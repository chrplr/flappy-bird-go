// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package main

import (
	"embed"
	"fmt"
	"math"
	"strconv"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/chrplr/goxpyriment/apparatus"
	"github.com/chrplr/goxpyriment/control"
	"github.com/chrplr/goxpyriment/stimuli"
)

//go:embed assets/sprites/*.png assets/audio/*.wav assets/LICENSE
var assets embed.FS

var birdColors = []string{"yellow", "blue", "red"}

// The wing beat: the pictures of the bird, each shown for wingSec.
var wingCycle = []string{"up", "mid", "down", "mid"}

const (
	wingSec = 0.1

	scoreY = 50.0  // top of the score
	overY  = 120.0 // top of "Game Over"
	msgY   = 61.0  // top of the "Get Ready" picture
)

// view draws the game in the playfield, a rectangle in the middle of the
// screen where a pixel of the pictures covers scale pixels.
type view struct {
	screen *apparatus.Screen
	scale  float32
	field  sdl.FRect // in SDL's top-left coordinates
	sheets map[string]*stimuli.SpriteSheet
}

// fitScale is the largest multiple of 0.5 at which the world fits a w×h
// screen, or, on a screen smaller than the world, the exact fit.
func fitScale(w, h int) float64 {
	fit := min(float64(w)/worldW, float64(h)/worldH)
	if fit < 1 {
		return fit
	}
	return math.Floor(fit*2) / 2
}

// newView loads every picture into the GPU, so that none is loaded in the
// frame loop.
func newView(screen *apparatus.Screen, scale float64) (*view, error) {
	v := &view{screen: screen, scale: float32(scale), sheets: map[string]*stimuli.SpriteSheet{}}
	v.field = *screen.CenteredRect(control.Origin(), worldW*v.scale, worldH*v.scale)
	v.field.X = float32(math.Round(float64(v.field.X)))
	v.field.Y = float32(math.Round(float64(v.field.Y)))
	entries, err := assets.ReadDir("assets/sprites")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		data, err := assets.ReadFile("assets/sprites/" + e.Name())
		if err != nil {
			return nil, err
		}
		s := stimuli.NewSpriteSheetFromMemory(data)
		if _, _, err := s.Size(screen); err != nil {
			v.unload()
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		v.sheets[e.Name()] = s
	}
	return v, nil
}

func (v *view) unload() {
	for _, s := range v.sheets {
		_ = s.Unload()
	}
}

// put draws a picture with its top left corner at (x, y) of the world, turned
// by angle degrees clockwise about its centre.
func (v *view) put(name string, x, y, angle float64, flip sdl.FlipMode) error {
	s, ok := v.sheets[name+".png"]
	if !ok {
		return fmt.Errorf("no picture %s.png", name)
	}
	dst := sdl.FRect{
		X: v.field.X + float32(x)*v.scale, Y: v.field.Y + float32(y)*v.scale,
		W: s.Width * v.scale, H: s.Height * v.scale,
	}
	if angle == 0 && flip == sdl.FLIP_NONE {
		return v.screen.Renderer.RenderTexture(s.Texture, nil, &dst)
	}
	return v.screen.Renderer.RenderTextureRotated(s.Texture, nil, &dst, angle, nil, flip)
}

func (v *view) width(name string) float64 { return float64(v.sheets[name+".png"].Width) }

// tilt is the angle of a bird of vertical speed vy: 20° up after a flap, 60°
// down at full speed.
func tilt(vy float64) float64 {
	if vy < 0 {
		return -20 * vy / flapV
	}
	return 60 * vy / maxFall
}

// draw draws a frame of the game, without presenting it.
func (v *view) draw(g *Game) (err error) {
	if err := v.screen.Clear(); err != nil {
		return err
	}
	// Nothing outside the playfield: pipes and ground enter and leave at its
	// edges.
	r := v.screen.Renderer
	clip := sdl.Rect{
		X: int32(v.field.X), Y: int32(v.field.Y),
		W: int32(math.Round(float64(v.field.W))), H: int32(math.Round(float64(v.field.H))),
	}
	if err := r.SetClipRect(&clip); err != nil {
		return err
	}
	defer func() {
		if cerr := r.SetClipRect(nil); err == nil {
			err = cerr
		}
	}()

	background := "background-day"
	if g.Look.Night {
		background = "background-night"
	}
	if err := v.put(background, 0, 0, 0, sdl.FLIP_NONE); err != nil {
		return err
	}

	pipe := "pipe-green"
	if g.Look.Red {
		pipe = "pipe-red"
	}
	pipeH := float64(v.sheets[pipe+".png"].Height)
	for _, p := range g.Pipes {
		if err := v.put(pipe, p.X, p.GapTop-pipeH, 0, sdl.FLIP_VERTICAL); err != nil {
			return err
		}
		if err := v.put(pipe, p.X, p.GapTop+p.Gap, 0, sdl.FLIP_NONE); err != nil {
			return err
		}
	}

	// The ground is wider than the world, by a whole number of its stripes.
	if err := v.put("base", -math.Mod(g.Scroll, v.width("base")-worldW), groundY, 0, sdl.FLIP_NONE); err != nil {
		return err
	}

	if g.State == Ready {
		if err := v.put("message", (worldW-v.width("message"))/2, msgY, 0, sdl.FLIP_NONE); err != nil {
			return err
		}
	}

	y, angle, wing := g.Y, 0.0, "mid"
	switch g.State {
	case Ready:
		y += 6 * math.Sin(2*math.Pi*g.Clock)
	default:
		angle = tilt(g.V)
	}
	if g.State == Ready || g.State == Playing {
		wing = wingCycle[int(g.Clock/wingSec)%len(wingCycle)]
	}
	if err := v.put(birdColors[g.Look.Bird]+"bird-"+wing+"flap", birdX, y, angle, sdl.FLIP_NONE); err != nil {
		return err
	}

	if g.State != Ready {
		if err := v.score(g.Score); err != nil {
			return err
		}
	}
	if g.State == GameOver {
		return v.put("gameover", (worldW-v.width("gameover"))/2, overY, 0, sdl.FLIP_NONE)
	}
	return nil
}

// score draws the score, centred at the top of the playfield.
func (v *view) score(n int) error {
	digits := strconv.Itoa(n)
	total := 0.0
	for _, d := range digits {
		total += v.width(string(d))
	}
	x := (worldW - total) / 2
	for _, d := range digits {
		if err := v.put(string(d), x, scoreY, 0, sdl.FLIP_NONE); err != nil {
			return err
		}
		x += v.width(string(d))
	}
	return nil
}
