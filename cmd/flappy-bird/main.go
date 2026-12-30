// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

//go:build !js

// Command flappy-bird is the game Flappy Bird, with the flags, triggers and
// data files of the MEG programs of the Digital Brain Project (DBP_MEG): each
// press makes the bird flap, and the player steers it through the gaps between
// pipes.
//
// Without -duration, it is played until ESC. With -duration, the run lasts a
// fixed time, whatever the number of games.
//
// Starts of games, points and crashes are marked by the photodiode square and
// a TTL code. Every press sends a trigger: through -button-ttl
// (internal/buttonttl), the code of the key as soon as the kernel delivers the
// press; or, without -button-ttl, the code -ttl-press-code written by the
// program when it reads the press. A sync code is written at the start and at
// the end of the run, for a clock-drift check.
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/chrplr/goxpyriment/control"

	"github.com/chrplr/flappy-bird-go/internal/buttonttl"
	"github.com/chrplr/flappy-bird-go/internal/controls"
	"github.com/chrplr/flappy-bird-go/internal/gosignal"
	"github.com/chrplr/flappy-bird-go/internal/origin"
	"github.com/chrplr/flappy-bird-go/internal/rigflag"
)

const (
	expName = "flappy-bird"

	markerFrames = 3
	markerTTLMs  = 5

	// After ESC in free play, the result screen closes by itself: the quit
	// request stays set, so a later one would not be seen.
	escResultsTime = 10 * time.Second
)

