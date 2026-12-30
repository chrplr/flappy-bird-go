# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Distributed under the Apache License, Version 2.0.
# SPDX-License-Identifier: Apache-2.0

"""The rules of the game: cmd/flappy-bird/game.go, for one game, from Ready to GameOver.

The two are kept the same by tests/traces.json, games played by the Go code. No picture, no
sound and no clock here: a game is a function of its random numbers, of the frame duration and
of the frames at which the player presses.
"""

from __future__ import annotations

from dataclasses import dataclass
from enum import IntEnum
from typing import Protocol

# The world is that of the pictures, in pixels, the origin at the top left, y downwards.
WORLD_W, WORLD_H = 288, 512
GROUND_Y = 404.0

BIRD_X = 57.0  # left edge
BIRD_W, BIRD_H = 34.0, 24.0
BIRD_INSET = 2.0  # the box tested for collisions is smaller than the picture
BIRD_Y0 = (WORLD_H - BIRD_H) / 2  # top edge, before the game starts

PIPE_W = 52.0
PIPE_SPACING = 144.0  # from one pipe to the next, left edge to left edge
FIRST_PIPE = 112.0  # scrolled from the start of a game to its first pipe

# With an easy start, the first pipe has a gap higher by EASY_GAP and is followed by a space wider
# by EASY_SPACING. Both extras shrink with each pipe, down to none from pipe number EASY_PIPES
# (counted from 0) on.
EASY_GAP, EASY_SPACING, EASY_PIPES = 80.0, 96.0, 30

GRAVITY = 900.0  # px/s²
FLAP_V = -270.0  # px/s
MAX_FALL = 300.0  # px/s

DEFAULT_GAP, MIN_GAP, MAX_GAP = 100.0, 60.0, 200.0  # px
DEFAULT_SPEED, MIN_SPEED, MAX_SPEED = 120.0, 30.0, 400.0  # px/s


class State(IntEnum):
    """A phase of the game."""

    READY = 0  # the bird hovers; a press starts the game
    PLAYING = 1  # until the crash
    FALLING = 2  # the bird has hit a pipe and drops to the ground
    GAME_OVER = 3


@dataclass(frozen=True)
class Event:
    """Something that happened in a frame: ``game_start``, ``pipe``, ``point`` or ``crash``."""

    kind: str
    gap_y: float = 0.0  # pipe, point: the middle of the gap
    gap: float = 0.0  # pipe, point: its height
    hit: str = ""  # crash: "pipe" or "ground"


@dataclass
class Pipe:
    """A pair of pipes, above and below a gap."""

    x: float  # left edge
    gap_top: float
    gap: float  # height of the gap
    passed: bool = False


class RandomSource(Protocol):
    """What the game draws its pipes from, such as a ``numpy.random.Generator``."""

    def random(self) -> float:
        """A number in [0, 1)."""


class Game:
    """The state of one game."""

    def __init__(self, gap: float, speed: float, easy_start: bool,
                 rng: RandomSource) -> None:
        self.gap, self.speed, self.easy_start, self._rng = gap, speed, easy_start, rng
        self.state = State.READY
        self.clock = 0.0  # seconds since the state was entered
        self.since_crash = 0.0
        self.score = 0
        self.y, self.v = BIRD_Y0, 0.0
        self.pipes: list[Pipe] = []
        self.scroll = 0.0  # distance travelled by the ground
        self._next_pipe = FIRST_PIPE
        self._pipe_count = 0

    def _enter(self, state: State) -> None:
        self.state, self.clock = state, 0.0

    def step(self, dt: float, press: bool) -> list[Event]:
        """Advance by a frame of ``dt`` seconds, at the start of which the player pressed or not."""
        events: list[Event] = []
        if press and self.state == State.READY:
            self._enter(State.PLAYING)
            self.v = FLAP_V
            events.append(Event("game_start"))
        elif press and self.state == State.PLAYING:
            self.v = FLAP_V
        self.clock += dt
        self.since_crash += dt

        if self.state == State.READY:
            self.scroll += self.speed * dt
        elif self.state == State.PLAYING:
            events += self._play(dt)
        elif self.state == State.FALLING:
            self._fall(dt)
            if self.y + BIRD_H >= GROUND_Y:
                self._land()
        return events

    def _play(self, dt: float) -> list[Event]:
        self._fall(dt)
        if self.y < -BIRD_H:  # no higher than just out of sight
            self.y, self.v = -BIRD_H, 0.0
        events = self._scroll_pipes(dt)
        hit = self._hit()
        if hit:
            self.since_crash = 0.0
            if hit == "ground":
                self._land()
            else:
                self.v = max(self.v, 0.0)
                self._enter(State.FALLING)
            return [*events, Event("crash", hit=hit)]
        for pipe in self.pipes:
            if not pipe.passed and pipe.x + PIPE_W / 2 <= BIRD_X + BIRD_W / 2:
                pipe.passed = True
                self.score += 1
                events.append(Event("point", gap_y=pipe.gap_top + pipe.gap / 2, gap=pipe.gap))
        return events

    def _land(self) -> None:
        self.y = GROUND_Y - BIRD_H
        self._enter(State.GAME_OVER)

    def _fall(self, dt: float) -> None:
        """A constant acceleration until MAX_FALL, integrated exactly: the same at any frame rate."""
        t = min(dt, max(0.0, (MAX_FALL - self.v) / GRAVITY))
        self.y += self.v * t + GRAVITY * t * t / 2
        self.v += GRAVITY * t
        self.y += self.v * (dt - t)

    def _scroll_pipes(self, dt: float) -> list[Event]:
        """Move the pipes, remove those out of sight and add the next one."""
        d = self.speed * dt
        self.scroll += d
        for pipe in self.pipes:
            pipe.x -= d
        while self.pipes and self.pipes[0].x + PIPE_W < 0:
            self.pipes.pop(0)
        self._next_pipe -= d
        if self._next_pipe > 0:
            return []
        gap, spacing = self.difficulty(self._pipe_count)
        self._pipe_count += 1
        gap_top = GROUND_Y * 0.2 + self._rng.random() * (GROUND_Y * 0.6 - gap)
        self.pipes.append(Pipe(WORLD_W + self._next_pipe, gap_top, gap))
        self._next_pipe += spacing
        return [Event("pipe", gap_y=gap_top + gap / 2, gap=gap)]

    def difficulty(self, n: int) -> tuple[float, float]:
        """The height of the gap of the nth pipe, from 0, and the distance to the next one."""
        if not self.easy_start:
            return self.gap, PIPE_SPACING
        ease = max(0.0, 1 - n / EASY_PIPES)
        return min(self.gap + EASY_GAP * ease, MAX_GAP), PIPE_SPACING + EASY_SPACING * ease

    def _hit(self) -> str:
        """What the bird touches: "pipe", "ground" or "". It cannot fly over the upper pipe."""
        if self.y + BIRD_H >= GROUND_Y:
            return "ground"
        left, right = BIRD_X + BIRD_INSET, BIRD_X + BIRD_W - BIRD_INSET
        top, bottom = self.y + BIRD_INSET, self.y + BIRD_H - BIRD_INSET
        for pipe in self.pipes:
            in_pipe = right > pipe.x and left < pipe.x + PIPE_W
            if in_pipe and (top < pipe.gap_top or bottom > pipe.gap_top + pipe.gap):
                return "pipe"
        return ""

    def pipes_ahead(self) -> list[Pipe]:
        """The pipes the bird has not left behind, the nearest first."""
        return [pipe for pipe in self.pipes if pipe.x + PIPE_W > BIRD_X]
