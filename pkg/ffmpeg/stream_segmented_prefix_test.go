package ffmpeg

import "testing"

func TestSanitizeProxyPrefix(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"", ""},
		{"/", ""},
		{"/stash", "/stash"},
		{"/stash/", "/stash"},
		{"/my/stash/", "/my/stash"},
		{"//evil.example", ""},
		{"https://evil.example/stash", ""},
		{"stash", ""},
		{"/stash\n#EXT-X-KEY:METHOD=AES-128", ""},
		{"/stash\"injected", ""},
		{"/stash?foo=bar", ""},
		{"/stash#frag", ""},
		{"/stash\\bad", ""},
		{"/stash<script>", ""},
	}

	for _, tc := range tests {
		if got := sanitizeProxyPrefix(tc.raw); got != tc.want {
			t.Errorf("sanitizeProxyPrefix(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
