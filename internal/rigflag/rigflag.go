// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package rigflag gives the MEG programs the -rig flag: an fmri-gym rig file
// that sets, for this run, what rig2toml would write into the site file (the
// monitor, the screen's geometry, the photodiode square, the TTL device...).
//
//	control.SetDefaultConfigFile(rigflag.ConfigFile())  // in place of siteconfig.Default()
//	exp := control.NewExperimentFromFlags(...)
//	defer exp.End()
//	rigflag.Record(exp)
//
// Without -rig, ConfigFile is siteconfig.Default() and nothing changes. With
// it, the program reads its flag defaults from a copy of the site file with
// the rig's settings in its top level (see rig.ConfigFile): the command line
// wins over a [program] table of the site file, which wins over the rig, which
// wins over the site file's top level.
//
// goxpyriment parses the command line inside NewExperimentFromFlags, after the
// default of -config is set: ConfigFile finds -rig in os.Args itself, and
// Record checks that the flag package found the same.
//
// It also gives them -results-dir, the folder of the data files, which rig2toml
// and -rig set from the rig file's data_root (<data_root>/dbp_meg). goxpyriment
// takes the folder from $GOXPY_DATA before the command line is parsed, so
// ConfigFile finds -results-dir itself too, in os.Args or the site file, and
// sets $GOXPY_DATA to it, as an absolute path from the folder the program
// starts in. -results-dir on the command line wins over $GOXPY_DATA, which
// wins over the site file's results-dir: a session script that exports
// GOXPY_DATA chooses for that session, the site file for the PC.
package rigflag

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/chrplr/goxpyriment/config"
	"github.com/chrplr/goxpyriment/control"
	"github.com/chrplr/goxpyriment/results"

	"github.com/chrplr/flappy-bird-go/internal/rig"
	"github.com/chrplr/flappy-bird-go/internal/siteconfig"
)

// FlagName is the flag.
const FlagName = "rig"

// ResultsDirFlag is the folder of the data files, in place of $GOXPY_DATA.
const ResultsDirFlag = "results-dir"

var (
	flagRig        *string
	flagResultsDir *string
	scanned        string   // the -rig that ConfigFile found in os.Args
	resultsDir     string   // the -results-dir that ConfigFile found
	lines          []string // what Record writes into the -info.txt
)

