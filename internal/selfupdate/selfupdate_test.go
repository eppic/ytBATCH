package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain also plays the new version for TestStartNew: with
// YTB_FAKE_NEW set, the test binary reports that it runs ("ready"), or
// ends at once ("crash"), or hangs ("hang").
func TestMain(m *testing.M) {
	if mode := os.Getenv("YTB_FAKE_NEW"); mode != "" {
		for _, a := range os.Args[1:] {
			if f, ok := strings.CutPrefix(a, ReadyFlag); ok && mode == "ready" {
				Ready(f)
				time.Sleep(time.Second)
			}
		}
		if mode == "hang" {
			time.Sleep(time.Minute)
		}
		os.Exit(3)
	}
	os.Exit(m.Run())
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		release, current string
		want             bool
	}{
		{"3.0.1", "3.0.0", true},
		{"3.0.0", "2.9.3", true},
		{"2.9.3", "3.0.0", false},
		{"3.0.0", "3.0.0", false},
		{"3.0.0", "3.0.0-beta.2", true},
		{"3.0.0-beta.2", "3.0.0", false},
		{"3.0.0-beta.10", "3.0.0-beta.2", true},
		{"3.0.0-beta.2", "3.0.0-beta.1", true},
		{"3.0.0-rc.1", "3.0.0-beta.9", true},
		{"3.0.0-beta.1", "3.0.0-dev", false}, // dev builds are never updated to a beta
		{"3.1", "3.0.9", true},
		{"v3.0.1", "3.0.0", true},
		{"nonsense", "3.0.0", false},
		{"3.0.1", "nonsense", false},
		{"3.0.0-beta.1.1", "3.0.0-beta.1", true},
	} {
		if got := Newer(c.release, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.release, c.current, got, c.want)
		}
	}
	if !IsPrerelease("3.0.0-beta.1") || !IsPrerelease("3.0.0-dev") || IsPrerelease("3.0.0") {
		t.Error("IsPrerelease")
	}
}

// fakeGitHub serves releases: latest is the "latest" redirect (or none),
// list is the API answer, files are the release downloads.
func fakeGitHub(t *testing.T, latest string, list string, files map[string]string) Source {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/eppic/ytBATCH/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if latest == "" {
			http.Redirect(w, r, "/eppic/ytBATCH/releases", http.StatusFound)
			return
		}
		http.Redirect(w, r, "/eppic/ytBATCH/releases/tag/"+latest, http.StatusFound)
	})
	mux.HandleFunc("/repos/eppic/ytBATCH/releases", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, list)
	})
	mux.HandleFunc("/eppic/ytBATCH/releases/download/", func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/eppic/ytBATCH/releases/download/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return Source{Web: srv.URL + "/eppic/ytBATCH", API: srv.URL + "/repos/eppic/ytBATCH", Agent: "test", Client: srv.Client()}
}

func TestLatest(t *testing.T) {
	list := `[{"tag_name":"3.0.0-beta.3","draft":true},{"tag_name":"3.0.0-beta.2"},{"tag_name":"3.0.0-beta.10"},{"tag_name":"2.9.3"},{"tag_name":"odd"}]`
	s := fakeGitHub(t, "2.9.3", list, nil)
	ctx := context.Background()
	if v, err := s.Latest(ctx, "3.0.0"); err != nil || v != "2.9.3" {
		t.Errorf("final: %q, %v", v, err)
	}
	if v, err := s.Latest(ctx, "3.0.0-beta.1"); err != nil || v != "3.0.0-beta.10" {
		t.Errorf("beta: %q, %v (drafts and odd tags do not count)", v, err)
	}
	if v, err := fakeGitHub(t, "", "[]", nil).Latest(ctx, "3.0.0"); err != nil || v != "" {
		t.Errorf("no release: %q, %v", v, err)
	}
}

