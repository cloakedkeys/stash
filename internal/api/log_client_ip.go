package api

import (
	"net"
	"net/http"

	"github.com/go-chi/chi/v5"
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

// useAccessLog logs the requests to r with the given logger. The address of the client must already be
// in their context.
func useAccessLog(r chi.Router, requestLogger func(http.Handler) http.Handler) {
	r.Use(requestLogger)
	r.Use(logClientIP)
}

// clientAddr is the address of the connection, or the client's own if it came
// through a proxy in trusted_proxies. Another address that was sent along can be
// made up, so it's only added to the one that is sure to be real.
func clientAddr(r *http.Request) string {
	ret := r.RemoteAddr
	direct, _, err := getRequestIPs(&http.Request{RemoteAddr: r.RemoteAddr}, nil, nil)
	if err != nil {
		return ret
	}

	verified := direct
	if ip, ok := r.Context().Value(verifiedIPCtxKey).(net.IP); ok && !ip.Equal(direct) {
		verified, ret = ip, ip.String()
	}
	if ip, err := getRequestIPFromCtx(r.Context()); err == nil && !ip.Equal(verified) {
		ret += ", forwarded for " + ip.String()
	}

	return ret
}
