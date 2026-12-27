package session

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/sessions"
	"github.com/stashapp/stash/pkg/models"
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
		require.True(t, j[cookieName].Secure)
		require.False(t, j[httpCookieName].Secure)
		require.True(t, loggedIn(j, true))
		require.True(t, j[cookieName].Secure, "refreshed")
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
	loginTime := func(https bool) time.Time {
		s, err := store.GetSession(httptest.NewRecorder(), old.request(https))
		require.NoError(t, err)
		return s.LoginTime
	}
	before := loginTime(false)
	require.True(t, loggedIn(old, false))
	// and isn't lost by opening HTTPS
	require.True(t, loggedIn(old, true))
	require.True(t, old[cookieName].Secure)
	require.True(t, loggedIn(old, false))
	require.True(t, before.Equal(loginTime(false)), "it's still the same login")

	w := httptest.NewRecorder()
	require.NoError(t, store.Logout(w, old.request(false)))
	old.store(false, w)
	require.False(t, loggedIn(old, false))
}

// The first request after an update can be the one to log out. Checking the login
// moves it to the new cookie in the same response.
func TestLogoutWithLoginOfOlderVersion(t *testing.T) {
	store := NewStore(stubSessionConfig{}, nil, nil)
	j := cookieJar{}
	w := httptest.NewRecorder()
	require.NoError(t, store.LoginForSetup(w, j.request(true), "admin", "secret"))
	j.store(true, w)
	j[cookieName].Secure = false

	r := j.request(false)
	w = httptest.NewRecorder()
	s, err := store.GetSession(w, r)
	require.NoError(t, err)
	require.NotNil(t, s)
	require.NoError(t, store.Logout(w, r))
	j.store(false, w)
	require.Empty(t, j)
}

func TestSessionCookiesOfOthers(t *testing.T) {
	store := NewStore(stubSessionConfig{}, nil, nil)
	login := func(j cookieJar, https bool, user string) {
		r := j.request(https)
		r.Form = map[string][]string{usernameFormKey: {user}, passwordFormKey: {"secret"}}
		w := httptest.NewRecorder()
		require.NoError(t, store.LoginForSetup(w, r, user, "secret"))
		j.store(https, w)
	}
	userOf := func(j cookieJar, https bool) string {
		s, err := store.GetSession(httptest.NewRecorder(), j.request(https))
		require.NoError(t, err)
		if s == nil {
			return ""
		}
		return s.UserID
	}
	logout := func(j cookieJar, https bool) {
		w := httptest.NewRecorder()
		require.NoError(t, store.Logout(w, j.request(https)))
		j.store(https, w)
	}

	// Alice logged in with an older version, which used this name for HTTP
	j := cookieJar{}
	login(j, true, "alice")
	j[cookieName].Secure = false
	require.Equal(t, "alice", userOf(j, false))
	// then Bob logs in: Alice's login must not come back without his
	login(j, false, "bob")
	require.Equal(t, "bob", userOf(j, false))
	delete(j, httpCookieName)
	require.Empty(t, userOf(j, false))
	require.Empty(t, userOf(j, true))

	// another service on the same host name has a cookie of the same name
	j = cookieJar{cookieName: {Name: cookieName, Value: "of another service"}}
	login(j, false, "bob")
	require.Equal(t, "bob", userOf(j, false))
	logout(j, false)
	require.Empty(t, userOf(j, false))
	require.NotNil(t, j[cookieName], "not ours")
	j = cookieJar{httpCookieName: {Name: httpCookieName, Value: "of another service"}}
	login(j, true, "bob")
	logout(j, true)
	require.Empty(t, userOf(j, true))
	require.NotNil(t, j[httpCookieName], "not ours")

	// also not while moving the login of an older version
	for _, end := range []bool{false, true} {
		j = cookieJar{}
		login(j, true, "bob")
		j[cookieName].Secure = false
		other := &http.Cookie{Name: httpCookieName, Value: "of another service"}
		j[httpCookieName] = other
		r, w := j.request(false), httptest.NewRecorder()
		s, err := store.GetSession(w, r)
		require.NoError(t, err)
		require.Equal(t, "bob", s.UserID)
		if end {
			require.NoError(t, store.Logout(w, r))
		}
		j.store(false, w)
		require.Equal(t, other, j[httpCookieName])
	}

	require.NotEqual(t, "session", httpCookieName)
	require.Contains(t, httpCookieName, "stash", "a name that no other service has")

	// a login that can't be read doesn't keep the other one from ending
	j = cookieJar{cookieName: {Name: cookieName, Value: "expired", Secure: true}}
	login(j, false, "bob")
	logout(j, true)
	require.Empty(t, userOf(j, false))
}

// Plugins get a new cookie for each call, which can be of another user. A
// browser-like client in the plugin must not keep the user of an earlier one.
func TestPluginCookieIsNotKept(t *testing.T) {
	store := NewStore(stubSessionConfig{}, nil, nil)
	j := cookieJar{}
	for _, user := range []string{"admin", "reader"} {
		ctx := SetCurrentUser(context.Background(), models.User{Username: user})
		j[cookieName] = store.MakePluginCookie(ctx)
		for range 2 {
			w := httptest.NewRecorder()
			got, err := store.GetSession(w, j.request(false))
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Equal(t, user, got.UserID)
			j.store(false, w)
			require.NotContains(t, j, httpCookieName)
		}
	}
}
