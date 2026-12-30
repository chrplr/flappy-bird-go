// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package gosignal shows the screen "Waiting for 'KEY' press..." at the start
// of a program, before its instructions, where KEY is the value of -go-key
// (g by default), and keeps it up until that key is pressed. The operator
// presses it when the MEG is ready, so the participant does not read the
// instructions while the recording is still being set up. The response boxes
// of the NeuroSpin MEG send a, b, x, y, l, r, u and d, so the default g cannot
// come from a participant's button.
//
// When the go key is pressed, the TTL code -ttl-go-code (128 by default, a
// single line) is written, so that the MEG recording marks the moment the
// instructions come up: the start code of the run (-ttl-sync-code) comes only
// after the instructions. The -info.txt records the press, with the SDL time
// of the write (m go_signal_ns), on the same clock as the programs'
// m sync_start_ns. -ttl-go-code 0 writes no code.
//
// The screen is on by default; -go-screen=false (or go-screen = false in
// site.toml) goes straight to the instructions, and writes no code.
//
// A program declares the flags with Flags, before the experiment parses its
// flags; adds the go code to the codes it uses with Claim, before
// buttonttl.Start, which refuses a button code equal to one of them; and
// calls Wait just before its first instruction screen, inside the same "not
// -autostart" guard, so that unattended test runs skip it too:
//
//	gosignal.Flags()
//	exp := control.NewExperimentFromFlags(...)
//	...
//	if err := gosignal.Claim(used); err != nil {
//		return err
//	}
//	stopButtons, err := buttonttl.Start(exp, used)
//	...
//	if !*autostart {
//		if err := gosignal.Wait(exp); err != nil {
//			return err
//		}
//		if err := exp.ShowInstructions(...); err != nil {
//	...
package gosignal

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"github.com/chrplr/goxpyriment/control"

	"github.com/chrplr/flappy-bird-go/internal/keys"
)

// The names of the flags, which are also the keys of the site file.
const (
	ScreenFlagName = "go-screen"
	KeyFlagName    = "go-key"
	CodeFlagName   = "ttl-go-code"
)

// DefaultCode is the default -ttl-go-code: line 7 alone, which any TTL device
// can write, above every code the programs use by default and below the
// NeuroSpin button codes (129-136).
const DefaultCode = 128

// Text is what the screen says when key, the -go-key value, is awaited.
func Text(key string) string {
	return "Waiting for '" + strings.TrimSpace(key) + "' press..."
}

var flagScreen *bool
var flagKey *string
var flagCode *int

// Flags registers -go-screen, -go-key and -ttl-go-code. Call it before
// control.NewExperimentFromFlags, which parses the flags.
func Flags() {
	flagScreen = flag.Bool(ScreenFlagName, true,
		"Show \""+Text("<"+KeyFlagName+">")+"\" before the instructions, until -"+KeyFlagName+" is pressed; "+
			"-"+ScreenFlagName+"=false goes straight to the instructions")
	flagKey = flag.String(KeyFlagName, "g",
		"Key that ends the go screen ("+keys.Names+"; a digit also accepts its keypad key)")
	flagCode = flag.Int(CodeFlagName, DefaultCode,
		"TTL code (1-255) written when -"+KeyFlagName+" is pressed; 0 disables")
}

// code is the TTL code to write at the go key: 0 when there is none to write
// (Flags not called, -go-screen=false, or -ttl-go-code 0).
func code() int {
	if flagScreen == nil || !*flagScreen || flagCode == nil {
		return 0
	}
	return *flagCode
}

// Claim checks the go code against used, the TTL codes of the program (code
// to what it marks), and adds it there as "-ttl-go-code". It returns an error
// if the code is outside 0-255 or already marks something else. It does
// nothing when no code will be written.
func Claim(used map[int]string) error {
	c := code()
	if c < 0 || c > 255 {
		return fmt.Errorf("-%s=%d out of range (0-255)", CodeFlagName, c)
	}
	if c == 0 {
		return nil
	}
	if what, dup := used[c]; dup {
		return fmt.Errorf("-%s=%d is already the code of %s", CodeFlagName, c, what)
	}
	used[c] = "-" + CodeFlagName
	return nil
}

// goKeys resolves a -go-key value to the keys that end the screen: the key,
// and for a digit its keypad key too.
func goKeys(name string) ([]control.Keycode, error) {
	k, err := keys.Parse(name)
	if err != nil {
		return nil, fmt.Errorf("-%s: %w", KeyFlagName, err)
	}
	ks := []control.Keycode{k}
	if kp, ok := keys.Keypad(k); ok {
		ks = append(ks, kp)
	}
	return ks, nil
}

// Wait shows the screen and waits for the go key. Other keys are ignored; ESC
// or closing the window returns control.EndLoop, as the other waits do. It
// does nothing with -go-screen=false, or if Flags was not called.
func Wait(exp *control.Experiment) error {
	if flagScreen == nil || !*flagScreen {
		return nil
	}
	ks, err := goKeys(*flagKey)
	if err != nil {
		return err
	}
	tb := exp.FittedTextBox(Text(*flagKey))
	defer tb.Unload()
	// A press made before the screen was shown must not end it.
	exp.Keyboard.Clear()
	if err := exp.Show(tb); err != nil {
		return fmt.Errorf("gosignal: %w", err)
	}
	key := strings.ToLower(strings.TrimSpace(*flagKey))
	log.Printf("waiting for the go signal: press %q to show the instructions (-%s=false skips this screen)", key, ScreenFlagName)
	if _, err := exp.Keyboard.WaitKeys(ks, -1); err != nil {
		return err
	}
	// Fire returns the SDL time taken just before the write, and 0 when
	// nothing was written (no TTL output, or code 0).
	c := code()
	ns := exp.Marker.Fire(byte(c))
	if ns == 0 {
		log.Printf("go signal: %q pressed, no TTL code written", key)
		exp.AddExperimentInfo(fmt.Sprintf("go signal: %q pressed, no TTL code", key))
		exp.LogEvent("go_signal", 0, -1, key)
		return nil
	}
	exp.LogEvent("go_signal", ns, c, key)
	log.Printf("go signal: %q pressed, TTL code %d written", key, c)
	exp.AddExperimentInfo(fmt.Sprintf("go signal: %q pressed, TTL code %d at SDL time %d ns", key, c, ns))
	if exp.Data != nil {
		exp.Data.WriteComment(fmt.Sprintf("m go_signal_ns: %d  ttl_go_code: %d  (SDL clock)", ns, c))
	}
	return nil
}
