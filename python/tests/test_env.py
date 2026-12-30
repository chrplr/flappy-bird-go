# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Distributed under the Apache License, Version 2.0.
# SPDX-License-Identifier: Apache-2.0

"""The environment: the Gymnasium contract, the button, the end, the pictures and the sound."""

from __future__ import annotations

import gymnasium
import numpy as np
import pytest
from gymnasium.utils.env_checker import check_env

from flappy_bird_go_gym import OBS_FIELDS
from flappy_bird_go_gym.sound import Mixer

GAP_BOTTOM = OBS_FIELDS.index("pipe1_gap_bottom")


def make(**kwargs):
    return gymnasium.make("FlappyBirdGo-v0", render_mode="rgb_array", **kwargs)


def bot(obs, info):
    """Press when the bird is low; the button goes up again at the next step."""
    if info["flap"]:
        return 0
    return int(info["game_state"] == "ready" or obs[1] + 24 > obs[GAP_BOTTOM] - 10)


def play(env, policy, seed=0, max_steps=3000):
    """Play an episode; return a list of (action, obs, reward, terminated, info, frame, sound)."""
    obs, info = env.reset(seed=seed)
    steps = []
    for _ in range(max_steps):
        action = policy(obs, info)
        obs, reward, terminated, truncated, info = env.step(action)
        assert env.observation_space.contains(obs), obs
        assert not truncated
        steps.append((action, obs, reward, terminated, info, env.render(), env.unwrapped.sound()))
        if terminated:
            break
    return steps


def test_gymnasium_contract():
    check_env(make().unwrapped)


def test_waits_for_a_press():
    steps = play(make(), lambda obs, info: 0, max_steps=300)
    assert all(info["game_state"] == "ready" for *_, info, _, _ in steps)


def test_a_held_button_is_one_flap():
    steps = play(make(), lambda obs, info: 1)
    assert [step[4]["flap"] for step in steps].count(True) == 1
    assert steps[-1][4]["crash"] == "ground"
    assert steps[-1][3]


def test_the_return_is_the_score():
    steps = play(make(), bot, max_steps=2000)
    score = steps[-1][4]["score"]
    assert score >= 5
    assert sum(step[2] for step in steps) == score == sum(step[4]["point"] for step in steps)


@pytest.mark.parametrize("seconds", [0.0, 1.0])
def test_time_after_the_crash(seconds):
    steps = play(make(seconds_after_crash=seconds), lambda obs, info: 1)
    crash = next(i for i, step in enumerate(steps) if step[4]["crash"])
    assert len(steps) - 1 - crash == round(seconds * 60)


def test_a_seed_and_its_actions_give_the_same_episode():
    first = play(make(), bot, seed=3, max_steps=900)
    actions = iter([step[0] for step in first])
    env = make()
    play(env, bot, seed=8, max_steps=200)  # leaves nothing behind
    for a, b in zip(first, play(env, lambda obs, info: next(actions), seed=3, max_steps=900),
                    strict=True):
        assert np.array_equal(a[1], b[1]) and a[4] == b[4]
        assert np.array_equal(a[5], b[5]) and np.array_equal(a[6], b[6])


def test_seeds_differ():
    env = make()
    ends = {tuple(play(env, bot, seed=seed, max_steps=400)[-1][1]) for seed in range(5)}
    assert len(ends) == 5


def test_render_does_not_change_the_game_nor_share_its_array():
    env = make()
    env.reset(seed=0)
    first = env.render()
    copy = first.copy()
    assert first.shape == (512, 288, 3) and first.dtype == np.uint8
    assert np.array_equal(first, env.render())
    env.step(1)
    env.render()
    assert np.array_equal(first, copy)


@pytest.mark.parametrize(("easy_start", "height"), [(True, 180), (False, 100)])
def test_easy_start(easy_start, height):
    steps = play(make(easy_start=easy_start), bot, max_steps=200)
    first = next(obs for _, obs, _, _, info, *_ in steps if info["pipe"])
    assert first[GAP_BOTTOM] - first[GAP_BOTTOM - 1] == pytest.approx(height, abs=1e-3)


@pytest.mark.parametrize("fps", [60, 59.94, 144])
def test_sound_lasts_as_long_as_the_frames(fps):
    steps = play(make(fps=fps), lambda obs, info: 0, max_steps=500)
    assert sum(len(step[6]) for step in steps) == round(500 * 44100 / fps)
    assert not any(step[6].any() for step in steps)


def test_a_flap_is_heard():
    steps = play(make(), bot, max_steps=30)
    assert steps[0][4]["flap"]
    sound = np.concatenate([step[6] for step in steps])
    assert sound.dtype == np.int16 and np.abs(sound.astype(int)).max() > 1000


def test_a_sound_that_starts_again_cuts_itself():
    again, once, both, point = Mixer(60), Mixer(60), Mixer(60), Mixer(60)
    for _ in range(5):
        again.next_frame(["wing"])
    assert np.array_equal(again.next_frame(["wing"]), once.next_frame(["wing"]))
    wing = Mixer(60).next_frame(["wing"]).astype(int)
    assert np.array_equal(both.next_frame(["wing", "point"]), wing + point.next_frame(["point"]))


@pytest.mark.parametrize("kwargs", [
    {"gap": 10}, {"speed": 1000}, {"fps": 0}, {"fps": float("nan")}, {"seconds_after_crash": -1}])
def test_refuses_parameters_out_of_range(kwargs):
    with pytest.raises(ValueError, match=next(iter(kwargs))):
        make(**kwargs)
