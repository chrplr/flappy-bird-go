// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package rigflag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chrplr/goxpyriment/config"
)

func TestScan(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want args
	}{
		{nil, args{}},
		{[]string{"-s", "3", "-w"}, args{}},
		{[]string{"-rig", "a.json"}, args{rig: "a.json"}},
		{[]string{"--rig", "a.json"}, args{rig: "a.json"}},
		{[]string{"-rig=a.json"}, args{rig: "a.json"}},
		{[]string{"--rig=a.json", "-d", "1"}, args{rig: "a.json"}},
		{[]string{"-rig", "a.json", "-rig", "b.json"}, args{rig: "b.json"}}, // the last wins
		{[]string{"-w", "-resolution", "800x600", "-rig", "a.json"}, args{rig: "a.json", resolution: "800x600"}},
		{[]string{"-config", "x.toml", "-rig", "a.json"}, args{rig: "a.json", configFile: "x.toml", config: true}},
		{[]string{"--config=x.toml"}, args{configFile: "x.toml", config: true}},
		{[]string{"-results-dir", "/d", "-s", "1"}, args{resultsDir: "/d", resultsDirSet: true}},
		{[]string{"-results-dir="}, args{resultsDirSet: true}}, // given, empty
		{[]string{"-d", "1", "--", "-rig", "a.json"}, args{}},  // after --, arguments
		{[]string{"-rigs", "a.json"}, args{}},                  // another flag
	} {
		if got := scan(c.argv); got != c.want {
			t.Errorf("scan(%q) = %+v, want %+v", c.argv, got, c.want)
		}
	}
}