// ConfigFile registers -rig and returns the file the program reads its flag
// defaults from: siteconfig.Default(), or, with -rig, that site file with the
// rig file merged into it. It prints the merge on stderr. A bad rig file, or
// -rig with -config, is fatal: the run would not use the settings asked for.
func ConfigFile() string {
	flagRig = flag.String(FlagName, "",
		"fmri-gym rig file (JSON): its monitor, screen geometry, photodiode square, TTL device... replace the site file's top-level settings for this run (see cmd/rig2toml/README.md)")
	flagResultsDir = flag.String("results-dir", "",
		"folder of the data files; relative, from the folder the program starts in. On the command line it wins over $GOXPY_DATA, in the site file $GOXPY_DATA wins over it (rig2toml and -rig set it to the rig file's data_root/dbp_meg)")
	path, l, err := configFile(os.Args[1:], os.Args[0], siteconfig.Default(), cacheDir())
	if err != nil {
		log.Fatal(err)
	}
	var fromCommandLine bool
	if resultsDir, fromCommandLine, err = resultsDirOf(os.Args[1:], path, programName(os.Args[0])); err != nil {
		log.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	source := "the site file"
	if scanned != "" {
		source = "the site file with -rig"
	}
	dir, line := dataDir(resultsDir, fromCommandLine, source, os.Getenv(results.EnvDataDir), cwd)
	if dir != "" {
		os.Setenv(results.EnvDataDir, dir)
	}
	if line != "" {
		l = append(l, line)
	}
	for _, line := range l {
		fmt.Fprintln(os.Stderr, line)
	}
	lines = l
	return path
}

// Record writes the merge into the run's -info.txt, after checking that the
// -rig parsed by NewExperimentFromFlags is the one ConfigFile found.
func Record(exp *control.Experiment) {
	if flagRig == nil {
		log.Fatal("rigflag.Record without rigflag.ConfigFile")
	}
	if *flagRig != scanned {
		log.Fatalf("-rig %q was read as %q: give -rig FILE before the other arguments", *flagRig, scanned)
	}
	if *flagResultsDir != resultsDir {
		log.Fatalf("-results-dir %q was read as %q: give -results-dir DIR before the other arguments", *flagResultsDir, resultsDir)
	}
	for _, line := range lines {
		exp.AddExperimentInfo(line)
	}
}

// configFile is ConfigFile for the command line args of the program exe, whose
// site file is site ("" for none), writing the merged file into dir.
func configFile(args []string, exe, site, dir string) (string, []string, error) {
	a := scan(args)
	scanned = a.rig
	if a.rig == "" {
		return site, nil, nil
	}
	if a.config {
		return "", nil, fmt.Errorf("-rig with -%s: the rig file is merged into this PC's site file; "+
			"to use another site file, set $%s to it", config.FlagName, siteconfig.EnvVar)
	}
	var monitor rig.Size
	if a.resolution != "" {
		m, err := rig.ParseSize(a.resolution)
		if err != nil {
			return "", nil, fmt.Errorf("-resolution: %v", err)
		}
		monitor = m
	}
	path, l, err := rig.ConfigFile(site, a.rig, programName(exe), dir, monitor)
	if err != nil {
		return "", nil, fmt.Errorf("-rig %s: %v", a.rig, err)
	}
	return path, l, nil
}

// resultsDirOf is the -results-dir of the command line args, even "", else
// that of the file the program reads its flag defaults from (that of -config,
// else path, "" for none), as the flag package will find it: the program's
// table, else the top level. fromCommandLine says which.
func resultsDirOf(args []string, path, program string) (dir string, fromCommandLine bool, err error) {
	a := scan(args)
	if a.resultsDirSet {
		return a.resultsDir, true, nil
	}
	if a.config {
		path = a.configFile
	}
	if path == "" {
		return "", false, nil
	}
	values, err := config.Load(path, program)
	if err != nil {
		return "", false, err
	}
	return values[ResultsDirFlag], false, nil
}

// dataDir chooses the folder of the data files from the -results-dir flagDir
// (given on the command line, or else from source, the file the program reads
// its flag defaults from) and $GOXPY_DATA env:
// flagDir from the command line, else env, else flagDir from the site file. It
// returns the folder to set $GOXPY_DATA to, absolute from cwd ("" to leave
// $GOXPY_DATA as it is), and the line for the -info.txt ("" for none).
func dataDir(flagDir string, fromCommandLine bool, source, env, cwd string) (dir, line string) {
	envSet := strings.TrimSpace(env) != ""
	switch {
	case flagDir == "":
		return "", ""
	case !fromCommandLine && envSet:
		return "", fmt.Sprintf("results-dir: %s of %s not used: $%s is set (%s)", flagDir, source, results.EnvDataDir, env)
	}
	dir = flagDir
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(cwd, dir)
	}
	dir = filepath.Clean(dir)
	how := source
	if fromCommandLine {
		how = "the command line"
		if envSet {
			how += ", in place of $" + results.EnvDataDir
		}
	}
	return dir, fmt.Sprintf("results-dir: %s (%s)", dir, how)
}

// scanned flags: the values of -rig, -resolution, -results-dir and -config,
// and whether -results-dir and -config are given.
type args struct {
	rig, resolution, resultsDir, configFile string
	resultsDirSet, config                   bool
}

// scan finds -rig, -resolution, -results-dir and -config in the command line,
// in any of the flag package's forms (-f v, -f=v, --f v, --f=v), up to "--".
// The last one wins, as in the flag package.
func scan(argv []string) args {
	var a args
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		var dst *string
		switch name {
		case FlagName:
			dst = &a.rig
		case "resolution":
			dst = &a.resolution
		case ResultsDirFlag:
			a.resultsDirSet = true
			dst = &a.resultsDir
		case config.FlagName:
			a.config = true
			dst = &a.configFile
		default:
			continue
		}
		if !hasValue && i+1 < len(argv) {
			i++
			value = argv[i]
		}
		*dst = value
	}
	return a
}

// programName is the program's table in the site file: the name of its
// executable, without ".exe" (as goxpyriment's control names it).
func programName(exe string) string {
	base := filepath.Base(strings.ReplaceAll(exe, `\`, "/"))
	if ext := filepath.Ext(base); strings.EqualFold(ext, ".exe") {
		base = strings.TrimSuffix(base, ext)
	}
	return base
}

// cacheDir is where the merged site files go: the user's cache folder, else
// the temporary folder.
func cacheDir() string {
	if d, err := os.UserCacheDir(); err == nil {
		return filepath.Join(d, "DBP_MEG")
	}
	return filepath.Join(os.TempDir(), "DBP_MEG")
}
