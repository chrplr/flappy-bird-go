// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package rig converts an fmri-gym rig file (configs/<team>/rigs/<rig>.json,
// schema in fmri-gym's humans/config/rig.py) into the flag defaults of the
// DBP_MEG programs. Only what the rig file writes is converted: a key it
// leaves out stays at DBP_MEG's own default, not fmri-gym's.
//
// cmd/rig2toml writes the conversion into a block of the site file
// (RenderBlock, Splice); the -rig flag of the MEG programs (internal/rigflag)
// merges it into a copy of the site file at each run (ConfigFile).
package rig

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// Setting is one key of the block: a flag of the DBP_MEG programs, its value,
// and the field of the rig file it comes from.
type Setting struct {
	Key   string
	Value any // bool, int, float64 or string
	From  string
}

// Conversion is what a rig file gives: the settings, the comments that open
// the block (what the rig is, and what was not converted), and the warnings
// for the operator.
type Conversion struct {
	Settings []Setting
	Comments []string
	Warnings []string
}

// rigJSON is the part of a rig file that rig2toml reads. Pointers tell a key
// the file leaves out from one it sets to the zero value.
type rigJSON struct {
	Site            string `json:"site"`
	Rig             string `json:"rig"`
	PI              string `json:"pi"`
	Modality        string `json:"modality"`
	Monitor         string `json:"monitor"`
	Photodiode      string `json:"photodiode"`
	TriggerHardware string `json:"trigger_hardware"`
	Notes           string `json:"notes"`

	Screen *struct {
		Size         *string `json:"size"`
		IsFullscreen *bool   `json:"is_fullscreen"`
		Monitor      *int    `json:"monitor"`
		HasVsync     *bool   `json:"has_vsync"`
		Geometry     *struct {
			WidthCm    *float64 `json:"width_cm"`
			HeightCm   *float64 `json:"height_cm"`
			DistanceCm *float64 `json:"distance_cm"`
		} `json:"geometry"`
	} `json:"screen"`

	// json.RawMessage: present (even null) or absent.
	PhotodiodePatch json.RawMessage `json:"photodiode_patch"`

	Triggers *struct {
		Backend *string  `json:"backend"`
		Port    *string  `json:"port"`
		PulseMs *float64 `json:"pulse_ms"`
	} `json:"triggers"`

	Eyelink *struct {
		HostIP *string `json:"host_ip"`
	} `json:"eyelink"`

	DbpMeg *struct {
		ExclusiveFullscreen *string  `json:"exclusive_fullscreen"`
		IsRealtime          *bool    `json:"is_realtime"`
		RealtimePriority    *int     `json:"realtime_priority"`
		CenterShiftX        *int     `json:"center_shift_x"`
		CenterShiftY        *int     `json:"center_shift_y"`
		Magnification       *float64 `json:"magnification"`
	} `json:"dbp_meg"`

	DataRoot *string `json:"data_root"`

	// The fields fmri-gym plays from and DBP_MEG has no use for, named in the
	// block's comments when the file sets them.
	Inputs         json.RawMessage `json:"inputs"`
	ResponseKeys   json.RawMessage `json:"response_keys"`
	HasAudio       json.RawMessage `json:"has_audio"`
	StartFixation  json.RawMessage `json:"start_fixation"`
	EndFixation    json.RawMessage `json:"end_fixation"`
	RigMeasurement json.RawMessage `json:"rig_measurement"`
}

// photodiodePatch is a rig file's "photodiode_patch". fmri-gym fills what it
// leaves out with these defaults (PHOTODIODE_PATCH_DEFAULTS).
type photodiodePatch struct {
	Corner *string `json:"corner"`
	SizePx *int    `json:"size_px"`
}

const (
	defaultPatchCorner = "br"
	defaultPatchSizePx = 120
)

// fmri-gym's canvas when a rig file says no screen.size (DEFAULTS["screen"]).
const defaultCanvasW, defaultCanvasH = 1024, 768

// ttlKinds are fmri-gym's trigger backends that are also DBP_MEG TTL devices,
// with the name goxpyriment's triggers.Open gives them.
var ttlKinds = map[string]string{
	"dlpio8":    "dlpio8",
	"megttlbox": "megttlbox",
	"parallel":  "parallel",
}

// Size is a width and a height in pixels.
type Size struct{ W, H int }

func (s Size) String() string { return fmt.Sprintf("%dx%d", s.W, s.H) }

// ParseSize reads "1920x1080".
func ParseSize(s string) (Size, error) {
	w, h, ok := strings.Cut(strings.TrimSpace(s), "x")
	W, err1 := strconv.Atoi(strings.TrimSpace(w))
	H, err2 := strconv.Atoi(strings.TrimSpace(h))
	if !ok || err1 != nil || err2 != nil || W <= 0 || H <= 0 {
		return Size{}, fmt.Errorf("%q is not WIDTHxHEIGHT", s)
	}
	return Size{W, H}, nil
}

