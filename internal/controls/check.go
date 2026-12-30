// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"flag"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/chrplr/goxpyriment/apparatus"
	"github.com/chrplr/goxpyriment/control"
	"github.com/chrplr/goxpyriment/stimuli"
)

// The button check: after the instructions, a box for each response button,
// titled by what the button means and labelled by its controls (-controls),
// whose frame turns green at the button's first press. The run starts once
// every box is green. The participant learns which button is which, and the
// experimenter sees that each one reaches the PC. It is the screen of the
// fMRI version of ARC (arc_run.py), first made for MEG-ARC.

// Box is one box of the button check: its title, and the presses that turn
// it green.
type Box struct {
	Title   string // what the button means: "SAME", "LEFT", "YES"...
	Action  int    // a press of any control of this action turns it green...
	Control string // ...or, if set, only a press of this control (its name in -controls)
	// The centre of the box, in lines of text from the centre of the screen,
	// +Y up. When no box of a check has one (all zero), the boxes are laid out
	// in a row, in their order.
	X, Y float32
}

// Row is a box for each action, 0, 1..., titled by titles, side by side.
func Row(titles ...string) []Box {
	b := make([]Box, len(titles))
	for i, t := range titles {
		b[i] = Box{Title: t, Action: i}
	}
	return b
}

// ControlBoxes is a box for each control of an action, titled by the
// control's label: for a program whose buttons all mean the same thing
// (MEG-button-press), but each of which must be tested.
func (m *Map) ControlBoxes(action int) []Box {
	var b []Box
	for _, name := range m.controls(action) {
		b = append(b, Box{Title: strings.ToUpper(m.labels[name]), Action: action, Control: name})
	}
	return b
}

// buttonCheckFlag is -button-check, declared by Flags.
var buttonCheckFlag *bool

// label is the label of the controls that turn a box green.
func (m *Map) boxLabel(b Box) string {
	if b.Control != "" {
		return m.labels[b.Control]
	}
	return m.Label(b.Action)
}

// press marks the boxes that a press of the control name, whose action is
// action, turns green, and returns how many boxes are still to be pressed.
// A box already green stays green.
func press(boxes []Box, pressed []bool, name string, action int) (left int) {
	for i, b := range boxes {
		if !pressed[i] && b.Action == action && (b.Control == "" || b.Control == name) {
			pressed[i] = true
		}
	}
	for _, p := range pressed {
		if !p {
			left++
		}
	}
	return left
}

// layout places boxes that have no position in a row, centred, gap lines
// apart, for boxes w lines wide and h high; in as many rows as it takes for no
// row to be wider than maxW lines, the first at the top, and the whole, with
// the above lines of the prompt over it, centred vertically. It leaves
// positions that are set alone.
func layout(boxes []Box, w, gap, h, maxW, above float32) []Box {
	for _, b := range boxes {
		if b.X != 0 || b.Y != 0 {
			return boxes
		}
	}
	n := len(boxes)
	cols := n
	for cols > 1 && float32(cols)*w+float32(cols-1)*gap > maxW {
		cols--
	}
	nRows := (n + cols - 1) / cols
	perRow := (n + nRows - 1) / nRows // the rows as even as they can be
	out := make([]Box, n)
	copy(out, boxes)
	for i := range out {
		r, j := i/perRow, i%perRow
		inRow := min(perRow, n-r*perRow)
		width := float32(inRow)*w + float32(inRow-1)*gap
		out[i].X = -width/2 + w/2 + float32(j)*(w+gap)
		out[i].Y = (float32(nRows-1)/2-float32(r))*(h+gap) - above/2
	}
	return out
}

// promptLines is the height of the prompt over the boxes, in lines: its two
// lines and a blank one.
const promptLines = 3

// checkGreen is the frame of a box once its button has been pressed: the
// "lime" of the fMRI version.
var checkGreen = control.Color{R: 0, G: 255, B: 0, A: 255}

