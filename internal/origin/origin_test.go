// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE.txt).

package origin

import (
	"testing"

	"github.com/chrplr/goxpyriment/control"
)

// TestRecordWithoutFiles checks that Record is safe before Initialize, and
// with no experiment at all, as in the programs' unit tests.
func TestRecordWithoutFiles(t *testing.T) {
	Record(nil, 1)
	Record(&control.Experiment{}, 1)
}
