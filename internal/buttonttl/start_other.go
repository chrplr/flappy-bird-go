// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

//go:build !linux

package buttonttl

import (
	"strings"

	"github.com/chrplr/goxpyriment/control"
)

// StartSession does nothing without -button-ttl. With it, it fails: the
// button triggers read a Linux input device. See the Linux version for the
// rest.
func StartSession(exp *control.Experiment, used map[int]string) (*Session, error) {
	if strings.TrimSpace(spec()) == "" {
		return &Session{}, nil
	}
	return &Session{}, errNotLinux
}
