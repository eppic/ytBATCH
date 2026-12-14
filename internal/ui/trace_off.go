//go:build !trace

package ui

// traceMark is a no-op in normal builds. Build with -tags trace to log
// startup timings (see trace_on.go).
func traceMark(string) {}
