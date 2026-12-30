# Copyright (2026) Christophe Pallier <christophe@pallier.org>
# Distributed under the Apache License, Version 2.0.
# SPDX-License-Identifier: Apache-2.0

"""The Python rules play the games of the Go code (cmd/flappy-bird/trace_test.go) the same way."""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from flappy_bird_go_gym.game import GROUND_Y, Game, State

HERE = Path(__file__).parent
TRACES = json.loads((HERE / "traces.json").read_text())


class PipesOfTrace:
    """Draws the numbers that give the pipes of a trace."""

    def __init__(self, trace: dict) -> None:
        gaps = [event["gap"] for event in trace["events"] if event["kind"] == "pipe"]
        self._draws = [(top - 0.2 * GROUND_Y) / (0.6 * GROUND_Y - gap)
                       for top, gap in zip(trace["gap_tops"], gaps, strict=True)]

    def random(self) -> float:
        return self._draws.pop(0)


@pytest.mark.parametrize("trace", TRACES, ids=[trace["name"] for trace in TRACES])
def test_same_game_as_go(trace):
    game = Game(trace["gap"], trace["speed"], trace["easy_start"], PipesOfTrace(trace))
    presses, events = set(trace["presses"]), []
    samples = {sample["frame"]: sample for sample in trace["samples"]}
    for frame in range(trace["frames"]):
        assert game.state != State.GAME_OVER
        for event in game.step(1 / trace["hz"], frame in presses):
            events.append({"frame": frame, "kind": event.kind,
                           "gap_y": pytest.approx(event.gap_y, abs=1e-6),
                           "gap": pytest.approx(event.gap, abs=1e-6), "hit": event.hit})
        if frame in samples:
            sample = samples[frame]
            assert (game.state, game.score) == (sample["state"], sample["score"])
            assert (game.y, game.v, game.scroll) == pytest.approx(
                (sample["y"], sample["v"], sample["scroll"]), abs=1e-6)
    assert game.state == State.GAME_OVER
    assert trace["events"] == events


def test_traces_cover_the_rules():
    hits = {event["hit"] for trace in TRACES for event in trace["events"]}
    assert hits == {"", "pipe", "ground"}
    assert any(sample["y"] == -24 for trace in TRACES for sample in trace["samples"])  # ceiling
    assert max(sample["score"] for trace in TRACES for sample in trace["samples"]) >= 5
    gaps = {event["gap"] for trace in TRACES for event in trace["events"] if trace["gap"] == 100}
    assert {100, 180} <= gaps  # the hardest and the easiest


def test_assets_are_those_of_the_go_program():
    go = HERE.parents[1] / "cmd" / "flappy-bird" / "assets"
    if not go.exists():
        pytest.skip("not in a checkout of the repository")
    python = HERE.parent / "src" / "flappy_bird_go_gym" / "assets"
    names = sorted(path.relative_to(go) for path in go.rglob("*") if path.is_file())
    assert names == sorted(path.relative_to(python) for path in python.rglob("*") if path.is_file())
    for name in names:
        assert (go / name).read_bytes() == (python / name).read_bytes(), name
