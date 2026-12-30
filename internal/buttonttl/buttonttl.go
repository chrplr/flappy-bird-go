// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package buttonttl writes a TTL code on the onset-marker device (-ttl) when a
// response button is pressed, for response boxes that emulate a keyboard and
// are not wired to the recording system themselves (the Arduino gamepad of the
// NeuroSpin MEG sends the keys a, b, x, y, l, r, u, d).
//
// Linux only. A goroutine reads the response box's input device
// (-button-device, /dev/input/...) and writes the code as soon as the kernel
// delivers the press, whatever the experiment's main thread is doing. The
// programs keep receiving the keys through SDL exactly as before: the device
// is read, not grabbed. Every press is written to the -info.txt with the
// kernel's time of the event and the time the code was written. See
// README.md.
package buttonttl

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chrplr/goxpyriment/control"

	"github.com/chrplr/flappy-bird-go/internal/keys"
)

// FlagName is the name of the flag registered by Flags, and the key of the
// site file. DeviceFlagName names the input device.
const (
	FlagName       = "button-ttl"
	DeviceFlagName = "button-device"
)

var flagSpec, flagDevice *string

// Flags registers -button-ttl and -button-device. Call it before
// control.NewExperimentFromFlags, which parses the flags.
func Flags() {
	flagSpec = flag.String(FlagName, "",
		"TTL code written when a response button is pressed, as key=code,... "+
			"(e.g. a=129,b=130; keys: "+keys.Names+"; codes 1-255); empty: none. Linux only")
	flagDevice = flag.String(DeviceFlagName, "",
		"input device of the response box, for -"+FlagName+
			" (e.g. /dev/input/by-id/usb-Arduino_LLC_Arduino_Leonardo-if02-event-kbd)")
}

// spec returns the -button-ttl value, "" without Flags.
func spec() string {
	if flagSpec == nil {
		return ""
	}
	return *flagSpec
}

// Enabled reports whether -button-ttl maps at least one key to a code, that
// is, whether Start will write a code at button presses (given a -ttl device).
func Enabled() bool { return strings.TrimSpace(spec()) != "" }

// Mapping is one key and the code its press writes.
type Mapping struct {
	Name   string // the key name as given
	EvCode uint16 // the Linux key code (KEY_*)
	KPCode uint16 // the same digit on the numeric keypad, 0 if not a digit
	Code   byte
}

// Parse reads a -button-ttl value: key=code pairs separated by commas. An
// empty value gives no mapping.
func Parse(spec string) ([]Mapping, error) {
	var maps []Mapping
	if strings.TrimSpace(spec) == "" {
		return nil, nil
	}
	for _, item := range strings.Split(spec, ",") {
		name, codeStr, ok := strings.Cut(item, "=")
		if !ok {
			return nil, fmt.Errorf("-%s: %q is not key=code", FlagName, strings.TrimSpace(item))
		}
		name = strings.ToLower(strings.TrimSpace(name))
		// The names of the response-key flags, so that the two read alike.
		if _, err := keys.Parse(name); err != nil {
			return nil, fmt.Errorf("-%s: %v", FlagName, err)
		}
		ev, ok := evCodes[name]
		if !ok {
			return nil, fmt.Errorf("-%s: key %s has no Linux key code", FlagName, name)
		}
		code, err := strconv.Atoi(strings.TrimSpace(codeStr))
		if err != nil || code < 1 || code > 255 {
			return nil, fmt.Errorf("-%s: key %s: code %q is not 1-255", FlagName, name, strings.TrimSpace(codeStr))
		}
		for _, m := range maps {
			if m.Name == name {
				return nil, fmt.Errorf("-%s: key %s is given twice", FlagName, name)
			}
			if int(m.Code) == code {
				return nil, fmt.Errorf("-%s: keys %s and %s are both %d; each button needs its own code",
					FlagName, m.Name, name, code)
			}
		}
		maps = append(maps, Mapping{Name: name, EvCode: ev, KPCode: kpCodes[name], Code: byte(code)})
	}
	return maps, nil
}

// checkUsed reports a button code that is also one of the program's own
// codes (code -> what it marks).
func checkUsed(maps []Mapping, used map[int]string) error {
	for _, m := range maps {
		if what, ok := used[int(m.Code)]; ok {
			return fmt.Errorf("-%s: key %s: code %d is already the code of %s", FlagName, m.Name, m.Code, what)
		}
	}
	return nil
}

// prepare parses -button-ttl, checks it against the program's codes and
// writes the map to the -info.txt. No mapping (nil, nil) means nothing to do.
func prepare(exp *control.Experiment, used map[int]string) ([]Mapping, error) {
	maps, err := Parse(spec())
	if err != nil || len(maps) == 0 {
		return nil, err
	}
	if err := checkUsed(maps, used); err != nil {
		return nil, err
	}
	pairs := make([]string, len(maps))
	for i, m := range maps {
		pairs[i] = fmt.Sprintf("%s=%d", m.Name, m.Code)
	}
	exp.AddExperimentInfo("button_ttl map: " + strings.Join(pairs, " "))
	return maps, nil
}

