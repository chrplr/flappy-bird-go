# flappy-bird-go

Flappy Bird, written in Go with
[goxpyriment](https://github.com/chrplr/goxpyriment). It has the flags,
triggers, response devices and data files of the MEG programs of
[DBP_MEG](https://github.com/digital-brain-project/DBP_MEG), so it runs on a
laptop as well as in the MEG.

```bash
./build.sh
bin/flappy-bird -w            # in a window, played until ESC
bin/flappy-bird -s 1 -duration 300      # full screen, a 5 min run
```

Without `-s`, a dialog asks for the subject ID and the display. Then come the
go screen (`g`, `-go-screen=false` skips it), the instructions (SPACE) and the
button check (press the button once).

SPACE or UP flaps. A press starts a game; after a crash, presses are ignored
for 1 s, and the next one goes back to "Get Ready".

- **Free play** (default): ESC ends the run, which counts as complete (exit
  status 0). The scores are shown for 10 s, or until SPACE. Closing the window
  or killing the program stops the run instead (exit status 3).
- **`-duration S`**: the run lasts S seconds, whatever the number of games. ESC
  before the end stops it (exit status 3, as in DBP_MEG).

The same game is a [Gymnasium environment](python/README.md), for
[fmri-gym](https://github.com/tomov/fmri-gym) and for agents.

## In a browser

Play it at <https://chrplr.github.io/flappy-bird-go/>.

`./build-web.sh` builds a web page of the game into `dist-web/`; to play it, run
`python3 -m http.server -d dist-web 8080` and open <http://localhost:8080>.
SPACE, UP, a click or a tap flaps. It is the game alone, for a demonstration: no
flags, triggers, gamepad or data file, and new pipes each time. It pauses while
its tab is hidden. `?autoplay` at the end of the address lets the program play.

## Flags

Besides goxpyriment's own (`-w`, `-d N`, `-s ID`, `-config FILE`,
`-resolution`...; `-h` lists them all):

| Flag | Default | Meaning |
|---|---|---|
| `-duration S` | 0 | Run duration in s; 0: until ESC |
| `-gap PX` | 100 | Height of the gaps (60–200) once the easy start is over; smaller is harder |
| `-easy-start` | on | Start each game with gaps 80 px higher (up to 200) and pipes 96 px further apart; both extras shrink with each pipe, down to none at the 31st. `-easy-start=false`: the same difficulty throughout, as in v0.1.0 |
| `-speed PX` | 120 | Scrolling speed in px/s (30–400) |
| `-scale X` | 0 | Screen pixels per pixel of the pictures; 0: the largest multiple of 0.5 that fits |
| `-seed N` | 1 | Seed of the pipes and colours, combined with the subject ID |
| `-mute` | off | No sounds |
| `-autostart` | off | Skip the go, instruction and result screens |
| `-autoplay` | off | The program plays, and lets the bird fall after 5 points |
| `-controls JSON` | SPACE, UP | The controls that flap ([internal/controls](internal/controls/README.md)) |
| `-button-check` | on | The button check after the instructions |
| `-button-ttl`, `-button-device` | none | A TTL code at each press, at the kernel's time ([internal/buttonttl](internal/buttonttl/README.md); Linux) |
| `-ttl KIND[:PORT]`, `-ttl-ms` | none, 5 | TTL device and pulse width |
| `-photodiode`, `-photodiode-size`, `-photodiode-corner`, `-marker-frames` | on, 100, tl, 3 | Photodiode square |
| `-rig FILE` | none | fmri-gym rig file: monitor, photodiode, TTL device... for this run |
| `-results-dir DIR` | `~/goxpy_data` | Folder of the data files |

Sizes and speeds are in pixels of the pictures, whose world is 288 × 512.

`site.toml`, at the root of the repository, sets the defaults for a PC; see
[site.example.toml](site.example.toml), [site.neurospin.toml](site.neurospin.toml)
and [site.f310.toml](site.f310.toml) (a gamepad). `$DBP_MEG_CONFIG` names
another file, so a DBP_MEG site file works too, once it has a `[flappy-bird]`
table with the `controls` of its gamepad.

## Triggers

| Event | Flag | Code | Photodiode |
|---|---|---|---|
| point (the bird passes the middle of a pipe) | `-ttl-point-code` | 1 | yes |
| crash | `-ttl-crash-code` | 2 | yes |
| start and end of the run | `-ttl-sync-code` | 4 | no |
| start of a game | `-ttl-game-code` | 8 | yes |
| press, without `-button-ttl` | `-ttl-press-code` | 32 | no |
| the operator's go key | `-ttl-go-code` | 128 | no |

Code 0 sends no TTL code; the photodiode square still marks the event. The
codes of points, crashes and starts are written right after the flip that shows
them. A crash less than three frames after a point prolongs the white square
rather than making a second one: use the TTL codes or the data file to separate
them.

A press read during the pulse of a point, crash or start waits for its end
before its own code is written, 6.5 ms after the flip at most with the default
`-ttl-ms`. This needs a frame of at least two pulses (13 ms, so 60 Hz but not
120 Hz); otherwise the program warns at the start. With `-button-ttl`, codes are
written at once and may overlap: the `-info.txt` counts the overlaps (`marker
stats`). There, the presses of a game controller send no code.

## Data

One row per event in `flappy-bird_sub-NNN_date-….csv`, written when the run
ends (after ESC too; a crash of the program loses them), sorted by onset. The
`-info.txt` next to it has the settings, the physics, the scores and the number
of late frames; the `-events.csv` has every flip.

| Column | Description |
|---|---|
| `event_type` | `press`, `game_start`, `pipe` (one enters at the right edge), `point`, `crash`, `ready` (back to "Get Ready"), `sync_start`, `sync_end` |
| `onset_ms` | Time of the flip that shows the event, or of the press, in ms from the start of the run |
| `ttl_code` | The TTL code written, blank if none |
| `game`, `score` | Number of the game, from 1, and its score; 0 before the first game |
| `frame` | Frame of the event; for a press, the frame that takes it into account |
| `bird_y` | Middle of the bird in that frame, in px from the top |
| `gap_y` | `pipe`, `point`: middle of the gap |
| `gap_height` | `pipe`, `point`: its height |
| `key` | `press`: the control, or `autoplay` |
| `press_event_ms` | `press` matched to a `-button-ttl` press: the kernel's time |
| `outcome` | `press`: `start`, `flap`, `restart` or `ignored`; `crash`: `pipe` or `ground` |

The game advances by one nominal frame duration at each flip. The same seed,
subject, settings and refresh rate, with presses in the same frames, give the
same run.

## Development

`cmd/flappy-bird/game.go` has the rules, without display or clock; `view.go`
draws them; `main.go` runs the session. The checks of the CI are `go vet ./...`,
`go test ./...` and `./package.sh`, which makes the zips of `dist/`.

`internal/` is copied from DBP_MEG (commit b31e7b2) with only its import paths
and three tests changed: later fixes there must be copied by hand.

## Licence

Apache 2.0. The pictures and sounds, by Samuel Custodio, are from
[flappy-bird-assets](https://github.com/samuelcust/flappy-bird-assets), under
the MIT licence. See [NOTICE](NOTICE).
