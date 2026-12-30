// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

//go:build !js

package main

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/chrplr/goxpyriment/control"

	"github.com/chrplr/flappy-bird-go/internal/buttonttl"
)

// columns are the columns of the data file, after the subject's.
var columns = []string{"event_type", "onset_ms", "ttl_code", "game", "frame", "score",
	"bird_y", "gap_y", "gap_height", "key", "press_event_ms", "outcome"}

// row is one line of the data file.
type row struct {
	event   string
	tsNS    uint64
	code    byte // the TTL code written for this row, 0 if none
	game    int
	frame   int // -1: none
	score   int
	birdY   float64
	gapY    float64 // 0: none
	gap     float64 // height of the gap, 0: none
	key     string
	outcome string
	pressNS uint64 // for a press matched to a -button-ttl press, the kernel's time of the press
}

// recorder keeps the rows until the run is over, and then writes them.
type recorder struct {
	exp     *control.Experiment
	buttons *buttonttl.Session
	t0NS    uint64
	rows    []row
}

func (r *recorder) add(w row) { r.rows = append(r.rows, w) }

// matchLead is how long before SDL's key-down the kernel's event of the same
// press may be (buttonttl.Match).
const matchLead = 50 * time.Millisecond

const eventPress = "press"

// flush writes the rows in onset order, once the run is over: it stops the
// button triggers and gives each press the kernel's time and the code of its
// -button-ttl press.
func (r *recorder) flush() {
	presses := r.buttons.Stop()
	var at []int
	var downs []buttonttl.KeyTime
	for i, w := range r.rows {
		if w.event == eventPress {
			at = append(at, i)
			downs = append(downs, buttonttl.KeyTime{T: w.tsNS, Key: w.key})
		}
	}
	for n, j := range buttonttl.Match(presses, downs, matchLead) {
		if j < 0 {
			continue
		}
		w := &r.rows[at[n]]
		w.pressNS = presses[j].EventSDL
		if presses[j].Sent {
			w.code = presses[j].Code
		}
	}
	sortRows(r.rows)
	for _, w := range r.rows {
		r.exp.Data.Add(w.fields(r.t0NS)...)
	}
	r.rows = nil
}

// sortRows puts the rows in onset order, and rows with the same onset in the
// order they were added.
func sortRows(rows []row) {
	slices.SortStableFunc(rows, func(a, b row) int {
		switch {
		case a.tsNS < b.tsNS:
			return -1
		case a.tsNS > b.tsNS:
			return 1
		}
		return 0
	})
}

// fields are the values of columns, times in ms from t0NS.
func (w row) fields(t0NS uint64) []any {
	ms := func(ns uint64) string {
		if ns == 0 {
			return ""
		}
		return strconv.FormatFloat(float64(int64(ns-t0NS))/1e6, 'f', 3, 64)
	}
	px := func(y float64) string { return strconv.FormatFloat(y, 'f', 2, 64) }
	var code, frame any = "", ""
	if w.code != 0 {
		code = int(w.code)
	}
	birdY, gapY, gap := "", "", ""
	if w.frame >= 0 {
		frame, birdY = w.frame, px(w.birdY)
	}
	if w.gapY != 0 {
		gapY, gap = px(w.gapY), px(w.gap)
	}
	return []any{w.event, ms(w.tsNS), code, w.game, frame, w.score, birdY, gapY, gap, w.key, ms(w.pressNS), w.outcome}
}

// ttlCode is one of the program's TTL codes and the flag that sets it.
type ttlCode struct {
	flag  string
	value int
}

// checkCodes checks that the codes are bytes, and different from one another
// (0 is no code), and returns them, code to flag, for buttonttl and gosignal.
func checkCodes(codes []ttlCode) (map[int]string, error) {
	used := map[int]string{}
	for _, c := range codes {
		if c.value < 0 || c.value > 255 {
			return nil, fmt.Errorf("%s=%d out of range (0-255)", c.flag, c.value)
		}
		if c.value == 0 {
			continue
		}
		if other, dup := used[c.value]; dup {
			return nil, fmt.Errorf("%s and %s are both code %d", other, c.flag, c.value)
		}
		used[c.value] = c.flag
	}
	return used, nil
}
