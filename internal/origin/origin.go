// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package origin records the time origin of a program's data file: the SDL
// time (control.TicksNS) from which its *_ms columns are counted.
//
// The programs write their onsets and response times in ms since t0, a
// TicksNS reading taken at the start of the run. Everything else is absolute
// SDL time: the go key (m go_signal_ns), the button presses of -button-ttl,
// the sync codes, and every row of the event log that goxpyriment streams to
// <data file>-events.csv. Record writes t0 to both files, so that
// t_ns = t0_ns + 1e6 * onset_ms joins a data-file onset to its flip in the
// event log, and to the presses around it:
//
//	t0NS = control.TicksNS()
//	origin.Record(exp, t0NS)
package origin

import (
	"fmt"

	"github.com/chrplr/goxpyriment/control"
)

// Record writes t0NS, the SDL time from which the program's *_ms columns are
// counted, to the -info.txt ("m t0_ns: ...") and to the event log (a "t0" row).
func Record(exp *control.Experiment, t0NS uint64) {
	if exp == nil {
		return
	}
	if exp.Data != nil {
		exp.Data.WriteComment(fmt.Sprintf("m t0_ns: %d  (SDL clock; the *_ms columns of the data file are counted from it)", t0NS))
	}
	exp.LogEvent("t0", t0NS, -1, "origin of the *_ms columns of the data file")
}
