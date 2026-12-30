// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package rig

// The site file with a rig file merged into it, for the -rig flag of the MEG
// programs: goxpyriment reads the flag defaults from it in place of the site
// file. The rig's settings replace the site file's top-level keys of the same
// name; the [program] tables still override them, and the command line
// overrides everything.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/chrplr/goxpyriment/config"
	"github.com/pelletier/go-toml/v2"
)

// MonitorHint is the -rig flag's advice for a photodiode square that cannot be
// converted to screen pixels (see Convert).
const MonitorHint = "set resolution (the monitor's mode) in the site file, or give -resolution,"

// ConfigFile merges the rig file at rigPath into the site file at sitePath
// ("" when there is none) and writes the result into dir, as
// rig-<checksum>.toml: a file named after its content, so that the path
// recorded in a run's -info.txt keeps naming what that run read. program is
// the program's table in the site file, which gives the monitor's resolution
// when monitor is the zero size (see Convert). It returns the file and the
// lines that record the merge, for stderr and the -info.txt.
//
// The file is written only once goxpyriment's config reads back from it, for
// the top level and for every table of the site file, what the site file gives
// with the rig's settings in place of its own.
func ConfigFile(sitePath, rigPath, program, dir string, monitor Size) (string, []string, error) {
	data, err := os.ReadFile(rigPath)
	if err != nil {
		return "", nil, err
	}
	h := sha256.Sum256(data)
	sum := hex.EncodeToString(h[:])

	var site []byte
	doc := map[string]any{}
	if sitePath != "" {
		if site, err = os.ReadFile(sitePath); err != nil {
			return "", nil, fmt.Errorf("site file: %v", err)
		}
		if err := toml.Unmarshal(site, &doc); err != nil {
			return "", nil, fmt.Errorf("%s: %v", sitePath, err)
		}
		if monitor == (Size{}) {
			values, err := config.Load(sitePath, program)
			if err != nil {
				return "", nil, err
			}
			if r := values["resolution"]; r != "" {
				if monitor, err = ParseSize(r); err != nil {
					return "", nil, fmt.Errorf("%s: resolution: %v", sitePath, err)
				}
			}
		}
	}
	conv, err := Convert(data, rigPath, monitor, MonitorHint)
	if err != nil {
		return "", nil, err
	}

	// The tables' own keys, before the rig's settings go into the top level.
	tables := map[string]map[string]any{}
	for k, v := range doc {
		if t, ok := v.(map[string]any); ok {
			tables[k] = t
		}
	}
	var replaced []string
	for _, s := range conv.Settings {
		if _, isTable := tables[s.Key]; isTable {
			return "", nil, fmt.Errorf("%s: [%s] is a table, but the rig file sets the flag %s", sitePath, s.Key, s.Key)
		}
		if _, ok := doc[s.Key]; ok {
			replaced = append(replaced, s.Key)
		}
		doc[s.Key] = s.Value
	}
	sort.Strings(replaced)

	body, err := toml.Marshal(doc)
	if err != nil {
		return "", nil, err
	}
	abs := rigPath
	if a, err := filepath.Abs(rigPath); err == nil {
		abs = a
	}
	siteName := sitePath
	if a, err := filepath.Abs(sitePath); err == nil && sitePath != "" {
		siteName = a
	}
	if siteName == "" {
		siteName = "no site file"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Written by the -rig flag of the DBP_MEG programs; do not edit, it is made again at each run.\n")
	fmt.Fprintf(&b, "# site file: %s\n", oneLine(siteName))
	fmt.Fprintf(&b, "# rig file: %s (sha256 %s)\n", oneLine(abs), sum)
	for _, line := range conv.Comments {
		b.WriteString("# " + line + "\n")
	}
	for _, s := range conv.Settings {
		fmt.Fprintf(&b, "# from the rig: %s = %s  (%s)\n", s.Key, TOMLValue(s.Value), oneLine(s.From))
	}
	if len(replaced) > 0 {
		fmt.Fprintf(&b, "# replaced in the site file's top level: %s\n", strings.Join(replaced, ", "))
	}
	b.WriteString("\n")
	b.Write(body)
	text := []byte(b.String())

	hs := sha256.Sum256(text)
	path := filepath.Join(dir, "rig-"+hex.EncodeToString(hs[:])[:12]+".toml")
	if err := writeOnce(path, text); err != nil {
		return "", nil, err
	}
	if err := checkMerged(path, sitePath, conv.Settings, tables); err != nil {
		os.Remove(path)
		return "", nil, err
	}

	lines := []string{fmt.Sprintf("rig: %s (sha256 %s)", abs, sum)}
	if len(replaced) > 0 {
		lines = append(lines, fmt.Sprintf("rig: replaces in %s: %s", filepath.Base(sitePath), strings.Join(replaced, ", ")))
	}
	for _, c := range conv.Comments {
		if strings.HasPrefix(c, "not converted: ") {
			lines = append(lines, "rig: "+c)
		}
	}
	for _, w := range conv.Warnings {
		lines = append(lines, "rig: warning: "+w)
	}
	return path, lines, nil
}

// checkMerged checks that goxpyriment's config reads from the merged file at
// path what the site file gives, with the rig's settings in place of the
// top-level keys, for the top level and for each of the site file's tables.
func checkMerged(path, sitePath string, settings []Setting, tables map[string]map[string]any) error {
	names := []string{""}
	for t := range tables {
		names = append(names, t)
	}
	sort.Strings(names)
	for _, t := range names {
		want := map[string]string{}
		if sitePath != "" {
			var err error
			if want, err = config.Load(sitePath, t); err != nil {
				return err
			}
		}
		for _, s := range settings {
			if _, own := tables[t][s.Key]; t == "" || !own {
				want[s.Key] = FlagValue(s.Value)
			}
		}
		got, err := config.Load(path, t)
		if err != nil {
			return fmt.Errorf("the merged site file does not read back: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			where := "the top level"
			if t != "" {
				where = "[" + t + "]"
			}
			return fmt.Errorf("the merged site file does not give back, for %s, what the site file and the rig file give:\n got %v\nwant %v",
				where, got, want)
		}
	}
	return nil
}

// writeOnce writes text to path, unless the file is there with that content.
func writeOnce(path string, text []byte) error {
	if old, err := os.ReadFile(path); err == nil && string(old) == string(text) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".rig-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // after the rename, there is nothing to remove
	if _, err := tmp.Write(text); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
