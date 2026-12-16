package api

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSecurityHeadersCSPAndHSTS(t *testing.T) {
	t.Run("CSP includes base-uri self and excludes plain HTTP gstatic", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()

		setPageSecurityHeaders(w, req, nil)

		csp := w.Header().Get("Content-Security-Policy")
		require.Contains(t, csp, "base-uri 'self'")
		require.Contains(t, csp, "https://www.gstatic.com")
		require.NotContains(t, csp, "http://www.gstatic.com")
		require.Equal(t, "same-origin", w.Header().Get("Referrer-Policy"))
	})

	t.Run("HSTS emitted on TLS requests and omitted on plain HTTP", func(t *testing.T) {
		h := SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		httpReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:9999/", nil)
		httpW := httptest.NewRecorder()
		h.ServeHTTP(httpW, httpReq)
		require.Equal(t, "nosniff", httpW.Header().Get("X-Content-Type-Options"))
		require.Empty(t, httpW.Header().Get("Strict-Transport-Security"))

		tlsReq := httptest.NewRequest(http.MethodGet, "https://127.0.0.1:9999/", nil)
		tlsReq.TLS = &tls.ConnectionState{}
		tlsW := httptest.NewRecorder()
		h.ServeHTTP(tlsW, tlsReq)
		require.Equal(t, "nosniff", tlsW.Header().Get("X-Content-Type-Options"))
		require.Contains(t, tlsW.Header().Get("Strict-Transport-Security"), "max-age=31536000")
	})
}
