//go:build trace

package ui

import "time"

// traceInit is the fallback start time: when the Go package was initialized.
var traceInit = time.Now()
