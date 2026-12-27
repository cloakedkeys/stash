// Package session provides session authentication and management for the application.
package session

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/sessions"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
)

type key int

const (
	contextUser key = iota
	contextVisitedPlugins
	contextLocalRequest
	contextSessionLoginTime
	contextAPIKeyFingerprint
)

const (
	userIDKey             = "userID"
	loginTimeKey          = "loginTime"
	loginTimeNanosKey     = "loginTimeNanos"
	visitedPluginHooksKey = "visitedPluginsHooks"
	apiKeyFingerprintKey  = "apiKeyFingerprint"
)

const (
	ApiKeyHeader    = "ApiKey"
	ApiKeyParameter = "apikey"
)

const (
	cookieName = "session"
	// httpCookieName is the name for plain HTTP. A browser doesn't let an HTTP
	// page replace the cookie of an HTTPS page on the same host name, so with
	// the same name, logging in over HTTP would have no effect.
	httpCookieName  = "stash_session_http"
	usernameFormKey = "username"
	passwordFormKey = "password"
)

type InvalidCredentialsError struct {
	Username string
}

func (e InvalidCredentialsError) Error() string {
	// don't leak the username
	return "invalid credentials"
}

var ErrUnauthorized = errors.New("unauthorized")

type Authenticator interface {
	ValidateCredentials(ctx context.Context, username string, password string) error
}

type TxnReader interface {
	WithReadTxn(ctx context.Context, fn txn.TxnFunc) error
}

type Store struct {
	sessionStore *sessions.CookieStore

	authMutex     sync.RWMutex
	authenticator Authenticator

	txnReader TxnReader
	config    SessionConfig
}

func NewStore(c SessionConfig, a Authenticator, txnReader TxnReader) *Store {
	ret := &Store{
		sessionStore:  sessions.NewCookieStore(c.GetSessionStoreKey()),
		txnReader:     txnReader,
		config:        c,
		authenticator: a,
	}

	ret.sessionStore.MaxAge(c.GetMaxSessionAge())
	ret.sessionStore.Options.HttpOnly = true
	ret.sessionStore.Options.SameSite = http.SameSiteLaxMode

	return ret
}

func GetUsernameFromForm(r *http.Request) string {
	return r.FormValue(usernameFormKey)
}

func (s *Store) RegisterAuthenticator(a Authenticator) {
	s.authMutex.Lock()
	defer s.authMutex.Unlock()
	s.authenticator = a
}

func (s *Store) getAuthenticator() Authenticator {
	s.authMutex.RLock()
	defer s.authMutex.RUnlock()
	return s.authenticator
}

func (s *Store) Login(w http.ResponseWriter, r *http.Request) error {
	// ignore error - we want a new session regardless
	newSession, _ := s.sessionStore.Get(r, cookieNameFor(r))

	username := r.FormValue(usernameFormKey)
	password := r.FormValue(passwordFormKey)

	// authenticate the user
	if err := s.txnReader.WithReadTxn(r.Context(), func(ctx context.Context) error {
		return s.getAuthenticator().ValidateCredentials(ctx, username, password)
	}); err != nil {
		return &InvalidCredentialsError{Username: username}
	}

	logger.Infof("User %s logged in", username)

	newSession.Values[userIDKey] = username
	loginTime := time.Now()
	newSession.Values[loginTimeKey] = loginTime.Unix()
	newSession.Values[loginTimeNanosKey] = loginTime.UnixNano()
	applySecureCookieFlag(newSession, r)

	s.expireLegacyCookie(w, r)

	err := newSession.Save(r, w)
	if err != nil {
		return err
	}

	return nil
}

// LoginForSetup handles login for the initial setup of a new system. It checks the provided credentials against the expected credentials for a new system setup, which are stored in the config. This is separate from the regular Login function to handle the case where there is no session store or user service available yet.
func (s *Store) LoginForSetup(w http.ResponseWriter, r *http.Request, expectedUser, expectedPassword string) error {
	// ignore error - we want a new session regardless
	newSession, _ := s.sessionStore.Get(r, cookieNameFor(r))

	username := r.FormValue(usernameFormKey)
	password := r.FormValue(passwordFormKey)

	// authenticate the user
	if username != expectedUser || password != expectedPassword {
		return &InvalidCredentialsError{Username: username}
	}

	logger.Info("Setup user logged in")

	newSession.Values[userIDKey] = username
	loginTime := time.Now()
	newSession.Values[loginTimeKey] = loginTime.Unix()
	newSession.Values[loginTimeNanosKey] = loginTime.UnixNano()
	applySecureCookieFlag(newSession, r)

	s.expireLegacyCookie(w, r)

	err := newSession.Save(r, w)
	if err != nil {
		return err
	}

	return nil
}

