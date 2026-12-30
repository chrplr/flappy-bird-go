// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"math"
	"testing"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
)

func gamepadButtonEvent(which sdl.JoystickID, b sdl.GamepadButton, ts uint64) *sdl.Event {
	var ev sdl.Event
	e := (*sdl.GamepadButtonEvent)(unsafe.Pointer(&ev))
	e.Type, e.Which, e.Button, e.Down, e.Timestamp = sdl.EVENT_GAMEPAD_BUTTON_DOWN, which, uint8(b), true, ts
	return &ev
}

func gamepadAxisEvent(which sdl.JoystickID, a sdl.GamepadAxis, v int16, ts uint64) *sdl.Event {
	var ev sdl.Event
	e := (*sdl.GamepadAxisEvent)(unsafe.Pointer(&ev))
	e.Type, e.Which, e.Axis, e.Value, e.Timestamp = sdl.EVENT_GAMEPAD_AXIS_MOTION, which, uint8(a), v, ts
	return &ev
}

func joyButtonEvent(which sdl.JoystickID, b uint8, ts uint64) *sdl.Event {
	var ev sdl.Event
	e := (*sdl.JoyButtonEvent)(unsafe.Pointer(&ev))
	e.Type, e.Which, e.Button, e.Down, e.Timestamp = sdl.EVENT_JOYSTICK_BUTTON_DOWN, which, b, true, ts
	return &ev
}

func TestGamepadPress(t *testing.T) {
	p := &pad{kind: xboxController, id: 7, held: map[string]bool{}}
	if n, ts, ok := p.press(gamepadButtonEvent(7, sdl.GAMEPAD_BUTTON_WEST, 42)); !ok || n != "CONTROLLER_BUTTON_X" || ts != 42 {
		t.Errorf("WEST: %q %d %v, want CONTROLLER_BUTTON_X at 42", n, ts, ok)
	}
	if _, _, ok := p.press(gamepadButtonEvent(8, sdl.GAMEPAD_BUTTON_WEST, 43)); ok {
		t.Error("a press on another controller counted")
	}
	if _, _, ok := p.press(joyButtonEvent(7, 2, 44)); ok {
		t.Error("the gamepad's raw joystick event counted")
	}

	// A trigger presses past half its travel, once, until it is let go under 0.3.
	rt := sdl.GAMEPAD_AXIS_RIGHT_TRIGGER
	for i, step := range []struct {
		v    int16
		want bool
	}{{8000, false}, {20000, true}, {32767, false}, {12000, false}, {20000, false}, {5000, false}, {17000, true}} {
		n, _, ok := p.press(gamepadAxisEvent(7, rt, step.v, uint64(i)))
		if ok != step.want || (ok && n != "CONTROLLER_AXIS_TRIGGERRIGHT") {
			t.Errorf("step %d, value %d: %q %v, want press %v", i, step.v, n, ok, step.want)
		}
	}
	if _, _, ok := p.press(gamepadAxisEvent(7, sdl.GAMEPAD_AXIS_LEFTX, 32767, 99)); ok {
		t.Error("an uncalibrated stick pressed")
	}
}

func TestGMPD3Press(t *testing.T) {
	p := &pad{kind: gmpd3, id: 3, held: map[string]bool{}}
	for b, want := range map[uint8]string{2: "CONTROLLER_BUTTON_X", 5: "CONTROLLER_AXIS_TRIGGERRIGHT", 3: "CONTROLLER_AXIS_TRIGGERLEFT"} {
		if n, _, ok := p.press(joyButtonEvent(3, b, 1)); !ok || n != want {
			t.Errorf("raw button %d: %q %v, want %s", b, n, ok, want)
		}
	}
	if _, _, ok := p.press(joyButtonEvent(3, 6, 1)); ok {
		t.Error("raw button 6 counted: the GMPD3 has six")
	}
	if _, _, ok := p.press(gamepadButtonEvent(3, sdl.GAMEPAD_BUTTON_WEST, 1)); ok {
		t.Error("a gamepad event counted on the GMPD3")
	}
	if !p.has("CONTROLLER_AXIS_TRIGGERLEFT") || p.has("CONTROLLER_BUTTON_START") {
		t.Error("the GMPD3 has its six controls and no START")
	}
}

// testAxis is the LEFTX of fmri-gym's README: it rests at -0.16, travels 0.366
// to its low stop and 1.155 to its high one, and drifts 0.075.
var testAxis = axisCalibration{Rest: -0.16, Low: -0.526, High: 0.995, Drift: 0.075, On: 0.5, Off: 0.3}