// Convert converts the rig file data (from path, named in the messages).
// monitor is the stimulus monitor's resolution, the zero size when not known:
// it converts the photodiode square of a fullscreen rig from fmri-gym's canvas
// pixels to screen pixels. monitorHint, in the warning given when it is not
// known, tells the operator how to give it ("give -monitor-resolution").
func Convert(data []byte, path string, monitor Size, monitorHint string) (Conversion, error) {
	var r rigJSON
	if err := json.Unmarshal(data, &r); err != nil {
		return Conversion{}, fmt.Errorf("%s: %v", path, err)
	}
	var c Conversion
	set := func(key string, value any, from string) {
		c.Settings = append(c.Settings, Setting{key, value, from})
	}
	skip := func(format string, args ...any) {
		c.Comments = append(c.Comments, "not converted: "+fmt.Sprintf(format, args...))
	}

	// What the rig is, for people. fmri-gym's site and rig are the team's
	// folder and the file's name when the file does not write them.
	site, rigName := r.Site, r.Rig
	if site == "" {
		site = filepath.Base(filepath.Dir(filepath.Dir(path)))
	}
	if rigName == "" {
		rigName = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	desc := []string{"rig " + site + "/" + rigName}
	for _, f := range []struct{ name, v string }{
		{"modality", r.Modality}, {"pi", r.PI}, {"monitor", r.Monitor},
		{"photodiode", r.Photodiode}, {"trigger hardware", r.TriggerHardware}, {"notes", r.Notes},
	} {
		if f.v != "" {
			desc = append(desc, fmt.Sprintf("%s: %s", f.name, oneLine(f.v)))
		}
	}
	c.Comments = append(c.Comments, desc...)

	// The screen.
	canvas := Size{defaultCanvasW, defaultCanvasH}
	fullscreen := true // fmri-gym's default, and DBP_MEG's
	if s := r.Screen; s != nil {
		if s.Size != nil {
			sz, err := ParseSize(*s.Size)
			if err != nil {
				return Conversion{}, fmt.Errorf("%s: screen.size: %v", path, err)
			}
			canvas = sz
		}
		if s.IsFullscreen != nil {
			fullscreen = *s.IsFullscreen
		}
		if s.Monitor != nil {
			if *s.Monitor < 0 {
				return Conversion{}, fmt.Errorf("%s: screen.monitor %d: must be 0 or more", path, *s.Monitor)
			}
			set("d", *s.Monitor, "screen.monitor")
		}
		if !fullscreen {
			// A window of screen.size, as -w with -resolution opens it.
			set("w", true, "screen.is_fullscreen = false")
			set("resolution", canvas.String(), "screen.size (the window's size)")
		} else if s.Size != nil {
			skip("screen.size %s: fmri-gym's canvas, scaled to fit the monitor; DBP_MEG's resolution would switch the monitor's mode", canvas)
		}
		if s.HasVsync != nil {
			skip("screen.has_vsync: the DBP_MEG programs always lock to the refresh")
		}
		if g := s.Geometry; g != nil {
			if g.WidthCm == nil || g.DistanceCm == nil || !(*g.WidthCm > 0) || !(*g.DistanceCm > 0) {
				return Conversion{}, fmt.Errorf("%s: screen.geometry: width_cm and distance_cm must be more than 0", path)
			}
			set("screen-width-cm", *g.WidthCm, "screen.geometry.width_cm")
			set("viewing-distance-cm", *g.DistanceCm, "screen.geometry.distance_cm")
		}
	}

	// The photodiode. fmri-gym: no photodiode_patch, no photodiode at the screen.
	if len(r.PhotodiodePatch) == 0 || string(r.PhotodiodePatch) == "null" {
		set("photodiode", false, "no photodiode_patch")
	} else {
		var p photodiodePatch
		if err := json.Unmarshal(r.PhotodiodePatch, &p); err != nil {
			return Conversion{}, fmt.Errorf("%s: photodiode_patch: %v", path, err)
		}
		corner, px := defaultPatchCorner, defaultPatchSizePx
		if p.Corner != nil {
			corner = *p.Corner
		}
		if p.SizePx != nil {
			px = *p.SizePx
		}
		switch corner {
		case "tl", "tr", "bl", "br":
		default:
			return Conversion{}, fmt.Errorf("%s: photodiode_patch.corner %q: want tl, tr, bl or br", path, corner)
		}
		if px <= 0 {
			return Conversion{}, fmt.Errorf("%s: photodiode_patch.size_px %d: must be more than 0", path, px)
		}
		set("photodiode", true, "photodiode_patch")
		set("photodiode-corner", corner, "photodiode_patch.corner")
		screenPx, from := px, "photodiode_patch.size_px"
		switch {
		case !fullscreen:
			// The canvas is the window: its pixels are the screen's.
		case monitor.W > 0:
			// fmri-gym scales the canvas to fit the monitor, aspect kept.
			k := math.Min(float64(monitor.W)/float64(canvas.W), float64(monitor.H)/float64(canvas.H))
			screenPx = int(math.Round(float64(px) * k))
			from = fmt.Sprintf("photodiode_patch.size_px %d on the %s canvas, scaled to the %s monitor", px, canvas, monitor)
		default:
			c.Warnings = append(c.Warnings, fmt.Sprintf(
				"photodiode-size = %d is fmri-gym's size in pixels of its %s canvas: right only if the monitor runs at %s; "+
					"%s to convert it to screen pixels", px, canvas, canvas, monitorHint))
			from += " (canvas pixels, not converted: monitor resolution unknown)"
		}
		set("photodiode-size", screenPx, from)
	}

	// The trigger line.
	if t := r.Triggers; t != nil {
		if t.Backend != nil {
			b := *t.Backend
			port := ""
			if t.Port != nil {
				port = *t.Port
			}
			switch kind, ok := ttlKinds[b]; {
			case ok && port != "":
				set("ttl", kind+":"+port, "triggers.backend, triggers.port")
			case ok:
				set("ttl", kind, "triggers.backend")
			case b == "null":
				skip("triggers.backend null: no TTL device")
			default:
				msg := fmt.Sprintf("triggers.backend %q", b)
				if port != "" {
					msg += fmt.Sprintf(" on %q", port)
				}
				c.Warnings = append(c.Warnings, msg+": not a TTL device of the DBP_MEG programs; set ttl in the site file, outside rig2toml's block "+
					"(bin/<program> -h lists the devices)")
				skip("%s: not a DBP_MEG TTL device", msg)
			}
		}
		if t.PulseMs != nil {
			if *t.PulseMs < 0 {
				return Conversion{}, fmt.Errorf("%s: triggers.pulse_ms %g: must not be negative", path, *t.PulseMs)
			}
			set("ttl-ms", *t.PulseMs, "triggers.pulse_ms")
		}
		skip("triggers.sync and triggers.codes: fmri-gym's own start and codes")
	}

	// The EyeLink.
	if e := r.Eyelink; e != nil && e.HostIP != nil {
		set("tracker-host", *e.HostIP, "eyelink.host_ip")
	}

	// What only the DBP_MEG programs read, in their names and units.
	if d := r.DbpMeg; d != nil {
		if v := d.ExclusiveFullscreen; v != nil {
			switch *v {
			case "auto", "on", "off":
			default:
				return Conversion{}, fmt.Errorf("%s: dbp_meg.exclusive_fullscreen %q: want auto, on or off", path, *v)
			}
			set("exclusive-fullscreen", *v, "dbp_meg.exclusive_fullscreen")
		}
		if v := d.IsRealtime; v != nil {
			set("no-realtime", !*v, "dbp_meg.is_realtime (its opposite)")
		}
		if v := d.RealtimePriority; v != nil {
			if *v < 1 || *v > 99 {
				return Conversion{}, fmt.Errorf("%s: dbp_meg.realtime_priority %d: want 1 to 99", path, *v)
			}
			set("realtime-priority", *v, "dbp_meg.realtime_priority")
		}
		if v := d.CenterShiftX; v != nil {
			set("center-shift-x", *v, "dbp_meg.center_shift_x")
		}
		if v := d.CenterShiftY; v != nil {
			set("center-shift-y", *v, "dbp_meg.center_shift_y")
		}
		if v := d.Magnification; v != nil {
			if !(*v > 0) {
				return Conversion{}, fmt.Errorf("%s: dbp_meg.magnification %g: must be more than 0", path, *v)
			}
			set("magnification", *v, "dbp_meg.magnification")
		}
	}

	// data_root is the folder every DBP toolbox writes into, each in a folder of
	// its own (DBP_Welcome's "Where the data go"). The MEG programs had no flag
	// for theirs (it was $GOXPY_DATA or ~/goxpy_data), so data_root was lost:
	// -results-dir (internal/rigflag) now takes <data_root>/dbp_meg. A relative
	// data_root is from the folder the program starts in, as in fmri-gym.
	if r.DataRoot != nil && *r.DataRoot != "" {
		set("results-dir", filepath.Join(*r.DataRoot, "dbp_meg"), "data_root, + dbp_meg")
	}

	// fmri-gym's own run settings.
	var own []string
	for _, f := range []struct {
		name string
		raw  json.RawMessage
	}{
		{"inputs", r.Inputs}, {"response_keys", r.ResponseKeys}, {"has_audio", r.HasAudio},
		{"start_fixation", r.StartFixation}, {"end_fixation", r.EndFixation},
		{"rig_measurement", r.RigMeasurement},
	} {
		if len(f.raw) > 0 {
			own = append(own, f.name)
		}
	}
	if len(own) > 0 {
		skip("%s: fmri-gym's own run settings", strings.Join(own, ", "))
	}
	return c, nil
}

// oneLine is s on one line, for a TOML comment.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// TOMLValue writes v as a TOML value.
func TOMLValue(v any) string {
	switch x := v.(type) {
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case float64:
		s := strconv.FormatFloat(x, 'f', -1, 64)
		if !strings.ContainsAny(s, ".eE") {
			s += ".0" // a float, as the flag is
		}
		return s
	case string:
		return tomlString(x)
	}
	panic(fmt.Sprintf("rig: no TOML form for %T", v))
}

// tomlString is s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\u%04X", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