// expireLegacyCookie removes the login that an older version stored for plain
// HTTP. It could be of another user, and would be used again without this one.
func (s *Store) expireLegacyCookie(w http.ResponseWriter, r *http.Request) {
	if cookieNameFor(r) != cookieName {
		s.expire(w, r, cookieName)
	}
}

// getCookieSession returns the session of the request. A plain HTTP request
// also accepts the cookie that HTTPS uses, since plugins send that one, and
// older versions used it for HTTP too.
func (s *Store) getCookieSession(r *http.Request) (*sessions.Session, error) {
	name := cookieNameFor(r)
	ret, err := s.sessionStore.Get(r, name)
	if name == cookieName || (err == nil && !ret.IsNew) {
		return ret, err
	}
	if other, otherErr := s.sessionStore.Get(r, cookieName); otherErr == nil && !other.IsNew {
		return other, nil
	}
	return ret, err
}

// expire removes the cookie if it's a session of ours. Other services on the
// same host name can use a cookie of the same name, which isn't ours to remove.
// It returns the session, or nil.
func (s *Store) expire(w http.ResponseWriter, r *http.Request, name string) *sessions.Session {
	session, err := s.sessionStore.Get(r, name)
	if err != nil || session.IsNew {
		return nil
	}

	options := *s.sessionStore.Options
	options.MaxAge = -1
	options.Secure = isSecureRequest(r)
	http.SetCookie(w, sessions.NewCookie(name, "", &options))
	return session
}

func (s *Store) Logout(w http.ResponseWriter, r *http.Request) error {
	// Both, since the other one would still be a valid login. One that can't be
	// read, such as an expired one, doesn't keep the other from being removed.
	for _, name := range []string{cookieName, httpCookieName} {
		if session := s.expire(w, r, name); session != nil {
			userID, _ := session.Values[userIDKey].(string)
			logger.Infof("User %s logged out", userID)
		}
	}

	// This request can have moved a login from an older version to the other
	// cookie. Then it's in the response, although the browser didn't send it.
	for _, c := range w.Header().Values("Set-Cookie") {
		if strings.HasPrefix(c, httpCookieName+"=") {
			options := *s.sessionStore.Options
			options.MaxAge = -1
			http.SetCookie(w, sessions.NewCookie(httpCookieName, "", &options))
			break
		}
	}

	return nil
}

type Session struct {
	UserID    string
	LoginTime time.Time
	// APIKeyFingerprint is set on plugin cookies made for a request that was
	// signed in with an API key. The cookie is only valid while the user still
	// has that key. Empty for a normal login.
	APIKeyFingerprint string
}

func (s *Store) GetSession(w http.ResponseWriter, r *http.Request) (*Session, error) {
	session, err := s.getCookieSession(r)
	// ignore errors and treat as an empty user id, so that we handle expired
	// cookie
	if err != nil {
		return nil, nil
	}

	if !session.IsNew {
		// refresh the cookie
		applySecureCookieFlag(session, r)
		err = session.Save(r, w)
		if err != nil {
			return nil, err
		}

		// A login from an older version. HTTPS would take over its cookie, so
		// that it's gone for HTTP. Not the cookie of a plugin, which the plugin
		// replaces with that of another user, and not if there's already a cookie
		// of that name, which isn't ours then.
		_, noCookie := r.Cookie(httpCookieName)
		_, fromPlugin := session.Values[visitedPluginHooksKey]
		if name := cookieNameFor(r); session.Name() != name && !fromPlugin && noCookie != nil {
			moved := sessions.NewSession(s.sessionStore, name)
			moved.Values = session.Values
			moved.Options = session.Options
			if err := moved.Save(r, w); err != nil {
				return nil, err
			}
		}

		ret := &Session{}
		ret.UserID, _ = session.Values[userIDKey].(string)
		loginTimeUnix, _ := session.Values[loginTimeKey].(int64)
		ret.LoginTime = time.Unix(loginTimeUnix, 0)
		if loginTimeNanos, ok := session.Values[loginTimeNanosKey].(int64); ok {
			ret.LoginTime = time.Unix(0, loginTimeNanos)
		}
		ret.APIKeyFingerprint, _ = session.Values[apiKeyFingerprintKey].(string)

		return ret, nil
	}

	return nil, nil
}

