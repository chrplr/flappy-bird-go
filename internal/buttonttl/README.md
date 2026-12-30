# Button triggers (`-button-ttl`)

The gamepad of the NeuroSpin MEG is an Arduino that emulates a USB keyboard
(keys a, b, x, y, l, r, u, d). It is not wired to the STI box, so on its own a
press leaves no trace in the recording. With `-button-ttl`, the MEG programs
also write a TTL code on the onset-marker device (`-ttl`) at each press:

```
-button-ttl "a=129,b=130,x=131,y=132,l=133,r=134,u=135,d=136"
-button-device /dev/input/by-id/usb-Arduino_LLC_Arduino_Leonardo-if02-event-kbd
```

or `button-ttl = "..."` and `button-device = "..."` at the top of `site.toml`.
Keys are the names accepted by the response-key flags (left, right, up, down,
space, a-z, 0-9; a digit also matches the same digit on the keypad); codes are
1-255, all different. A code that is also one of the program's own codes (a
stimulus, feedback or sync code) stops the program at the start. Only presses
write a code: releases and key repeats do not.

Every program that marks onsets has the flags, except MEG-display-calibration.
The programs receive the keys exactly as before.

**Linux only.** On Windows and macOS, a program given `-button-ttl` stops at
the start; without it, nothing changes.

## Setting up the device

`-button-device` is the response box's input device. Use its
`/dev/input/by-id/...-event-kbd` name, which stays the same across reboots and
USB ports, not `/dev/input/eventN`, which can change. To find it, plug the box
in and run `ls -l /dev/input/by-id/`. A program started with `-button-ttl` but
no `-button-device` lists the keyboards it finds. It also stops at the start
if the device lacks one of the mapped keys (a mouse, say).

The user running the programs needs read access to the device. On most Linux
systems this means being in the `input` group:

```
sudo usermod -aG input $USER     # then log out and in again
```

Only the named device writes codes: a key typed on the operator's keyboard
does not.

**Keyboard layout.** The codes are read before the OS applies its keyboard
layout, so the names are the keys of a US keyboard, which is what the gamepad
sends. The programs see the keys after the layout. With a US layout the two
agree. With a French (AZERTY) layout, the gamepad's `a` reaches the programs
as `q`, but `-button-ttl a=...` still matches it.

## How, and how late

A goroutine reads the device and writes the code as soon as the kernel
delivers the press. Unlike reading the keys through SDL, which only sees a key
when the program's main thread services its events, this does not depend on
what the program is doing: waiting, playing a movie, loading images. The
device is read, not grabbed, so SDL still receives the keys.

Each press is written to the -info.txt at the end of the run:

```
e button_ttl device: /dev/input/by-id/usb-Arduino_LLC_Arduino_Leonardo-if02-event-kbd "Arduino LLC Arduino Leonardo"
e button_ttl press: key=a code=129 sent=true event_ms=12345.678 write_ms=12345.712 lag_ms=0.034
e button_ttl stats: presses=42 lag_ms (write - kernel event time, n=42): min=0.020 median=0.040 max=0.310
```

(The figures in this example are made up.) `lag_ms` is the time from the
kernel's timestamp of the event to just before the code was written, both on
`CLOCK_MONOTONIC`. `write_ms` is that moment on the SDL clock (ms since SDL
started), the clock of the flip timestamps, and `event_ms` is the event moved
to the same clock (`write_ms - lag_ms`). `lag_ms` leaves out what comes before
the kernel: the gamepad's scanning and the USB polling interval (1 ms or
more). Measuring the whole delay, from the press to the edge on the STI
channel, needs an outside witness, such as one button also wired to a free
STI input.

`sent=false` means no code was written (no `-ttl` device). The presses are
still logged. The lines are written when the program ends normally (including
Esc). A program that stops on an error writes none.

MEG-retinotopy, MEG-left-right and MEG-button-press also put the press into
their CSV: on the row of each response, `press_event_ms` (the kernel's time,
as `event_ms` but from the start of the run) and `ttl_code` (the code). They
get the presses from `StartSession`, whose `Stop` returns them, and match
each SDL key-down to its press with `Match`.

## Reading the codes in the recording

Button codes and onset codes share the 8 lines. A press during the pulse of an
onset code (`-ttl-ms`, 5 ms by default), or an onset during the pulse of a
button code, replaces the code on the lines. Both rising edges are kept; the
first code is only cut short. Such cases are counted in the `marker stats` line
of the -info.txt (`overlaps=`).

On STI101 the value then steps from one code straight to another, without going
back to 0. MNE finds such a step only with:

```python
mne.find_events(raw, stim_channel="STI101", consecutive=True)
```

With the codes 129-136 suggested above, every press also raises line 7, so a
per-line channel (STI008) shows all the presses. No onset code of the programs
reaches 128 by default.
