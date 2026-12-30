// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package main

import (
	"encoding/json"
	"flag"
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

// The rules are written twice, here and in python/src/flappy_bird_go_gym. The
// traces are what keeps the two the same: games played by this code, which the
// Python tests play again. After a change of the rules, `go test
// ./cmd/flappy-bird -run Traces -update` writes them anew, and the Python
// tests fail until the Python rules have changed too.

const tracesFile = "../../python/tests/traces.json"

var update = flag.Bool("update", false, "write "+tracesFile)

type traceEvent struct {
	Frame int       `json:"frame"`
	Kind  EventKind `json:"kind"`
	GapY  float64   `json:"gap_y"`
	Gap   float64   `json:"gap"`
	Hit   string    `json:"hit"`
}

type traceSample struct {
	Frame  int     `json:"frame"`
	State  State   `json:"state"`
	Score  int     `json:"score"`
	Y      float64 `json:"y"`
	V      float64 `json:"v"`
	Scroll float64 `json:"scroll"`
}

// trace is one game, from Ready to GameOver.
type trace struct {
	Name    string        `json:"name"`
	Gap     float64       `json:"gap"`
	Speed   float64       `json:"speed"`
	Easy    bool          `json:"easy_start"`
	Hz      float64       `json:"hz"`
	Frames  int           `json:"frames"`
	Presses []int         `json:"presses"` // the frames with a press
	GapTops []float64     `json:"gap_tops"`
	Events  []traceEvent  `json:"events"`
	Samples []traceSample `json:"samples"` // every 5th frame, and the last
}

func playTrace(name string, gap, speed float64, easy bool, hz float64, seed uint64, press func(*Game, int) bool) trace {
	tr := trace{Name: name, Gap: gap, Speed: speed, Easy: easy, Hz: hz}
	g := NewGame(gap, speed, easy, rand.New(rand.NewPCG(seed, 0)))
	for f := 0; g.State != GameOver && f < 10000; f++ {
		p := press(g, f)
		if p {
			tr.Presses = append(tr.Presses, f)
		}
		for _, e := range g.Step(1/hz, p) {
			tr.Events = append(tr.Events, traceEvent{f, e.Kind, e.GapY, e.Gap, e.Hit})
			if e.Kind == EvPipe {
				tr.GapTops = append(tr.GapTops, g.Pipes[len(g.Pipes)-1].GapTop)
			}
		}
		if f%5 == 0 || g.State == GameOver {
			tr.Samples = append(tr.Samples, traceSample{f, g.State, g.Score, g.Y, g.V, g.Scroll})
		}
		tr.Frames = f + 1
	}
	return tr
}

func TestTraces(t *testing.T) {
	bot := func(g *Game, _ int) bool { return autoplay(g) }
	every := func(n int) func(*Game, int) bool {
		return func(_ *Game, f int) bool { return f%n == 0 }
	}
	traces := []trace{
		playTrace("bot", defaultGap, defaultSpeed, true, 60, 1, bot),
		playTrace("past the easy start", defaultGap, defaultSpeed, true, 60, 1,
			func(g *Game, _ int) bool { return autoplayTo(g, easyPipes+3) }),
		playTrace("no easy start", defaultGap, defaultSpeed, false, 60, 1, bot),
		playTrace("no easy start, 120 Hz", defaultGap, defaultSpeed, false, 120, 2, bot),
		playTrace("wide and fast", 140, 200, true, 60, 3, bot),
		playTrace("one press", defaultGap, defaultSpeed, true, 60, 4, every(10000)),
		playTrace("up to the ceiling", defaultGap, defaultSpeed, true, 60, 5, every(3)),
		playTrace("regular presses at 30 Hz", 200, 60, false, 30, 6, every(17)),
	}
	for _, tr := range traces {
		if last := tr.Samples[len(tr.Samples)-1]; last.State != GameOver {
			t.Fatalf("%s: the game did not end", tr.Name)
		}
	}
	if *update {
		data, err := json.Marshal(traces)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tracesFile, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(tracesFile)
	if err != nil {
		t.Fatal(err)
	}
	var want []trace
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(traces) {
		t.Fatalf("%d traces, %s has %d", len(traces), tracesFile, len(want))
	}
	for i, tr := range traces {
		if !sameTrace(tr, want[i]) {
			t.Errorf("%s: not the game in %s; if the rules were meant to change, see the top of this file",
				tr.Name, tracesFile)
		}
	}
}

// sameTrace allows for the last bits, which differ between processors.
func sameTrace(a, b trace) bool {
	near := func(x, y float64) bool { return math.Abs(x-y) < 1e-6 }
	if a.Name != b.Name || a.Gap != b.Gap || a.Speed != b.Speed || a.Easy != b.Easy || a.Hz != b.Hz || a.Frames != b.Frames ||
		len(a.Presses) != len(b.Presses) || len(a.GapTops) != len(b.GapTops) ||
		len(a.Events) != len(b.Events) || len(a.Samples) != len(b.Samples) {
		return false
	}
	for i := range a.Presses {
		if a.Presses[i] != b.Presses[i] {
			return false
		}
	}
	for i := range a.GapTops {
		if !near(a.GapTops[i], b.GapTops[i]) {
			return false
		}
	}
	for i, x := range a.Events {
		y := b.Events[i]
		if x.Frame != y.Frame || x.Kind != y.Kind || x.Hit != y.Hit || !near(x.GapY, y.GapY) || !near(x.Gap, y.Gap) {
			return false
		}
	}
	for i, x := range a.Samples {
		y := b.Samples[i]
		if x.Frame != y.Frame || x.State != y.State || x.Score != y.Score ||
			!near(x.Y, y.Y) || !near(x.V, y.V) || !near(x.Scroll, y.Scroll) {
			return false
		}
	}
	return true
}
