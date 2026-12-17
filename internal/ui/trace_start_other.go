//go:build trace && !windows

package ui

import "time"

func processStart() time.Time { return traceInit }