// Press is one button press recorded by a Session, for the program's data
// file. The times are on the SDL clock, the clock of the flip timestamps and
// of SDL's key events.
type Press struct {
	Key      string // the key name as given in -button-ttl
	Code     byte   // its code
	Sent     bool   // the code was written (there is a -ttl device)
	EventSDL uint64 // the kernel's time of the press; 0 if it cannot be placed on the SDL clock
	WriteSDL uint64 // just before the code was written
}

// Session is the button triggers of one run, from StartSession.
type Session struct {
	once    sync.Once
	stop    func() []Press // nil: no triggers
	presses []Press
}

// Stop stops the triggers, writes the presses to the -info.txt and returns
// them in the order of the presses. Only the first call does anything; the
// later ones return the same presses. A nil or empty Session returns nil.
func (s *Session) Stop() []Press {
	if s == nil {
		return nil
	}
	s.once.Do(func() {
		if s.stop != nil {
			s.presses = s.stop()
		}
	})
	return s.presses
}

// Start is StartSession for a program that only needs the triggers: it
// returns the session's Stop. Defer it after exp.End, so that it runs first.
func Start(exp *control.Experiment, used map[int]string) (stop func(), err error) {
	s, err := StartSession(exp, used)
	return func() { s.Stop() }, err
}

// KeyTime is an SDL key-down that Match places among the recorded presses:
// its timestamp (SDL clock) and the name of the key, as the program's
// response-key flag gives it.
type KeyTime struct {
	T   uint64
	Key string
}

// matchSlackNS is how far after an SDL key-down its kernel event may be
// placed: none should be, but the two clocks are read at different moments.
const matchSlackNS = uint64(time.Millisecond)

// Match finds, for each SDL key-down of keys (in time order), the recorded
// press it comes from: the index in presses, or -1. SDL sees a press after
// the kernel does, so a candidate is an unused press placed (by EventSDL, else
// WriteSDL) within maxLead before the key-down. The earliest candidate of the
// same key name wins, else the earliest candidate: the names can differ when
// the keyboard layout is not US (see README.md), and the presses come in the
// same order through both paths. A key typed on another keyboard than
// -button-device has no recorded press and gets -1.
func Match(presses []Press, keys []KeyTime, maxLead time.Duration) []int {
	used := make([]bool, len(presses))
	out := make([]int, len(keys))
	for i, k := range keys {
		out[i] = -1
		same, first := -1, -1
		for j, p := range presses {
			t := p.EventSDL
			if t == 0 {
				t = p.WriteSDL
			}
			if used[j] || t > k.T+matchSlackNS || t+uint64(maxLead) < k.T {
				continue
			}
			if first < 0 {
				first = j
			}
			if same < 0 && strings.EqualFold(strings.TrimSpace(p.Key), strings.TrimSpace(k.Key)) {
				same = j
			}
		}
		if same < 0 {
			same = first
		}
		if same >= 0 {
			used[same] = true
			out[i] = same
		}
	}
	return out
}

// press is one recorded button press. eventNS and writeNS are on the
// monotonic clock (CLOCK_MONOTONIC, the clock the kernel stamps the events
// with); writeSDL is on the SDL clock, the clock of the flip timestamps.
type press struct {
	m        Mapping
	eventNS  uint64 // the kernel's time of the event
	writeNS  uint64 // just before the code was written
	writeSDL uint64 // the same moment on the SDL clock
	sent     bool   // a code was written
}

// recorder turns key events into codes and keeps the presses. Only the
// reading goroutine calls handle; report is called once it has stopped.
type recorder struct {
	codes   map[uint16]Mapping
	fire    func(byte) uint64 // exp.Marker.Fire: the SDL-clock write time, 0 if nothing was written
	now     func() uint64     // the monotonic clock
	sdlNow  func() uint64     // the SDL clock, when fire wrote nothing
	onPress func(press)       // called with each press as it is recorded; nil: none

	presses []press
}

func newRecorder(maps []Mapping, fire func(byte) uint64, now, sdlNow func() uint64) *recorder {
	r := &recorder{codes: map[uint16]Mapping{}, fire: fire, now: now, sdlNow: sdlNow}
	for _, m := range maps {
		r.codes[m.EvCode] = m
		if m.KPCode != 0 {
			r.codes[m.KPCode] = m // a box may send the keypad digit
		}
	}
	return r
}

// Linux input events (linux/input.h).
const (
	evKey      = 0x01 // EV_KEY
	valuePress = 1    // 0: release, 2: autorepeat
	// struct input_event: a struct timeval (two longs), __u16 type, __u16
	// code, __s32 value. A long is the size of an int on Linux.
	eventSize = 2*strconv.IntSize/8 + 8
)

