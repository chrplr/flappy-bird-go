# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Distributed under the Apache License, Version 2.0.
# SPDX-License-Identifier: Apache-2.0

"""The sounds of the game, mixed one frame at a time."""

from __future__ import annotations

import wave
from functools import cache
from importlib.resources import files

import numpy as np

SAMPLE_RATE = 44100


@cache
def _samples(name: str) -> np.ndarray:
    """A sound as ``(n, 2)`` int16 samples."""
    with (files(__package__) / "assets" / "audio" / f"{name}.wav").open("rb") as file:
        with wave.open(file) as wav:
            pcm = np.frombuffer(wav.readframes(wav.getnframes()), "<i2")
            return np.broadcast_to(pcm.reshape(-1, wav.getnchannels()), (wav.getnframes(), 2))


class Mixer:
    """The sounds that are playing. Different ones overlap; one that starts again cuts itself."""

    def __init__(self, fps: float) -> None:
        self._fps = fps
        self._frame = 0
        self._played: dict[str, int] = {}  # the sounds playing, and how many samples of each were

    def next_frame(self, started: list[str]) -> np.ndarray:
        """The ``(n, 2)`` int16 samples of a frame at whose start the ``started`` sounds begin."""
        self._played.update(dict.fromkeys(started, 0))
        # Rounded from the start, so that the frames add up to the right duration.
        n = round((self._frame + 1) * SAMPLE_RATE / self._fps)
        n -= round(self._frame * SAMPLE_RATE / self._fps)
        self._frame += 1
        mix = np.zeros((n, 2), np.int32)
        for name, start in self._played.items():
            chunk = _samples(name)[start:start + n]
            mix[:len(chunk)] += chunk
        self._played = {name: start + n for name, start in self._played.items()
                        if start + n < len(_samples(name))}
        return np.clip(mix, -32768, 32767).astype(np.int16)