func SetCurrentUser(ctx context.Context, u models.User) context.Context {
	ctx = models.WithUserID(ctx, u.ID)
	ctx = models.WithLibraryLimit(ctx, u.LibraryLimit)
	return context.WithValue(ctx, contextUser, u)
}

// SetSessionLoginTime records the login time of the current request: the login
// time of the session cookie that authenticated it, or for a request without a
// session, the time it came in. Plugin cookies made for the request carry it,
// so they are revoked together with the user's own session, or by any change to
// the user after the request.
func SetSessionLoginTime(ctx context.Context, loginTime time.Time) context.Context {
	return context.WithValue(ctx, contextSessionLoginTime, loginTime)
}

func getSessionLoginTime(ctx context.Context) (time.Time, bool) {
	t, ok := ctx.Value(contextSessionLoginTime).(time.Time)
	return t, ok
}

// APIKeyFingerprint identifies the API key whose stored hash is apiKeyHash,
// without putting the hash itself in a cookie. A new key, or no key, gives a
// different fingerprint.
func APIKeyFingerprint(apiKeyHash string) string {
	sum := sha256.Sum256([]byte("stash plugin cookie api key:" + apiKeyHash))
	return hex.EncodeToString(sum[:])
}

// MatchesAPIKeyFingerprint reports whether fingerprint identifies the API key
// whose stored hash is apiKeyHash.
func MatchesAPIKeyFingerprint(fingerprint, apiKeyHash string) bool {
	want := APIKeyFingerprint(apiKeyHash)
	return subtle.ConstantTimeCompare([]byte(fingerprint), []byte(want)) == 1
}

// SetAPIKeyFingerprint records that the current request was signed in with the
// API key that has this fingerprint. Plugin cookies made for the request carry
// it, so they stop working once the user's key is deleted or replaced.
func SetAPIKeyFingerprint(ctx context.Context, fingerprint string) context.Context {
	return context.WithValue(ctx, contextAPIKeyFingerprint, fingerprint)
}

func getAPIKeyFingerprint(ctx context.Context) (string, bool) {
	fp, ok := ctx.Value(contextAPIKeyFingerprint).(string)
	return fp, ok && fp != ""
}

// GetCurrentUser gets the current user id from the provided context
func GetCurrentUser(ctx context.Context) *models.User {
	userCtxVal := ctx.Value(contextUser)
	if userCtxVal != nil {
		currentUser := userCtxVal.(models.User)
		return &currentUser
	}

	return nil
}

func GetRequestApiKey(r *http.Request) string {
	apiKey := r.Header.Get(ApiKeyHeader)

	// try getting the api key as a query parameter
	if apiKey == "" {
		apiKey = r.URL.Query().Get(ApiKeyParameter)
	}

	return apiKey
}

// cookieNameFor returns the name of the session cookie for the request.
func cookieNameFor(r *http.Request) string {
	if isSecureRequest(r) {
		return cookieName
	}
	return httpCookieName
}

func isSecureRequest(r *http.Request) bool {
	return r != nil && (r.TLS != nil || ForwardedHTTPS(r))
}

// ForwardedHTTPS returns whether a proxy says that the browser used HTTPS. With
// several proxies, the first value is of the one that's next to the browser.
func ForwardedHTTPS(r *http.Request) bool {
	proto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

func applySecureCookieFlag(sess *sessions.Session, r *http.Request) {
	if sess == nil || sess.Options == nil {
		return
	}
	opts := *sess.Options
	opts.Secure = isSecureRequest(r)
	sess.Options = &opts
}
