// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chrplr/goxpyriment/config"
)

// parseWithSite parses args for a program named prog whose -controls default
// is def, with site as its site file ("" = none), as goxpyriment does, and
// returns the flag set.
func parseWithSite(t *testing.T, prog, def, site string, args ...string) *flag.FlagSet {
	t.Helper()
	fs := flag.NewFlagSet(prog, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("controls", def, "")
	path := ""
	if site != "" {
		path = filepath.Join(t.TempDir(), "site.toml")
		if err := os.WriteFile(path, []byte(site), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fs.String(config.FlagName, path, "")
	if _, err := config.ParseFlags(fs, args, prog); err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestCheckReplaced(t *testing.T) {
	const lr = `{"controls": {"left": 0, "right": 1}}`
	const vcs = `{"controls": {"1": 0, "2": 1, "3": 2, "4": 3}}`
	for _, c := range []struct {
		name, prog, def, site string
		args                  []string
		replaced              []string
		want                  string // in the error; "" = no error
	}{
		{name: "old keys at the top", prog: "MEG-left-right", def: lr, replaced: []string{"left-key", "right-key"},
			site: "left-key = \"l\"\nright-key = \"r\"\n",
			want: `left-key = "l", right-key = "r"`},
		{name: "the line to add", prog: "MEG-left-right", def: lr, replaced: []string{"left-key", "right-key"},
			site: "left-key = \"l\"\nright-key = \"r\"\n",
			want: "[MEG-left-right]\ncontrols = '{\"controls\": {\"l\": 0, \"r\": 1}}'"},
		{name: "one old key: the other action keeps its default", prog: "MEG-left-right", def: lr,
			replaced: []string{"left-key", "right-key"}, site: "right-key = \"r\"\n",
			want: `{"controls": {"left": 0, "r": 1}}`},
		{name: "resp-keys, a list", prog: "MEG-VCS", def: vcs, replaced: []string{"resp-keys"},
			site: "resp-keys = \"l,u,d,r\"\n",
			want: `{"controls": {"l": 0, "u": 1, "d": 2, "r": 3}}`},
		{name: "three flags", prog: "MEG-ARC", def: `{"controls": {"1": 0, "2": 1, "4": 2}}`,
			replaced: []string{"accept-key", "reject-key", "done-key"}, site: "done-key = \"x\"\n",
			want: `{"controls": {"1": 0, "2": 1, "x": 2}}`},
		{name: "controls in the program's table", prog: "MEG-left-right", def: lr, replaced: []string{"left-key", "right-key"},
			site: "left-key = \"l\"\nright-key = \"r\"\n\n[MEG-left-right]\ncontrols = '{\"controls\": {\"l\": 0, \"r\": 1}}'\n"},
		{name: "controls on the command line", prog: "MEG-left-right", def: lr, replaced: []string{"left-key", "right-key"},
			site: "left-key = \"l\"\n", args: []string{"-controls", `{"controls": {"l": 0, "r": 1}}`}},
		{name: "controls for another program only", prog: "MEG-left-right", def: lr, replaced: []string{"left-key", "right-key"},
			site: "left-key = \"l\"\n\n[MEG-VCS]\ncontrols = '{\"controls\": {\"1\": 0, \"2\": 1, \"3\": 2, \"4\": 3}}'\n",
			want: `left-key = "l"`},
		{name: "no old key", prog: "MEG-left-right", def: lr, replaced: []string{"left-key", "right-key"},
			site: "d = 1\n"},
		{name: "no site file", prog: "MEG-left-right", def: lr, replaced: []string{"left-key", "right-key"}},
		{name: "a program that replaced nothing", prog: "MEG-button-press", def: lr, site: "left-key = \"l\"\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fs := parseWithSite(t, c.prog, c.def, c.site, c.args...)
			err := checkReplaced(fs, c.replaced, c.prog)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case c.want != "" && err == nil:
				t.Fatalf("no error, want one with %q", c.want)
			case c.want != "" && !strings.Contains(err.Error(), c.want):
				t.Fatalf("error\n%v\ndoes not contain %q", err, c.want)
			}
		})
	}
}

// The suggested controls line parses and gives each action a control.
func TestCheckReplacedSuggestionParses(t *testing.T) {
	fs := parseWithSite(t, "MEG-VCS", `{"controls": {"1": 0, "2": 1, "3": 2, "4": 3}}`,
		"resp-keys = \"l,u,d,r\"\n")
	err := checkReplaced(fs, []string{"resp-keys"}, "MEG-VCS")
	if err == nil {
		t.Fatal("no error")
	}
	msg := err.Error()
	i := strings.Index(msg, "controls = '")
	if i < 0 {
		t.Fatalf("no controls line in %q", msg)
	}
	value := msg[i+len("controls = '"):]
	value = value[:strings.Index(value, "'")]
	m, err := Parse(value)
	if err != nil {
		t.Fatalf("%s: %v", value, err)
	}
	if err := m.Check(4); err != nil {
		t.Fatalf("%s: %v", value, err)
	}
}