func main() {
	// Registered before NewExperimentFromFlags, which calls flag.Parse().
	var (
		flagDuration = flag.Float64("duration", 0, "Run duration in seconds; 0: play until ESC")
		flagGap      = flag.Float64("gap", defaultGap, fmt.Sprintf("Height of the gap between pipes (%g-%g), in pixels of the pictures, once the easy start is over", minGap, maxGap))
		flagSpeed    = flag.Float64("speed", defaultSpeed, fmt.Sprintf("Scrolling speed (%g-%g), in pixels of the pictures per second", minSpeed, maxSpeed))
		flagEasy     = flag.Bool("easy-start", true, fmt.Sprintf("Start each game with gaps %g pixels higher (up to %g) and pipes %g pixels further apart, less so with each pipe until number %d; =false: the same difficulty throughout", easyGap, maxGap, easySpacing, easyPipes+1))
		flagScale    = flag.Float64("scale", 0, "Screen pixels per pixel of the pictures; 0: the largest multiple of 0.5 that fits the screen")
		flagSeed     = flag.Uint64("seed", 1, "Random seed of the pipes and colours, combined with the subject ID")
		flagMute     = flag.Bool("mute", false, "No sounds")
		flagAuto     = flag.Bool("autostart", false, "Skip the go, instruction and result screens (for test runs)")
		flagBot      = flag.Bool("autoplay", false, fmt.Sprintf("The program plays by itself, and lets the bird fall after %d points (for test runs)", autoplayPoints))

		flagTTLPoint = flag.Int("ttl-point-code", 1, "TTL code (1-255) of a point; 0 disables")
		flagTTLCrash = flag.Int("ttl-crash-code", 2, "TTL code (1-255) of a crash; 0 disables")
		flagTTLSync  = flag.Int("ttl-sync-code", 4, "TTL code (1-255) written at the start and at the end of the run, for clock-drift checks; 0 disables")
		flagTTLGame  = flag.Int("ttl-game-code", 8, "TTL code (1-255) of the start of a game; 0 disables")
		flagTTLPress = flag.Int("ttl-press-code", 32, "TTL code (1-255) written by the program at each press when -button-ttl is empty; 0 disables")
	)
	controls.Flags(`{"controls": {"space": 0, "up": 0}}`, "0: flap")
	control.MarkerFlags(control.MarkerConfig{
		Photodiode:  true,
		Frames:      markerFrames,
		TTLDuration: markerTTLMs * time.Millisecond,
	})
	// Defaults of the flags for this PC: site.toml, with the rig file of -rig
	// merged into it (internal/rigflag); the command line overrides them.
	control.SetDefaultConfigFile(rigflag.ConfigFile())
	buttonttl.Flags()
	gosignal.Flags()
	exp := control.NewExperimentFromFlags(expName, control.Gray, control.Black, 24)
	defer exp.End()
	// Exit 3 (control.ExitStopped) when the run is stopped before exp.Done().
	exp.ReportStopped = true
	rigflag.Record(exp)

	switch {
	case !(*flagDuration >= 0 && *flagDuration <= 24*3600): // NaN too
		log.Fatalf("-duration=%g out of range (0-86400)", *flagDuration)
	case !(*flagGap >= minGap && *flagGap <= maxGap):
		log.Fatalf("-gap=%g out of range (%g-%g)", *flagGap, minGap, maxGap)
	case !(*flagSpeed >= minSpeed && *flagSpeed <= maxSpeed):
		log.Fatalf("-speed=%g out of range (%g-%g)", *flagSpeed, minSpeed, maxSpeed)
	case !(*flagScale >= 0 && *flagScale <= 100):
		log.Fatalf("-scale=%g out of range (0-100)", *flagScale)
	}

	// Who sends the press triggers: buttonttl when -button-ttl maps keys,
	// otherwise the program itself (pressCode != 0).
	pressCode := 0
	pressPath := "button-ttl (code of the key, written when the kernel delivers the press)"
	switch {
	case buttonttl.Enabled():
	case !exp.Marker.TTLEnabled():
		pressPath = "none (no -ttl device): presses are only in the data file"
		// The code is still noted in the event log.
		pressCode = *flagTTLPress
	case *flagTTLPress == 0:
		pressPath = "none (-button-ttl empty, -ttl-press-code 0): presses are only in the data file"
	default:
		pressCode = *flagTTLPress
		pressPath = fmt.Sprintf("program (code %d, written when the frame loop reads the press, up to one frame late)", pressCode)
	}
	used, err := checkCodes([]ttlCode{
		{"-ttl-point-code", *flagTTLPoint}, {"-ttl-crash-code", *flagTTLCrash},
		{"-ttl-sync-code", *flagTTLSync}, {"-ttl-game-code", *flagTTLGame},
		{"-ttl-press-code", pressCode},
	})
	if err != nil {
		log.Fatal(err)
	}
	if gerr := gosignal.Claim(used); gerr != nil {
		log.Fatal(gerr)
	}
	buttons, err := buttonttl.StartSession(exp, used)
	if err != nil {
		log.Fatal(err)
	}
	defer buttons.Stop() // a backstop: recorder.flush stops it first
	rc, err := controls.Load(1)
	if err != nil {
		log.Fatalf("-controls: %v", err)
	}
	defer rc.Close()

	if herr := exp.HideCursor(); herr != nil {
		log.Printf("Warning: could not hide cursor: %v", herr)
	}

	runErr := exp.Run(func() error {
		refresh := float64(exp.Screen.RefreshRate())
		if refresh <= 0 {
			refresh = 60
			log.Print("Warning: refresh rate unknown, assuming 60 Hz")
		}
		totalFrames := 0 // no limit
		if *flagDuration > 0 {
			totalFrames = max(1, int(math.Round(*flagDuration*refresh)))
		}

		// ── Pictures and sounds ─────────────────────────────────────────────
		scale := *flagScale
		if scale == 0 {
			scale = fitScale(exp.Screen.Width, exp.Screen.Height)
		}
		v, verr := newView(exp.Screen, scale)
		if verr != nil {
			return verr
		}
		defer v.unload()
		if exp.Screen.MarkerOverlaps(v.field, 0) {
			log.Print("Warning: the photodiode square covers part of the game; see -scale, -photodiode-size and -photodiode-corner")
		}
		sound := "on"
		var snd *sounds
		switch {
		case *flagMute:
			sound = "off (-mute)"
		case exp.AudioDevice == 0:
			sound = "off (no audio device)"
			log.Print("Warning: no audio device, the game is silent")
		default:
			var serr error
			if snd, serr = loadSounds(exp); serr != nil {
				sound = "off (" + serr.Error() + ")"
				log.Printf("Warning: the game is silent: %v", serr)
			}
		}
		defer snd.unload()

		// ── Data file header ────────────────────────────────────────────────
		note := func(format string, args ...any) { exp.Data.WriteComment("m " + fmt.Sprintf(format, args...)) }
		exp.Data.WriteComment("--FLAPPY BIRD")
		note("task: press to make the bird flap, and steer it through the gaps between the pipes")
		if totalFrames > 0 {
			note("duration_s: %g (%d frames)", *flagDuration, totalFrames)
		} else {
			note("duration_s: free play, until ESC")
		}
		if *flagBot {
			note("player: autoplay")
		} else {
			note("player: participant")
		}
		note("seed: %d", *flagSeed)
		note("refresh_hz: %.4f  frame_ms: %.4f", refresh, 1000/refresh)
		note("world_px: %g x %g  scale: %g  playfield_sdl: x %.0f y %.0f w %.0f h %.0f",
			worldW, worldH, scale, v.field.X, v.field.Y, v.field.W, v.field.H)
		note("gap_px: %g  speed_px_s: %g  pipe_spacing_px: %g", *flagGap, *flagSpeed, pipeSpacing)
		if *flagEasy {
			note("easy_start: on  extra_gap_px: %g  extra_spacing_px: %g  pipes: %d  max_gap_px: %g", easyGap, easySpacing, easyPipes, maxGap)
		} else {
			note("easy_start: off")
		}
		note("gravity_px_s2: %g  flap_px_s: %g  max_fall_px_s: %g  lockout_s: %g", gravity, flapV, maxFall, lockoutSec)
		note("sound: %s", sound)
		note("press_triggers: %s", pressPath)
		if exp.Marker.TTLEnabled() {
			note("ttl_codes: point %d  crash %d  sync %d  game %d", *flagTTLPoint, *flagTTLCrash, *flagTTLSync, *flagTTLGame)
		}
		rc.Record(exp)
		exp.AddDataVariableNames(columns)
		log.Printf("press triggers: %s", pressPath)

		// ── Start ───────────────────────────────────────────────────────────
		if !*flagAuto {
			if ierr := gosignal.Wait(exp); ierr != nil {
				return ierr
			}
			msg := "Press " + rc.Label(0) + " to flap the wings of the bird.\n\n" +
				"Fly through the gaps between the pipes:\neach one gives a point.\n" +
				"The game is over when the bird hits a pipe or the ground.\n" +
				"Press again to play another game."
			if totalFrames == 0 {
				msg += "\n\nPress ESC to stop playing."
			}
			if ierr := rc.ShowInstructions(exp, msg); ierr != nil {
				return ierr
			}
			if ierr := rc.CheckButtons(exp, controls.Row("FLAP")); ierr != nil {
				return ierr
			}
		}
		rc.Clear(exp) // the press that ended the instructions must not start a game

		r := &runner{
			exp:  exp,
			rc:   rc,
			view: v,
			snd:  snd,
			game: NewGame(*flagGap, *flagSpeed, *flagEasy, rand.New(rand.NewPCG(*flagSeed, exp.Subject.Seed()))),
			bot:  *flagBot,
			codes: map[EventKind]byte{
				EvGameStart: byte(*flagTTLGame), EvPoint: byte(*flagTTLPoint), EvCrash: byte(*flagTTLCrash),
			},
			pressCode: byte(pressCode),
			dt:        1 / refresh,
			rec:       recorder{exp: exp, buttons: buttons, t0NS: control.TicksNS()},
		}
		if exp.Marker.TTLEnabled() && pressCode != 0 && !r.canSeparate() {
			log.Print("Warning: a frame is too short for two TTL pulses: a press may cut the code of a point or a crash short; see -ttl-ms and -button-ttl")
		}
		// The rows are kept until the run ends, on any path (ESC and errors
		// included), and then written in onset order.
		defer r.rec.flush()
		origin.Record(exp, r.rec.t0NS)
		syncCode := byte(*flagTTLSync)
		startNS := exp.Marker.Fire(syncCode)
		if startNS != 0 {
			r.rec.add(row{event: "sync_start", tsNS: startNS, code: syncCode, frame: -1})
		}

		rerr := r.run(totalFrames)
		r.waitPulse()
		// Sent even when the run was aborted (ESC).
		if endNS := exp.Marker.Fire(syncCode); startNS != 0 && endNS != 0 {
			r.rec.add(row{event: "sync_end", tsNS: endNS, code: syncCode, game: r.game.Number, frame: -1, score: r.game.Score})
			note("sync_start_ns: %d  sync_end_ns: %d  (SDL clock)", startNS, endNS)
			note("sync_interval_ms: %.3f", float64(endNS-startNS)/1e6)
		}
		summary := r.summary()
		for _, line := range summary {
			note("%s", line)
			log.Print(line)
		}
		escaped := control.IsEndLoop(rerr)
		// Only the ESC key ends free play. A run stopped by closing the window or
		// by a signal is not complete, nor is a timed run stopped by ESC.
		if rerr != nil && !(escaped && r.escKey && totalFrames == 0) {
			return rerr
		}
		exp.Done() // the run is complete: ESC from here on still exits 0

		if berr := exp.Screen.ClearAndUpdate(); berr != nil {
			return berr
		}
		if *flagAuto {
			return control.EndLoop
		}
		if serr := r.showResults(escaped); serr != nil {
			return serr
		}
		return control.EndLoop // nil would run the session again
	})
	if runErr != nil && !control.IsEndLoop(runErr) {
		// exp.Fatal, not log.Fatalf: it saves the data file and the -info.txt
		// (End) before exiting; log.Fatalf skips the deferred End and loses both.
		exp.Fatal("%s: %v", expName, runErr)
	}
}

