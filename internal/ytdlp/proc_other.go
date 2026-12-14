//go:build !windows

package ytdlp

import "os/exec"

func hideWindow(*exec.Cmd) {}
