// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package rig

// The block rig2toml keeps at the top of the site file. Everything outside it
// is the PC's own and is kept byte for byte.

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	BeginMarker = "# BEGIN rig2toml"
	EndMarker   = "# END rig2toml"
)

// headerSum finds the rig file's checksum in the block's first line.
var headerSum = regexp.MustCompile(`sha256 ([0-9a-f]{64})`)

// RenderBlock writes the block for the conversion c of the rig file rigPath,
// whose checksum is sum, written on date.
func RenderBlock(c Conversion, rigPath, sum, date string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: from %s (sha256 %s), written %s\n", BeginMarker, oneLine(rigPath), sum, date)
	b.WriteString("# Do not edit this block: change the rig file and run rig2toml again\n")
	b.WriteString("# (cmd/rig2toml/README.md). A key set below the block is refused; a\n")
	b.WriteString("# [program] table may override one for that program.\n")
	for _, line := range c.Comments {
		b.WriteString("# " + line + "\n")
	}
	for _, s := range c.Settings {
		fmt.Fprintf(&b, "%s = %s  # %s\n", s.Key, TOMLValue(s.Value), oneLine(s.From))
	}
	b.WriteString(EndMarker + "\n")
	return b.String()
}

// blockSpan is where the block is in a site file: [start, end) in bytes, whole
// lines. found is false when the file has no block.
type blockSpan struct {
	start, end int
	header     string // the BEGIN line
	found      bool
}

// findBlock locates the block in text. A BEGIN without its END, or a second
// block, is an error: the file was edited by hand.
func findBlock(text []byte) (blockSpan, error) {
	var sp blockSpan
	off, inside := 0, false
	for _, line := range bytes.SplitAfter(text, []byte("\n")) {
		trimmed := strings.TrimRight(string(line), "\r\n")
		switch {
		case strings.HasPrefix(trimmed, BeginMarker):
			if inside || sp.found {
				return blockSpan{}, fmt.Errorf("a second %q line: keep one block", BeginMarker)
			}
			inside, sp.start, sp.header = true, off, trimmed
		case strings.HasPrefix(trimmed, EndMarker):
			if !inside {
				return blockSpan{}, fmt.Errorf("%q without %q before it", EndMarker, BeginMarker)
			}
			inside, sp.end, sp.found = false, off+len(line), true
		}
		off += len(line)
	}
	if inside {
		return blockSpan{}, fmt.Errorf("%q without %q after it", BeginMarker, EndMarker)
	}
	return sp, nil
}

// newFileHeader opens a site file that rig2toml creates.
const newFileHeader = "\n# Site file of this PC (see site.example.toml for every setting). The\n" +
	"# block above comes from the rig file; add this PC's other settings below it.\n"

// Splice returns the site file old (nil: no file yet) with the block in it:
// in place of the one it has, else at the top, before any [program] table. It
// refuses a key set both by the block and at the top level outside it, and
// returns the [program] tables that override a key of the block.
func Splice(old []byte, block string, keys []string) (out []byte, overrides []string, err error) {
	sp, err := findBlock(old)
	if err != nil {
		return nil, nil, err
	}
	var before, after []byte
	switch {
	case old == nil:
		after = []byte(newFileHeader)
	case sp.found:
		before, after = old[:sp.start], old[sp.end:]
	default:
		after = old
		if len(after) > 0 {
			after = append([]byte("\n"), after...)
		}
	}
	// The rest of the file, without the block: what is set there.
	rest := append(append([]byte{}, before...), after...)
	doc, err := DecodeTOML(rest)
	if err != nil {
		return nil, nil, err
	}
	inBlock := map[string]bool{}
	for _, k := range keys {
		inBlock[k] = true
	}
	var twice []string
	for k, v := range doc {
		if sub, isTable := v.(map[string]any); isTable {
			for sk := range sub {
				if inBlock[sk] {
					overrides = append(overrides, fmt.Sprintf("[%s] %s", k, sk))
				}
			}
		} else if inBlock[k] {
			twice = append(twice, k)
		}
	}
	if len(twice) > 0 {
		sort.Strings(twice)
		return nil, nil, fmt.Errorf("set both by the rig file and in the site file outside the block: %s; "+
			"remove them from the site file (the rig file now sets them), or from the rig file",
			strings.Join(twice, ", "))
	}
	sort.Strings(overrides)
	out = append(append(append([]byte{}, before...), block...), after...)
	return out, overrides, nil
}

// DecodeTOML reads the site file outside the block.
func DecodeTOML(text []byte) (map[string]any, error) {
	var doc map[string]any
	if err := toml.Unmarshal(text, &doc); err != nil {
		return nil, fmt.Errorf("the site file outside the block is not valid TOML: %v", err)
	}
	return doc, nil
}

// FlagValue is v as goxpyriment's config hands it to the flag: what the site
// file must give back for the key.
func FlagValue(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	case string:
		return x
	}
	panic(fmt.Sprintf("rig: no flag value for %T", v))
}

// BlockSum is the rig file checksum written in the site file's block, "" when
// the file has no block (or no checksum in it).
func BlockSum(text []byte) (string, error) {
	sp, err := findBlock(text)
	if err != nil || !sp.found {
		return "", err
	}
	if m := headerSum.FindStringSubmatch(sp.header); m != nil {
		return m[1], nil
	}
	return "", nil
}

// OutsideBlock is the site file's TOML without the block.
func OutsideBlock(site []byte) (map[string]any, error) {
	sp, err := findBlock(site)
	if err != nil {
		return nil, err
	}
	rest := site
	if sp.found {
		rest = append(append([]byte{}, site[:sp.start]...), site[sp.end:]...)
	}
	return DecodeTOML(rest)
}
