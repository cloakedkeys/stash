package api

import "testing"

func TestSanitizeReturnURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "root", in: "/", want: "/"},
		{name: "relative path", in: "/scenes/123?t=45", want: "/scenes/123?t=45"},
		{name: "external https", in: "https://evil.example/phish", want: ""},
		{name: "external http", in: "http://evil.example", want: ""},
		{name: "protocol relative", in: "//evil.example/path", want: ""},
		{name: "backslash trick", in: `/\evil.example`, want: ""},
		{name: "javascript scheme", in: "javascript:alert(1)", want: ""},
		{name: "no leading slash", in: "scenes/123", want: ""},
		{name: "crlf injection", in: "/scenes\r\nSet-Cookie: a=b", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitizeReturnURL(tc.in); got != tc.want {
				t.Fatalf("sanitizeReturnURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
