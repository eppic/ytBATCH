//go:build trace

package ui

import (
	"time"

	"golang.org/x/sys/windows"
)

// processStart returns when Windows created the process, so the trace also
// covers loading the exe and the Go runtime.
func processStart() time.Time {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &creation, &exit, &kernel, &user); err != nil {
		return traceInit
	}
	return time.Unix(0, creation.Nanoseconds())
}
