// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// The web page (build-web.sh): the game alone, played until the page is closed.
// It has no triggers, no data file and none of the flags of the program.
package main

import (
	"log"
	"math"
	"math/rand/v2"
	"syscall/js"

	"github.com/chrplr/goxpyriment/apparatus"
	"github.com/chrplr/goxpyriment/control"
)

const (
	// On a computer, the canvas is the largest that leaves room for the line of
	// text under it. On a phone, goxpyriment fits the canvas to the screen.
	belowCanvas = 70.0 // CSS pixels
	touchScale  = 2.0

	// A frame longer than this slows the game down instead of making it jump.
	maxFrameSec = 0.05
)

func main() {
	window := js.Global()
	scale := touchScale
	if !apparatus.TouchDevice() {
		scale = max(1, fitScale(window.Get("innerWidth").Int(), window.Get("innerHeight").Int()-belowCanvas))
	}
	apparatus.SetTouchMode(apparatus.TouchOff) // no response pad: a tap on the picture flaps

	exp := control.NewExperiment("flappy-bird", int(math.Round(worldW*scale)), int(math.Round(worldH*scale)),
		false, control.Black, control.White, 24)
	if err := exp.Initialize(); err != nil {
		log.Fatal(err)
	}
	if err := playWeb(exp, scale); err != nil {
		log.Fatal(err)
	}
}

// playWeb plays one game after another; it returns only on an error.
func playWeb(exp *control.Experiment, scale float64) error {
	v, err := newView(exp.Screen, scale)
	if err != nil {
		return err
	}
	var snd *sounds
	if exp.AudioDevice != 0 {
		if snd, err = loadSounds(exp); err != nil {
			log.Printf("the game is silent: %v", err)
		}
	}
	// ?autoplay: the program plays and logs what happens, to test the page.
	query := js.Global().Get("URLSearchParams").New(js.Global().Get("location").Get("search"))
	bot := query.Call("has", "autoplay").Bool()

	g := NewGame(defaultGap, defaultSpeed, true, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	var last uint64
	dt := 0.0
	for {
		pressed := webPress(exp)
		if bot {
			pressed = autoplay(g)
		}
		outcome := g.PressOutcome()
		var events []Event
		// The game waits while its tab is hidden, and goes on from where it was.
		hidden := js.Global().Get("document").Get("hidden").Bool()
		if !hidden {
			events = g.Step(dt, pressed)
			snd.frame(pressed && (outcome == pressStart || outcome == pressFlap), events)
		}
		if bot {
			for _, e := range events {
				log.Printf("%s %s game %d score %d", e.Kind, e.Hit, g.Number, g.Score)
			}
		}
		if err := v.draw(g); err != nil {
			return err
		}
		now, err := exp.Screen.FlipTS()
		if err != nil {
			return err
		}
		if last != 0 {
			// The real duration of the frame: browsers do not give the refresh
			// rate, and it can change while the page is open.
			dt = min(float64(now-last)/1e9, maxFrameSec)
		}
		last = now
		if hidden {
			last, dt = 0, 0
		}
	}
}

// webPress reads every event waiting, and says whether one is a press: SPACE,
// UP, the left mouse button or a finger.
func webPress(exp *control.Experiment) bool {
	pressed := false
	for more := true; more; { // PollEvents stops after each press
		more = false
		state := exp.PollEvents(func(e control.Event) bool {
			more = true
			if e.Type == control.EVENT_KEY_DOWN {
				k := e.KeyboardEvent()
				pressed = pressed || !k.Repeat && (k.Key == control.K_SPACE || k.Key == control.K_UP)
			}
			return false
		})
		// Not the mouse events: SDL sends one after each finger event too.
		pressed = pressed || state.TapSeen
	}
	return pressed
}