func TestLatestOffline(t *testing.T) {
	s := GitHub("test")
	s.Web = "http://127.0.0.1:1" // nothing listens there
	if _, err := s.Latest(context.Background(), "3.0.0"); !errors.Is(err, ErrOffline) {
		t.Errorf("err = %v, want ErrOffline", err)
	}
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func TestDownload(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "ytBATCH.exe")
	body := "MZ the new program"
	files := map[string]string{
		"3.0.1/SHA256SUMS.txt":        sum("other") + "  ytBATCH-Portable-x64.zip\n" + sum(body) + "  ytBATCH-Setup-x64.exe\n",
		"3.0.1/ytBATCH-Setup-x64.exe": body,
		"3.0.2/SHA256SUMS.txt":        sum("something else") + "  ytBATCH-Setup-x64.exe\n",
		"3.0.2/ytBATCH-Setup-x64.exe": body,
		"3.0.3/SHA256SUMS.txt":        sum(body) + "  ytBATCH-Setup-arm64.exe\n",
	}
	s := fakeGitHub(t, "3.0.1", "[]", files)
	var last int64
	p, err := s.Download(context.Background(), "3.0.1", "amd64", exe, func(done, total int64) { last = done })
	if err != nil || p != NewPath(exe) || last != int64(len(body)) {
		t.Fatalf("download: %q, %v, progress %d", p, err, last)
	}
	if b, _ := os.ReadFile(p); string(b) != body {
		t.Errorf("new exe holds %q", b)
	}
	for _, tag := range []string{"3.0.2", "3.0.3", "3.0.4"} {
		if _, err := s.Download(context.Background(), tag, "amd64", exe, nil); err == nil {
			t.Errorf("%s: no error", tag)
		}
		if _, err := os.Stat(downloadPath(exe)); !os.IsNotExist(err) {
			t.Errorf("%s: the download stayed", tag)
		}
	}
}

func TestSwapAndUndo(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "ytBATCH.exe")
	os.WriteFile(exe, []byte("old"), 0o755)
	os.WriteFile(NewPath(exe), []byte("new"), 0o755)
	os.WriteFile(OldPath(exe), []byte("older"), 0o755) // left from an earlier update
	if err := Swap(exe, NewPath(exe)); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	if read(exe) != "new" || read(OldPath(exe)) != "old" {
		t.Fatalf("after swap: exe %q, old %q", read(exe), read(OldPath(exe)))
	}
	if err := Undo(exe); err != nil {
		t.Fatal(err)
	}
	if read(exe) != "old" {
		t.Fatalf("after undo: exe %q", read(exe))
	}
	if _, err := os.Stat(OldPath(exe)); !os.IsNotExist(err) {
		t.Error("undo left the old file")
	}
	// A failed second step puts the old exe back.
	if err := Swap(exe, filepath.Join(dir, "missing")); err == nil || read(exe) != "old" {
		t.Errorf("swap with a missing new exe: %v, exe %q", err, read(exe))
	}
}

func TestCleanup(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "ytBATCH.exe")
	for _, p := range []string{OldPath(exe), NewPath(exe), downloadPath(exe)} {
		os.WriteFile(p, nil, 0o644)
	}
	Cleanup(exe)
	if _, err := os.Stat(OldPath(exe)); !os.IsNotExist(err) {
		t.Error("the old exe stayed")
	}
	if _, err := os.Stat(NewPath(exe)); err != nil {
		t.Error("a fresh new exe was removed: another ytBATCH may be updating")
	}
	old := time.Now().Add(-2 * time.Hour)
	os.Chtimes(NewPath(exe), old, old)
	os.Chtimes(downloadPath(exe), old, old)
	Cleanup(exe)
	if _, err := os.Stat(NewPath(exe)); !os.IsNotExist(err) {
		t.Error("an old new exe stayed")
	}
}

func TestStartNew(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		mode string
		ok   bool
	}{{"ready", true}, {"crash", false}, {"hang", false}} {
		t.Setenv("YTB_FAKE_NEW", c.mode)
		start := time.Now()
		err := StartNew(context.Background(), self, 3*time.Second)
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, ErrNoStart)) {
			t.Errorf("%s: %v", c.mode, err)
		}
		if c.mode == "crash" && time.Since(start) > 2*time.Second {
			t.Errorf("crash: noticed only after %v", time.Since(start))
		}
	}
}
