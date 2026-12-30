// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package rig

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chrplr/goxpyriment/config"
)

// sitePart is a site file of a PC that sets keys the rig file sets too.
const sitePart = `# This PC's settings
d = 1
ttl = "parallel:/dev/parport1"
button-ttl = "a=129,b=130"
resolution = "1920x1080"

[MEG-Reading-Sentences]
photodiode-size = 200

[MEG-ARC]
accept-key = "1"
`

func writeFile(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The rig replaces the site file's top-level keys, the tables still override
// it, and the site file's other keys come through.
func TestConfigFileMerges(t *testing.T) {
	dir := t.TempDir()
	site := writeFile(t, filepath.Join(dir, "site.toml"), sitePart)
	rig := writeFile(t, filepath.Join(dir, "full.json"), fullRig)

	path, lines, err := ConfigFile(site, rig, "MEG-left-right", filepath.Join(dir, "cache"), Size{})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != filepath.Join(dir, "cache") || !strings.HasPrefix(filepath.Base(path), "rig-") {
		t.Errorf("merged file at %s", path)
	}
	top, err := config.Load(path, "")
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"d": "2", "ttl": "megttlbox:/dev/ttyACM0", // the rig's, in place of the site file's
		"button-ttl": "a=129,b=130", "resolution": "1920x1080", // the site file's own
		"screen-width-cm": "70.8", "viewing-distance-cm": "120", "ttl-ms": "5", "magnification": "0.95",
		"photodiode-size": "141", // 100 on the 1024x768 canvas, on the site file's 1920x1080
	} {
		if top[k] != v {
			t.Errorf("top level %s = %q, want %q", k, top[k], v)
		}
	}
	if rs, _ := config.Load(path, "MEG-Reading-Sentences"); rs["photodiode-size"] != "200" || rs["d"] != "2" {
		t.Errorf("[MEG-Reading-Sentences]: photodiode-size %q (want its own 200), d %q (want the rig's 2)", rs["photodiode-size"], rs["d"])
	}
	if arc, _ := config.Load(path, "MEG-ARC"); arc["accept-key"] != "1" {
		t.Errorf("[MEG-ARC] accept-key = %q, want 1", arc["accept-key"])
	}
	all := strings.Join(lines, "\n")
	for _, want := range []string{"rig: " + rig + " (sha256 ", "rig: replaces in site.toml: d, ttl\n"} {
		if !strings.Contains(all+"\n", want) {
			t.Errorf("lines %q: no %q", lines, want)
		}
	}
	text := string(mustRead(t, path))
	if !strings.Contains(text, "# rig file: "+rig) || !strings.Contains(text, "# site file: "+site) {
		t.Errorf("the merged file does not name its sources:\n%s", text)
	}

	// Again: the same file, left as it is.
	again, _, err := ConfigFile(site, rig, "MEG-left-right", filepath.Join(dir, "cache"), Size{})
	if err != nil || again != path {
		t.Errorf("second merge: %s %v, want %s", again, err, path)
	}
	// Another rig file: another merged file.
	other := writeFile(t, filepath.Join(dir, "fmri.json"), string(mustRead(t, filepath.Join("testdata", "examples/rigs/fmri.json"))))
	if p, _, err := ConfigFile(site, other, "MEG-left-right", filepath.Join(dir, "cache"), Size{}); err != nil || p == path {
		t.Errorf("another rig: %s %v", p, err)
	}
}

// The resolution on the command line wins over the site file's, and so does a
// program's table over the top level, for the photodiode square.
func TestConfigFileMonitor(t *testing.T) {
	dir := t.TempDir()
	site := writeFile(t, filepath.Join(dir, "site.toml"), "resolution = \"1920x1080\"\n[MEG-movie]\nresolution = \"1024x768\"\n")
	rig := writeFile(t, filepath.Join(dir, "meg.json"), string(mustRead(t, filepath.Join("testdata", "examples/rigs/meg.json"))))
	for _, c := range []struct {
		program string
		monitor Size
		want    string
	}{
		{"MEG-left-right", Size{}, "169"},
		{"MEG-movie", Size{}, "120"},
		{"MEG-left-right", Size{1280, 1024}, "150"},
	} {
		path, _, err := ConfigFile(site, rig, c.program, dir, c.monitor)
		if err != nil {
			t.Fatal(err)
		}
		if top, _ := config.Load(path, ""); top["photodiode-size"] != c.want {
			t.Errorf("%s, monitor %v: photodiode-size %q, want %s", c.program, c.monitor, top["photodiode-size"], c.want)
		}
	}
	// No resolution anywhere: copied, with a warning that says what to do.
	_, lines, err := ConfigFile("", rig, "MEG-left-right", dir, Size{})
	if err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(lines, "\n"); !strings.Contains(all, "rig: warning: photodiode-size = 120") || !strings.Contains(all, MonitorHint) {
		t.Errorf("no warning: %q", lines)
	}
}

