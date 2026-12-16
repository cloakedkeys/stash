package api

import "testing"

func TestSanitizeReturnURL(t *testing.T) {
	const host = "stash.local:9999"
	tests := []struct {
		name string
		in   string
		host string
		want string
	}{
		{name: "empty", in: "", host: host, want: ""},
		{name: "root", in: "/", host: host, want: "/"},
		{name: "relative path", in: "/scenes/123?t=45", host: host, want: "/scenes/123?t=45"},
		{name: "same-host http URL", in: "http://stash.local:9999/scenes/1?t=10#top", host: host, want: "/scenes/1?t=10#top"},
		{name: "same-host https URL root", in: "https://STASH.LOCAL:9999", host: host, want: "/"},
		{name: "same-host with userinfo rejected", in: "http://user@stash.local:9999/scenes/1", host: host, want: ""},
		{name: "different port rejected", in: "http://stash.local:8888/scenes/1", host: host, want: ""},
		{name: "external https", in: "https://evil.example/phish", host: host, want: ""},
		{name: "external http", in: "http://evil.example", host: host, want: ""},
		{name: "protocol relative", in: "//evil.example/path", host: host, want: ""},
		{name: "backslash trick", in: `/\evil.example`, host: host, want: ""},
		{name: "javascript scheme", in: "javascript:alert(1)", host: host, want: ""},
		{name: "no leading slash", in: "scenes/123", host: host, want: ""},
		{name: "crlf injection", in: "/scenes\r\nSet-Cookie: a=b", host: host, want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitizeReturnURL(tc.in, tc.host); got != tc.want {
				t.Fatalf("sanitizeReturnURL(%q, %q) = %q, want %q", tc.in, tc.host, got, tc.want)
			}
		})
	}
}
