// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package buttonttl

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/chrplr/flappy-bird-go/internal/keys"
)

func TestParse(t *testing.T) {
	maps, err := Parse(" a=129, B=130 ,left=131,1=132")
	if err != nil {
		t.Fatal(err)
	}
	want := []Mapping{
		{"a", 30, 0, 129}, {"b", 48, 0, 130},
		{"left", 105, 0, 131}, {"1", 2, 79, 132},
	}
	if len(maps) != len(want) {
		t.Fatalf("got %d mappings, want %d", len(maps), len(want))
	}
	for i := range want {
		if maps[i] != want[i] {
			t.Errorf("mapping %d: got %+v, want %+v", i, maps[i], want[i])
		}
	}
	if maps, err := Parse("  "); err != nil || maps != nil {
		t.Errorf("empty: got %v, %v; want nil, nil", maps, err)
	}
}

// Every name keys.Parse accepts has a Linux key code.
func TestEvCodesCoverKeys(t *testing.T) {
	names := []string{"left", "right", "up", "down", "space"}
	for c := 'a'; c <= 'z'; c++ {
		names = append(names, string(c))
	}
	for c := '0'; c <= '9'; c++ {
		names = append(names, string(c))
		if _, ok := kpCodes[string(c)]; !ok {
			t.Errorf("no keypad code for %s", string(c))
		}
	}
	seen := map[uint16]string{}
	for _, n := range names {
		if _, err := keys.Parse(n); err != nil {
			t.Fatalf("keys.Parse(%q): %v", n, err)
		}
		ev, ok := evCodes[n]
		if !ok {
			t.Errorf("no Linux key code for %q", n)
		}
		if other, dup := seen[ev]; dup {
			t.Errorf("%q and %q share the code %d", n, other, ev)
		}
		seen[ev] = n
	}
}

func TestParseErrors(t *testing.T) {
	for _, spec := range []string{
		"a", "a=", "a=0", "a=256", "a=x", "f1=3", "a=1,a=2", "a=1,b=1", "a=1,",
	} {
		if _, err := Parse(spec); err == nil {
			t.Errorf("Parse(%q): no error", spec)
		}
	}
}

func TestCheckUsed(t *testing.T) {
	maps, _ := Parse("a=129,b=4")
	if err := checkUsed(maps, map[int]string{1: "x", 129: "-ttl-x"}); err == nil || !strings.Contains(err.Error(), "-ttl-x") {
		t.Errorf("collision with 129: got %v", err)
	}
	if err := checkUsed(maps, map[int]string{1: "x", 2: "y"}); err != nil {
		t.Errorf("no collision: got %v", err)
	}
}

// event encodes one struct input_event.
func event(typ, code uint16, value int32, ns uint64) []byte {
	b := make([]byte, eventSize)
	n := eventSize - 8
	sec, usec := ns/1e9, ns%1e9/1e3
	if n == 16 {
		binary.NativeEndian.PutUint64(b[0:], sec)
		binary.NativeEndian.PutUint64(b[8:], usec)
	} else {
		binary.NativeEndian.PutUint32(b[0:], uint32(sec))
		binary.NativeEndian.PutUint32(b[4:], uint32(usec))
	}
	binary.NativeEndian.PutUint16(b[n:], typ)
	binary.NativeEndian.PutUint16(b[n+2:], code)
	binary.NativeEndian.PutUint32(b[n+4:], uint32(value))
	return b
}

func TestDecodeEvent(t *testing.T) {
	typ, code, value, ns := decodeEvent(event(evKey, 30, 1, 12_345_678_000))
	if typ != evKey || code != 30 || value != 1 || ns != 12_345_678_000 {
		t.Errorf("got %d %d %d %d", typ, code, value, ns)
	}
}

// The presses of a stream of events, read one byte at a time so that events
// arrive split across reads.
func TestReadLoop(t *testing.T) {
	maps, _ := Parse("a=129,b=130,3=131")
	var written []byte
	mono, sdlClock := uint64(5_000_000), uint64(105_000_000) // SDL clock = mono + 100 ms
	r := newRecorder(maps,
		func(c byte) uint64 { written = append(written, c); return sdlClock },
		func() uint64 { return mono }, func() uint64 { return sdlClock })

	var stream []byte
	for _, e := range [][]byte{
		event(0x04, 4, 0x70004, 2_900_000), // EV_MSC scan code: ignored
		event(evKey, 30, 1, 3_000_000),     // a pressed: written
		event(0x00, 0, 0, 3_000_000),       // EV_SYN: ignored
		event(evKey, 30, 2, 3_100_000),     // autorepeat: ignored
		event(evKey, 30, 0, 3_200_000),     // release: ignored
		event(evKey, 44, 1, 3_300_000),     // z, unmapped: ignored
		event(evKey, 48, 1, 4_000_000),     // b pressed: written
		event(evKey, 81, 1, 4_500_000),     // keypad 3: written as 3
	} {
		stream = append(stream, e...)
	}
	if err := r.readLoop(iotest.OneByteReader(bytes.NewReader(stream))); err != io.EOF {
		t.Fatalf("readLoop: %v, want EOF", err)
	}
	if string(written) != string([]byte{129, 130, 131}) {
		t.Fatalf("written codes %v, want [129 130 131]", written)
	}
	lines := r.report()
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	for i, want := range []string{
		"key=a code=129 sent=true event_ms=103.000 write_ms=105.000 lag_ms=2.000",
		"key=b code=130 sent=true event_ms=104.000 write_ms=105.000 lag_ms=1.000",
		"key=3 code=131 sent=true event_ms=104.500 write_ms=105.000 lag_ms=0.500",
	} {
		if !strings.HasSuffix(lines[i], want) {
			t.Errorf("line %d: got %q, want suffix %q", i, lines[i], want)
		}
	}
	if want := "presses=3 lag_ms (write - kernel event time, n=3): min=0.500 median=1.000 max=2.000"; !strings.HasSuffix(lines[3], want) {
		t.Errorf("stats: got %q, want suffix %q", lines[3], want)
	}
}

