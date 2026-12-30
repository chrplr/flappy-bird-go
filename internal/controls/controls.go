// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package controls reads a program's -controls: the keyboard keys and the
// controls of a game controller that answer, each with the action (0, 1, ...)
// it stands for, the controls that dismiss a screen of instructions, and the
// label the instructions give each. The syntax is fmri-gym's
// (github.com/tomov/fmri-gym: a game phase's "controls" and a screen's
// "controls_to_dismiss", with the names of humans/inputs/control_names.py),
// with "labels" added:
//
//	{"controls":            {"CONTROLLER_BUTTON_X": 0, "CONTROLLER_BUTTON_B": 1,
//	                         "CONTROLLER_AXIS_LEFTX_LEFT": 2, "CONTROLLER_AXIS_TRIGGERLEFT": 3},
//	 "controls_to_dismiss": ["CONTROLLER_BUTTON_A", "space"],
//	 "labels":              {"CONTROLLER_AXIS_LEFTX_LEFT": "LEFT_JOYSTICK"}}
//
// A control whose name starts with CONTROLLER_ is a game controller's (see
// pad.go); any other is a keyboard key, as internal/keys names it, and a digit
// also stands for its keypad key. So -controls alone says whether a controller
// is used: it is opened only when a control is one of its, and it must then be
// plugged in.
//
// "controls_to_dismiss" is optional: without it, SPACE dismisses, as it does
// goxpyriment's ShowInstructions and fmri-gym's messages. A control may both
// answer and dismiss. "labels" is optional too; a control it does not label
// is shown by its name less CONTROLLER_BUTTON_ or CONTROLLER_AXIS_, as
// fmri-gym shows it: X, TRIGGERLEFT, LEFTX_LEFT, 1. Other fields, such as
// "_note", are left alone.
//
// -controls is the JSON itself, or the name of a file holding it. A program
// declares it with Flags, before the experiment parses its flags, and reads it
// with Load once the experiment is made:
//
//	controls.Flags(`{"controls": {"1": 0, "2": 1}}`, "0 and 1: the left and the right picture")
//	exp := control.NewExperimentFromFlags(...)
//	rc, err := controls.Load(2)
//	if err != nil {
//		log.Fatalf("-controls: %v", err)
//	}
//	defer rc.Close()
//	rc.Record(exp)
//	...
//	err = rc.ShowInstructions(exp, "...") // ends with "OPERATOR: Press SPACE to continue"
//	...
//	rc.Clear(exp) // before the stimulus: a stale press must not answer it
//	r, err := rc.Wait(exp, 5000)
//	// r.Action is -1 if nothing answered
package controls

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/chrplr/goxpyriment/control"

	"github.com/chrplr/flappy-bird-go/internal/keys"
)

// defaultDismiss is the control that dismisses a screen when
// "controls_to_dismiss" is not given.
const defaultDismiss = "SPACE"

// Map is a -controls value: the controls that answer, each with its action,
// the controls that dismiss a screen, and their labels.
type Map struct {
	source   string                     // where it comes from, for the data file
	actions  map[string]int             // the controls that answer, by their names in -controls
	dismiss  []string                   // the controls that dismiss a screen, in the order given
	labels   map[string]string          // each control's label
	keys     map[control.Keycode]string // the keyboard keys, by the control each is
	keyNames map[control.Keycode]string // and as the data names them: KP1 for the keypad twin of 1
	dev      *pad                       // the controller, once open
}

// Response is the answer to a Wait.
type Response struct {
	Action  int    // the action of the control pressed; -1 if none was
	Control string // its name: "CONTROLLER_BUTTON_X", "1", or "KP1" for the keypad twin of 1
	TimeNS  uint64 // its SDL timestamp, on the clock of the flips
}

