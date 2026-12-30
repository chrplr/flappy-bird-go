# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Distributed under the Apache License, Version 2.0.
# SPDX-License-Identifier: Apache-2.0

"""The pictures of the game, drawn as by cmd/flappy-bird/view.go, one pixel per world pixel.

A pixel of a picture is drawn or not: the few half-transparent ones are not blended.
"""

from __future__ import annotations

import math
from dataclasses import dataclass
from functools import cache
from importlib.resources import files

import numpy as np
from PIL import Image

from .game import BIRD_X, FLAP_V, GROUND_Y, MAX_FALL, WORLD_H, WORLD_W, Game, State

BIRD_COLORS = ("yellow", "blue", "red")
_WING_CYCLE = ("up", "mid", "down", "mid")  # the wing beat, each picture for _WING_SECONDS
_WING_SECONDS = 0.1
_SCORE_Y, _GAME_OVER_Y, _MESSAGE_Y = 50, 120, 61


@dataclass(frozen=True)
class Look:
    """The pictures of one game."""

    bird: str
    is_night: bool
    has_red_pipes: bool


@dataclass(frozen=True)
class _Sprite:
    rgb: np.ndarray  # (h, w, 3) uint8
    opaque: np.ndarray | None  # (h, w, 1) bool; None: all of it


@cache
def _sprite(name: str, angle: int = 0, is_flipped: bool = False) -> _Sprite:
    """A picture, turned by ``angle`` degrees clockwise about its centre, or upside down."""
    with (files(__package__) / "assets" / "sprites" / f"{name}.png").open("rb") as file:
        image = Image.open(file).convert("RGBA")
    if angle:
        image = image.rotate(-angle, resample=Image.Resampling.NEAREST, expand=True)
    pixels = np.asarray(image)
    if is_flipped:
        pixels = pixels[::-1]
    opaque = pixels[..., 3:] > 127
    return _Sprite(pixels[..., :3].copy(), None if opaque.all() else opaque)


def _put(frame: np.ndarray, sprite: _Sprite, x: float, y: float) -> None:
    """Draw a picture with its top left corner at (x, y), cut at the edges of the frame."""
    h, w = sprite.rgb.shape[:2]
    left, top = math.floor(x + 0.5), math.floor(y + 0.5)
    x0, x1 = max(left, 0), min(left + w, frame.shape[1])
    y0, y1 = max(top, 0), min(top + h, frame.shape[0])
    if x0 >= x1 or y0 >= y1:
        return
    part = (slice(y0 - top, y1 - top), slice(x0 - left, x1 - left))
    is_drawn = True if sprite.opaque is None else sprite.opaque[part]
    np.copyto(frame[y0:y1, x0:x1], sprite.rgb[part], where=is_drawn)


def _put_centred(frame: np.ndarray, sprite: _Sprite, y: float) -> None:
    _put(frame, sprite, (WORLD_W - sprite.rgb.shape[1]) / 2, y)


def _tilt(v: float) -> int:
    """The bird's angle: 20° up after a flap, 60° down at full speed."""
    return round(-20 * v / FLAP_V if v < 0 else 60 * v / MAX_FALL)


def _put_bird(frame: np.ndarray, game: Game, look: Look) -> None:
    y, angle, wing = game.y, 0, "mid"
    if game.state == State.READY:
        y += 6 * math.sin(2 * math.pi * game.clock)
    else:
        angle = _tilt(game.v)
    if game.state in (State.READY, State.PLAYING):
        wing = _WING_CYCLE[int(game.clock / _WING_SECONDS) % len(_WING_CYCLE)]
    name = f"{look.bird}bird-{wing}flap"
    upright, turned = _sprite(name).rgb.shape, _sprite(name, angle)
    # A turned picture is larger; its centre stays in place.
    _put(frame, turned, BIRD_X - (turned.rgb.shape[1] - upright[1]) / 2,
         y - (turned.rgb.shape[0] - upright[0]) / 2)


def _put_score(frame: np.ndarray, score: int) -> None:
    digits = [_sprite(digit) for digit in str(score)]
    x = (WORLD_W - sum(digit.rgb.shape[1] for digit in digits)) / 2
    for digit in digits:
        _put(frame, digit, x, _SCORE_Y)
        x += digit.rgb.shape[1]


def draw(game: Game, look: Look) -> np.ndarray:
    """The frame of the game, a new ``(512, 288, 3)`` uint8 array."""
    frame = np.zeros((WORLD_H, WORLD_W, 3), np.uint8)
    _put(frame, _sprite("background-night" if look.is_night else "background-day"), 0, 0)
    pipe_name = "pipe-red" if look.has_red_pipes else "pipe-green"
    lower, upper = _sprite(pipe_name), _sprite(pipe_name, is_flipped=True)
    for pipe in game.pipes:
        _put(frame, upper, pipe.x, pipe.gap_top - upper.rgb.shape[0])
        _put(frame, lower, pipe.x, pipe.gap_top + game.gap)
    # The ground is wider than the world, by a whole number of its stripes.
    base = _sprite("base")
    _put(frame, base, -math.fmod(game.scroll, base.rgb.shape[1] - WORLD_W), GROUND_Y)
    if game.state == State.READY:
        _put_centred(frame, _sprite("message"), _MESSAGE_Y)
    _put_bird(frame, game, look)
    if game.state != State.READY:
        _put_score(frame, game.score)
    if game.state == State.GAME_OVER:
        _put_centred(frame, _sprite("gameover"), _GAME_OVER_Y)
    return frame
