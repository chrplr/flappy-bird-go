// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package keys resolves the key names given to the response buttons of the
// MEG programs (the keyboard keys of -controls) to key codes.
package keys

import (
	"fmt"
	"strings"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/chrplr/goxpyriment/control"
)

// Names lists the names Parse accepts, for flag help and error messages.
const Names = "left, right, up, down, space, a-z, 0-9"

// Parse resolves a key name to a key code.
func Parse(name string) (control.Keycode, error) {
	switch n := strings.ToLower(strings.TrimSpace(name)); {
	case n == "left":
		return control.K_LEFT, nil
	case n == "right":
		return control.K_RIGHT, nil
	case n == "up":
		return control.K_UP, nil
	case n == "down":
		return control.K_DOWN, nil
	case n == "space":
		return control.K_SPACE, nil
	// SDL key codes for letters and digits are their ASCII codes, so the
	// K_A..K_Z and K_0..K_9 ranges are contiguous.
	case len(n) == 1 && n[0] >= 'a' && n[0] <= 'z':
		return control.K_A + control.Keycode(n[0]-'a'), nil
	case len(n) == 1 && n[0] >= '0' && n[0] <= '9':
		return control.K_0 + control.Keycode(n[0]-'0'), nil
	}
	return 0, fmt.Errorf("unknown key %q (use %s)", name, Names)
}

// keypad maps the digit keys to the same digits on the numeric keypad.
var keypad = map[control.Keycode]control.Keycode{
	control.K_0: control.K_KP_0, control.K_1: control.K_KP_1, control.K_2: control.K_KP_2,
	control.K_3: control.K_KP_3, control.K_4: control.K_KP_4, control.K_5: control.K_KP_5,
	control.K_6: control.K_KP_6, control.K_7: control.K_KP_7, control.K_8: control.K_KP_8,
	control.K_9: control.K_KP_9,
}

// Keypad returns the keypad key of the digit key k, and false if k is not a
// digit. Response boxes that emulate a keyboard may send either.
func Keypad(k control.Keycode) (control.Keycode, bool) {
	kp, ok := keypad[k]
	return kp, ok
}

// IsModifier reports whether k is a modifier key: Shift, Ctrl, Alt, AltGr,
// the Windows/Command key or Caps Lock. A response box that types uppercase
// letters, as the NeuroSpin MEG gamepad does, sends Shift with each letter, as
// a key-down of its own.
func IsModifier(k control.Keycode) bool {
	switch k {
	case sdl.K_LSHIFT, sdl.K_RSHIFT, sdl.K_LCTRL, sdl.K_RCTRL, sdl.K_LALT, sdl.K_RALT,
		sdl.K_LGUI, sdl.K_RGUI, sdl.K_MODE, sdl.K_CAPSLOCK:
		return true
	}
	return false
}
