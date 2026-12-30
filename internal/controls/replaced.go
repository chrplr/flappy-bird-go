// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package controls

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chrplr/goxpyriment/config"
)

// replacedFlags are the key flags that -controls replaced in the running
// program, in the order of the actions they stood for (see Flags).
var replacedFlags []string

// checkReplaced refuses a site file that still sets, at its top level, a key
// flag that -controls replaced in program, when nothing sets -controls.
// goxpyriment ignores a top-level key that a program has no flag for (it may
// be meant for another program), so such a program would silently wait for
// its default keys, and the response buttons the site file names would never
// answer. A top-level key left there is fine once the program sets controls
// in its table.
//
// replaced are the former flags in action order: "left-key", "right-key" stood
// for actions 0 and 1; "resp-keys" was a comma-separated list, actions 0, 1...
func checkReplaced(fs *flag.FlagSet, replaced []string, program string) error {
	if len(replaced) == 0 {
		return nil
	}
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "controls" })
	if set {
		return nil
	}
	cf := fs.Lookup(config.FlagName)
	if cf == nil || cf.Value.String() == "" {
		return nil
	}
	path := cf.Value.String()
	top, err := config.Load(path, "")
	if err != nil {
		return err
	}
	// The suggested controls: the keys the file gives, and, for an action
	// whose flag it leaves out, the program's default controls.
	var def *Map
	if f := fs.Lookup("controls"); f != nil {
		def, _ = Parse(f.DefValue)
	}
	defaultOf := func(a int) string {
		if def == nil || len(def.controls(a)) == 0 {
			return ""
		}
		return def.controls(a)[0]
	}
	var found, controls []string
	add := func(key string, a int) {
		if key = strings.TrimSpace(key); key != "" {
			controls = append(controls, fmt.Sprintf("%s: %d", strconv.Quote(key), a))
		}
	}
	action := 0
	for _, name := range replaced {
		v, ok := top[name]
		if ok {
			found = append(found, fmt.Sprintf("%s = %q", name, v))
		}
		switch {
		case name == "resp-keys" && ok: // a list: one key per action
			for _, k := range strings.Split(v, ",") {
				add(k, action)
				action++
			}
		case name == "resp-keys":
			for ; defaultOf(action) != ""; action++ {
				add(defaultOf(action), action)
			}
		case ok:
			add(v, action)
			action++
		default:
			add(defaultOf(action), action)
			action++
		}
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf("%s: %s, at the top of the file, no longer set the response buttons of %s, "+
		"which would wait for its default keys: add to the file\n\n[%s]\ncontrols = '{\"controls\": {%s}}'\n\n"+
		"(see \"Response buttons\" in the README of the repository)",
		path, strings.Join(found, ", "), program, program, strings.Join(controls, ", "))
}

// programName is the program's name, as goxpyriment names its table in the
// site file: the base name of its executable, without .exe.
func programName() string {
	base := filepath.Base(strings.ReplaceAll(os.Args[0], `\`, "/"))
	if ext := filepath.Ext(base); strings.EqualFold(ext, ".exe") {
		return strings.TrimSuffix(base, ext)
	}
	return base
}
