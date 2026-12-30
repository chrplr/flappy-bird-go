// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

// The game controller. It is found as fmri-gym finds it (humans/inputs/): a
// gamepad SDL has a mapping for (Xbox, PlayStation, 8BitDo...) is read through
// SDL's gamepad layer, whose numbers are the same for every pad, OS and
// connection; any other joystick with six buttons and two axes is taken for a
// Current Designs GMPD3 on its 932 interface in joystick mode, read by its raw
// button and axis numbers.
//
// A button is pressed when it goes down. A trigger, and each side of a stick
// axis (CONTROLLER_AXIS_LEFTX_LEFT, ..._RIGHT, CONTROLLER_AXIS_LEFTY_UP,
// ..._DOWN), is read as a button: pressed once pushed to its "on" value,
// released under its "off" value, and only pressed again after that. A stick is
// read through the controller's calibration file, which fmri-gym's
// gamepad-calibration writes (see calibration.go).

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

// The two kinds of controller, by fmri-gym's names for them (a rig's "inputs").
const (
	xboxController = "xbox_controller"
	gmpd3          = "current_designs_gamepad3"
)

// gamepadButtons are the buttons of a gamepad SDL has a mapping for, by
// fmri-gym's names (pygame's, SDL2's). SDL3 names the face buttons by where
// they are: A, B, X and Y are SOUTH, EAST, WEST and NORTH.
var gamepadButtons = map[string]sdl.GamepadButton{
	"CONTROLLER_BUTTON_A":             sdl.GAMEPAD_BUTTON_SOUTH,
	"CONTROLLER_BUTTON_B":             sdl.GAMEPAD_BUTTON_EAST,
	"CONTROLLER_BUTTON_X":             sdl.GAMEPAD_BUTTON_WEST,
	"CONTROLLER_BUTTON_Y":             sdl.GAMEPAD_BUTTON_NORTH,
	"CONTROLLER_BUTTON_BACK":          sdl.GAMEPAD_BUTTON_BACK,
	"CONTROLLER_BUTTON_GUIDE":         sdl.GAMEPAD_BUTTON_GUIDE,
	"CONTROLLER_BUTTON_START":         sdl.GAMEPAD_BUTTON_START,
	"CONTROLLER_BUTTON_LEFTSTICK":     sdl.GAMEPAD_BUTTON_LEFT_STICK,
	"CONTROLLER_BUTTON_RIGHTSTICK":    sdl.GAMEPAD_BUTTON_RIGHT_STICK,
	"CONTROLLER_BUTTON_LEFTSHOULDER":  sdl.GAMEPAD_BUTTON_LEFT_SHOULDER,
	"CONTROLLER_BUTTON_RIGHTSHOULDER": sdl.GAMEPAD_BUTTON_RIGHT_SHOULDER,
	"CONTROLLER_BUTTON_DPAD_UP":       sdl.GAMEPAD_BUTTON_DPAD_UP,
	"CONTROLLER_BUTTON_DPAD_DOWN":     sdl.GAMEPAD_BUTTON_DPAD_DOWN,
	"CONTROLLER_BUTTON_DPAD_LEFT":     sdl.GAMEPAD_BUTTON_DPAD_LEFT,
	"CONTROLLER_BUTTON_DPAD_RIGHT":    sdl.GAMEPAD_BUTTON_DPAD_RIGHT,
}

// gamepadTriggers are its analog triggers. Each is read as a button, as in
// fmri-gym (humans/inputs/xbox_controller.py), with no calibration: pressed
// once pulled triggerOn of its travel, released under triggerOff.
var gamepadTriggers = map[string]sdl.GamepadAxis{
	"CONTROLLER_AXIS_TRIGGERLEFT":  sdl.GAMEPAD_AXIS_LEFT_TRIGGER,
	"CONTROLLER_AXIS_TRIGGERRIGHT": sdl.GAMEPAD_AXIS_RIGHT_TRIGGER,
}

const triggerOn, triggerOff = 0.5, 0.3

