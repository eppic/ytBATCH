package ytdlp

import "strings"

// explanations turn yt-dlp's error messages into a sentence a user can act
// on (screens/inventory.md 4.6: no internet, a yt-dlp error). The first
// match wins; the parts are matched without case.
var explanations = []struct {
	parts []string
	text  string
}{
	// HTTP errors first: "Unable to download webpage: HTTP Error 404" is
	// not a missing connection.
	{[]string{"http error 404"}, "The page was not found (HTTP 404). Check the link."},
	{[]string{"http error 429", "too many requests"}, "The site refuses too many requests right now. Wait a while and try again."},
	{[]string{"http error 403"}, "The site refused the download (HTTP 403). An update of yt-dlp often helps."},
	{[]string{"getaddrinfo failed", "failed to resolve", "name or service not known", "temporary failure in name resolution",
		"no address associated", "network is unreachable", "errno 11001", "errno 11002", "connection refused",
		"timed out", "connection reset", "remote end closed connection"},
		"No internet connection, or the site cannot be reached. Check the connection and try again."},
	{[]string{"unsupported url"}, "yt-dlp does not support this link."},
	{[]string{"sign in to confirm", "login required", "use --cookies", "cookies-from-browser"},
		"The site wants you to be signed in: turn on Cookies for this link (needs cfg\\cookies.txt)."},
	{[]string{"private video", "video unavailable", "has been removed", "not available in your country", "members-only", "this video is unavailable"},
		"The video is not available: it may be private, removed or blocked in your country."},
	{[]string{"requested format is not available"}, "This format is not available for the video. List All shows the formats it has."},
	{[]string{"ffmpeg not found", "ffprobe and ffmpeg not found", "ffmpeg is not installed"},
		"ffmpeg is missing. ytBATCH needs it to convert and merge; put it into the tools folder."},
}

// Explain returns a short explanation of a yt-dlp error message, or "" if
// there is none.
func Explain(msg string) string {
	m := strings.ToLower(msg)
	for _, e := range explanations {
		for _, p := range e.parts {
			if strings.Contains(m, p) {
				return e.text
			}
		}
	}
	return ""
}
