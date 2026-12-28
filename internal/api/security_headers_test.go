package api

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/manager/config"
)

func TestSecurityHeadersCSPAndHSTS(t *testing.T) {
	t.Run("CSP includes base-uri self and excludes plain HTTP gstatic on HTTPS", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-Proto", "https, https")
		w := httptest.NewRecorder()

		setPageSecurityHeaders(w, req, nil)

		csp := w.Header().Get("Content-Security-Policy")
		require.Contains(t, csp, "base-uri 'self'")
		require.Contains(t, csp, "https://www.gstatic.com")
		require.NotContains(t, csp, "http://www.gstatic.com")
		require.Equal(t, "same-origin", w.Header().Get("Referrer-Policy"))
	})

	// #2449: the cast script loads its second part with the scheme of the page
	t.Run("CSP includes plain HTTP gstatic on HTTP", func(t *testing.T) {
		w := httptest.NewRecorder()
		setPageSecurityHeaders(w, httptest.NewRequest(http.MethodGet, "/", nil), nil)
		require.Contains(t, w.Header().Get("Content-Security-Policy"), "http://www.gstatic.com")
	})

	t.Run("HSTS only emitted on TLS requests, if turned on", func(t *testing.T) {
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
		require.Empty(t, tlsW.Header().Get("Strict-Transport-Security"))

		c := config.GetInstance()
		c.SetBool(config.StrictTransportSecurity, true)
		defer c.SetBool(config.StrictTransportSecurity, false)
		httpW, tlsW = httptest.NewRecorder(), httptest.NewRecorder()
		h.ServeHTTP(httpW, httpReq)
		h.ServeHTTP(tlsW, tlsReq)
		require.Empty(t, httpW.Header().Get("Strict-Transport-Security"))
		require.Equal(t, "max-age=31536000", tlsW.Header().Get("Strict-Transport-Security"))
	})
}
