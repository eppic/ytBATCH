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
		{"https://example.com/a b", false},
		{"ftp://example.com/file", false},
		{"https://localhost/a", false},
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