// gamepadSticks are its stick axes.
var gamepadSticks = map[string]sdl.GamepadAxis{
	"CONTROLLER_AXIS_LEFTX":  sdl.GAMEPAD_AXIS_LEFTX,
	"CONTROLLER_AXIS_LEFTY":  sdl.GAMEPAD_AXIS_LEFTY,
	"CONTROLLER_AXIS_RIGHTX": sdl.GAMEPAD_AXIS_RIGHTX,
	"CONTROLLER_AXIS_RIGHTY": sdl.GAMEPAD_AXIS_RIGHTY,
}

// stickSides are the two controls of each stick axis, as fmri-gym names them
// (humans/inputs/controller.py, AXIS_CONTROLS): its negative side's, left or
// up, then its positive side's. The axis itself is where the stick is, and is
// never pressed.
var stickSides = map[string][2]string{
	"CONTROLLER_AXIS_LEFTX":  {"CONTROLLER_AXIS_LEFTX_LEFT", "CONTROLLER_AXIS_LEFTX_RIGHT"},
	"CONTROLLER_AXIS_LEFTY":  {"CONTROLLER_AXIS_LEFTY_UP", "CONTROLLER_AXIS_LEFTY_DOWN"},
	"CONTROLLER_AXIS_RIGHTX": {"CONTROLLER_AXIS_RIGHTX_LEFT", "CONTROLLER_AXIS_RIGHTX_RIGHT"},
	"CONTROLLER_AXIS_RIGHTY": {"CONTROLLER_AXIS_RIGHTY_UP", "CONTROLLER_AXIS_RIGHTY_DOWN"},
}

// gmpd3Buttons are the GMPD3's buttons by SDL's raw button number, as in
// fmri-gym (humans/inputs/current_designs_gamepad3.py): four face buttons and
// two index-finger buttons, named as the places of an Xbox controller's, so
// that its "triggers" are buttons. SDL has no mapping for it.
var gmpd3Buttons = map[uint8]string{
	0: "CONTROLLER_BUTTON_Y",
	1: "CONTROLLER_BUTTON_B",
	2: "CONTROLLER_BUTTON_X",
	3: "CONTROLLER_AXIS_TRIGGERLEFT",
	4: "CONTROLLER_BUTTON_A",
	5: "CONTROLLER_AXIS_TRIGGERRIGHT",
}

// gmpd3Sticks are its stick's axes by SDL's raw axis number. It reports two
// more, pinned at -1, which are no control.
var gmpd3Sticks = map[uint8]string{
	0: "CONTROLLER_AXIS_LEFTX",
	1: "CONTROLLER_AXIS_LEFTY",
}

// The reverse tables, for the events.
var (
	gamepadButtonNames  = invert(gamepadButtons)
	gamepadTriggerNames = invert(gamepadTriggers)
	gamepadStickNames   = invert(gamepadSticks)
)

func invert[K comparable, V comparable](m map[K]V) map[V]K {
	r := make(map[V]K, len(m))
	for k, v := range m {
		r[v] = k
	}
	return r
}

// stickOf is the stick axis whose side the control is, if it is one.
func stickOf(name string) (axis string, ok bool) {
	for axis, sides := range stickSides {
		if name == sides[0] || name == sides[1] {
			return axis, true
		}
	}
	return "", false
}

// scaled is what SDL reports for an axis, -32768..32767, as fmri-gym's raw
// value, -1..1: the scale its calibrations are measured on.
func scaled(v int16) float64 { return max(-1, min(1, float64(v)/32767)) }

// shortName is a control's default label: its name less CONTROLLER_BUTTON_ or
// CONTROLLER_AXIS_, as fmri-gym shows it (humans/inputs/controller.py,
// short_name): X, TRIGGERLEFT, LEFTX_LEFT; a keyboard key as it is given.
func shortName(name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, "CONTROLLER_BUTTON_"), "CONTROLLER_AXIS_")
}

