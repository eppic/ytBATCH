package shortcut

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteRead(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Jörg's ytBATCH", "ytBATCH.exe")
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("MZ"), 0o755)
	lnk := filepath.Join(dir, "links", "ytBATCH.lnk")
	if err := Write(lnk, Link{Target: target, Dir: filepath.Dir(target)}); err != nil {
		t.Fatal(err)
	}
	l, err := Read(lnk)
	if err != nil {
		t.Fatal(err)
	}
	// The temp folder may come in its short 8.3 form (RUNNER~1).
	same := func(a, b string) bool {
		fa, err1 := os.Stat(a)
		fb, err2 := os.Stat(b)
		return err1 == nil && err2 == nil && os.SameFile(fa, fb)
	}
	if !same(l.Target, target) || !same(l.Dir, filepath.Dir(target)) || !same(l.Icon, target) {
		t.Errorf("read back %+v", l)
	}
	if _, err := Read(filepath.Join(dir, "missing.lnk")); err == nil {
		t.Error("reading a missing shortcut gave no error")
	}
	if len(Places()) == 0 {
		t.Errorf("places %v", Places())
	}
}