// Parse reads a -controls value: the JSON, or the name of a file of it.
func Parse(value string) (*Map, error) {
	b, source, where := []byte(value), "-controls (given inline)", ""
	if !strings.HasPrefix(strings.TrimSpace(value), "{") {
		var err error
		if b, err = os.ReadFile(value); err != nil {
			return nil, err
		}
		source, where = "-controls "+value, value+": "
	}
	var f struct {
		Controls map[string]int    `json:"controls"`
		Dismiss  *[]string         `json:"controls_to_dismiss"`
		Labels   map[string]string `json:"labels"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s%w", where, err)
	}
	if len(f.Controls) == 0 {
		return nil, fmt.Errorf(`%sno "controls"`, where)
	}
	m := &Map{
		source:   source,
		actions:  map[string]int{},
		labels:   map[string]string{},
		keys:     map[control.Keycode]string{},
		keyNames: map[control.Keycode]string{},
	}
	for _, name := range slices.Sorted(maps.Keys(f.Controls)) {
		a := f.Controls[name]
		if a < 0 {
			return nil, fmt.Errorf("%s%s: action %d is negative", where, name, a)
		}
		if err := m.add(name); err != nil {
			return nil, fmt.Errorf("%s%w", where, err)
		}
		m.actions[name] = a
	}
	if err := m.addDismiss(f.Dismiss); err != nil {
		return nil, fmt.Errorf("%scontrols_to_dismiss: %w", where, err)
	}
	for _, name := range slices.Sorted(maps.Keys(f.Labels)) {
		l := strings.TrimSpace(f.Labels[name])
		switch _, ok := m.labels[name]; {
		case !ok:
			return nil, fmt.Errorf(`%slabels: %q is not one of the "controls" or "controls_to_dismiss"`, where, name)
		case l == "":
			return nil, fmt.Errorf("%slabels: %s has an empty label", where, name)
		}
		m.labels[name] = l
	}
	return m, nil
}

// add checks a control and adds it, with its default label; a control already
// added, which answers and dismisses, is added once.
func (m *Map) add(name string) error {
	if _, done := m.labels[name]; done {
		return nil
	}
	switch {
	case name == "" || strings.Contains(name, "+"):
		return fmt.Errorf("%q: a control is one name, not none or a combination", name)
	case strings.HasPrefix(name, "CONTROLLER_"):
		if err := checkPadControl(name); err != nil {
			return err
		}
	default:
		if err := m.addKey(name); err != nil {
			return err
		}
	}
	m.labels[name] = shortName(name)
	return nil
}

// addKey adds a keyboard key, and the keypad key of a digit.
func (m *Map) addKey(name string) error {
	k, err := keys.Parse(name)
	if err != nil {
		return err
	}
	if k == control.K_ESCAPE {
		return fmt.Errorf("key %q stops the run; it cannot be a control", name)
	}
	add := func(k control.Keycode, as string) error {
		if other, dup := m.keys[k]; dup {
			return fmt.Errorf("%q and %q are the same key", other, name)
		}
		m.keys[k], m.keyNames[k] = name, as
		return nil
	}
	if err := add(k, name); err != nil {
		return err
	}
	if kp, ok := keys.Keypad(k); ok {
		return add(kp, "KP"+name)
	}
	return nil
}

// addDismiss adds the controls of "controls_to_dismiss", or, when it is not
// given, SPACE: the control that already is the space bar, if one is.
func (m *Map) addDismiss(names *[]string) error {
	if names == nil {
		name, ok := m.keys[control.K_SPACE]
		if !ok {
			name = defaultDismiss
			m.keys[control.K_SPACE], m.keyNames[control.K_SPACE] = name, name
			m.labels[name] = name
		}
		m.dismiss = []string{name}
		return nil
	}
	if len(*names) == 0 {
		return errors.New("no control: give one at least, or leave it out for SPACE")
	}
	for _, name := range *names {
		if slices.Contains(m.dismiss, name) {
			return fmt.Errorf("%s is given twice", name)
		}
		if err := m.add(name); err != nil {
			return err
		}
		m.dismiss = append(m.dismiss, name)
	}
	return nil
}

// Check checks that the actions are those of a program with n of them,
// 0..n-1, and that each has a control: one without could never be answered.
func (m *Map) Check(n int) error {
	for _, name := range slices.Sorted(maps.Keys(m.actions)) {
		if a := m.actions[name]; a >= n {
			return fmt.Errorf("%s: action %d, but the actions are 0-%d", name, a, n-1)
		}
	}
	for a := range n {
		if len(m.controls(a)) == 0 {
			return fmt.Errorf("no control answers action %d", a)
		}
	}
	return nil
}

// controls are the controls of an action, sorted.
func (m *Map) controls(action int) []string {
	var c []string
	for _, name := range slices.Sorted(maps.Keys(m.actions)) {
		if m.actions[name] == action {
			c = append(c, name)
		}
	}
	return c
}

// padControls are the controller's controls that answer or dismiss, sorted.
func (m *Map) padControls() []string {
	var c []string
	for _, name := range slices.Sorted(maps.Keys(m.labels)) {
		if strings.HasPrefix(name, "CONTROLLER_") {
			c = append(c, name)
		}
	}
	return c
}

// UsesController says whether a control is a game controller's.
func (m *Map) UsesController() bool { return len(m.padControls()) > 0 }

// Label is how the instructions name the controls of an action: their labels,
// separated by slashes.
func (m *Map) Label(action int) string { return m.joinLabels(m.controls(action)) }

// DismissLabel is how the instructions name the controls that dismiss a
// screen: their labels, separated by slashes.
func (m *Map) DismissLabel() string { return m.joinLabels(m.dismiss) }

func (m *Map) joinLabels(names []string) string {
	var l []string
	for _, name := range names {
		l = append(l, m.labels[name])
	}
	return strings.Join(l, "/")
}

// String is the controls of each action, those that dismiss, and their
// labels, for the data file and the console.
func (m *Map) String() string {
	quoted := func(names []string) string {
		var c []string
		for _, name := range names {
			c = append(c, fmt.Sprintf("%s %q", name, m.labels[name]))
		}
		return strings.Join(c, ", ")
	}
	var s []string
	for a := range slices.Max(slices.Collect(maps.Values(m.actions))) + 1 {
		s = append(s, fmt.Sprintf("%d = %s", a, quoted(m.controls(a))))
	}
	return m.source + "; actions " + strings.Join(s, "; ") + "; dismissed by " + quoted(m.dismiss)
}

// Open opens the controller, when a control is one of its, and checks that it
// has every control named. When a side of a stick answers or dismisses, it
// reads the calibration fmri-gym made of the controller: calibrationFile, or
// else the controller's newest in fmri-gym's folder (see calibration.go). Call
// it once SDL is up, that is once the experiment is made.
func (m *Map) Open(calibrationFile string) error {
	names := m.padControls()
	if len(names) == 0 {
		return nil
	}
	p, err := openPad(500 * time.Millisecond)
	if err != nil {
		return fmt.Errorf("%w; the controls name %s", err, strings.Join(names, ", "))
	}
	var sticks []string // the stick axes that answer or dismiss
	for _, n := range names {
		if !p.has(n) {
			p.close()
			return fmt.Errorf("the controller %q (%s) has no %s", p.name, p.kind, n)
		}
		if axis, side := stickOf(n); side && !slices.Contains(sticks, axis) {
			sticks = append(sticks, axis)
		}
	}
	if len(sticks) > 0 {
		if err := p.loadCalibration(calibrationFile, sticks); err != nil {
			p.close()
			return err
		}
	}
	m.dev = p
	return nil
}

// Close closes the controller, if one is open.
func (m *Map) Close() {
	if m != nil && m.dev != nil {
		m.dev.close()
		m.dev = nil
	}
}

// Controller is the controller open, and the calibration file of its sticks;
// "" when none is open.
func (m *Map) Controller() string {
	if m.dev == nil {
		return ""
	}
	return m.dev.status()
}

// Record writes the controls, and the controller with its calibration, to the
// data file and to the console.
func (m *Map) Record(exp *control.Experiment) {
	lines := []string{"response controls: " + m.String()}
	if c := m.Controller(); c != "" {
		lines = append(lines, "controller: "+c)
	}
	for _, l := range lines {
		exp.AddExperimentInfo(l)
		log.Print(l)
	}
}

// Clear drops the presses waiting in the queue, keyboard and controller alike
// (SDL has one queue), so that none answers the next stimulus.
func (m *Map) Clear(exp *control.Experiment) {
	exp.Keyboard.Clear()
	if m.dev != nil {
		m.dev.resync()
	}
}

// Wait waits up to timeoutMS (forever if negative) for the first press of a
// control that answers: of one of actions, if any are given, and else of any.
// A press of another control is dropped. ESC or the window closing returns
// control.EndLoop, as Keyboard.GetKeyEventTS does.
func (m *Map) Wait(exp *control.Experiment, timeoutMS int, actions ...int) (Response, error) {
	name, as, ts, err := m.wait(exp, timeoutMS, func(n string) bool {
		a, ok := m.actions[n]
		return ok && (len(actions) == 0 || slices.Contains(actions, a))
	})
	if err != nil || name == "" {
		return Response{Action: -1}, err
	}
	return Response{Action: m.actions[name], Control: as, TimeNS: ts}, nil
}

// Match is the press ev is, if it is one of a control that answers: a key
// going down (not a repeat), or a controller's button, trigger or stick side.
// It is for a handler of exp.PollEvents that reads the events itself, while a
// stimulus is drawn frame by frame. Call it on every event the handler sees,
// before any test of the event's type, since a controller's events are not
// keyboard events, and its triggers and sticks are followed from one event to
// the next.
func (m *Map) Match(ev *control.Event) (Response, bool) {
	if ev.Type == control.EVENT_KEY_DOWN {
		ke := ev.KeyboardEvent()
		if n, ok := m.keys[ke.Key]; ok && !ke.Repeat {
			if a, answers := m.actions[n]; answers {
				return Response{Action: a, Control: m.keyNames[ke.Key], TimeNS: ke.Timestamp}, true
			}
		}
		return Response{Action: -1}, false
	}
	if m.dev != nil {
		if n, t, ok := m.dev.press(ev); ok {
			if a, answers := m.actions[n]; answers {
				return Response{Action: a, Control: n, TimeNS: t}, true
			}
		}
	}
	return Response{Action: -1}, false
}

// Dismiss waits, with no time limit, for a press of a control that dismisses
// a screen. ESC or the window closing returns control.EndLoop.
func (m *Map) Dismiss(exp *control.Experiment) error {
	_, _, _, err := m.wait(exp, -1, func(n string) bool { return slices.Contains(m.dismiss, n) })
	return err
}

// OperatorLine is the last line of every instruction screen: the participant
// reads the instructions, and the operator ends the screen once they are ready.
const OperatorLine = "OPERATOR: Press SPACE to continue"

// WithOperatorLine is text with OperatorLine below it, for a screen that SPACE
// ends, such as goxpyriment's exp.ShowInstructions.
func WithOperatorLine(text string) string {
	return text + "\n\n" + OperatorLine
}

// operatorLine is the OperatorLine of a screen that the controls of
// "controls_to_dismiss" end. It names SPACE when SPACE is one of them, as it
// is by default; otherwise those controls.
func (m *Map) operatorLine() string {
	if name, ok := m.keys[control.K_SPACE]; ok && slices.Contains(m.dismiss, name) {
		return OperatorLine
	}
	return "OPERATOR: Press " + m.DismissLabel() + " to continue"
}

// ShowInstructions shows text, with the operator's line below it
// (operatorLine), as exp.ShowInstructions does, laid out by FittedTextBox, and
// waits for a control that dismisses it (Dismiss) instead of SPACE. A press
// made before the text was shown does not dismiss it.
func (m *Map) ShowInstructions(exp *control.Experiment, text string) error {
	tb := exp.FittedTextBox(text + "\n\n" + m.operatorLine())
	defer tb.Unload()
	m.Clear(exp)
	if err := exp.Show(tb); err != nil {
		return fmt.Errorf("controls.ShowInstructions: %w", err)
	}
	return m.Dismiss(exp)
}

// wait waits up to timeoutMS (forever if negative) for the first press of a
// control that want accepts, and returns its name in -controls, its name for
// the data, and its SDL timestamp; "" if none came.
//
// It reads the queue through exp.PollEvents, which keeps ESC working and leaves
// the events it has not reached for the next call. (apparatus.GamePad's own
// waits poll SDL themselves and throw away every other event, ESC included,
// and see no trigger or stick.)
func (m *Map) wait(exp *control.Experiment, timeoutMS int, want func(string) bool) (name, as string, ts uint64, err error) {
	deadline := control.TicksNS() + uint64(max(timeoutMS, 0))*uint64(time.Millisecond)
	for {
		var got string
		var gotTS uint64
		var handle func(sdl.Event) bool
		if m.dev != nil {
			handle = func(ev sdl.Event) bool {
				if n, t, ok := m.dev.press(&ev); ok && want(n) {
					got, gotTS = n, t
					return true // leave the rest of the queue for the next call
				}
				return false
			}
		}
		st := exp.PollEvents(handle)
		switch {
		case st.QuitRequested:
			return "", "", 0, control.EndLoop
		case got != "":
			return got, got, gotTS, nil
		case st.LastKey != 0:
			if n, ok := m.keys[st.LastKey]; ok && want(n) {
				return n, m.keyNames[st.LastKey], st.LastKeyTimestamp, nil
			}
		}
		if timeoutMS >= 0 && control.TicksNS() >= deadline {
			return "", "", 0, nil
		}
		time.Sleep(time.Millisecond)
	}
}

// The flags of Flags, for Load.
var controlsFlag, calibrationFlag *string

// Flags declares -controls, with def its default, -pad-calibration and
// -button-check (CheckButtons) on the command line. actions says what the
// program's actions are, for -help. Call it before the experiment parses its
// flags. replaced are the key flags that
// -controls replaced in the program, in the order of the actions they stood for
// ("left-key", "right-key"; "resp-keys" for a comma-separated list): Load
// refuses a site file that still sets one at its top level (see checkReplaced).
func Flags(def, actions string, replaced ...string) {
	replacedFlags = replaced
	controlsFlag = flag.String("controls", def,
		`The response controls: JSON, or a file of it, {"controls": {"<control>": <action>, ...}, `+
			`"controls_to_dismiss": ["<control>", ...], "labels": {"<control>": "<label>", ...}}. `+
			"A control is a game controller's, by fmri-gym's name (CONTROLLER_BUTTON_A/B/X/Y, ..._LEFTSHOULDER, ..._DPAD_UP, "+
			"CONTROLLER_AXIS_TRIGGERLEFT/RIGHT, CONTROLLER_AXIS_LEFTX_LEFT/RIGHT, ..._LEFTY_UP/DOWN, ...), which then must be plugged in, "+
			"or a keyboard key ("+keys.Names+"; a digit also accepts its keypad key). "+
			"controls_to_dismiss end the instructions (default: SPACE). Actions: "+actions)
	calibrationFlag = flag.String("pad-calibration", "",
		"Calibration file of the controller's sticks, as fmri-gym's gamepad-calibration writes it, read when -controls names a side of a stick "+
			"(default: the controller's newest in $XDG_CONFIG_HOME/fmri-gym/pads, or ~/.config/fmri-gym/pads, as fmri-gym reads it)")
	buttonCheckFlags()
}

// Load reads -controls for a program with n actions, 0..n-1, and opens the
// controller it names. Call it once the experiment is made: SDL must be up.
func Load(n int) (*Map, error) {
	if controlsFlag == nil {
		return nil, errors.New("controls.Load before controls.Flags")
	}
	if err := checkReplaced(flag.CommandLine, replacedFlags, programName()); err != nil {
		return nil, err
	}
	m, err := Parse(*controlsFlag)
	if err == nil {
		err = m.Check(n)
	}
	if err == nil {
		err = m.Open(*calibrationFlag)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}
