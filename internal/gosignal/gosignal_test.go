// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package gosignal

import (
	"slices"
	"strings"
	"testing"

	"github.com/chrplr/goxpyriment/control"
)

func TestGoKeys(t *testing.T) {
	for _, c := range []struct {
		name string
		want []control.Keycode
	}{
		{"g", []control.Keycode{control.K_G}},
		{" G ", []control.Keycode{control.K_G}},
		{"space", []control.Keycode{control.K_SPACE}},
		{"5", []control.Keycode{control.K_5, control.K_KP_5}}, // a digit and its keypad twin
	} {
		got, err := goKeys(c.name)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("goKeys(%q) = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if _, err := goKeys("escape"); err == nil || !strings.Contains(err.Error(), "-"+KeyFlagName) {
		t.Errorf("goKeys(escape): %v, want an error naming -%s", err, KeyFlagName)
	}
}

// Without Flags, or with -go-screen=false, Wait returns at once without
// touching the experiment (nil here: it would panic if it did).
func TestWaitOff(t *testing.T) {
	flagScreen, flagKey, flagCode = nil, nil, nil
	if err := Wait(nil); err != nil {
		t.Errorf("Wait before Flags: %v", err)
	}
	off, key := false, "g"
	flagScreen, flagKey = &off, &key
	if err := Wait(nil); err != nil {
		t.Errorf("Wait with -go-screen=false: %v", err)
	}
}

// The screen names the -go-key value as given.
func TestText(t *testing.T) {
	for key, want := range map[string]string{
		"g":       "Waiting for 'g' press...",
		" space ": "Waiting for 'space' press...",
		"5":       "Waiting for '5' press...",
	} {
		if got := Text(key); got != want {
			t.Errorf("Text(%q) = %q, want %q", key, got, want)
		}
	}
}

// Claim adds the go code to the program's codes, refuses a code that is taken
// or out of range, and does nothing when no code will be written.
func TestClaim(t *testing.T) {
	set := func(screen bool, code int) {
		key := "g"
		flagScreen, flagKey, flagCode = &screen, &key, &code
	}
	defer func() { flagScreen, flagKey, flagCode = nil, nil, nil }()

	set(true, DefaultCode)
	used := map[int]string{64: "-ttl-sync-code"}
	if err := Claim(used); err != nil || used[DefaultCode] != "-"+CodeFlagName {
		t.Errorf("Claim(free code): %v, used = %v", err, used)
	}

	set(true, 64)
	used = map[int]string{64: "-ttl-sync-code"}
	if err := Claim(used); err == nil || !strings.Contains(err.Error(), "-"+CodeFlagName) ||
		!strings.Contains(err.Error(), "-ttl-sync-code") {
		t.Errorf("Claim(taken code): %v, want an error naming both flags", err)
	}

	for _, c := range []int{-1, 256} {
		set(true, c)
		if err := Claim(map[int]string{}); err == nil {
			t.Errorf("Claim(%d): no error", c)
		}
	}

	// No code to write: used is left alone, even with a taken code.
	for _, c := range []struct {
		screen bool
		code   int
	}{{true, 0}, {false, 64}} {
		set(c.screen, c.code)
		used = map[int]string{64: "-ttl-sync-code"}
		if err := Claim(used); err != nil || len(used) != 1 {
			t.Errorf("Claim with -go-screen=%v -ttl-go-code=%d: %v, used = %v", c.screen, c.code, err, used)
		}
	}

	flagScreen, flagKey, flagCode = nil, nil, nil
	used = map[int]string{}
	if err := Claim(used); err != nil || len(used) != 0 {
		t.Errorf("Claim before Flags: %v, used = %v", err, used)
	}
}
