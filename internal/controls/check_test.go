// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"slices"
	"testing"
)

func TestRow(t *testing.T) {
	b := Row("SAME", "MIRROR")
	want := []Box{{Title: "SAME", Action: 0}, {Title: "MIRROR", Action: 1}}
	if !slices.Equal(b, want) {
		t.Errorf("Row = %v, want %v", b, want)
	}
}

func TestLayout(t *testing.T) {
	for n := 1; n <= 4; n++ {
		b := layout(Row(make([]string, n)...), 5, 1, 3, 100, 0)
		// One row, centred and symmetric, 6 lines from centre to centre.
		for i := range b {
			if b[i].Y != 0 {
				t.Errorf("n=%d: box %d at y=%v, want 0", n, i, b[i].Y)
			}
			if j := n - 1 - i; b[i].X != -b[j].X {
				t.Errorf("n=%d: boxes %d and %d at x=%v and %v, not symmetric", n, i, j, b[i].X, b[j].X)
			}
			if i > 0 && b[i].X-b[i-1].X != 6 {
				t.Errorf("n=%d: boxes %d and %d %v apart, want 6", n, i-1, i, b[i].X-b[i-1].X)
			}
		}
	}
	// Too wide for one row: two, the first above.
	b := layout(Row("a", "b", "c", "d"), 10, 1, 3, 30, 0)
	if b[0].Y != 2 || b[1].Y != 2 || b[2].Y != -2 || b[3].Y != -2 {
		t.Errorf("two rows: %v", b)
	}
	if b[0].X != -5.5 || b[1].X != 5.5 {
		t.Errorf("two rows, first row: %v", b[:2])
	}
	// Still too wide: one per row, from the top.
	b = layout(Row("a", "b", "c"), 10, 1, 3, 15, 0)
	if b[0].Y != 4 || b[1].Y != 0 || b[2].Y != -4 || b[0].X != 0 || b[2].X != 0 {
		t.Errorf("three rows: %v", b)
	}
	// Five in two rows: three, then two, each centred.
	b = layout(Row("a", "b", "c", "d", "e"), 10, 1, 3, 40, 0)
	if b[0].X != -11 || b[2].X != 11 || b[3].X != -5.5 || b[4].X != 5.5 || b[3].Y != -2 {
		t.Errorf("3 + 2: %v", b)
	}
	// With a prompt of 3 lines above, the whole is centred: boxes from -3 to
	// 0, prompt from 0 to 3.
	b = layout(Row("a"), 5, 1, 3, 100, 3)
	if b[0].Y != -1.5 {
		t.Errorf("with the prompt: y = %v, want -1.5", b[0].Y)
	}
	// Positions that are set are kept.
	set := []Box{{Title: "YES", X: -3.5, Y: 1.2}, {Title: "NO", Action: 1, X: 3.5, Y: 1.2}, {Title: "DONE", Action: 2, Y: -2.6}}
	if got := layout(set, 5, 1, 3, 100, 3); !slices.Equal(got, set) {
		t.Errorf("layout moved boxes that had positions: %v", got)
	}
}

func TestPress(t *testing.T) {
	m, err := Parse(`{"controls": {"1": 0, "CONTROLLER_BUTTON_X": 0, "2": 1}}`)
	if err != nil {
		t.Fatal(err)
	}
	b := Row("YES", "NO")
	pressed := make([]bool, len(b))
	if left := press(b, pressed, "CONTROLLER_BUTTON_X", m.actions["CONTROLLER_BUTTON_X"]); left != 1 || !pressed[0] {
		t.Errorf("either control of an action turns its box green: left %d, %v", left, pressed)
	}
	if left := press(b, pressed, "1", 0); left != 1 {
		t.Errorf("a box counts once: left %d", left)
	}
	if left := press(b, pressed, "2", 1); left != 0 {
		t.Errorf("left %d after both, want 0", left)
	}
}

func TestControlBoxes(t *testing.T) {
	m, err := Parse(`{"controls": {"right": 0, "left": 0, "CONTROLLER_BUTTON_X": 0}, "labels": {"CONTROLLER_BUTTON_X": "X button"}}`)
	if err != nil {
		t.Fatal(err)
	}
	b := m.ControlBoxes(0)
	var titles []string
	for _, x := range b {
		titles = append(titles, x.Title)
	}
	if want := []string{"X BUTTON", "LEFT", "RIGHT"}; !slices.Equal(titles, want) {
		t.Errorf("titles %v, want %v", titles, want)
	}
	// One box per control: a press of the other control does not turn it green.
	pressed := make([]bool, len(b))
	if left := press(b, pressed, "left", 0); left != 2 || !pressed[1] {
		t.Errorf("press of left: left %d, %v", left, pressed)
	}
	if got := m.boxLabel(b[0]); got != "X button" {
		t.Errorf("label of the X box %q", got)
	}
}
