package session

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/sessions"
	"github.com/stretchr/testify/require"
)

type stubSessionConfig struct{}

func (stubSessionConfig) GetSessionStoreKey() []byte { return []byte("0123456789abcdef0123456789abcdef") }
func (stubSessionConfig) GetMaxSessionAge() int      { return 3600 }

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

	t.Run("GetSession refresh preserves Secure flag over HTTPS", func(t *testing.T) {
		store := NewStore(stubSessionConfig{}, nil, nil)

		// Issue initial cookie via LoginForSetup over HTTPS proxy
		loginReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9999/login", nil)
		loginReq.Header.Set("X-Forwarded-Proto", "https")
		loginReq.Form = map[string][]string{
			usernameFormKey: {"admin"},
			passwordFormKey: {"secret"},
		}
		loginW := httptest.NewRecorder()
		require.NoError(t, store.LoginForSetup(loginW, loginReq, "admin", "secret"))
		cookies := loginW.Result().Cookies()
		require.Len(t, cookies, 1)
		require.True(t, cookies[0].Secure)

		// Refresh cookie via GetSession over HTTPS proxy
		refreshReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:9999/", nil)
		refreshReq.Header.Set("X-Forwarded-Proto", "https")
		refreshReq.AddCookie(cookies[0])
		refreshW := httptest.NewRecorder()

		got, err := store.GetSession(refreshW, refreshReq)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Equal(t, "admin", got.UserID)
		require.False(t, got.LoginTime.Before(time.Now().Add(-time.Minute)))

		refreshedCookies := refreshW.Result().Cookies()
		require.Len(t, refreshedCookies, 1)
		require.True(t, refreshedCookies[0].Secure)
	})
}