// checkPadControl checks that a CONTROLLER_ name is a control that can answer:
// a button, a trigger, or a side of a stick axis.
func checkPadControl(name string) error {
	_, button := gamepadButtons[name]
	_, trigger := gamepadTriggers[name]
	_, side := stickOf(name)
	sides, axis := stickSides[name]
	switch {
	case button || trigger || side:
		return nil
	case axis:
		return fmt.Errorf("%s is where the stick is, and is never pressed; name a side of it, %s or %s",
			name, sides[0], sides[1])
	}
	return fmt.Errorf("%s is not a control of a game controller", name)
}

// pad is the game controller the participant answers with.
type pad struct {
	kind     string // xboxController or gmpd3
	name     string // the device's own name
	id       sdl.JoystickID
	gamepad  *sdl.Gamepad    // an xboxController's
	joystick *sdl.Joystick   // a gmpd3's
	cal      *calibration    // its sticks' calibration; nil: its sticks press nothing
	calPath  string          // the file cal was read from
	held     map[string]bool // the triggers and stick sides pressed and not yet released
}

// openPad opens the first game controller plugged in: a gamepad SDL has a
// mapping for, or else a joystick with the GMPD3's buttons and axes. SDL can
// see a controller a moment after it starts (fmri-gym waits up to 0.5 s for
// one on macOS), so it looks for one for up to wait.
func openPad(wait time.Duration) (*pad, error) {
	deadline := time.Now().Add(wait)
	for {
		sdl.PumpEvents() // SDL finds new devices as it pumps; the events stay queued
		ids, err := sdl.GetJoysticks()
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !id.IsGamepad() {
				continue
			}
			gp, err := id.OpenGamepad()
			if err != nil {
				return nil, fmt.Errorf("gamepad %d: %w", id, err)
			}
			return &pad{kind: xboxController, name: gp.Name(), id: id, gamepad: gp, held: map[string]bool{}}, nil
		}
		for _, id := range ids {
			js, err := id.OpenJoystick()
			if err != nil {
				continue
			}
			nb, _ := js.NumButtons()
			na, _ := js.NumAxes()
			if int(nb) >= len(gmpd3Buttons) && int(na) >= len(gmpd3Sticks) {
				name, _ := js.Name()
				return &pad{kind: gmpd3, name: name, id: id, joystick: js, held: map[string]bool{}}, nil
			}
			js.Close()
		}
		if time.Now().After(deadline) {
			return nil, errors.New("no game controller is plugged in")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (p *pad) close() {
	if p.gamepad != nil {
		p.gamepad.Close()
	}
	if p.joystick != nil {
		p.joystick.Close()
	}
}

// axes are the controller's stick axes, which its calibration must calibrate,
// sorted.
func (p *pad) axes() []string {
	if p.kind == gmpd3 {
		return slices.Sorted(maps.Values(gmpd3Sticks))
	}
	return slices.Sorted(maps.Keys(gamepadSticks))
}

// has says whether the controller has the control.
func (p *pad) has(name string) bool {
	axis, side := stickOf(name)
	if p.kind == gmpd3 {
		return slices.Contains(slices.Collect(maps.Values(gmpd3Buttons)), name) ||
			side && slices.Contains(p.axes(), axis)
	}
	if b, ok := gamepadButtons[name]; ok {
		return p.gamepad.HasButton(b)
	}
	if a, ok := gamepadTriggers[name]; ok {
		return p.gamepad.HasAxis(a)
	}
	if side {
		return p.gamepad.HasAxis(gamepadSticks[axis])
	}
	return false
}

// press is the control ev pressed, if it is the press of a control of p, and
// its SDL timestamp. Only p's own events count: a gamepad sends raw joystick
// events beside its gamepad events, and those are not read.
func (p *pad) press(ev *sdl.Event) (name string, ts uint64, ok bool) {
	switch {
	case p.kind == xboxController && ev.Type == sdl.EVENT_GAMEPAD_BUTTON_DOWN:
		e := ev.GamepadButtonEvent()
		if e.Which == p.id {
			name, ok = gamepadButtonNames[sdl.GamepadButton(e.Button)]
			return name, e.Timestamp, ok
		}
	case p.kind == xboxController && ev.Type == sdl.EVENT_GAMEPAD_AXIS_MOTION:
		e := ev.GamepadAxisEvent()
		if e.Which == p.id {
			name, ok = p.moveGamepadAxis(sdl.GamepadAxis(e.Axis), e.Value)
			return name, e.Timestamp, ok
		}
	case p.kind == gmpd3 && ev.Type == sdl.EVENT_JOYSTICK_BUTTON_DOWN:
		e := ev.JoyButtonEvent()
		if e.Which == p.id {
			name, ok = gmpd3Buttons[e.Button]
			return name, e.Timestamp, ok
		}
	case p.kind == gmpd3 && ev.Type == sdl.EVENT_JOYSTICK_AXIS_MOTION:
		e := ev.JoyAxisEvent()
		if axis, isStick := gmpd3Sticks[e.Axis]; e.Which == p.id && isStick {
			name, ok = p.moveStick(axis, scaled(e.Value))
			return name, e.Timestamp, ok
		}
	}
	return "", 0, false
}

// moveGamepadAxis takes the value of a gamepad's trigger or stick axis, and is
// the control that pressed, if one did.
func (p *pad) moveGamepadAxis(a sdl.GamepadAxis, v int16) (string, bool) {
	if trigger, ok := gamepadTriggerNames[a]; ok {
		// A trigger rests at 0: its value is how far it is pulled.
		if p.pull(trigger, max(0, scaled(v)), triggerOn, triggerOff) {
			return trigger, true
		}
		return "", false
	}
	if axis, ok := gamepadStickNames[a]; ok {
		return p.moveStick(axis, scaled(v))
	}
	return "", false
}

// moveStick takes the raw value of a stick axis, and is the side that pressed,
// if one did. Each side is read on its own, like a trigger, from the axis's
// value through its calibration (fmri-gym's Controller._move_axis): how far it
// is pushed that way, 0..1. An uncalibrated axis presses nothing.
func (p *pad) moveStick(axis string, raw float64) (string, bool) {
	if p.cal == nil {
		return "", false
	}
	a, ok := p.cal.Axes[axis]
	if !ok {
		return "", false
	}
	v := a.value(raw)
	neg, pos := stickSides[axis][0], stickSides[axis][1]
	negPressed := p.pull(neg, max(0, -v), a.On, a.Off)
	posPressed := p.pull(pos, max(0, v), a.On, a.Off)
	switch {
	case negPressed:
		return neg, true
	case posPressed:
		return pos, true
	}
	return "", false
}

// pull takes the value of a control read as a button, and says whether that
// pressed it: pushed to on when it was released, released under off, and as it
// was in between (fmri-gym's _pull).
func (p *pad) pull(name string, value, on, off float64) bool {
	switch {
	case value >= on && !p.held[name]:
		p.held[name] = true
		return true
	case value < off:
		p.held[name] = false
	}
	return false
}

// resync takes each trigger's and stick's state from where it is now, after
// the queue was cleared: a control let go while its events were dropped can be
// pressed again, and one still held is no new press.
func (p *pad) resync() {
	switch p.kind {
	case xboxController:
		for _, a := range gamepadTriggers {
			p.moveGamepadAxis(a, p.gamepad.Axis(a))
		}
		for _, a := range gamepadSticks {
			p.moveGamepadAxis(a, p.gamepad.Axis(a))
		}
	case gmpd3:
		for n, axis := range gmpd3Sticks {
			// go-sdl3 reports a value of 0 as an error, with SDL's last error
			// message, whatever it is: the value is all that is read.
			v, _ := p.joystick.Axis(int32(n))
			p.moveStick(axis, scaled(v))
		}
	}
}

// status is the controller and, when its sticks answer, the calibration file
// read, for the data file and the console.
func (p *pad) status() string {
	s := fmt.Sprintf("%q, read as fmri-gym's %s", p.name, p.kind)
	if p.calPath != "" {
		s += "; sticks read through the calibration " + p.calPath
	}
	return s
}
