package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/session"
	"github.com/stashapp/stash/pkg/utils"
	"github.com/stashapp/stash/ui"
)

const (
	returnURLParam = "returnURL"

	defaultLocale = "en-GB"
)

func getLoginPage() []byte {
	data, err := fs.ReadFile(ui.LoginUIBox, "login.html")
	if err != nil {
		panic(err)
	}
	return data
}

type loginTemplateData struct {
	URL   string
	Error string
}

func serveLoginPage(w http.ResponseWriter, r *http.Request, returnURL string, loginError string) {
	loginPage := string(getLoginPage())
	prefix := getProxyPrefix(r)
	loginPage = strings.ReplaceAll(loginPage, "/%BASE_URL%", prefix)

	templ, err := template.New("Login").Parse(loginPage)
	if err != nil {
		http.Error(w, fmt.Sprintf("error: %s", err), http.StatusInternalServerError)
		return
	}

	buffer := bytes.Buffer{}
	err = templ.Execute(&buffer, loginTemplateData{URL: returnURL, Error: loginError})
	if err != nil {
		http.Error(w, fmt.Sprintf("error: %s", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html")

	// we shouldn't need to set plugin exceptions here
	setPageSecurityHeaders(w, r, nil)

	utils.ServeStaticContent(w, r, buffer.Bytes())
}

func handleLoginLocale(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// get the locale from the config
		lang := cfg.GetLanguage()
		if lang == "" {
			lang = defaultLocale
		}

		data, err := getLoginLocale(lang)
		if err != nil {
			logger.Debugf("Failed to load login locale file for language %s: %v", lang, err)
			// try again with the default language
			if lang != defaultLocale {
				data, err = getLoginLocale(defaultLocale)
				if err != nil {
					logger.Errorf("Failed to load login locale file for default language %s: %v", defaultLocale, err)
				}
			}

			// if there's still an error, response with an internal server error
			if err != nil {
				http.Error(w, "Failed to load login locale file", http.StatusInternalServerError)
				return
			}
		}

		// write a script to set the locale string map as a global variable
		localeScript := fmt.Sprintf("var localeStrings = %s;", data)
		w.Header().Set("Content-Type", "application/javascript")
		_, _ = w.Write([]byte(localeScript))
	}
}

func getLoginLocale(lang string) ([]byte, error) {
	data, err := fs.ReadFile(ui.LoginUIBox, "locales/"+lang+".json")
	if err != nil {
		return nil, err
	}
	return data, nil
}

// sanitizeReturnURL returns a safe relative same-origin path. Relative paths
// starting with "/" (and not "//" or "/\") are kept; full http(s) URLs whose
// host matches requestHost are reduced to their path, query, and fragment so
// UI redirects passing window.location.href keep working after session expiry.
func sanitizeReturnURL(raw string, requestHost string) string {
	if raw == "" {
		return ""
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme != "" || u.Host != "" {
		if (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || requestHost == "" || !strings.EqualFold(u.Host, requestHost) {
			return ""
		}
		rel := u.EscapedPath()
		if rel == "" {
			rel = "/"
		}
		if !strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "//") || strings.HasPrefix(rel, `/\`) {
			return ""
		}
		if u.RawQuery != "" {
			rel += "?" + u.RawQuery
		}
		if u.Fragment != "" {
			rel += "#" + u.Fragment
		}
		return rel
	}
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, `/\`) {
		return ""
	}
	return raw
}

func handleLogin() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		returnURL := sanitizeReturnURL(r.URL.Query().Get(returnURLParam), r.Host)
		if returnURL == "" {
			returnURL = getProxyPrefix(r) + "/"
		}

		s := manager.GetInstance().UserService
		loginRequired, err := s.LoginRequired(r.Context())
		if err != nil {
			http.Error(w, "An unexpected error occurred. See logs", http.StatusInternalServerError)
			return
		}

		if !loginRequired {
			http.Redirect(w, r, returnURL, http.StatusFound)
			return
		}

		serveLoginPage(w, r, returnURL, "")
	}
}

func handleLoginPost(s *session.Store, cfg authenticationConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// perform rate limiting before attempting to log in to prevent brute force attacks

		limitKey, err := keyByIP(r)
		if err != nil {
			logger.Errorf("Error getting IP for login rate limiting: %v", err)
			http.Error(w, "An unexpected error occurred. See logs", http.StatusInternalServerError)
			return
		}

		finishAttempt, ok := reserveLoginAttempt(limitKey, session.GetUsernameFromForm(r))
		if !ok {
			http.Error(w, "Too many login attempts. Please try again later.", http.StatusTooManyRequests)
			return
		}

		// handle new system setup
		if cfg.IsNewSystem() {
			expectedUsername, expectedPassword, _ := cfg.GetNewSystemCredentials()
			err = s.LoginForSetup(w, r, expectedUsername, expectedPassword)
		} else {
			err = s.Login(w, r)
		}

		if err != nil {
			// always log the error
			logger.Errorf("Error logging in: %v from IP: %s", err, clientAddr(r))
		}

		var invalidCredentialsError *session.InvalidCredentialsError
		invalidCredentials := errors.As(err, &invalidCredentialsError)

		finishAttempt(invalidCredentials)

		if invalidCredentials {
			http.Error(w, "Username or password is invalid", http.StatusUnauthorized)
			return
		}

		if err != nil {
			// don't expose the error to the user
			http.Error(w, "An unexpected error occurred. See logs", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
	}
}

// handleLogout only accepts POST, because any website can make a browser send a
// GET, and the cross-origin check only refuses unsafe methods.
func handleLogout(sessions *session.Store, isLoginRequired func(context.Context) (bool, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}

		if err := sessions.Logout(w, r); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		loginRequired, err := isLoginRequired(r.Context())
		if err != nil {
			http.Error(w, "An unexpected error occurred. See logs", http.StatusInternalServerError)
			return
		}

		// redirect to the login page if credentials are required
		prefix := getProxyPrefix(r)
		if loginRequired {
			http.Redirect(w, r, prefix+loginEndpoint, http.StatusSeeOther)
		} else {
			http.Redirect(w, r, prefix+"/", http.StatusSeeOther)
		}
	}
}
