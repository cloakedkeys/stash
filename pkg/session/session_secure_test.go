package session

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/sessions"
	"github.com/stretchr/testify/require"
)

func TestApplySecureCookieFlag(t *testing.T) {
	t.Run("plain HTTP leaves Secure false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9999/login", nil)
		sess := sessions.NewSession(nil, cookieName)
		sess.Options = &sessions.Options{Path: "/"}

		applySecureCookieFlag(sess, req)
		require.False(t, sess.Options.Secure)
	})

	t.Run("direct TLS sets Secure true", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "https://127.0.0.1:9999/login", nil)
		req.TLS = &tls.ConnectionState{}
		sess := sessions.NewSession(nil, cookieName)
		sess.Options = &sessions.Options{Path: "/"}

		applySecureCookieFlag(sess, req)
		require.True(t, sess.Options.Secure)
	})

	t.Run("X-Forwarded-Proto https sets Secure true", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9999/login", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		sess := sessions.NewSession(nil, cookieName)
		sess.Options = &sessions.Options{Path: "/"}

		applySecureCookieFlag(sess, req)
		require.True(t, sess.Options.Secure)
	})
}
