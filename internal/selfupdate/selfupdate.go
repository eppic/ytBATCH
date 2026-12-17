// Package selfupdate finds a newer ytBATCH on GitHub, downloads it and
// puts it in place of the running program.
//
// The steps, each safe to stop at:
//
//  1. Latest: the newest release (test releases too, if this is one).
//  2. Download: the new exe goes next to the running one as
//     ytBATCH.exe.new, checked against the release's SHA256SUMS.txt.
//  3. Swap: the running exe becomes ytBATCH.exe.old (Windows allows
//     renaming a running exe), the new one takes its name.
//  4. StartNew: the new exe starts and must report that it runs (Ready).
//     If it does not, Undo puts the old one back.
//  5. The new one removes ytBATCH.exe.old once the old one has ended
//     (Cleanup, also at every start).
package selfupdate

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

// Source is where the releases are. Tests point it to a local server.
type Source struct {
	Web    string // https://github.com/eppic/ytBATCH
	API    string // https://api.github.com/repos/eppic/ytBATCH
	Agent  string // the User-Agent, e.g. "ytBATCH/3.0.0"
	Client *http.Client
}

// GitHub is the real source.
func GitHub(agent string) Source {
	return Source{
		Web:   "https://github.com/eppic/ytBATCH",
		API:   "https://api.github.com/repos/eppic/ytBATCH",
		Agent: agent,
		Client: &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		}},
	}
}

// ErrOffline means GitHub could not be reached at all.
var ErrOffline = errors.New("no internet connection")

func (s Source) get(ctx context.Context, url string, follow bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.Agent)
	c := *s.Client
	if !follow {
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	resp, err := c.Do(req)
	if err != nil {
		var dns *net.DNSError
		var op *net.OpError
		if ctx.Err() == nil && (errors.As(err, &dns) || errors.As(err, &op)) {
			return nil, ErrOffline
		}
		return nil, err
	}
	return resp, nil
}

// Latest is the newest release's version, or "" if there is none. A test
// version (current has a "-", e.g. 3.0.0-beta.1) also sees test releases;
// a final version only sees final releases, as GitHub's "latest" does.
func (s Source) Latest(ctx context.Context, current string) (string, error) {
	if IsPrerelease(current) {
		return s.latestAny(ctx)
	}
	// github.com/<repo>/releases/latest answers with a redirect to
	// …/releases/tag/<tag>. Unlike the API it has no hourly limit.
	resp, err := s.get(ctx, s.Web+"/releases/latest", false)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", nil
	case resp.StatusCode < 300 || resp.StatusCode >= 400:
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	loc := resp.Header.Get("Location")
	i := strings.LastIndex(loc, "/releases/tag/")
	if i < 0 {
		return "", nil // no release yet: GitHub sends the releases page
	}
	return path.Base(loc[i:]), nil
}

// latestAny is the highest version of all published releases.
func (s Source) latestAny(ctx context.Context) (string, error) {
	resp, err := s.get(ctx, s.API+"/releases?per_page=30", true)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var rels []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rels); err != nil {
		return "", fmt.Errorf("GitHub's answer: %w", err)
	}
	best := ""
	for _, r := range rels {
		if !r.Draft && (best == "" || Newer(r.Tag, best)) {
			if _, ok := parseVersion(r.Tag); ok {
				best = r.Tag
			}
		}
	}
	return best, nil
}

// AssetName is the release file with the bare exe for an architecture
// (GOARCH): the setup exe is the program itself.
func AssetName(goarch string) string {
	if goarch == "arm64" {
		return "ytBATCH-Setup-arm64.exe"
	}
	return "ytBATCH-Setup-x64.exe"
}

// Paths next to the running exe.
func NewPath(exe string) string      { return exe + ".new" }
func OldPath(exe string) string      { return exe + ".old" }
func downloadPath(exe string) string { return exe + ".download" }

// maxExe is far more than ytBATCH needs; a larger download is wrong.
const maxExe = 200 << 20

// Download fetches release tag's exe for goarch to NewPath(exe) and checks
// it against the release's SHA256SUMS.txt. progress, if not nil, gets the
// bytes so far and the total (0 if unknown). A stopped or failed download
// leaves nothing behind.
func (s Source) Download(ctx context.Context, tag, goarch, exe string, progress func(done, total int64)) (string, error) {
	name := AssetName(goarch)
	base := s.Web + "/releases/download/" + tag + "/"
	want, err := s.checksum(ctx, base+"SHA256SUMS.txt", name)
	if err != nil {
		return "", err
	}
	resp, err := s.get(ctx, base+name, true)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: GitHub answered %s", name, resp.Status)
	}
	tmp := downloadPath(exe)
	f, err := os.Create(tmp)
	if err != nil {
		return "", fmt.Errorf("cannot write next to ytBATCH: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	h := sha256.New()
	pr := &progressReader{r: io.LimitReader(resp.Body, maxExe+1), total: resp.ContentLength, fn: progress}
	n, err := io.Copy(io.MultiWriter(f, h), pr)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("download of %s: %w", name, err)
	}
	if n > maxExe {
		return "", fmt.Errorf("%s is too large", name)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", fmt.Errorf("%s does not match its checksum", name)
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	dst := NewPath(exe)
	os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	ok = true
	return dst, nil
}

// checksum reads name's SHA-256 from a SHA256SUMS.txt ("hash  name").
func (s Source) checksum(ctx context.Context, url, name string) (string, error) {
	resp, err := s.get(ctx, url, true)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("SHA256SUMS.txt: GitHub answered %s", resp.Status)
	}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS.txt has no %s", name)
}

type progressReader struct {
	r     io.Reader
	done  int64
	total int64
	fn    func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.fn != nil && n > 0 {
		p.fn(p.done, max(p.total, 0))
	}
	return n, err
}

// Swap puts newPath in the place of exe. The running exe becomes
// OldPath(exe); if the second step fails, the first is undone.
func Swap(exe, newPath string) error {
	old := OldPath(exe)
	if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("an older update is still in use: %w", err)
	}
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(newPath, exe); err != nil {
		if err2 := os.Rename(old, exe); err2 != nil {
			return fmt.Errorf("%w; putting the old version back failed too: %v", err, err2)
		}
		return err
	}
	return nil
}

// Undo puts the old exe back after a swap whose new exe did not start.
// The new exe must not be running any more.
func Undo(exe string) error {
	old := OldPath(exe)
	if _, err := os.Stat(old); err != nil {
		return err
	}
	bad := exe + ".failed"
	os.Remove(bad)
	if err := os.Rename(exe, bad); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(old, exe); err != nil {
		os.Rename(bad, exe)
		return err
	}
	os.Remove(bad)
	return nil
}

// Cleanup removes what an update left next to exe: the old exe (once it
// no longer runs), a stopped download, an unused new exe. Files still in
// use stay for the next start. A download or new exe from the last hour
// may belong to another ytBATCH that is updating right now; it stays.
func Cleanup(exe string) {
	os.Remove(OldPath(exe))
	os.Remove(exe + ".failed")
	for _, p := range []string{downloadPath(exe), NewPath(exe)} {
		if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > time.Hour {
			os.Remove(p)
		}
	}
}
