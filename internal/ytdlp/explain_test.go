package ytdlp

import (
	"strings"
	"testing"
)

func TestExplain(t *testing.T) {
	for _, tt := range []struct{ msg, want string }{
		{"[youtube] dQw4w9WgXcQ: Unable to download webpage: <urlopen error [Errno 11001] getaddrinfo failed>", "No internet"},
		{"Unsupported URL: https://example.com/", "does not support"},
		{"[youtube] abc: Sign in to confirm you're not a bot. Use --cookies-from-browser or --cookies", "signed in"},
		{"[youtube] abc: Private video. Sign in if you've been granted access", "not available"},
		{"[youtube] abc: Video unavailable", "not available"},
		{"Requested format is not available. Use --list-formats", "format is not available"},
		{"[generic] novideo: Unable to download webpage: HTTP Error 404: Not Found (caused by <HTTPError 404: Not Found>)", "not found"},
		{"[youtube] abc: Unable to download webpage: HTTP Error 429: Too Many Requests", "too many"},
		{"exit status 2", ""},
	} {
		got := Explain(tt.msg)
		if tt.want == "" && got != "" || tt.want != "" && !strings.Contains(got, tt.want) {
			t.Errorf("Explain(%q) = %q, want it to say %q", tt.msg, got, tt.want)
		}
	}
}