// handle writes the code of a mapped key press. Releases and autorepeats are
// ignored.
func (r *recorder) handle(typ, code uint16, value int32, eventNS uint64) {
	if typ != evKey || value != valuePress {
		return
	}
	m, ok := r.codes[code]
	if !ok {
		return
	}
	writeNS := r.now()
	writeSDL := r.fire(m.Code)
	sent := writeSDL != 0
	if !sent {
		writeSDL = r.sdlNow()
	}
	p := press{m: m, eventNS: eventNS, writeNS: writeNS, writeSDL: writeSDL, sent: sent}
	r.presses = append(r.presses, p)
	if r.onPress != nil {
		r.onPress(p)
	}
}

// logPress writes p to the experiment's event log (control.Experiment.LogEvent)
// as it happens, so that the press survives a crash, which loses the -info.txt
// lines report writes at the end: a "button_ttl" row at the kernel's time of
// the press on the SDL clock (the write time when that cannot be placed), with
// the code.
func logPress(exp *control.Experiment, p press) {
	t, placed := p.eventSDL(), "kernel event time"
	if t == 0 {
		t, placed = p.writeSDL, "write time (the event time is not comparable)"
	}
	exp.LogEvent("button_ttl", t, int(p.m.Code), fmt.Sprintf("key=%s sent=%t write_ns=%d t_ns=%s",
		p.m.Name, p.sent, p.writeSDL, placed))
}

// decodeEvent reads one struct input_event, in the machine's byte order.
func decodeEvent(b []byte) (typ, code uint16, value int32, eventNS uint64) {
	var sec, usec int64
	n := eventSize - 8
	if n == 16 {
		sec = int64(binary.NativeEndian.Uint64(b[0:]))
		usec = int64(binary.NativeEndian.Uint64(b[8:]))
	} else {
		sec = int64(int32(binary.NativeEndian.Uint32(b[0:])))
		usec = int64(int32(binary.NativeEndian.Uint32(b[4:])))
	}
	typ = binary.NativeEndian.Uint16(b[n:])
	code = binary.NativeEndian.Uint16(b[n+2:])
	value = int32(binary.NativeEndian.Uint32(b[n+4:]))
	return typ, code, value, uint64(sec)*1e9 + uint64(usec)*1e3
}

// readLoop handles the events read from r until a read fails, and returns
// that error (io.EOF or os.ErrClosed when stopped normally).
func (rec *recorder) readLoop(r io.Reader) error {
	buf := make([]byte, 64*eventSize)
	have := 0
	for {
		n, err := r.Read(buf[have:])
		have += n
		off := 0
		for ; have-off >= eventSize; off += eventSize {
			rec.handle(decodeEvent(buf[off : off+eventSize]))
		}
		have = copy(buf, buf[off:have]) // a partial event, kept for the next read
		if err != nil {
			return err
		}
	}
}

// eventSDL is the kernel's time of the press moved to the SDL clock, 0 when
// the event's time is after the write (not comparable).
func (p press) eventSDL() uint64 {
	if p.writeNS < p.eventNS {
		return 0
	}
	d := p.writeNS - p.eventNS
	if p.writeSDL < d {
		return 0
	}
	return p.writeSDL - d
}

// Presses returns the recorded presses for the program.
func (r *recorder) Presses() []Press {
	out := make([]Press, len(r.presses))
	for i, p := range r.presses {
		out[i] = Press{Key: p.m.Name, Code: p.m.Code, Sent: p.sent, EventSDL: p.eventSDL(), WriteSDL: p.writeSDL}
	}
	return out
}

// report returns the -info.txt lines: one per press, then a summary.
func (r *recorder) report() []string {
	var lines []string
	var lags []float64
	for _, p := range r.presses {
		lag := "n/a" // the event's time is after the write: not comparable
		eventMS := "n/a"
		if p.writeNS >= p.eventNS {
			l := float64(p.writeNS-p.eventNS) / 1e6
			lags = append(lags, l)
			lag = fmt.Sprintf("%.3f", l)
			if e := p.eventSDL(); e != 0 {
				eventMS = fmt.Sprintf("%.3f", float64(e)/1e6)
			}
		}
		lines = append(lines, fmt.Sprintf("button_ttl press: key=%s code=%d sent=%t event_ms=%s write_ms=%.3f lag_ms=%s",
			p.m.Name, p.m.Code, p.sent, eventMS, float64(p.writeSDL)/1e6, lag))
	}
	lines = append(lines, "button_ttl stats: "+lagStats(len(r.presses), lags))
	return lines
}

// lagStats summarises the lags in ms.
func lagStats(n int, lags []float64) string {
	s := fmt.Sprintf("presses=%d", n)
	if len(lags) == 0 {
		return s
	}
	sorted := slices.Clone(lags)
	slices.Sort(sorted)
	med := sorted[len(sorted)/2]
	if len(sorted)%2 == 0 {
		med = (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
	}
	return fmt.Sprintf("%s lag_ms (write - kernel event time, n=%d): min=%.3f median=%.3f max=%.3f",
		s, len(sorted), sorted[0], med, sorted[len(sorted)-1])
}

// errNotLinux is returned by Start outside Linux when -button-ttl is set.
var errNotLinux = errors.New("-" + FlagName + " needs Linux: it reads the response box's input device (evdev)")
