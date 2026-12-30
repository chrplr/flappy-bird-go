package keys

import (
	"testing"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/chrplr/goxpyriment/control"
)

func TestParse(t *testing.T) {
	for name, want := range map[string]control.Keycode{
		"left": control.K_LEFT, " Right ": control.K_RIGHT, "up": control.K_UP,
		"down": control.K_DOWN, "space": control.K_SPACE,
		"a": control.K_A, "Y": control.K_Y, "z": control.K_Z,
		"0": control.K_0, "1": control.K_1, "9": control.K_9,
	} {
		got, err := Parse(name)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", name, got, err, want)
		}
	}
	for _, name := range []string{"", "enter", "12", "é", "kp1"} {
		if _, err := Parse(name); err == nil {
			t.Errorf("Parse(%q): no error", name)
		}
	}
}

func TestKeypad(t *testing.T) {
	if kp, ok := Keypad(control.K_3); !ok || kp != control.K_KP_3 {
		t.Errorf("Keypad(K_3) = %v, %v; want K_KP_3, true", kp, ok)
	}
	if _, ok := Keypad(control.K_A); ok {
		t.Error("Keypad(K_A): ok, want false")
	}
}

func TestIsModifier(t *testing.T) {
	for _, k := range []control.Keycode{sdl.K_LSHIFT, sdl.K_RSHIFT, sdl.K_LCTRL, sdl.K_RALT, sdl.K_RGUI, sdl.K_MODE, sdl.K_CAPSLOCK} {
		if !IsModifier(k) {
			t.Errorf("IsModifier(%v) = false", k)
		}
	}
	for _, k := range []control.Keycode{control.K_L, control.K_R, control.K_1, control.K_SPACE, control.K_ESCAPE, control.K_LEFT} {
		if IsModifier(k) {
			t.Errorf("IsModifier(%v) = true", k)
		}
	}
}
