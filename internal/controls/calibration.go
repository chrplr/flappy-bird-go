// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

// A controller's stick calibration, as fmri-gym's gamepad-calibration writes it
// (humans/standalone/gamepad_calibration.py, humans/inputs/calibration.py): for
// each stick axis, where it rests, its two stops and how far its centre drifts,
// as raw values (-1..1), and the value past which a side is pressed (on) and
// under which it is released (off).
//
//	{"axes": {"CONTROLLER_AXIS_LEFTX": {"rest": -0.16, "low": -0.526, "high": 0.995,
//	                                    "drift": 0.075, "on": 0.5, "off": 0.3}, ...}, ...}
//
// Making the file, and checking it, is fmri-gym's job; this package only reads
// the numbers and applies them as fmri-gym does. fmri-gym keeps one file per
// controller per measurement in $XDG_CONFIG_HOME/fmri-gym/pads
// (~/.config/fmri-gym/pads), named after the device and the time, and the
// newest of the controller is read, as fmri-gym reads it.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// calibration is the part of a calibration file that is read: its axes, by
// fmri-gym's names for them.
type calibration struct {
	Axes map[string]axisCalibration `json:"axes"`
}

// axisCalibration is one stick axis, in raw values.
type axisCalibration struct {
	Rest  float64 `json:"rest"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
	Drift float64 `json:"drift"`
	On    float64 `json:"on"`  // a side's value that presses it
	Off   float64 `json:"off"` // and under which it is released
}

// value is a raw value as the axis's value, -1..1, as fmri-gym's
// AxisCalibration.value computes it: the fraction of the travel on its side of
// rest, each side scaled by its own span so that each stop reads -1 or +1;
// 0 within drift of rest, and rescaled past that.
func (a axisCalibration) value(raw float64) float64 {
	span := a.High - a.Rest
	if raw < a.Rest {
		span = a.Rest - a.Low
	}
	if span <= 1e-6 {
		return 0
	}
	n := max(-1, min(1, (raw-a.Rest)/span))
	dead := a.Drift / span
	if math.Abs(n) <= dead {
		return 0
	}
	return math.Copysign((math.Abs(n)-dead)/(1-dead), n)
}

// calibrationsDir is where fmri-gym keeps this machine's calibrations.
func calibrationsDir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "fmri-gym", "pads"), nil
}

var notSlug = regexp.MustCompile(`[^A-Za-z0-9]+`)

// slug is a device's name as fmri-gym writes it in a file name.
func slug(name string) string {
	if s := strings.Trim(notSlug.ReplaceAllString(name, "-"), "-"); s != "" {
		return s
	}
	return "pad"
}

// newestCalibration is the newest calibration file of device in dir, by file
// time then name, as fmri-gym picks it; "" when there is none.
func newestCalibration(dir, device string) (string, error) {
	files, err := filepath.Glob(filepath.Join(dir, slug(device)+"_*.json"))
	if err != nil {
		return "", err
	}
	newest, newestNS := "", int64(0)
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil {
			return "", err
		}
		if ns := fi.ModTime().UnixNano(); newest == "" || ns > newestNS || ns == newestNS && f > newest {
			newest, newestNS = f, ns
		}
	}
	return newest, nil
}

// loadCalibration reads the calibration of p's sticks: file, or else p's newest
// in fmri-gym's folder, found by the device's name. axes are the stick axes
// that answer; a file without one of them could not read it.
func (p *pad) loadCalibration(file string, axes []string) error {
	path := file
	if path == "" {
		dir, err := calibrationsDir()
		if err != nil {
			return err
		}
		if path, err = newestCalibration(dir, p.name); err != nil {
			return err
		}
		if path == "" {
			return fmt.Errorf("no calibration of %q in %s: calibrate it with fmri-gym's gamepad-calibration, "+
				"or give its file (-pad-calibration)", p.name, dir)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var c calibration
	if err := json.Unmarshal(b, &c); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for _, a := range axes {
		if _, ok := c.Axes[a]; !ok {
			return fmt.Errorf("%s has no %s, which -controls reads", path, a)
		}
	}
	p.cal, p.calPath = &c, path
	return nil
}
