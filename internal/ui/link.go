package ui

import (
	"math/rand/v2"
	"net"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// cleanLink trims what was typed or pasted into LINK/COMMAND: and removes
// quotes around it, which some programs add when copying.
func cleanLink(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		switch {
		case s[0] == '"' && s[len(s)-1] == '"',
			s[0] == '\'' && s[len(s)-1] == '\'',
			s[0] == '<' && s[len(s)-1] == '>':
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	if strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		if l := linkInText(s); l != "" {
			return l
		}
	}
	return s
}

// linkInText finds the link in text like "Check this out: https://…", as
// messengers copy it. Only one with "://" or "www." counts, and only if it
// is the only one.
func linkInText(s string) string {
	found := ""
	for _, w := range strings.Fields(s) {
		w = strings.TrimLeft(w, "(<[\"'")
		w = strings.TrimRight(w, ")>]\"'.,;:!?")
		lw := strings.ToLower(w)
		if !strings.Contains(lw, "://") && !strings.HasPrefix(lw, "www.") {
			continue
		}
		if _, ok := parseLink(w); !ok {
			continue
		}
		if found != "" {
			return ""
		}
		found = w
	}
	return found
}

// parseLink reports whether s (already cleaned) is a web link: http or
// https, or no scheme at all as in "www.youtube.com/watch?v=…", and a host
// name like example.com. yt-dlp accepts links without a scheme.
func parseLink(s string) (*url.URL, bool) {
	if s == "" || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return nil, false
	}
	full := s
	if !strings.Contains(s, "://") {
		full = "https://" + s
	}
	u, err := url.Parse(full)
	if err != nil {
		return nil, false
	}
	if sch := strings.ToLower(u.Scheme); sch != "http" && sch != "https" {
		return nil, false
	}
	return u, validHost(u.Hostname())
}

// validHost accepts names like youtu.be or www.example.co.uk: labels of
// letters, digits and hyphens, and a top-level domain of at least two
// letters. Also localhost and IP addresses, e.g. of a media server at home.
func validHost(h string) bool {
	if strings.EqualFold(h, "localhost") || net.ParseIP(h) != nil {
		return true
	}
	labels := strings.Split(strings.TrimSuffix(h, "."), ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, r := range l {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' {
				return false
			}
		}
	}
	tld := []rune(labels[len(labels)-1])
	if len(tld) < 2 {
		return false
	}
	for _, r := range tld {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// isLink reports whether s is a link that Enter accepts.
func isLink(s string) bool {
	_, ok := parseLink(cleanLink(s))
	return ok
}

// isPastedLink is stricter, for text that comes from the clipboard on its
// own: a bare "notes.txt" is a valid host name, but rarely meant as a link.
// It needs a scheme, "www." or a path.
func isPastedLink(s string) bool {
	s = cleanLink(s)
	u, ok := parseLink(s)
	if !ok {
		return false
	}
	return strings.Contains(s, "://") ||
		strings.HasPrefix(strings.ToLower(s), "www.") ||
		strings.Trim(u.Path, "/") != "" || u.RawQuery != ""
}

// Messages for text that is neither a link nor a command. The first one is
// plain; when it happens again, ytBATCH gets a little cheeky (the sayings
// come from ytBASH).
const (
	msgInvalidLink = "Invalid link."
	msgNeedLink    = "Paste a link (URL) from your web browser into this field."
)

var invalidSayings = []string{
	"That's a weird URL.",
	"This doesn't look like a URL to me.",
	"Please check your URL.",
	"Your URL has one or more faults.",
	"Do you think that's a URL?",
	"Weird URL detected.",
	"Faulty URL detected.",
	"Please stop spamming bad URLs.",
	"WARNING: CHECK YOUR URL IMMEDIATELY.",
	"This URL does not look right.",
	"Please eat your URL.",
	"Bad URL detected.",
	"There seems to be something wrong with your URL.",
	"That's not a valid URL.",
}

// pickSaying chooses a saying; tests replace it.
var pickSaying = func(n int) int { return rand.IntN(n) }

// invalidInput counts failed attempts in a row and picks the message.
type invalidInput struct {
	fails int
	last  int // 1 + index of the last saying, 0 = none yet
}

// sayingMinLen is the shortest text that gets a saying. Shorter text is
// more likely a typo, e.g. of a command.
const sayingMinLen = 3

// message is shown for text that is not a link. Typing "url" or "link"
// literally gets a hint instead.
func (v *invalidInput) message(text string) string {
	v.fails++
	switch strings.ToLower(text) {
	case "url", "link":
		return msgNeedLink
	}
	if v.fails == 1 || utf8.RuneCountInString(text) < sayingMinLen {
		return msgInvalidLink
	}
	var i int
	if v.last == 0 {
		i = pickSaying(len(invalidSayings))
	} else {
		// Never the same saying twice in a row.
		i = pickSaying(len(invalidSayings) - 1)
		if i >= v.last-1 {
			i++
		}
	}
	v.last = i + 1
	return invalidSayings[i]
}

// reset ends the series after a link or command worked.
func (v *invalidInput) reset() { *v = invalidInput{} }