// A site file with a rig2toml block: the -rig file replaces the block's keys.
func TestConfigFileOverABlock(t *testing.T) {
	dir := t.TempDir()
	meg := filepath.Join("testdata", "examples/rigs/meg.json")
	conv, err := Convert(mustRead(t, meg), meg, Size{1920, 1080}, "")
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, s := range conv.Settings {
		keys = append(keys, s.Key)
	}
	text, _, err := Splice([]byte("button-ttl = \"a=129\"\n"), RenderBlock(conv, meg, "0", "2026-11-24"), keys)
	if err != nil {
		t.Fatal(err)
	}
	site := writeFile(t, filepath.Join(dir, "site.toml"), string(text))
	rig := writeFile(t, filepath.Join(dir, "fmri.json"), string(mustRead(t, filepath.Join("testdata", "examples/rigs/fmri.json"))))
	path, _, err := ConfigFile(site, rig, "MEG-left-right", dir, Size{})
	if err != nil {
		t.Fatal(err)
	}
	top, _ := config.Load(path, "")
	// fmri.json: no photodiode, a 40 cm screen; the block's corner stays, as the
	// fmri rig does not set one (and -photodiode false makes it moot).
	if top["photodiode"] != "false" || top["screen-width-cm"] != "40" || top["button-ttl"] != "a=129" {
		t.Errorf("%v", top)
	}
}

// Every fmri-gym rig file of testdata, over no site file and over one.
func TestConfigFileFmriGymRigs(t *testing.T) {
	dir := t.TempDir()
	site := writeFile(t, filepath.Join(dir, "site.toml"), sitePart)
	rigs, _ := filepath.Glob(filepath.Join("testdata", "*", "rigs", "*.json"))
	if len(rigs) < 5 {
		t.Fatalf("rig files: %v", rigs)
	}
	for _, r := range rigs {
		for _, s := range []string{"", site} {
			if _, _, err := ConfigFile(s, r, "MEG-ARC", dir, Size{}); err != nil {
				t.Errorf("%s over %q: %v", r, s, err)
			}
		}
	}
}

func TestConfigFileErrors(t *testing.T) {
	dir := t.TempDir()
	rig := writeFile(t, filepath.Join(dir, "full.json"), fullRig)
	for name, c := range map[string]struct{ site, rig string }{
		"no rig file":    {"", filepath.Join(dir, "none.json")},
		"bad rig file":   {"", writeFile(t, filepath.Join(dir, "bad.json"), `{"screen": {"monitor": -1}}`)},
		"no site file":   {filepath.Join(dir, "none.toml"), rig},
		"bad site file":  {writeFile(t, filepath.Join(dir, "bad.toml"), "d = \n"), rig},
		"a table d":      {writeFile(t, filepath.Join(dir, "table.toml"), "[d]\nx = 1\n"), rig},
		"bad resolution": {writeFile(t, filepath.Join(dir, "res.toml"), "resolution = \"big\"\n"), rig},
	} {
		if _, _, err := ConfigFile(c.site, c.rig, "MEG-left-right", dir, Size{}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// What a program does with the merged file: goxpyriment's ParseFlags sets the
// flags from it, and the command line still wins.
func TestCommandLineWins(t *testing.T) {
	dir := t.TempDir()
	site := writeFile(t, filepath.Join(dir, "site.toml"), sitePart)
	rig := writeFile(t, filepath.Join(dir, "full.json"), fullRig)
	path, _, err := ConfigFile(site, rig, "MEG-left-right", dir, Size{})
	if err != nil {
		t.Fatal(err)
	}
	fs := flag.NewFlagSet("MEG-left-right", flag.ContinueOnError)
	d := fs.Int("d", -1, "")
	ttl := fs.String("ttl", "", "")
	width := fs.Float64("screen-width-cm", 0, "")
	fs.String("rig", "", "")
	fs.String(config.FlagName, path, "")
	if _, err := config.ParseFlags(fs, []string{"-d", "3", "-rig", rig}, "MEG-left-right"); err != nil {
		t.Fatal(err)
	}
	if *d != 3 || *ttl != "megttlbox:/dev/ttyACM0" || *width != 70.8 {
		t.Errorf("d %d (want 3, the command line's), ttl %q, screen-width-cm %g (want the rig's)", *d, *ttl, *width)
	}
}
