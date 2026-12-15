//go:build !windows

package ytdlp

import (
	"os/exec"
	"syscall"
)

// hideWindow puts yt-dlp into a process group of its own, so cancelling
// also ends ffmpeg.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
