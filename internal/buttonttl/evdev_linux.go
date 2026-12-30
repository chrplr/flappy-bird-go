// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

//go:build linux

package buttonttl

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/chrplr/goxpyriment/control"
	"golang.org/x/sys/unix"
)

// ioctl requests of linux/input.h: _IOC(dir, 'E', nr, size).
func eviocRead(nr, size uintptr) uintptr { return 2<<30 | size<<16 | 'E'<<8 | nr }

const (
	eviocsClockID = 1<<30 | 4<<16 | 'E'<<8 | 0xa0 // EVIOCSCLOCKID: _IOW('E', 0xa0, int)
	keyMax        = 0x2ff                         // KEY_MAX
)

// StartSession installs the button triggers given by -button-ttl, once the
// experiment is initialised: it opens -button-device and reads it in a
// goroutine, which writes a code at each press of a mapped key. used lists
// the program's own TTL codes (code -> what it marks): a button code among
// them is an error. Session.Stop stops the triggers, writes the presses to
// the -info.txt and returns them. Without Flags, or with an empty
// -button-ttl, the session does nothing.
func StartSession(exp *control.Experiment, used map[int]string) (*Session, error) {
	maps, err := prepare(exp, used)
	if err != nil || len(maps) == 0 {
		return &Session{}, err
	}
	path := ""
	if flagDevice != nil {
		path = strings.TrimSpace(*flagDevice)
	}
	if path == "" {
		return &Session{}, fmt.Errorf("-%s needs -%s, the input device of the response box%s",
			FlagName, DeviceFlagName, candidates())
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return &Session{}, fmt.Errorf("-%s: %v (the user must be in the 'input' group)", DeviceFlagName, err)
		}
		return &Session{}, fmt.Errorf("-%s: %v%s", DeviceFlagName, err, candidates())
	}
	name, err := setupDevice(f, maps)
	if err != nil {
		f.Close()
		return &Session{}, fmt.Errorf("-%s %s: %v", DeviceFlagName, path, err)
	}
	exp.AddExperimentInfo(fmt.Sprintf("button_ttl device: %s %q", path, name))
	if !exp.Marker.TTLEnabled() {
		exp.AddExperimentInfo("button_ttl: no TTL output (-ttl), presses are logged but no code is written")
		log.Printf("-%s: no TTL output (-ttl): button presses are logged, no code is written", FlagName)
	}

	rec := newRecorder(maps, exp.Marker.Fire, monotonicNS, sdl.TicksNS)
	rec.onPress = func(p press) { logPress(exp, p) }
	done := make(chan error, 1)
	go func() { done <- rec.readLoop(f) }()

	return &Session{stop: func() []Press {
		f.Close() // unblocks the read: f is in the poller
		if err := <-done; !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.EOF) {
			exp.AddExperimentInfo("button_ttl: reading the device stopped early: " + err.Error())
			log.Printf("-%s: reading %s stopped early: %v", FlagName, path, err)
		}
		for _, line := range rec.report() {
			exp.AddExperimentInfo(line)
		}
		return rec.Presses()
	}}, nil
}

// setupDevice returns the name of the device, checks that it has every
// mapped key, and has the kernel stamp its events with CLOCK_MONOTONIC. It
// goes through SyscallConn: f.Fd would put f back in blocking mode, and
// Close would then no longer stop a pending Read.
func setupDevice(f *os.File, maps []Mapping) (string, error) {
	rc, err := f.SyscallConn()
	if err != nil {
		return "", err
	}
	var name [256]byte
	var bits [keyMax/8 + 1]byte
	var ioErr error
	err = rc.Control(func(fd uintptr) {
		if _, _, e := unix.Syscall(unix.SYS_IOCTL, fd, eviocRead(0x06, uintptr(len(name))), uintptr(unsafe.Pointer(&name[0]))); e != 0 {
			ioErr = fmt.Errorf("not an input device (EVIOCGNAME: %v)", e)
			return
		}
		if _, _, e := unix.Syscall(unix.SYS_IOCTL, fd, eviocRead(0x20+evKey, uintptr(len(bits))), uintptr(unsafe.Pointer(&bits[0]))); e != 0 {
			ioErr = fmt.Errorf("EVIOCGBIT(EV_KEY): %v", e)
			return
		}
		if err := unix.IoctlSetPointerInt(int(fd), eviocsClockID, unix.CLOCK_MONOTONIC); err != nil {
			ioErr = fmt.Errorf("EVIOCSCLOCKID: %v", err)
		}
	})
	if err == nil {
		err = ioErr
	}
	if err != nil {
		return "", err
	}
	devName := unix.ByteSliceToString(name[:])
	for _, m := range maps {
		if bits[m.EvCode/8]&(1<<(m.EvCode%8)) == 0 {
			return "", fmt.Errorf("%q has no key %s: is it the response box?", devName, m.Name)
		}
	}
	return devName, nil
}

// monotonicNS reads CLOCK_MONOTONIC, the clock of the event times.
func monotonicNS() uint64 {
	var ts unix.Timespec
	_ = unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts)
	return uint64(ts.Nano())
}

// candidates lists the keyboards of /dev/input/by-id, for an error message.
func candidates() string {
	list, _ := filepath.Glob("/dev/input/by-id/*-event-kbd")
	if len(list) == 0 {
		return ""
	}
	return "; keyboards here: " + strings.Join(list, ", ")
}
