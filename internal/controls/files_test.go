// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chrplr/goxpyriment/config"
)

// programActions is the number of actions of each program that takes
// -controls (its controls.Load(n)).
var programActions = map[string]int{"flappy-bird": 1}

// checkSiteControls checks that the site file at path gives each program of
// programActions a controls with a control for each of its actions, and no
// more.
func checkSiteControls(t *testing.T, path string) {
	t.Helper()
	for prog, n := range programActions {
		values, err := config.Load(path, prog)
		if err != nil {
			t.Fatal(err)
		}
		v, ok := values["controls"]
		if !ok {
			t.Errorf("[%s]: no controls", prog)
			continue
		}
		m, err := Parse(v)
		if err == nil {
			err = m.Check(n)
		}
		if err != nil {
			t.Errorf("[%s] controls = %s: %v", prog, v, err)
		}
	}
}

// The site file of the NeuroSpin MEG stimulation PC, kept in the repository,
// gives the program its buttons: a mistake in it fails here, not at the MEG.
func TestNeurospinSite(t *testing.T) {
	checkSiteControls(t, filepath.Join("..", "..", "site.neurospin.toml"))
}

// The site file of the Logitech F310 gamepad (buttons only, no PC settings)
// gives the program its buttons.
func TestF310Site(t *testing.T) {
	checkSiteControls(t, filepath.Join("..", "..", "site.f310.toml"))
}

// The gamepad preset at the end of site.example.toml (the "## " lines: the
// NeuroSpin MEG gamepad, which types l, r, u, d, x, y, b) gives each program
// that takes -controls a control for each of its actions, and no more.
func TestGamepadPreset(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "site.example.toml"))
	if err != nil {
		t.Fatal(err)
	}
	var preset []string
	for _, l := range strings.Split(string(b), "\n") {
		if l == "##" || strings.HasPrefix(l, "## ") {
			preset = append(preset, strings.TrimPrefix(strings.TrimPrefix(l, "##"), " "))
		}
	}
	path := filepath.Join(t.TempDir(), "site.toml")
	if err := os.WriteFile(path, []byte(strings.Join(preset, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	checkSiteControls(t, path)
}
