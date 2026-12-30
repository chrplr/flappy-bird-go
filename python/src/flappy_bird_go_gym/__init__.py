# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Distributed under the Apache License, Version 2.0.
# SPDX-License-Identifier: Apache-2.0

"""The Flappy Bird of flappy-bird-go as a Gymnasium environment.

    >>> import gymnasium, flappy_bird_go_gym          # doctest: +SKIP
    >>> env = gymnasium.make("FlappyBirdGo-v0", render_mode="rgb_array")
    >>> obs, info = env.reset(seed=0)
    >>> obs, reward, terminated, truncated, info = env.step(1)
"""

from __future__ import annotations

import gymnasium

from .env import OBS_FIELDS, FlappyBirdGoEnv
from .game import Game, State

__all__ = ["OBS_FIELDS", "FlappyBirdGoEnv", "Game", "State"]

__version__ = "0.2.0"

gymnasium.register(id="FlappyBirdGo-v0", entry_point="flappy_bird_go_gym.env:FlappyBirdGoEnv")
