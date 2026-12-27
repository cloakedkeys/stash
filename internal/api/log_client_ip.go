package api

import (
	"net/http"

	"github.com/go-chi/httplog"
)

// logClientIP adds the address of the client to the access log. The remoteIP of
// httplog is the address of the connection, so behind a reverse proxy it's the
// proxy for every request.
func logClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip, err := getRequestIPFromCtx(r.Context()); err == nil {
			httplog.LogEntrySetField(r.Context(), "clientIP", ip.String())
		}
		next.ServeHTTP(w, r)
	})
}

// clientAddr is the address of the connection, or the client's own if it came
// through a reverse proxy.
func clientAddr(r *http.Request) string {
	ip, err := getRequestIPFromCtx(r.Context())
	if err != nil {
		return r.RemoteAddr
	}

	if direct, err := getRequestIP(&http.Request{RemoteAddr: r.RemoteAddr}, nil, nil); err == nil && direct.Equal(ip) {
		return r.RemoteAddr
	}

	return ip.String()
}
