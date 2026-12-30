// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package main

import (
	"fmt"
	"log"

	"github.com/chrplr/goxpyriment/control"
	"github.com/chrplr/goxpyriment/stimuli"
)

// sounds are the game's sounds, loaded once: each has its own audio stream, so
// that they can overlap. A nil *sounds is silent.
type sounds struct {
	wing, point, hit, die, swoosh *stimuli.Sound
	failed                        bool
}

func loadSounds(exp *control.Experiment) (*sounds, error) {
	s := &sounds{}
	for name, dst := range map[string]**stimuli.Sound{
		"wing": &s.wing, "point": &s.point, "hit": &s.hit, "die": &s.die, "swoosh": &s.swoosh,
	} {
		data, err := assets.ReadFile("assets/audio/" + name + ".wav")
		if err != nil {
			return nil, err
		}
		snd := stimuli.NewSoundFromMemory(data)
		if err := snd.PreloadDevice(exp.AudioDevice); err != nil {
			s.unload()
			return nil, fmt.Errorf("%s.wav: %w", name, err)
		}
		*dst = snd
	}
	return s, nil
}

// play starts a sound; a failure is logged once and does not stop the game.
func (s *sounds) play(snd *stimuli.Sound) {
	if err := snd.Play(); err != nil && !s.failed {
		s.failed = true
		log.Printf("Warning: sound: %v (further failures are not logged)", err)
	}
}

// frame plays the sounds of a frame: flapped, and what Step returned.
func (s *sounds) frame(flapped bool, events []Event) {
	if s == nil {
		return
	}
	if flapped {
		s.play(s.wing)
	}
	for _, e := range events {
		switch e.Kind {
		case EvPoint:
			s.play(s.point)
		case EvReady:
			s.play(s.swoosh)
		case EvCrash:
			s.play(s.hit)
			if e.Hit == "pipe" {
				s.play(s.die)
			}
		}
	}
}

func (s *sounds) unload() {
	if s == nil {
		return
	}
	for _, snd := range []*stimuli.Sound{s.wing, s.point, s.hit, s.die, s.swoosh} {
		if snd != nil {
			_ = snd.Unload()
		}
	}
}
