package ui

import "testing"

func TestIsLink(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want bool
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"http://youtu.be/dQw4w9WgXcQ", true},
		{"HTTPS://Example.COM", true},
		{"www.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"youtube.com", true},
		{"https://example.com:8080/a", true},
		{"https://bücher.de/x", true},
		{` "https://example.com/a" `, true},
		{"<https://example.com/a>", true},
		{"", false},
		{"p", false},
		{"hello there", false},
		// A link in text, as messengers copy it.
		{"https://example.com/a b", true},
		{"Check this out: https://youtu.be/dQw4w9WgXcQ!", true},
		{"(see www.youtube.com/watch?v=dQw4w9WgXcQ)", true},
		{"https://a.com/x and https://b.com/y", false},
		{"look at example.com now", false},
		{"ftp://example.com/file", false},
		{"https://localhost/a", true},
		{"http://192.168.1.20:8096/v", true},
		{"http://[::1]/v", true},
		{"http://999.1.1.1/v", false},
		{"https://example.c/a", false},
		{"https://example.123/a", false},
		{"https://-bad.com/a", false},
		{"https:///path", false},
		{"javascript:alert(1)", false},
		{"C:\\Users\\me\\video.mp4", false},
	} {
		if got := isLink(tt.in); got != tt.want {
			t.Errorf("isLink(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestCleanLinkFromText(t *testing.T) {
	if got := cleanLink("  Check this out: https://youtu.be/dQw4w9WgXcQ. "); got != "https://youtu.be/dQw4w9WgXcQ" {
		t.Errorf("cleanLink = %q", got)
	}
	if !isPastedLink("Schau mal: https://youtu.be/dQw4w9WgXcQ") {
		t.Error("a link in pasted text is not taken")
	}
}

func TestInvalidSayingsNeverRepeat(t *testing.T) {
	var v invalidInput
	if v.message("xyz") != msgInvalidLink {
		t.Fatal("the first message must be the plain one")
	}
	last := ""
	for range 200 {
		m := v.message("xyz")
		if m == last {
			t.Fatalf("%q twice in a row", m)
		}
		last = m
	}
}

// Text shorter than three characters is more likely a typo: it always gets
// the plain message, also after other failures.
func TestShortTextNoSaying(t *testing.T) {
	var v invalidInput
	for _, in := range []string{"l", "sd", "ab", "xyz", "q", "ab"} {
		m := v.message(in)
		short := len([]rune(in)) < 3
		if short && m != msgInvalidLink {
			t.Errorf("message(%q) = %q, want the plain one", in, m)
		}
		if !short && m == msgInvalidLink {
			t.Errorf("message(%q) after %d failures = plain, want a saying", in, v.fails-1)
		}
	}
	if m := v.message("äö"); m != msgInvalidLink {
		t.Errorf("two umlauts count as two characters, got %q", m)
	}
}
