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

func (stubSessionConfig) GetSessionStoreKey() []byte {
	return []byte("0123456789abcdef0123456789abcdef")
}
func (stubSessionConfig) GetMaxSessionAge() int { return 3600 }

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

// #2449: a browser keeps a Secure cookie when an HTTP page sets one of the same
// name, and doesn't send it to HTTP pages.
type cookieJar map[string]*http.Cookie

func (j cookieJar) request(https bool) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "http://stash:9999/login", nil)
	if https {
		r.Header.Set("X-Forwarded-Proto", "https, https")
	}
	for _, c := range j {
		if https || !c.Secure {
			r.AddCookie(c)
		}
	}
	r.Form = map[string][]string{usernameFormKey: {"admin"}, passwordFormKey: {"secret"}}
	return r
}

func (j cookieJar) store(https bool, w *httptest.ResponseRecorder) {
	for _, c := range w.Result().Cookies() {
		if old := j[c.Name]; old != nil && old.Secure && !https {
			continue
		}
		if c.MaxAge < 0 {
			delete(j, c.Name)
		} else {
			j[c.Name] = c
		}
	}
}

func TestLoginWithHTTPAndHTTPS(t *testing.T) {
	store := NewStore(stubSessionConfig{}, nil, nil)
	login := func(j cookieJar, https bool) {
		w := httptest.NewRecorder()
		require.NoError(t, store.LoginForSetup(w, j.request(https), "admin", "secret"))
		j.store(https, w)
	}
	loggedIn := func(j cookieJar, https bool) bool {
		w := httptest.NewRecorder()
		s, err := store.GetSession(w, j.request(https))
		require.NoError(t, err)
		j.store(https, w)
		return s != nil && s.UserID == "admin"
	}

	for _, first := range []bool{true, false} {
		j := cookieJar{}
		login(j, first)
		login(j, !first)
		require.True(t, loggedIn(j, true))
		require.True(t, loggedIn(j, false))

		// logging out with HTTPS ends both
		w := httptest.NewRecorder()
		require.NoError(t, store.Logout(w, j.request(true)))
		j.store(true, w)
		require.False(t, loggedIn(j, true))
		require.False(t, loggedIn(j, false))
	}

	// HTTPS doesn't accept the cookie of HTTP, which others could have set
	j := cookieJar{}
	login(j, false)
	require.False(t, loggedIn(j, true))

	// a login from an older version, and the cookie of a plugin, stay valid
	c := j[httpCookieName]
	require.NotNil(t, c)
	old := cookieJar{}
	login(old, true)
	old[cookieName].Secure = false
	require.True(t, loggedIn(old, false))
	w := httptest.NewRecorder()
	require.NoError(t, store.Logout(w, old.request(false)))
	old.store(false, w)
	require.False(t, loggedIn(old, false))
}
