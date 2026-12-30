// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package buttonttl

// evCodes gives the Linux key code (linux/input-event-codes.h) of each name
// that keys.Parse accepts. These are key positions of a US keyboard, which is
// what a USB keyboard such as the Arduino gamepad sends, whatever the layout
// the OS applies afterwards (see README.md).
var evCodes = map[string]uint16{
	"left": 105, "right": 106, "up": 103, "down": 108, "space": 57,

	"1": 2, "2": 3, "3": 4, "4": 5, "5": 6, "6": 7, "7": 8, "8": 9, "9": 10, "0": 11,

	"q": 16, "w": 17, "e": 18, "r": 19, "t": 20, "y": 21, "u": 22, "i": 23, "o": 24, "p": 25,
	"a": 30, "s": 31, "d": 32, "f": 33, "g": 34, "h": 35, "j": 36, "k": 37, "l": 38,
	"z": 44, "x": 45, "c": 46, "v": 47, "b": 48, "n": 49, "m": 50,
}

// kpCodes gives the keypad key of each digit, as keys.Keypad does for the
// response keys: a box may send either.
var kpCodes = map[string]uint16{
	"7": 71, "8": 72, "9": 73, "4": 75, "5": 76, "6": 77, "1": 79, "2": 80, "3": 81, "0": 82,
}
