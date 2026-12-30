// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package rig

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// settingsOf is the Conversion's settings as key -> value.
func settingsOf(c Conversion) map[string]any {
	m := map[string]any{}
	for _, s := range c.Settings {
		m[s.Key] = s.Value
	}
	return m
}

func convertFile(t *testing.T, path string, monitor Size) Conversion {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Convert(data, path, monitor, "give the resolution")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// fmri-gym's own rig files (testdata/README.md), as fmri-gym documents them.
func TestConvertFmriGymRigs(t *testing.T) {
	for _, c := range []struct {
		file     string
		want     map[string]any
		warnings int
	}{
		// MEG: fullscreen, the photodiode square at the bottom right (120 px on
		// the 1024x768 canvas, 169 on a 1920x1080 monitor), codes over a serial
		// port that DBP_MEG has no device for.
		{"examples/rigs/meg.json", map[string]any{
			"d": 0, "screen-width-cm": 48.0, "viewing-distance-cm": 100.0,
			"photodiode": true, "photodiode-corner": "br", "photodiode-size": 169, "results-dir": "data/dbp_meg"}, 1},
		// fMRI: no photodiode patch, so no photodiode; the null backend sets no ttl.
		{"examples/rigs/fmri.json", map[string]any{
			"d": 0, "screen-width-cm": 40.0, "viewing-distance-cm": 100.0, "photodiode": false,
			"results-dir": "data/dbp_meg"}, 0},
		// The geometry alone.
		{"examples/rigs/minimal.json", map[string]any{
			"screen-width-cm": 28.6, "viewing-distance-cm": 50.0, "photodiode": false}, 0},
		// Windowed: -w, the window of screen.size.
		{"examples/rigs/gmpd3.json", map[string]any{
			"d": 0, "w": true, "resolution": "1024x768", "screen-width-cm": 53.1, "viewing-distance-cm": 60.0,
			"photodiode": false, "results-dir": "data/dbp_meg"}, 0},
		{"examples/rigs/laptop.json", map[string]any{
			"d": 0, "w": true, "resolution": "1024x768", "screen-width-cm": 28.6, "viewing-distance-cm": 50.0,
			"photodiode": false, "results-dir": "data/dbp_meg"}, 0},
		// The second monitor, and the pulse length.
		{"BC/rigs/3T_MIT_GMPD3.json", map[string]any{
			"d": 1, "screen-width-cm": 44.5, "viewing-distance-cm": 122.0, "photodiode": false, "ttl-ms": 10.0,
			"results-dir": "data/dbp_meg"}, 0},
	} {
		conv := convertFile(t, filepath.Join("testdata", c.file), Size{1920, 1080})
		if got := settingsOf(conv); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.file, got, c.want)
		}
		if len(conv.Warnings) != c.warnings {
			t.Errorf("%s: warnings %q, want %d", c.file, conv.Warnings, c.warnings)
		}
	}
}

// The square of a fullscreen rig is in fmri-gym's canvas pixels: converted when
// the monitor's resolution is known, copied with a warning when it is not. A
// window's pixels are the screen's.
func TestPhotodiodeSize(t *testing.T) {
	meg := filepath.Join("testdata", "examples/rigs/meg.json")
	for _, c := range []struct {
		monitor Size
		want    int
		warn    bool
	}{
		{Size{1920, 1080}, 169, false}, // 120 × 1080/768
		{Size{1024, 768}, 120, false},
		{Size{2560, 1080}, 169, false}, // wider than 4:3: the height decides
		{Size{1280, 1024}, 150, false}, // 5:4: the width decides, 120 × 1280/1024
		{Size{}, 120, true},
	} {
		conv := convertFile(t, meg, c.monitor)
		if got := settingsOf(conv)["photodiode-size"]; got != c.want {
			t.Errorf("monitor %v: photodiode-size %v, want %d", c.monitor, got, c.want)
		}
		if warned := strings.Contains(strings.Join(conv.Warnings, " "), "canvas"); warned != c.warn {
			t.Errorf("monitor %v: warnings %q, want a canvas warning %t", c.monitor, conv.Warnings, c.warn)
		}
	}
	window := []byte(`{"screen": {"size": "800x600", "is_fullscreen": false}, "photodiode_patch": {"corner": "tl", "size_px": 80}}`)
	conv, err := Convert(window, "w.json", Size{}, "give the resolution")
	if err != nil {
		t.Fatal(err)
	}
	if got := settingsOf(conv); got["photodiode-size"] != 80 || got["photodiode-corner"] != "tl" || len(conv.Warnings) != 0 {
		t.Errorf("windowed rig: %v, warnings %q", got, conv.Warnings)
	}
	// fmri-gym's defaults for what the patch leaves out: br, 120.
	conv, err = Convert([]byte(`{"photodiode_patch": {}}`), "p.json", Size{1024, 768}, "give the resolution")
	if err != nil {
		t.Fatal(err)
	}
	if got := settingsOf(conv); got["photodiode-corner"] != "br" || got["photodiode-size"] != 120 {
		t.Errorf("empty patch: %v", got)
	}
}

