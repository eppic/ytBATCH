//go:build trace

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var traceMu sync.Mutex

// traceMark appends the time since process start to ytbatch-trace.txt next
// to the exe. Only in builds with -tags trace.
func traceMark(what string) {
	traceMu.Lock()
	defer traceMu.Unlock()
	exe, err := os.Executable()
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(filepath.Dir(exe), "ytbatch-trace.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%-22s %7.1f ms\n", what, float64(time.Since(processStart()).Microseconds())/1000)
}