func TestHandleNoTTL(t *testing.T) {
	maps, _ := Parse("a=129")
	r := newRecorder(maps, func(byte) uint64 { return 0 },
		func() uint64 { return 9_000_000 }, func() uint64 { return 19_000_000 })
	r.handle(evKey, 30, 1, 8_000_000)
	lines := r.report()
	if !strings.Contains(lines[0], "sent=false event_ms=18.000 write_ms=19.000 lag_ms=1.000") {
		t.Errorf("no-TTL press line: %q", lines[0])
	}
}

func TestLagStatsEmpty(t *testing.T) {
	if got := lagStats(0, nil); got != "presses=0" {
		t.Errorf("got %q", got)
	}
}

// The presses of the program come with the recorder's times on the SDL clock.
func TestPresses(t *testing.T) {
	maps, _ := Parse("a=129")
	r := newRecorder(maps, func(byte) uint64 { return 19_000_000 },
		func() uint64 { return 9_000_000 }, func() uint64 { return 0 })
	r.handle(evKey, 30, 1, 8_000_000)  // 1 ms before the write
	r.handle(evKey, 30, 1, 10_000_000) // after the write: not comparable
	got := r.Presses()
	want := []Press{
		{Key: "a", Code: 129, Sent: true, EventSDL: 18_000_000, WriteSDL: 19_000_000},
		{Key: "a", Code: 129, Sent: true, EventSDL: 0, WriteSDL: 19_000_000},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d presses, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("press %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestMatch(t *testing.T) {
	const ms = uint64(1_000_000)
	presses := []Press{
		{Key: "b", EventSDL: 100 * ms},
		{Key: "y", EventSDL: 103 * ms}, // two buttons 3 ms apart
		{Key: "a", EventSDL: 300 * ms}, // a mapped key the program does not read
		{Key: "y", EventSDL: 301 * ms},
		{Key: "b", WriteSDL: 500 * ms}, // EventSDL unknown: WriteSDL is used
	}
	keys := []KeyTime{
		{T: 105 * ms, Key: "b"},
		{T: 108 * ms, Key: "y"},
		{T: 200 * ms, Key: "b"}, // the operator's keyboard: nothing recorded
		{T: 306 * ms, Key: "y"}, // the same key wins over the earlier "a"
		{T: 505 * ms, Key: "b"},
		{T: 600 * ms, Key: "b"}, // more than maxLead after the last press
	}
	got := Match(presses, keys, 50*time.Millisecond)
	want := []int{0, 1, -1, 3, 4, -1}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("key-down %d: matched %d, want %d", i, got[i], want[i])
		}
	}

	// Under a non-US layout the names differ: the earliest candidate wins,
	// in order, and a press is used once.
	got = Match([]Press{{Key: "a", EventSDL: 10 * ms}, {Key: "a", EventSDL: 12 * ms}},
		[]KeyTime{{T: 15 * ms, Key: "q"}, {T: 16 * ms, Key: "q"}, {T: 17 * ms, Key: "q"}}, 50*time.Millisecond)
	if want := []int{0, 1, -1}; got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("other layout: matched %v, want %v", got, want)
	}
}

func TestSessionNil(t *testing.T) {
	var s *Session
	if p := s.Stop(); p != nil {
		t.Errorf("nil session: Stop returned %v", p)
	}
	if p := (&Session{}).Stop(); p != nil {
		t.Errorf("empty session: Stop returned %v", p)
	}
}

// Each recorded press goes to onPress as it happens (for the event log), and
// releases, repeats and unmapped keys do not.
func TestOnPress(t *testing.T) {
	maps, _ := Parse("a=129")
	r := newRecorder(maps, func(byte) uint64 { return 19_000_000 },
		func() uint64 { return 9_000_000 }, func() uint64 { return 0 })
	var got []press
	r.onPress = func(p press) { got = append(got, p) }
	r.handle(evKey, 30, 1, 8_000_000) // a, pressed
	r.handle(evKey, 30, 0, 8_500_000) // a, released
	r.handle(evKey, 30, 2, 8_600_000) // a, autorepeat
	r.handle(evKey, 48, 1, 8_700_000) // b: not mapped
	if len(got) != 1 {
		t.Fatalf("onPress called %d times, want 1", len(got))
	}
	if got[0].m.Code != 129 || got[0].eventSDL() != 18_000_000 || got[0].writeSDL != 19_000_000 {
		t.Errorf("press %+v, eventSDL %d", got[0], got[0].eventSDL())
	}
}