// fullRig sets every field rig2toml converts.
const fullRig = `{
  "screen": {"size": "1024x768", "is_fullscreen": true, "monitor": 2,
             "geometry": {"width_cm": 70.8, "height_cm": 39.8, "distance_cm": 120}},
  "photodiode_patch": {"corner": "tr", "size_px": 100},
  "triggers": {"backend": "megttlbox", "port": "/dev/ttyACM0", "pulse_ms": 5},
  "eyelink": {"host_ip": "100.1.1.1"},
  "dbp_meg": {"exclusive_fullscreen": "on", "is_realtime": false, "realtime_priority": 40,
              "center_shift_x": -40, "center_shift_y": 12, "magnification": 0.95},
  "data_root": "/data/DBP"
}`

func TestConvertEverything(t *testing.T) {
	conv, err := Convert([]byte(fullRig), "full.json", Size{1024, 768}, "give the resolution")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"d": 2, "screen-width-cm": 70.8, "viewing-distance-cm": 120.0,
		"photodiode": true, "photodiode-corner": "tr", "photodiode-size": 100,
		"ttl": "megttlbox:/dev/ttyACM0", "ttl-ms": 5.0, "tracker-host": "100.1.1.1",
		"exclusive-fullscreen": "on", "no-realtime": true, "realtime-priority": 40,
		"center-shift-x": -40, "center-shift-y": 12, "magnification": 0.95,
		"results-dir": filepath.Join("/data/DBP", "dbp_meg"),
	}
	if got := settingsOf(conv); !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %v\nwant %v", got, want)
	}
	for backend, ttl := range map[string]string{
		`"backend": "parallel", "port": "/dev/parport1"`: "parallel:/dev/parport1",
		`"backend": "dlpio8"`:                            "dlpio8",
	} {
		conv, err := Convert([]byte(`{"triggers": {`+backend+`}}`), "t.json", Size{}, "give the resolution")
		if err != nil {
			t.Fatal(err)
		}
		if got := settingsOf(conv)["ttl"]; got != ttl {
			t.Errorf("%s: ttl %v, want %q", backend, got, ttl)
		}
	}
}

func TestBadRigsAreRefused(t *testing.T) {
	for name, rig := range map[string]string{
		"not JSON":            `{`,
		"bad size":            `{"screen": {"size": "big"}}`,
		"negative monitor":    `{"screen": {"monitor": -1}}`,
		"no distance":         `{"screen": {"geometry": {"width_cm": 40}}}`,
		"bad corner":          `{"photodiode_patch": {"corner": "middle"}}`,
		"no square":           `{"photodiode_patch": {"size_px": 0}}`,
		"negative pulse":      `{"triggers": {"pulse_ms": -1}}`,
		"bad fullscreen mode": `{"dbp_meg": {"exclusive_fullscreen": "yes"}}`,
		"priority too high":   `{"dbp_meg": {"realtime_priority": 100}}`,
		"no magnification":    `{"dbp_meg": {"magnification": 0}}`,
	} {
		if _, err := Convert([]byte(rig), "bad.json", Size{}, "give the resolution"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFindBlockRefusesAHandEditedBlock(t *testing.T) {
	for name, text := range map[string]string{
		"no end":       BeginMarker + "\nd = 0\n",
		"no begin":     "d = 0\n" + EndMarker + "\n",
		"two blocks":   BeginMarker + "\n" + EndMarker + "\n" + BeginMarker + "\n" + EndMarker + "\n",
		"nested begin": BeginMarker + "\n" + BeginMarker + "\n" + EndMarker + "\n",
	} {
		if _, err := findBlock([]byte(text)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Every key rig2toml writes is a flag of a MEG program or of goxpyriment's
// experiment flags: a key that is a flag of none would be ignored by every
// program, and the rig's setting lost without a word.
func TestEveryKeyIsAFlag(t *testing.T) {
	conv, err := Convert([]byte(fullRig), "full.json", Size{1024, 768}, "give the resolution")
	if err != nil {
		t.Fatal(err)
	}
	keys := settingsOf(conv)
	win, err := Convert([]byte(`{"screen": {"is_fullscreen": false}}`), "w.json", Size{}, "give the resolution")
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range settingsOf(win) {
		keys[k] = v
	}
	// The sources that register flags: the programs, internal/rigflag (-rig and
	// -results-dir, which they all have), and goxpyriment's control.
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/chrplr/goxpyriment").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	files, _ := filepath.Glob("../../cmd/*/*.go")
	rigflag, _ := filepath.Glob("../rigflag/*.go")
	files = append(files, rigflag...)
	more, _ := filepath.Glob(filepath.Join(strings.TrimSpace(string(out)), "control", "*.go"))
	var src strings.Builder
	for _, f := range append(files, more...) {
		if !strings.HasSuffix(f, "_test.go") {
			src.Write(mustRead(t, f))
		}
	}
	// Settings of DBP_MEG programs that flappy-bird has no use for: the screen
	// geometry (its sizes are in pixels) and the eye tracker.
	for _, k := range []string{"screen-width-cm", "viewing-distance-cm", "tracker-host"} {
		delete(keys, k)
	}
	for k := range keys {
		re := regexp.MustCompile(`flag\.[A-Za-z0-9]+\((&[^,]+, )?"` + regexp.QuoteMeta(k) + `"`)
		if !re.MatchString(src.String()) {
			t.Errorf("%s is not a flag of any program", k)
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
