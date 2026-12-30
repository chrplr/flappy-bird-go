# internal/controls

The response controls of a program, given by `-controls`: which keyboard keys
and which controls of a game controller answer, the action (0, 1, ...) each one
stands for, which ones end a screen of instructions, and how the instructions
name them. The syntax is [fmri-gym](https://github.com/tomov/fmri-gym)'s (a
game phase's `"controls"` and a screen's `"controls_to_dismiss"`), with
`"labels"` added:

```json
{
  "controls": {
    "CONTROLLER_BUTTON_X": 0,
    "CONTROLLER_BUTTON_B": 1,
    "CONTROLLER_AXIS_LEFTX_LEFT": 2,
    "CONTROLLER_AXIS_TRIGGERLEFT": 3
  },
  "controls_to_dismiss": ["CONTROLLER_BUTTON_A", "space"],
  "labels": {
    "CONTROLLER_AXIS_LEFTX_LEFT": "LEFT_JOYSTICK"
  }
}
```

Only `"controls"` is required. Other fields, such as `"_note"`, are ignored.
`-controls` is this JSON, or the name of a file holding it; a relative name is
read from the working directory. The repository's files are in
[controls/](../../controls/README.md):

```
bin/MEG-VCS -controls controls/meg-vcs-GMPD3.json
bin/MEG-VCS -controls '{"controls": {"1": 0, "2": 1, "3": 2, "4": 3}}'
```

## Controls

A control whose name starts with `CONTROLLER_` is a game controller's. Any
other name is a keyboard key, as `internal/keys` names it; a digit also accepts
its keypad key. `-controls` alone decides whether a controller is used: one is
opened only when a control is one of its, and the program does not start if
none is plugged in.

| Controls | On an Xbox-type gamepad | On a GMPD3 |
|---|---|---|
| `CONTROLLER_BUTTON_A`, `_B`, `_X`, `_Y` | face buttons (bottom, right, left, top) | raw buttons 4, 1, 2, 0 |
| `CONTROLLER_AXIS_TRIGGERLEFT`, `_TRIGGERRIGHT` | analog triggers, pressed past half their travel | raw buttons 3, 5 |
| `CONTROLLER_BUTTON_LEFTSHOULDER`, `_RIGHTSHOULDER`, `_BACK`, `_START`, `_GUIDE`, `_LEFTSTICK`, `_RIGHTSTICK`, `_DPAD_UP`, `_DPAD_DOWN`, `_DPAD_LEFT`, `_DPAD_RIGHT` | buttons | — |
| `CONTROLLER_AXIS_LEFTX_LEFT`, `_LEFTX_RIGHT`, `_LEFTY_UP`, `_LEFTY_DOWN` | left stick | its stick (raw axes 0, 1) |
| `CONTROLLER_AXIS_RIGHTX_LEFT`, `_RIGHTX_RIGHT`, `_RIGHTY_UP`, `_RIGHTY_DOWN` | right stick | — |

The controller is found as fmri-gym finds it. A gamepad that SDL has a mapping
for (Xbox, PlayStation, 8BitDo...) is read through SDL's gamepad layer, with
`xbox_controller`'s names. Any other joystick with at least six buttons and two
axes is read as a Current Designs GMPD3 on its 932 interface in joystick mode
(`current_designs_gamepad3`), by its raw button and axis numbers. The data
file records which controller was used and how it was read.

Each side of a stick is read like a button. It is pressed once pushed to its
calibration's `on` value, and released under its `off` value. It can be
pressed again only after it has been released. A whole axis
(`CONTROLLER_AXIS_LEFTX`) tells where the stick is but is never pressed, so it
cannot answer.

## Ending the instructions

`"controls_to_dismiss"` lists the controls that end a screen of instructions
(`ShowInstructions`), keyboard keys or a controller's, named as in
`"controls"`. Without it, SPACE ends them, as it does goxpyriment's
`ShowInstructions` and fmri-gym's messages. Given, it replaces SPACE: list
`"space"` too to keep the keyboard working, as the files of `controls/` do. It
must not be empty, and a control may not appear twice in it. A control may
both answer and end the instructions (`CONTROLLER_BUTTON_A` in
`controls/meg-arc-GMPD3.json`). `DismissLabel()` names these controls, for the
"Press ... to start" of the instructions. A control of `"controls_to_dismiss"`
also opens the controller when it is a controller's.