// ── the frame loop ─────────────────────────────────────────────────────────

type runner struct {
	exp  *control.Experiment
	rc   *controls.Map
	view *view
	snd  *sounds // nil: silent
	game *Game
	bot  bool

	codes     map[EventKind]byte // the events marked at their flip
	pressCode byte               // written at each press by the program; 0: buttonttl does it, or nothing
	dt        float64

	rec      recorder
	markedNS uint64 // the last flip that wrote a TTL code, 0 once its pulse is over
	quit     bool
	escKey   bool // quit by the ESC key, not by the window or a signal

	// The intervals between flips.
	frames, late int
	longestNS    uint64
}

// press is a press read in a frame.
type press struct {
	key  string
	ts   uint64
	code byte // the code the program wrote, 0 if none
}

// run plays for totalFrames frames, or until ESC if it is 0. ESC returns
// control.EndLoop.
//
// The game advances by the nominal frame duration at each flip: should a frame
// be late, the game waits rather than jumps.
func (r *runner) run(totalFrames int) error {
	g := r.game
	drawn := State(-1)
	var lastFlip uint64
	for frame := 0; totalFrames == 0 || frame < totalFrames; frame++ {
		presses := r.poll()
		if r.quit {
			for _, p := range presses { // read with the ESC: their codes are written
				r.rec.add(row{event: eventPress, tsNS: p.ts, code: p.code, game: g.Number, frame: -1,
					score: g.Score, key: p.key, outcome: pressIgnored})
			}
			return control.EndLoop
		}
		if r.bot {
			presses = nil
			if autoplay(g) {
				presses = []press{{key: "autoplay", ts: control.TicksNS()}}
			}
		}
		outcome := g.PressOutcome()
		events := g.Step(r.dt, len(presses) > 0)
		for i, p := range presses {
			o := outcome
			if i > 0 {
				o = pressIgnored // a frame has one flap
			}
			r.rec.add(row{event: eventPress, tsNS: p.ts, code: p.code, game: g.Number, frame: frame,
				score: g.Score, birdY: g.BirdCentre(), key: p.key, outcome: o})
		}

		if err := r.view.draw(g); err != nil {
			return err
		}
		if g.State != drawn {
			r.exp.LabelNextFlip(stateNames[g.State])
			drawn = g.State
		}
		for _, e := range events {
			if code, marked := r.codes[e.Kind]; marked {
				r.exp.Marker.Arm(code)
			}
		}
		r.snd.frame(len(presses) > 0 && (outcome == pressFlap || outcome == pressStart), events)
		ts, err := r.exp.Screen.FlipTS()
		if err != nil {
			return err
		}
		for _, e := range events {
			w := row{event: string(e.Kind), tsNS: ts, game: g.Number, frame: frame, score: g.Score,
				birdY: g.BirdCentre(), gapY: e.GapY, gap: e.Gap, outcome: e.Hit}
			if r.exp.Marker.TTLEnabled() {
				if w.code = r.codes[e.Kind]; w.code != 0 {
					r.markedNS = ts
				}
			}
			r.rec.add(w)
		}

		if lastFlip != 0 {
			d := ts - lastFlip
			r.longestNS = max(r.longestNS, d)
			if float64(d) > 1.5e9*r.dt {
				r.late++
			}
		}
		lastFlip = ts
		r.frames++
	}
	return nil
}

