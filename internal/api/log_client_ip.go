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
		client, forwardedFor := clientIP(r)
		if client != nil {
			httplog.LogEntrySetField(r.Context(), "clientIP", client.String())
		}
		if forwardedFor != nil {
			httplog.LogEntrySetField(r.Context(), "forwardedFor", forwardedFor.String())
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

// clientIP returns the last address that's sure to be real: the client's own if it
// came through a proxy in trusted_proxies, or the one of the connection. Another
// address that was sent along can be made up, and is returned as forwardedFor.
func clientIP(r *http.Request) (client, forwardedFor net.IP) {
	client, ok := r.Context().Value(verifiedIPCtxKey).(net.IP)
	if !ok {
		client = connectionIP(r)
	}
	if ip, err := getRequestIPFromCtx(r.Context()); err == nil && !ip.Equal(client) {
		forwardedFor = ip
	}
	return client, forwardedFor
}

func connectionIP(r *http.Request) net.IP {
	ip, _, _ := getRequestIPs(&http.Request{RemoteAddr: r.RemoteAddr}, nil, nil)
	return ip
}

// clientAddr returns the addresses of clientIP as text. A direct connection has
// its port as well.
func clientAddr(r *http.Request) string {
	client, forwardedFor := clientIP(r)
	ret := r.RemoteAddr
	if client != nil && !client.Equal(connectionIP(r)) {
		ret = client.String()
	}
	if forwardedFor != nil {
		ret += ", forwarded for " + forwardedFor.String()
	}
	return ret
}