// CheckButtons runs the button check, unless -button-check is false: it shows
// boxes, waits until each has been pressed once, keeps them up, all green, for
// 2 s, and writes how long it took to the data file. Each box shows its title
// and, below it, the label of its controls (-controls). ESC ends the program,
// as on every screen.
func (m *Map) CheckButtons(exp *control.Experiment, boxes []Box) error {
	if buttonCheckFlag != nil && !*buttonCheckFlag {
		return nil
	}
	if len(boxes) == 0 {
		return nil
	}
	font := exp.Screen.DefaultFont
	u := float32(font.Height()) // one line of text, the unit of the layout
	textW := func(s string) float32 {
		w, _, err := font.StringSize(s)
		if err != nil {
			return float32(len(s)) * u / 2
		}
		return float32(w)
	}
	// A box: room for the title and the label on two lines, and at least the
	// size of MEG-ARC's (5 x 3 lines).
	w := 5 * u
	for _, b := range boxes {
		w = max(w, textW(b.Title)+2*u, textW("["+m.boxLabel(b)+"]")+2*u)
	}
	h := 3 * u
	// The row must fit the part of the screen that is seen (VisibleRect: a
	// shift or a magnification, -center-shift-x, -magnification, pushes some
	// of the drawing off it), on both sides of the centre, where it is drawn.
	vis := exp.Screen.VisibleRect()
	cx := float32(exp.Screen.Width) / 2
	maxW := 0.95 * 2 * min(cx-vis.X, vis.X+vis.W-cx) / u
	boxes = layout(boxes, w/u, 1, h/u, maxW, promptLines)

	type drawn struct {
		x, y  float32 // centre, in pixels
		lines [2]*stimuli.TextLine
	}
	ds := make([]drawn, len(boxes))
	top := float32(math.Inf(-1))
	for i, b := range boxes {
		x, y := b.X*u, b.Y*u
		top = max(top, y+h/2)
		ds[i] = drawn{x: x, y: y, lines: [2]*stimuli.TextLine{
			stimuli.NewTextLine(b.Title, x, y+u/2, control.Black),
			stimuli.NewTextLine("["+m.boxLabel(b)+"]", x, y-u/2, control.Black),
		}}
	}
	what := "button"
	if len(boxes) > 1 {
		what = "each button"
	}
	py := top + (promptLines-1)*u // the prompt, above the boxes: its two lines, then one blank
	prompt := [2]*stimuli.TextLine{
		stimuli.NewTextLine("Press "+what+" to test it.", 0, py+u/2, control.Black),
		stimuli.NewTextLine("Its box turns green when it works.", 0, py-u/2, control.Black),
	}
	defer func() {
		for _, t := range prompt {
			t.Unload()
		}
		for _, d := range ds {
			for _, t := range d.lines {
				t.Unload()
			}
		}
	}()
	pressed := make([]bool, len(boxes))
	t := float32(max(3, math.Round(float64(u)/8))) // the frame of a box
	draw := stimuli.DrawFunc(func(screen *apparatus.Screen) error {
		if err := screen.Clear(); err != nil {
			return err
		}
		for _, l := range prompt {
			if err := l.Draw(screen); err != nil {
				return err
			}
		}
		for i, d := range ds {
			c := control.Black
			if pressed[i] {
				c = checkGreen
			}
			for _, r := range []*stimuli.Rectangle{
				stimuli.NewRectangle(d.x, d.y+h/2-t/2, w, t, c), // top
				stimuli.NewRectangle(d.x, d.y-h/2+t/2, w, t, c), // bottom
				stimuli.NewRectangle(d.x-w/2+t/2, d.y, t, h, c), // left
				stimuli.NewRectangle(d.x+w/2-t/2, d.y, t, h, c), // right
			} {
				if err := r.Draw(screen); err != nil {
					return err
				}
			}
			for _, l := range d.lines {
				if err := l.Draw(screen); err != nil {
					return err
				}
			}
		}
		return nil
	})

	m.Clear(exp)
	start := control.TicksNS()
	for left := len(boxes); left > 0; {
		if err := exp.Show(draw); err != nil {
			return fmt.Errorf("button check: %w", err)
		}
		name, _, _, err := m.wait(exp, -1, func(n string) bool { _, ok := m.actions[n]; return ok })
		if err != nil {
			return err
		}
		left = press(boxes, pressed, name, m.actions[name])
	}
	took := time.Duration(control.TicksNS() - start)
	if err := exp.Show(draw); err != nil {
		return fmt.Errorf("button check: %w", err)
	}
	if err := exp.Wait(2000); err != nil {
		return err
	}
	m.Clear(exp)
	titles := make([]string, len(boxes))
	for i, b := range boxes {
		titles[i] = b.Title + " [" + m.boxLabel(b) + "]"
	}
	info := fmt.Sprintf("button check: %s each pressed, in %.1f s", strings.Join(titles, ", "), took.Seconds())
	exp.AddExperimentInfo(info)
	log.Print(info)
	return nil
}

// buttonCheckFlags declares -button-check; Flags calls it.
func buttonCheckFlags() {
	buttonCheckFlag = flag.Bool("button-check", true,
		"After the instructions, show a box for each response button, with the controls that press it (-controls), "+
			"and wait until each button has been pressed once; -button-check=false skips it (as does -autostart)")
}