## Labels

A control without a label is shown by its name without `CONTROLLER_BUTTON_` or
`CONTROLLER_AXIS_`, as fmri-gym shows it: `X`, `TRIGGERLEFT`, `LEFTX_LEFT`.
A keyboard key is shown as it is written. `Label(action)` joins the labels of
an action's controls with `/`. A label for a control that is in neither
`"controls"` nor `"controls_to_dismiss"` is refused, so that a misspelt name is
caught; an empty label is refused too.

## Button check

`CheckButtons(exp, boxes)` shows a box for each response button after the
instructions: its title (what the button means) and, below it, the label of
its controls. The frame of a box turns green at the button's first press;
once all are green they stay up 2 s, and the run goes on. The `-info.txt`
records how long it took. `Flags` declares `-button-check` (on by default),
so `-button-check=false`, or `button-check = false` in the site file, skips
it. `Row("SAME", "MIRROR")` gives a box per action, 0, 1..., laid out side by
side (in as many rows as fit the part of the screen that is seen,
`Screen.VisibleRect`). `ControlBoxes(action)`
gives one per control of an action, for a program whose buttons all mean the
same (MEG-button-press). Boxes given positions (`X`, `Y`, in lines of text)
keep them, as MEG-ARC's do. Keep the titles short.

```go
if err := rc.CheckButtons(exp, controls.Row("SAME", "MIRROR")); err != nil {
	return err
}
```

## Stick calibration

The sticks are read through the calibration file that fmri-gym's
`gamepad-calibration` writes (`humans/standalone/gamepad_calibration.py`).
Calibrating, and checking the file, is fmri-gym's job: this package only reads
the file's numbers and applies them as fmri-gym does. The file is kept in
`$XDG_CONFIG_HOME/fmri-gym/pads` (otherwise `~/.config/fmri-gym/pads`) as
`<device>_<YYYYmmdd-HHMMSS>.json`, and the controller's newest file there is
read; `-pad-calibration` names a file instead. The file is read only when
`-controls` names a side of a stick. The program does not start if there is no
file, or if the file has no entry for a stick axis that `-controls` uses.
`Record` writes which file was read.

## In a program

```go
controls.Flags(`{"controls": {"1": 0, "2": 1}}`, "0 and 1: the left and the right picture",
	"same-key", "diff-key") // the key flags -controls replaced, if any, in action order
exp := control.NewExperimentFromFlags(expName, control.Gray, control.Black, 32)
rc, err := controls.Load(2) // after the experiment is made: SDL must be up
if err != nil {
	log.Fatalf("-controls: %v", err)
}
defer rc.Close()
rc.Record(exp)
...
err = rc.ShowInstructions(exp, "...\n\nPress "+rc.DismissLabel()+" to start.")
...
rc.Clear(exp)                // before the stimulus, so a stale press does not answer it
r, err := rc.Wait(exp, 5000) // r.Action is -1 if nothing answered; err is control.EndLoop on ESC
```

The last arguments of `Flags` are the key flags that `-controls` replaced in
the program, in the order of the actions they stood for (`"resp-keys"` for a
comma-separated list). goxpyriment ignores a key at the top of the site file
that a program has no flag for, so a site file that still had `left-key = "l"`
would leave the program waiting for its default keys. `Load` refuses it,
unless `-controls` is set (command line or site file), and its error gives the
`controls` line to add, built from the old keys (replaced.go).

`Wait` reads SDL's queue through `exp.PollEvents`, so ESC keeps working.
goxpyriment's own gamepad waits (`apparatus.GamePad`) poll SDL themselves and
throw away the other events, and they read neither triggers nor sticks.

A stick or an analog trigger answers when it reaches its `on` value (half its
travel for a trigger), which is after it starts to move. Its timestamp is that
moment. Reaction times to sticks or analog triggers are therefore not
comparable with those to buttons. A GMPD3's `TRIGGERLEFT` and `TRIGGERRIGHT`
are buttons, which this does not concern.
