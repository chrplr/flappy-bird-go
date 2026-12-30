// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAxisValue(t *testing.T) {
	// fmri-gym's formula worked out by hand for testAxis: past the drift, a raw
	// value r on the high side reads ((r - rest) - drift) / (span - drift), with
	// span 1.155, and on the low side -((rest - r) - drift) / (0.366 - drift).
	for _, c := range []struct{ raw, want float64 }{
		{0.995, 1}, {1, 1}, {-0.526, -1}, {-1, -1}, // the stops, and past them
		{-0.16, 0}, {-0.1, 0}, {-0.22, 0}, // within the drift of rest
		{0, 0.085 / 1.08}, {0.5, 0.585 / 1.08}, {-0.25, -0.015 / 0.291},
	} {
		if got := testAxis.value(c.raw); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("value(%g) = %g, want %g", c.raw, got, c.want)
		}
	}
}

// readmeCalibration is the example of fmri-gym's README, as gamepad-calibration
// writes it.
const readmeCalibration = `{"format": 1, "device": "Current Designs, Inc. 932", "tuned_from": null, "made": "2026-10-21T14:15:00+00:00",
 "axes": {"CONTROLLER_AXIS_LEFTX": {"rest": -0.16, "low": -0.526, "high": 0.995, "drift": 0.075, "on": 0.5, "off": 0.3},
          "CONTROLLER_AXIS_LEFTY": {"rest": -0.013, "low": -0.683, "high": 0.867, "drift": 0.006, "on": 0.5, "off": 0.3}}}`

func TestNewestCalibration(t *testing.T) {
	if got := slug("Current Designs, Inc. 932"); got != "Current-Designs-Inc-932" {
		t.Errorf("slug %q", got)
	}
	if got := slug(" !! "); got != "pad" {
		t.Errorf("slug of no name %q", got)
	}
	dir := t.TempDir()
	at := time.Now().Add(-time.Hour)
	for i, name := range []string{
		"Current-Designs-Inc-932_20261101-090000.json",  // the newest of the GMPD3's
		"Current-Designs-Inc-932_20261021-141500.json",  // older, though later in its name
		"Xbox-Wireless-Controller_20261120-100000.json", // newer, but another device's
		"Current-Designs-Inc-932_20261125-080000.csv",   // a recording, not a calibration
	} {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		mtime := at.Add(time.Duration(i) * time.Minute)
		if i == 1 {
			mtime = at.Add(-time.Minute)
		}
		if err := os.Chtimes(f, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	got, err := newestCalibration(dir, "Current Designs, Inc. 932")
	if err != nil || filepath.Base(got) != "Current-Designs-Inc-932_20261101-090000.json" {
		t.Errorf("newest %q, %v", got, err)
	}
	if got, err := newestCalibration(dir, "Some Other Pad"); got != "" || err != nil {
		t.Errorf("newest of a pad with none: %q, %v", got, err)
	}
}

func TestLoadCalibration(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	p := &pad{kind: gmpd3, name: "Current Designs, Inc. 932"}
	leftX := []string{"CONTROLLER_AXIS_LEFTX"}
	if err := p.loadCalibration("", leftX); err == nil || !strings.Contains(err.Error(), "no calibration of") {
		t.Errorf("none in the folder: %v", err)
	}

	pads := filepath.Join(cfg, "fmri-gym", "pads")
	if err := os.MkdirAll(pads, 0o755); err != nil {
		t.Fatal(err)
	}
	inFolder := filepath.Join(pads, "Current-Designs-Inc-932_20261021-141500.json")
	if err := os.WriteFile(inFolder, []byte(readmeCalibration), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.loadCalibration("", leftX); err != nil || p.calPath != inFolder || p.cal.Axes["CONTROLLER_AXIS_LEFTX"] != testAxis {
		t.Errorf("from the folder: %v, %q", err, p.calPath)
	}

	file := func(body string) string {
		f := filepath.Join(t.TempDir(), "cal.json")
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	if f := file(readmeCalibration); p.loadCalibration(f, leftX) != nil || p.calPath != f {
		t.Errorf("a file given: %q", p.calPath)
	}
	if err := p.loadCalibration(file(readmeCalibration), []string{"CONTROLLER_AXIS_RIGHTX"}); err == nil ||
		!strings.Contains(err.Error(), "has no CONTROLLER_AXIS_RIGHTX, which -controls reads") {
		t.Errorf("an axis it does not have: %v", err)
	}
	if err := p.loadCalibration(file("not json"), leftX); err == nil {
		t.Error("a file that is not JSON: no error")
	}
}