var stateNames = map[State]string{Ready: "ready", Playing: "playing", Falling: "falling", GameOver: "game_over"}

// pulseMargin is added to the duration of a TTL pulse for the time that its
// clearing may be late.
const pulseMargin = 1500 * time.Microsecond

// waitPulse waits until the code written at the last flip, if any, has left the
// TTL lines: a code written before that would replace it after a few
// microseconds, too short for the recording to see. It does not wait when a
// frame is too short for two pulses, since the next flip may write a code too.
func (r *runner) waitPulse() {
	pulse := r.exp.Marker.TTLDuration() + pulseMargin
	if r.markedNS == 0 || !r.canSeparate() {
		return
	}
	if left := int64(r.markedNS) + int64(pulse) - int64(control.TicksNS()); left > 0 {
		time.Sleep(time.Duration(left))
	}
	r.markedNS = 0
}

// canSeparate reports whether a frame has room for the pulse of a flip and that
// of a press.
func (r *runner) canSeparate() bool {
	pulse := r.exp.Marker.TTLDuration() + pulseMargin
	return 2*pulse.Seconds() <= r.dt
}

// poll reads every event waiting in the queue, and returns the presses of the
// controls of -controls. PollEvents stops after each key event, so it is
// called until it has nothing left to give.
func (r *runner) poll() []press {
	var presses []press
	for more := true; more; {
		more = false
		st := r.exp.PollEvents(func(e control.Event) bool {
			more = true
			if e.Type == control.EVENT_KEY_DOWN && e.KeyboardEvent().Key == control.K_ESCAPE {
				r.escKey = true
			}
			p, ok := r.rc.Match(&e)
			if !ok {
				return false
			}
			w := press{key: p.Control, ts: p.TimeNS}
			if !r.bot {
				r.waitPulse()
				if r.exp.Marker.Fire(r.pressCode) != 0 {
					w.code = r.pressCode
				}
			}
			presses = append(presses, w)
			return false
		})
		if st.QuitRequested {
			r.quit = true
			return presses
		}
	}
	return presses
}

