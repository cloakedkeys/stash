package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httplog"

	"github.com/stashapp/stash/internal/manager/config"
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
// through a proxy in trusted_proxies. Without that setting, any device in the
// local network can send an address, so both are returned.
func clientAddr(r *http.Request) string {
	ip, err := getRequestIPFromCtx(r.Context())
	if err != nil {
		return r.RemoteAddr
	}

	if direct, err := getRequestIP(&http.Request{RemoteAddr: r.RemoteAddr}, nil, nil); err == nil && direct.Equal(ip) {
		return r.RemoteAddr
	}

	if len(config.GetInstance().GetTrustedProxies()) == 0 {
		return r.RemoteAddr + ", forwarded for " + ip.String()
	}

	return ip.String()
}
