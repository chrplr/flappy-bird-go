// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const example = `{"_note": "fmri-gym keeps notes like this one",
 "controls": {"CONTROLLER_BUTTON_X": 0, "CONTROLLER_BUTTON_B": 1,
              "CONTROLLER_AXIS_LEFTX_LEFT": 2, "CONTROLLER_AXIS_TRIGGERLEFT": 3, "4": 3},
 "labels":   {"CONTROLLER_AXIS_LEFTX_LEFT": "LEFT_JOYSTICK"}}`

func writeFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "controls.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParse(t *testing.T) {
	file := writeFile(t, example)
	for _, value := range []string{example, file} {
		m, err := Parse(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Check(4); err != nil {
			t.Error(err)
		}
		// A label given, the default ones (fmri-gym's short names), and two
		// controls of one action.
		for a, want := range []string{"X", "B", "LEFT_JOYSTICK", "4/TRIGGERLEFT"} {
			if got := m.Label(a); got != want {
				t.Errorf("Label(%d) = %q, want %q", a, got, want)
			}
		}
		if !m.UsesController() {
			t.Error("UsesController: false")
		}
		if len(m.keys) != 3 { // 4, its keypad twin, and SPACE, the default dismiss
			t.Errorf("keys %v, want 4, KP4 and SPACE", m.keyNames)
		}
		s := m.String()
		for _, want := range []string{`2 = CONTROLLER_AXIS_LEFTX_LEFT "LEFT_JOYSTICK"`, `3 = 4 "4", CONTROLLER_AXIS_TRIGGERLEFT "TRIGGERLEFT"`} {
			if !strings.Contains(s, want) {
				t.Errorf("String %q has no %q", s, want)
			}
		}
	}
}

func TestKeyboardOnly(t *testing.T) {
	m, err := Parse(` {"controls": {"1": 0, "2": 1, "3": 2, "4": 3}}`)
	if err != nil {
		t.Fatal(err)
	}
	if m.UsesController() || len(m.keys) != 9 || m.Check(4) != nil {
		t.Errorf("keys %v: want the four digits, their keypad keys and SPACE, and no controller", m.keyNames)
	}
	if err := m.Open(""); err != nil || m.dev != nil {
		t.Errorf("Open without a controller control: %v, %v", err, m.dev)
	}
}

func TestParseRefuses(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{`{"controls": {"CONTROLLER_BUTTON_X": -1}}`, "action -1 is negative"},
		{`{"controls": {"CONTROLLER_AXIS_LEFTX": 0}}`, "is never pressed; name a side of it, CONTROLLER_AXIS_LEFTX_LEFT or CONTROLLER_AXIS_LEFTX_RIGHT"},
		{`{"controls": {"CONTROLLER_BUTTON_Z": 0}}`, "not a control of a game controller"},
		{`{"controls": {"CONTROLLER_BUTTON_A+CONTROLLER_BUTTON_B": 0}}`, "a control is one name"},
		{`{"controls": {"escape": 0}}`, ""}, // "stops the run", or keys.Parse's own error if it has no such name
		{`{"controls": {"CONTROLLER_BUTTON_X": 1.5}}`, "cannot unmarshal"},
		{`{"keys": {"1": 0}}`, `no "controls"`},
		{`{"controls": {"CONTROLLER_BUTTON_X": 0}, "labels": {"CONTROLLER_BUTTON_Y": "Y"}}`, `"CONTROLLER_BUTTON_Y" is not one of the "controls"`},
		{`{"controls": {"CONTROLLER_BUTTON_X": 0}, "labels": {"CONTROLLER_BUTTON_X": " "}}`, "empty label"},
	} {
		if _, err := Parse(c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", c.body, err, c.want)
		}
	}
	if _, err := Parse(writeFile(t, `{"controls": {"CONTROLLER_BUTTON_Z": 0}}`)); err == nil || !strings.HasSuffix(strings.Fields(err.Error())[0], "controls.json:") {
		t.Errorf("a file's error does not name it: %v", err)
	}
	if _, err := Parse(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("a file that is not there: no error")
	}
}

func TestCheck(t *testing.T) {
	m, err := Parse(`{"controls": {"CONTROLLER_BUTTON_X": 0, "CONTROLLER_BUTTON_B": 2}}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Check(3); err == nil || !strings.Contains(err.Error(), "no control answers action 1") {
		t.Errorf("Check(3): %v", err)
	}
	if err := m.Check(2); err == nil || !strings.Contains(err.Error(), "action 2, but the actions are 0-1") {
		t.Errorf("Check(2): %v", err)
	}
}

func TestLoadNeedsFlags(t *testing.T) {
	controlsFlag = nil
	if _, err := Load(2); err == nil {
		t.Error("Load before Flags: no error")
	}
}

func TestOperatorLine(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		// SPACE by default, or among the controls_to_dismiss (as in controls/*.json)
		{`{"controls": {"1": 0}}`, OperatorLine},
		{`{"controls": {"CONTROLLER_BUTTON_X": 0}, "controls_to_dismiss": ["CONTROLLER_BUTTON_A", "space"]}`, OperatorLine},
		// SPACE does not end the screen: the line names what does
		{`{"controls": {"1": 0}, "controls_to_dismiss": ["CONTROLLER_BUTTON_A", "g"]}`, "OPERATOR: Press A/g to continue"},
	} {
		m, err := Parse(c.body)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.operatorLine(); got != c.want {
			t.Errorf("%s: operatorLine() = %q, want %q", c.body, got, c.want)
		}
	}
	if got := WithOperatorLine("Read this."); got != "Read this.\n\nOPERATOR: Press SPACE to continue" {
		t.Errorf("WithOperatorLine = %q", got)
	}
}
