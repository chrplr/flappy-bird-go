# flappy-bird-go-gym

The Flappy Bird of [flappy-bird-go](https://github.com/chrplr/flappy-bird-go) as a [Gymnasium](https://gymnasium.farama.org) environment, for people (in [NeuroimaGym / fmri-gym](https://github.com/tomov/fmri-gym)) and for agents. It is pure Python: no Go, no binary.

```bash
pip install "flappy-bird-go-gym @ git+https://github.com/chrplr/flappy-bird-go#subdirectory=python"
```

```python
import gymnasium, flappy_bird_go_gym

env = gymnasium.make("FlappyBirdGo-v0", render_mode="rgb_array")
obs, info = env.reset(seed=0)
obs, reward, terminated, truncated, info = env.step(1)
```

| | |
|---|---|
| Step | one frame of `1 / fps` s |
| Action, `Discrete(2)` | the state of the button: 0 up, 1 down. The bird flaps when the button goes **down**: a button held for several steps is one flap, and two flaps need a 0 between them |
| Observation, `Box(10)` | `state` (0 ready, 1 playing, 2 falling, 3 game over), `bird_y`, `velocity`, `button`, then `x`, `gap_top` and `gap_bottom` of the next two pipes; in pixels and px/s, y downwards. For pixels, use `gymnasium.wrappers.AddRenderObservation` |
| Reward | 1 for each pipe passed, so the return is the score |
| End | `terminated` when the crashed bird is on the ground. An episode is one game, and the bird hovers until the first press, so an agent that never presses needs `max_episode_steps` |
| `info` | `game_state`, `score`, `bird_y`, `velocity`, and the events of the step: `flap`, `game_start`, `pipe`, `point`, `crash` (`""`, `"pipe"` or `"ground"`) |
| `render()` | 512 × 288 RGB; there is no `"human"` mode |
| `env.unwrapped.sound()` | the sound of the last step, `(n, 2)` int16 samples at `sample_rate` (44100 Hz) |

Arguments of `gymnasium.make`: `fps` (60), `gap` (100; 60–200 px), `easy_start` (True), `speed` (120; 30–400 px/s), and `seconds_after_crash` (0), the least time from the crash to the end of the episode.

With `easy_start`, the gaps are 80 px higher (up to 200) and the pipes 96 px further apart at the start of an episode; both extras shrink with each pipe, down to none at the 31st. `easy_start=False` gives the same difficulty throughout.

An episode is a function of the seed of `reset` and of the actions. The seeds are not those of the Go program: the same number gives other pipes there.

## In fmri-gym

No change to fmri-gym is needed: its `gym` backend plays the environment. In its folder:

```bash
uv pip install "flappy-bird-go-gym @ git+https://github.com/chrplr/flappy-bird-go#subdirectory=python"
curl -LO https://raw.githubusercontent.com/chrplr/flappy-bird-go/main/python/curricula/flappy_bird.json
uv run nigym play --subject sub-test --ses 1 --run 1 --dummy-trigger \
    --rig configs/examples/rigs/laptop.json --curriculum flappy_bird.json
```

`uv sync` removes the package, as it is not in fmri-gym's lock file; install it again after it.

To upgrade, run the first two commands again, with `--reinstall-package flappy-bird-go-gym` in the first: the curriculum needs the version of the package it comes with.

[`curricula/flappy_bird.json`](curricula/flappy_bird.json) is 5 minutes of games: UP leaves the instructions, SPACE flaps. For another device, change `controls` and `controls_to_dismiss`. Two things to know:

- **`fps` is written twice**, for the phase and in `env_kwargs`. The two must be equal, or the game is slower or faster than it should be; fmri-gym cannot check it.
- **There is no sound**: the `gym` backend has none. An adapter in fmri-gym can play `env.unwrapped.sound()`.

## Development

The rules are written twice, in `cmd/flappy-bird/game.go` and in `src/flappy_bird_go_gym/game.py`. `tests/traces.json` holds games played by the Go code, which both test suites check. After a change of the Go rules:

```bash
go test ./cmd/flappy-bird -run Traces -update     # then change game.py until pytest passes
pip install -e "python[dev]" && pytest python
```

The pictures and sounds are copies of those of the Go program (a test compares them), by Samuel Custodio, under the MIT License. The code is under the Apache License 2.0.
