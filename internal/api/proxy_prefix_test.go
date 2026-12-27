package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetProxyPrefix(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "empty", header: "", want: ""},
		{name: "root slash", header: "/", want: ""},
		{name: "simple prefix", header: "/stash", want: "/stash"},
		{name: "nested prefix with trailing slash", header: "/apps/stash/", want: "/apps/stash"},
		{name: "html attribute injection", header: `/stash"><script>alert(1)</script>`, want: ""},
		{name: "protocol relative", header: "//evil.example", want: ""},
		{name: "absolute url", header: "https://evil.example/stash", want: ""},
		{name: "no leading slash", header: "stash", want: ""},
		{name: "backslash", header: `/\evil.example`, want: ""},
		{name: "query string", header: "/stash?a=b", want: ""},
		{name: "crlf", header: "/stash\r\nX-Test: 1", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.header != "" {
				req.Header.Set("X-Forwarded-Prefix", tc.header)
			}
			if got := getProxyPrefix(req); got != tc.want {
				t.Fatalf("getProxyPrefix(%q) = %q, want %q", tc.header, got, tc.want)
			}
		})
	}
}
