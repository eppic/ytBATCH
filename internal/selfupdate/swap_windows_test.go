package selfupdate

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Windows lets a running exe be renamed, but not removed: the swap works
// while the old version runs, and Cleanup removes the old exe only after.
func TestSwapRunningExe(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "ytBATCH.exe")
	copyFile(t, self, exe)
	copyFile(t, self, NewPath(exe))
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "YTB_FAKE_NEW=hang")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	time.Sleep(500 * time.Millisecond)
	if err := Swap(exe, NewPath(exe)); err != nil {
		t.Fatalf("swap while running: %v", err)
	}
	Cleanup(exe)
	if _, err := os.Stat(OldPath(exe)); err != nil {
		t.Fatal("Cleanup removed the old exe while it runs (or it is gone)")
	}
	cmd.Process.Kill()
	cmd.Wait()
	time.Sleep(300 * time.Millisecond)
	RemoveOld(exe)
	if _, err := os.Stat(OldPath(exe)); !os.IsNotExist(err) {
		t.Errorf("the old exe stayed after it ended: %v", err)
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	out.Close()
}
