// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

//go:build !js

package main

import (
	"reflect"
	"testing"
)

func TestSortRows(t *testing.T) {
	rows := []row{{event: "a", tsNS: 30}, {event: "b", tsNS: 10}, {event: "c", tsNS: 30}, {event: "d", tsNS: 20}}
	sortRows(rows)
	got := ""
	for _, r := range rows {
		got += r.event
	}
	if got != "bdac" {
		t.Errorf("order %s, want bdac", got)
	}
}

func TestFields(t *testing.T) {
	// The kernel's time of a press may be before t0.
	w := row{event: "press", tsNS: 3_500_000, code: 130, game: 2, frame: 7, score: 4, birdY: 100, key: "b", pressNS: 500_000, outcome: "flap"}
	want := []any{"press", "2.500", 130, 2, 7, 4, "100.00", "", "", "b", "-0.500", "flap"}
	if got := w.fields(1_000_000); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if n := len(w.fields(0)); n != len(columns) {
		t.Errorf("%d fields, %d columns", n, len(columns))
	}
	pipe := row{event: "pipe", tsNS: 1_000_000, game: 1, frame: 9, birdY: 100, gapY: 200, gap: 180}
	want = []any{"pipe", "0.000", "", 1, 9, 0, "100.00", "200.00", "180.00", "", "", ""}
	if got := pipe.fields(1_000_000); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	sync := row{event: "sync_start", tsNS: 1_000_000, code: 4, frame: -1}
	want = []any{"sync_start", "0.000", 4, 0, "", 0, "", "", "", "", "", ""}
	if got := sync.fields(1_000_000); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestCheckCodes(t *testing.T) {
	used, err := checkCodes([]ttlCode{{"-a", 1}, {"-b", 0}, {"-c", 0}, {"-d", 255}})
	if err != nil || !reflect.DeepEqual(used, map[int]string{1: "-a", 255: "-d"}) {
		t.Errorf("%v, %v", used, err)
	}
	for _, bad := range [][]ttlCode{{{"-a", 1}, {"-b", 1}}, {{"-a", 256}}, {{"-a", -1}}} {
		if _, err := checkCodes(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestFitScale(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want float64
	}{{1920, 1080, 2}, {1024, 768, 1.5}, {3840, 2160, 4}, {288, 256, 0.5}, {600, 2000, 2}} {
		if got := fitScale(c.w, c.h); got != c.want {
			t.Errorf("%d×%d: %v, want %v", c.w, c.h, got, c.want)
		}
	}
}
