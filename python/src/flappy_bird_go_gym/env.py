# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Distributed under the Apache License, Version 2.0.
# SPDX-License-Identifier: Apache-2.0

"""The Gymnasium environment: one episode is one game."""

from __future__ import annotations

import math
from typing import Any

import gymnasium as gym
import numpy as np

from . import game as rules
from .game import Event, Game, State
from .sound import SAMPLE_RATE, Mixer
from .view import BIRD_COLORS, Look, draw

#: What each number of the observation is. A pipe that has not appeared yet is given at the right
#: edge, its gap in the middle of the range gaps are drawn from.
OBS_FIELDS = (
    "state", "bird_y", "velocity", "button",
    "pipe1_x", "pipe1_gap_top", "pipe1_gap_bottom",
    "pipe2_x", "pipe2_gap_top", "pipe2_gap_bottom",
)


class FlappyBirdGoEnv(gym.Env[np.ndarray, int]):
    """Flappy Bird: one step is one frame of ``1 / fps`` seconds.

    **Action**, ``Discrete(2)``: the state of the button, 0 up, 1 down. The bird flaps when the
    button goes down, so a button held for several steps is one flap, and two flaps need a 0
    between them. The first press of an episode starts the game; until then the bird hovers.

    **Observation**, ``Box(10)``: the numbers named by :data:`OBS_FIELDS`, in pixels and pixels
    per second, y downwards. ``bird_y`` is the top edge of the bird, ``pipe1_x`` the left edge of
    the nearest pipe the bird has not left behind. Pixels are ``render()``.

    **Reward**: 1 for each pipe passed, so the return is the score.

    **End**: ``terminated`` once the crashed bird is on the ground. Nothing truncates an episode;
    ``gymnasium.make(..., max_episode_steps=N)`` does.

    **Info**, the same keys at every step: ``game_state``, ``score``, ``bird_y`` and ``velocity``, and
    what happened in the step: ``flap``, ``game_start``, ``pipe`` (one appeared), ``point`` and
    ``crash`` (``""``, ``"pipe"`` or ``"ground"``).

    :param render_mode: ``"rgb_array"``, 512 × 288 pixels, or ``None``.
    :param fps: steps per second at which the game is at its real speed.
    :param gap: height of the gaps, in px, once the easy start is over; smaller is harder.
    :param speed: scrolling speed, in px/s.
    :param easy_start: whether an episode starts with higher gaps, further apart, which get harder
        with each pipe until the 31st; else all are the same.
    :param seconds_after_crash: the least time from the crash to the end of the episode, for a
        person to see and hear it.
    :raises ValueError: a parameter out of its range.
    """

    metadata = {"render_modes": ["rgb_array"], "render_fps": 60}

    #: samples per second of :meth:`sound`
    sample_rate = SAMPLE_RATE

    def __init__(self, render_mode: str | None = None, fps: float = 60,
                 gap: float = rules.DEFAULT_GAP, speed: float = rules.DEFAULT_SPEED,
                 easy_start: bool = True,
                 seconds_after_crash: float = 0.0) -> None:
        if render_mode not in (None, *self.metadata["render_modes"]):
            raise ValueError(f"render_mode: {render_mode!r} is not one of "
                             f"{self.metadata['render_modes']}")
        _require_within("fps", fps, 10, 1000)
        _require_within("gap", gap, rules.MIN_GAP, rules.MAX_GAP)
        _require_within("speed", speed, rules.MIN_SPEED, rules.MAX_SPEED)
        _require_within("seconds_after_crash", seconds_after_crash, 0, 60)
        self.render_mode = render_mode
        self.metadata = {**self.metadata, "render_fps": fps}
        self._fps, self._gap, self._speed = fps, float(gap), float(speed)
        self._easy_start = bool(easy_start)
        self._seconds_after_crash = seconds_after_crash

        top, bottom = 0.2 * rules.GROUND_Y, 0.8 * rules.GROUND_Y
        self._no_pipe = (rules.WORLD_W, (top + bottom - gap) / 2, (top + bottom + gap) / 2)
        pipe_low = (rules.BIRD_X - rules.PIPE_W, 0.0, 0.0)
        pipe_high = (rules.WORLD_W, rules.GROUND_Y, rules.GROUND_Y)
        self.observation_space = gym.spaces.Box(
            np.array((0, -rules.BIRD_H, rules.FLAP_V, 0, *pipe_low, *pipe_low), np.float32),
            np.array((max(State), rules.GROUND_Y, rules.MAX_FALL, 1, *pipe_high, *pipe_high),
                     np.float32))
        self.action_space = gym.spaces.Discrete(2)

        self._game: Game | None = None
        self._look: Look | None = None
        self._mixer: Mixer | None = None
        self._sound: np.ndarray | None = None
        self._is_button_down = False

    def reset(self, *, seed: int | None = None,
              options: dict[str, Any] | None = None) -> tuple[np.ndarray, dict[str, Any]]:
        super().reset(seed=seed)
        # Everything is drawn with random(), the simplest stream to reproduce.
        self._look = Look(bird=BIRD_COLORS[int(self.np_random.random() * len(BIRD_COLORS))],
                          is_night=bool(self.np_random.random() < 0.5),
                          has_red_pipes=bool(self.np_random.random() < 0.5))
        self._game = Game(self._gap, self._speed, self._easy_start, self.np_random)
        self._mixer = Mixer(self._fps)
        self._sound = None
        self._is_button_down = False
        return self._observation(), self._info(False, [])

    def step(self, action: int) -> tuple[np.ndarray, float, bool, bool, dict[str, Any]]:
        if self._game is None:
            raise gym.error.ResetNeeded("step() before reset()")
        if not self.action_space.contains(action):
            raise ValueError(f"action: {action!r} is not in {self.action_space}")
        game = self._game
        is_press = bool(action) and not self._is_button_down
        self._is_button_down = bool(action)
        has_flapped = is_press and game.state in (State.READY, State.PLAYING)
        score = game.score
        events = game.step(1 / self._fps, is_press)
        self._sound = self._mixer.next_frame(_sounds_of(has_flapped, events))
        terminated = (game.state == State.GAME_OVER
                      and game.since_crash >= self._seconds_after_crash)
        return (self._observation(), float(game.score - score), terminated, False,
                self._info(has_flapped, events))

    def render(self) -> np.ndarray | None:
        if self.render_mode is None:
            return None
        if self._game is None:
            raise gym.error.ResetNeeded("render() before reset()")
        return draw(self._game, self._look)

    def sound(self) -> np.ndarray | None:
        """The sound of the last step, ``(n, 2)`` int16 samples; ``None`` after a reset."""
        return self._sound

    def _observation(self) -> np.ndarray:
        game = self._game
        pipes = [(pipe.x, pipe.gap_top, pipe.gap_top + pipe.gap) for pipe in game.pipes_ahead()]
        first, second = (pipes + [self._no_pipe] * 2)[:2]
        return np.array((game.state, game.y, game.v, self._is_button_down, *first, *second),
                        np.float32)

    def _info(self, has_flapped: bool, events: list[Event]) -> dict[str, Any]:
        game, kinds = self._game, {event.kind for event in events}
        return {
            "game_state": game.state.name.lower(), "score": game.score,
            "bird_y": game.y, "velocity": game.v, "flap": has_flapped,
            "game_start": "game_start" in kinds, "pipe": "pipe" in kinds,
            "point": "point" in kinds, "crash": "".join(event.hit for event in events),
        }


def _require_within(name: str, value: float, low: float, high: float) -> None:
    # Written so that NaN is refused.
    if not (math.isfinite(value) and low <= value <= high):
        raise ValueError(f"{name}: {value} is not between {low:g} and {high:g}")


def _sounds_of(has_flapped: bool, events: list[Event]) -> list[str]:
    """The names of the sounds that a step starts."""
    names = ["wing"] if has_flapped else []
    for event in events:
        if event.kind == "point":
            names.append("point")
        elif event.kind == "crash":
            names += ["hit", "die"] if event.hit == "pipe" else ["hit"]
    return names
