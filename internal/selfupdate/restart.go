package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// ReadyFlag is the command line option that tells a freshly updated
// ytBATCH where to report that it runs: --updated=<file>.
const ReadyFlag = "--updated="

// ErrNoStart means the new version did not report that it runs.
var ErrNoStart = errors.New("the new version did not start")

// StartNew starts exe (the new version, already swapped in) and waits
// until it reports that it runs, or until timeout. On ErrNoStart the new
// process is ended, so Undo can put the old exe back.
func StartNew(ctx context.Context, exe string, timeout time.Duration) error {
	ready := readyPath()
	os.Remove(ready)
	defer os.Remove(ready)
	cmd := exec.Command(exe, ReadyFlag+ready)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: %v", ErrNoStart, err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(timeout)
	for {
		if _, err := os.Stat(ready); err == nil {
			return nil
		}
		select {
		case err := <-exited:
			// It may have written the file just before it ended.
			if _, err2 := os.Stat(ready); err2 == nil {
				return nil
			}
			return fmt.Errorf("%w (it ended: %v)", ErrNoStart, err)
		case <-deadline:
			stop(cmd, exited)
			return ErrNoStart
		case <-ctx.Done():
			stop(cmd, exited)
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func stop(cmd *exec.Cmd, exited chan error) {
	cmd.Process.Kill()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
	}
	time.Sleep(200 * time.Millisecond) // let Windows release the file
}

// readyPath is a file in the temp folder that only this update uses.
func readyPath() string {
	return fmt.Sprintf("%s%cytBATCH-update-%d-%d.ok", os.TempDir(), os.PathSeparator, os.Getpid(), time.Now().UnixNano())
}

// Ready reports to the old version that the new one runs: it creates the
// file the old one waits for.
func Ready(file string) error {
	if file == "" {
		return nil
	}
	return os.WriteFile(file, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// RemoveOld removes the old exe once the old version has ended; it keeps
// trying for a while.
func RemoveOld(exe string) {
	old := OldPath(exe)
	for range 120 {
		err := os.Remove(old)
		if err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