func joyAxisEvent(which sdl.JoystickID, a uint8, raw float64) *sdl.Event {
	var ev sdl.Event
	e := (*sdl.JoyAxisEvent)(unsafe.Pointer(&ev))
	e.Type, e.Which, e.Axis, e.Value = sdl.EVENT_JOYSTICK_AXIS_MOTION, which, a, int16(math.Round(raw*32767))
	return &ev
}

// stickSteps are raw values of testAxis, and the side each presses. Its high
// side presses from raw 0.455 (value 0.5) and releases under 0.239 (value
// 0.3); its low side presses from -0.3805 and releases over -0.3223.
var stickSteps = []struct {
	raw  float64
	want int // -1: the negative side presses, +1: the positive, 0: nothing
}{
	{0, 0}, {0.46, +1}, {0.9, 0}, {0.3, 0}, {0.45, 0}, // held until let go under off
	{0.2, 0}, {0.46, +1}, // let go, pushed again
	{-0.39, -1}, {-0.33, 0}, {-0.30, 0}, {-0.385, -1}, // straight across, and again
}

func TestGamepadStick(t *testing.T) {
	cal := &calibration{Axes: map[string]axisCalibration{}}
	for _, a := range []string{"CONTROLLER_AXIS_LEFTX", "CONTROLLER_AXIS_LEFTY", "CONTROLLER_AXIS_RIGHTX", "CONTROLLER_AXIS_RIGHTY"} {
		cal.Axes[a] = testAxis
	}
	for _, c := range []struct {
		axis     sdl.GamepadAxis
		neg, pos string
	}{
		{sdl.GAMEPAD_AXIS_LEFTX, "CONTROLLER_AXIS_LEFTX_LEFT", "CONTROLLER_AXIS_LEFTX_RIGHT"},
		{sdl.GAMEPAD_AXIS_RIGHTY, "CONTROLLER_AXIS_RIGHTY_UP", "CONTROLLER_AXIS_RIGHTY_DOWN"},
	} {
		p := &pad{kind: xboxController, id: 7, cal: cal, held: map[string]bool{}}
		for i, s := range stickSteps {
			n, ts, ok := p.press(gamepadAxisEvent(7, c.axis, int16(math.Round(s.raw*32767)), uint64(i)))
			want := map[int]string{-1: c.neg, +1: c.pos}[s.want]
			if ok != (s.want != 0) || n != want || (ok && ts != uint64(i)) {
				t.Errorf("%s step %d, raw %g: %q %v, want %q", c.pos, i, s.raw, n, ok, want)
			}
		}
	}
}

func TestGMPD3Stick(t *testing.T) {
	cal := &calibration{Axes: map[string]axisCalibration{"CONTROLLER_AXIS_LEFTX": testAxis, "CONTROLLER_AXIS_LEFTY": testAxis}}
	p := &pad{kind: gmpd3, id: 3, cal: cal, held: map[string]bool{}}
	for i, s := range stickSteps {
		n, _, ok := p.press(joyAxisEvent(3, 1, s.raw))
		want := map[int]string{-1: "CONTROLLER_AXIS_LEFTY_UP", +1: "CONTROLLER_AXIS_LEFTY_DOWN"}[s.want]
		if ok != (s.want != 0) || n != want {
			t.Errorf("step %d, raw %g: %q %v, want %q", i, s.raw, n, ok, want)
		}
	}
	if _, _, ok := p.press(joyAxisEvent(3, 2, 1)); ok {
		t.Error("the GMPD3's pinned axis 2 pressed")
	}
	if !p.has("CONTROLLER_AXIS_LEFTX_LEFT") || p.has("CONTROLLER_AXIS_RIGHTX_LEFT") {
		t.Error("the GMPD3 has the left stick only")
	}
}

func TestShortName(t *testing.T) {
	for name, want := range map[string]string{
		"CONTROLLER_BUTTON_X": "X", "CONTROLLER_AXIS_TRIGGERLEFT": "TRIGGERLEFT",
		"CONTROLLER_AXIS_LEFTX_LEFT": "LEFTX_LEFT", "CONTROLLER_BUTTON_DPAD_UP": "DPAD_UP", "1": "1",
	} {
		if got := shortName(name); got != want {
			t.Errorf("shortName(%s) = %q, want %q", name, got, want)
		}
	}
}