// summary returns the counts of the end of the run, one line each.
func (r *runner) summary() []string {
	best, total := 0, 0
	for _, s := range r.game.Scores {
		best = max(best, s)
		total += s
	}
	mean := "n/a"
	if n := len(r.game.Scores); n > 0 {
		mean = fmt.Sprintf("%.2f", float64(total)/float64(n))
	}
	lines := []string{fmt.Sprintf("games_over: %d  best_score: %d  mean_score: %s", len(r.game.Scores), best, mean)}
	if r.game.State == Playing {
		lines = append(lines, fmt.Sprintf("unfinished_game_score: %d", r.game.Score))
	}
	return append(lines, fmt.Sprintf("frames: %d  late_frames: %d (interval over 1.5 frames)  longest_interval_ms: %.2f",
		r.frames, r.late, float64(r.longestNS)/1e6))
}

// showResults displays the scores until SPACE; after ESC (escaped), for
// escResultsTime at most.
func (r *runner) showResults(escaped bool) error {
	scores := r.game.Scores
	if r.game.State == Playing { // the game that the end of the run cut short
		scores = append(scores[:len(scores):len(scores)], r.game.Score)
	}
	best, total := 0, 0
	for _, s := range scores {
		best = max(best, s)
		total += s
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Games played:   %d\n", len(scores))
	if len(scores) > 0 {
		fmt.Fprintf(&b, "Best score:   %d\nMean score:   %.1f\n", best, float64(total)/float64(len(scores)))
	}
	b.WriteString("\nThank you!\n\nPress SPACE to close")
	tb := r.exp.FittedTextBox(b.String())
	defer tb.Unload()
	// Not exp.Show, which draws nothing once ESC has been pressed.
	if err := tb.Present(r.exp.Screen, true, true); err != nil {
		return err
	}
	if !escaped {
		// The run may end in the middle of a game: the flaps that the player
		// still makes must not close the screen.
		time.Sleep(time.Second)
		r.rc.Clear(r.exp)
		return r.exp.Keyboard.WaitKey(control.K_SPACE)
	}
	// WaitKey would return at once: the quit request of the first ESC stays set.
	for end := time.Now().Add(escResultsTime); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		closed := false
		r.exp.PollEvents(func(e control.Event) bool {
			switch e.Type {
			case control.EVENT_QUIT:
				closed = true
			case control.EVENT_KEY_DOWN:
				k := e.KeyboardEvent()
				closed = closed || !k.Repeat && (k.Key == control.K_SPACE || k.Key == control.K_ESCAPE)
			}
			return false
		})
		if closed {
			break
		}
	}
	return control.EndLoop
}
