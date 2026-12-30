// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

// Package siteconfig locates the site file of this PC: site.toml at the root
// of the repository, which sets the defaults of the flags of the MEG programs
// (the monitor, the TTL device, the keys of the response buttons...) through
// goxpyriment's -config. See site.example.toml.
//
// It uses only the standard library, so that tools without a display can use
// it without goxpyriment's control package (and SDL).
package siteconfig

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	// FileName is the site file, at the root of the repository.
	FileName = "site.toml"
	// EnvVar names another site file; set to "", no site file at all.
	EnvVar = "DBP_MEG_CONFIG"

	binDir = "bin"
)

// RootDir returns the root of the repository: flagDir if it is set (relative
// to cwd), else the parent of the bin/ folder that holds the executable exe,
// directly or, on macOS, inside bin/<name>.app/Contents/MacOS/, else cwd (go
// run builds the executable in a temporary folder).
func RootDir(flagDir, exe, cwd string) string {
	switch {
	case flagDir != "" && filepath.IsAbs(flagDir):
		return filepath.Clean(flagDir)
	case flagDir != "":
		return filepath.Join(cwd, flagDir)
	case exe == "":
		return cwd
	}
	dir := filepath.Dir(exe)
	if filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
		if app := filepath.Dir(filepath.Dir(dir)); strings.HasSuffix(app, ".app") {
			dir = filepath.Dir(app)
		}
	}
	if filepath.Base(dir) == binDir {
		return filepath.Dir(dir)
	}
	return cwd
}

// Path returns the site file of the repository at root: $DBP_MEG_CONFIG if it
// is set (even to a file that does not exist, so that the program says so),
// else root/site.toml if it exists, else "" (no site file).
func Path(root string) string {
	if path, ok := os.LookupEnv(EnvVar); ok {
		return path
	}
	path := filepath.Join(root, FileName)
	if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() {
		return path
	}
	return ""
}

// Root returns the root of the repository of the running program, found from
// its own location (see RootDir).
func Root() string {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		exe = ""
	}
	cwd, _ := os.Getwd()
	return RootDir("", exe, cwd)
}

// Default returns the site file of the running program (see Root). The MEG
// programs pass it to control.SetDefaultConfigFile.
func Default() string {
	return Path(Root())
}