// -results-dir: the command line, else the program's table, else the top
// level of the file the program reads (-config's, else the site file).
func TestResultsDirOf(t *testing.T) {
	dir := t.TempDir()
	site := filepath.Join(dir, "site.toml")
	other := filepath.Join(dir, "other.toml")
	if err := os.WriteFile(site, []byte("results-dir = \"/top\"\n[MEG-ARC]\nresults-dir = \"/arc\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("results-dir = \"/other\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args          []string
		path, program string
		want          string
		cli           bool
	}{
		{nil, "", "MEG-ARC", "", false},
		{[]string{"-results-dir", "/cli"}, site, "MEG-ARC", "/cli", true},
		{[]string{"-results-dir", ""}, site, "MEG-ARC", "", true}, // clears the site file's
		{nil, site, "MEG-ARC", "/arc", false},
		{nil, site, "MEG-left-right", "/top", false},
		{[]string{"-config", other}, site, "MEG-ARC", "/other", false},
	} {
		got, cli, err := resultsDirOf(c.args, c.path, c.program)
		if err != nil || got != c.want || cli != c.cli {
			t.Errorf("resultsDirOf(%q, %s, %s) = %q, %v, %v; want %q, %v", c.args, filepath.Base(c.path), c.program, got, cli, err, c.want, c.cli)
		}
	}
	// The merged file of -rig carries the rig's data_root.
	rigPath := filepath.Join(dir, "rig.json")
	if err := os.WriteFile(rigPath, []byte(`{"data_root": "/data/DBP"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	path, _, err := configFile([]string{"-rig", rigPath}, "/r/bin/MEG-left-right", "", filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _, err := resultsDirOf(nil, path, "MEG-left-right"); err != nil || got != filepath.Join("/data/DBP", "dbp_meg") {
		t.Errorf("-rig: results-dir %q, %v", got, err)
	}
}

// The folder: -results-dir of the command line, else $GOXPY_DATA, else
// -results-dir of the site file; absolute, from the folder the program starts in.
func TestDataDir(t *testing.T) {
	cwd := filepath.FromSlash("/w/dbp_meg")
	abs := func(p string) string { return filepath.Join(cwd, filepath.FromSlash(p)) }
	for _, c := range []struct {
		flagDir   string
		cli       bool
		env       string
		want      string // "" leaves $GOXPY_DATA as it is
		lineMatch string
	}{
		{"", false, "", "", ""},
		{"", false, "/env", "", ""},
		{"", true, "/env", "", ""}, // -results-dir "": $GOXPY_DATA, else ~/goxpy_data
		{"data/dbp_meg", false, "", abs("data/dbp_meg"), "(the site file)"},
		{"data/dbp_meg", false, "/env", "", "of the site file not used: $GOXPY_DATA is set (/env)"},
		{"data/dbp_meg", false, "  ", abs("data/dbp_meg"), "(the site file)"}, // blank: unset
		{"/abs/../d", true, "", filepath.Clean("/abs/../d"), "(the command line)"},
		{"x", true, "/env", abs("x"), "(the command line, in place of $GOXPY_DATA)"},
	} {
		got, line := dataDir(c.flagDir, c.cli, "the site file", c.env, cwd)
		if got != c.want || !strings.Contains(line, c.lineMatch) || (c.lineMatch == "") != (line == "") {
			t.Errorf("dataDir(%q, %v, %q) = %q, %q; want %q, a line with %q", c.flagDir, c.cli, c.env, got, line, c.want, c.lineMatch)
		}
	}
}

func TestProgramName(t *testing.T) {
	for exe, want := range map[string]string{
		"/r/bin/MEG-left-right":                     "MEG-left-right",
		`C:\r\bin\MEG-left-right.exe`:               "MEG-left-right",
		"/r/bin/MEG-ARC.app/Contents/MacOS/MEG-ARC": "MEG-ARC",
	} {
		if got := programName(exe); got != want {
			t.Errorf("programName(%q) = %q, want %q", exe, got, want)
		}
	}
}

const megRig = `{"screen": {"monitor": 1, "geometry": {"width_cm": 48, "distance_cm": 100}},
 "photodiode_patch": {"corner": "tl", "size_px": 120}}`

func TestConfigFile(t *testing.T) {
	dir := t.TempDir()
	site := filepath.Join(dir, "site.toml")
	if err := os.WriteFile(site, []byte("d = 0\nresolution = \"1920x1080\"\n[MEG-ARC]\nphotodiode-size = 50\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rigPath := filepath.Join(dir, "meg.json")
	if err := os.WriteFile(rigPath, []byte(megRig), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(dir, "cache")

	// Without -rig: the site file, untouched, and nothing to record.
	if path, lines, err := configFile([]string{"-d", "1"}, "/r/bin/MEG-ARC", site, cache); err != nil || path != site || lines != nil {
		t.Errorf("without -rig: %q %q %v", path, lines, err)
	}
	if path, _, err := configFile(nil, "/r/bin/MEG-ARC", "", cache); err != nil || path != "" {
		t.Errorf("without -rig or site file: %q %v", path, err)
	}

	// With -rig: the merged file, in which the program's table still wins.
	path, lines, err := configFile([]string{"-rig", rigPath}, "/r/bin/MEG-ARC", site, cache)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != cache || scanned != rigPath {
		t.Errorf("merged file %s, scanned %q", path, scanned)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "rig: replaces in site.toml: d") {
		t.Errorf("lines %q", lines)
	}
	arc, err := config.Load(path, "MEG-ARC")
	if err != nil {
		t.Fatal(err)
	}
	if arc["d"] != "1" || arc["photodiode-corner"] != "tl" || arc["photodiode-size"] != "50" {
		t.Errorf("[MEG-ARC]: %v", arc)
	}
	// The resolution on the command line converts the photodiode square.
	path, _, err = configFile([]string{"-resolution", "1024x768", "-rig", rigPath}, "/r/bin/MEG-left-right", site, cache)
	if err != nil {
		t.Fatal(err)
	}
	if top, _ := config.Load(path, "MEG-left-right"); top["photodiode-size"] != "120" {
		t.Errorf("-resolution 1024x768: photodiode-size %q, want 120", top["photodiode-size"])
	}

	for name, argv := range map[string][]string{
		"with -config":   {"-config", site, "-rig", rigPath},
		"bad resolution": {"-resolution", "big", "-rig", rigPath},
		"no rig file":    {"-rig", filepath.Join(dir, "none.json")},
	} {
		if _, _, err := configFile(argv, "/r/bin/MEG-ARC", site, cache); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
