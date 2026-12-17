package selfupdate

import (
	"strconv"
	"strings"
)

// version is a release number like 3.0.1 or 3.0.0-beta.2. Two parts
// (2.9) count as 2.9.0, as the 2.x tags have them.
type version struct {
	nums [3]int
	pre  []string // after "-", split at "."; none for a final release
}

func parseVersion(s string) (version, bool) {
	var v version
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	s, _, _ = strings.Cut(s, "+") // build metadata does not count
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.nums[i] = n
	}
	if hasPre {
		if pre == "" {
			return v, false
		}
		v.pre = strings.Split(pre, ".")
	}
	return v, true
}

// compare is -1, 0 or 1 as a is older than, the same as or newer than b,
// by the rules of semantic versioning: 3.0.0-beta.2 < 3.0.0-beta.10 <
// 3.0.0 < 3.0.1.
func (a version) compare(b version) int {
	for i := range a.nums {
		if a.nums[i] != b.nums[i] {
			return cmpInt(a.nums[i], b.nums[i])
		}
	}
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		nx, errX := strconv.Atoi(x)
		ny, errY := strconv.Atoi(y)
		switch {
		case errX == nil && errY == nil:
			if nx != ny {
				return cmpInt(nx, ny)
			}
		case errX == nil: // numbers come before words
			return -1
		case errY == nil:
			return 1
		case x != y:
			return strings.Compare(x, y)
		}
	}
	return cmpInt(len(a.pre), len(b.pre))
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Newer reports whether release is a newer version than current. Text
// that is no version is never newer.
func Newer(release, current string) bool {
	r, ok := parseVersion(release)
	if !ok {
		return false
	}
	c, ok := parseVersion(current)
	if !ok {
		return false
	}
	return r.compare(c) > 0
}

// IsPrerelease reports whether v is a test version such as 3.0.0-beta.1
// or a dev build (3.0.0-dev). Those also see test releases.
func IsPrerelease(v string) bool {
	p, ok := parseVersion(v)
	return ok && len(p.pre) > 0
}
