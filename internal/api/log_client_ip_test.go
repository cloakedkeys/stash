package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httplog"
	"github.com/stretchr/testify/assert"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/session"
)

type errorLogger struct {
	logger.LoggerImpl
	errors []string
}

func (l *errorLogger) Errorf(format string, args ...interface{}) {
	l.errors = append(l.errors, fmt.Sprintf(format, args...))
}

func (l *errorLogger) Warnf(string, ...interface{}) {}

func TestLogsShowClientBehindProxy(t *testing.T) {
	c := config.InitializeEmpty()
	isolateOriginTestLimiters(t)
	// NewLogger changes them for everyone
	options := httplog.DefaultOptions
	t.Cleanup(func() { httplog.Configure(options) })

	original := logger.Logger
	t.Cleanup(func() { logger.Logger = original })

	tests := []struct {
		name      string
		remote    string
		forwarded string
		proxies   []string
		want      string
		// also in the access log, if it isn't sure
		wantForwarded string
		// the login error keeps the port of a direct connection
		wantLogin string
	}{
		{"behind a listed proxy", "127.0.0.1:59830", "203.0.113.7", []string{"127.0.0.1"}, "203.0.113.7", "", "203.0.113.7"},
		// it could also be a device that sends the address of another one
		{"behind a local proxy", "127.0.0.1:59830", "203.0.113.7", nil, "127.0.0.1", "203.0.113.7", "127.0.0.1:59830, forwarded for 203.0.113.7"},
		{"no valid proxy in the list", "192.168.1.20:59830", "192.168.1.30", []string{"localhost"}, "192.168.1.20", "192.168.1.30", "192.168.1.20:59830, forwarded for 192.168.1.30"},
		{"unlisted device with a public address", "192.168.1.20:59830", "203.0.113.7", []string{"127.0.0.1"}, "192.168.1.20", "203.0.113.7", "192.168.1.20:59830, forwarded for 203.0.113.7"},
		{"unlisted device behind a listed proxy", "127.0.0.1:59830", "203.0.113.7, 192.168.1.20", []string{"127.0.0.1"}, "192.168.1.20", "203.0.113.7", "192.168.1.20, forwarded for 203.0.113.7"},
		{"unlisted device", "192.168.1.20:59830", "192.168.1.30", []string{"127.0.0.1"}, "192.168.1.20", "", "192.168.1.20:59830"},
		{"without a proxy", "192.168.1.20:59830", "", nil, "192.168.1.20", "", "192.168.1.20:59830"},
		{"IPv6 without a proxy", "[fe80::1%eth0]:59830", "", nil, "fe80::1", "", "[fe80::1%eth0]:59830"},
		{"public address which isn't a proxy", "198.51.100.9:59830", "203.0.113.7", nil, "198.51.100.9", "", "198.51.100.9:59830"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c.SetInterface(config.TrustedProxies, tt.proxies)
			errors := &errorLogger{LoggerImpl: original}
			logger.Logger = errors
			var access bytes.Buffer

			store := session.NewStore(loginTestSessionConfig{}, loginTestAuthenticator{}, loginTestTxnReader{})
			router := chi.NewRouter()
			router.Use(RequestIPMiddleware)
			useAccessLog(router, httplog.RequestLogger(httplog.NewLogger("Stash", httplog.Options{Concise: true, JSON: true}).Output(&access)))
			router.Post("/login", handleLoginPost(store, loginTestConfig{}))

			form := url.Values{"username": {"someone"}, "password": {"wrong"}}
			r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.RemoteAddr = tt.remote
			if tt.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tt.forwarded)
			}

			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)

			assert.Equal(t, http.StatusUnauthorized, w.Code)
			if assert.Len(t, errors.errors, 1) {
				assert.True(t, strings.HasSuffix(errors.errors[0], "from IP: "+tt.wantLogin), errors.errors[0])
			}
			assert.Contains(t, access.String(), `"clientIP":"`+tt.want+`"`)
			if tt.wantForwarded == "" {
				assert.NotContains(t, access.String(), "forwardedFor")
			} else {
				assert.Contains(t, access.String(), `"forwardedFor":"`+tt.wantForwarded+`"`)
			}
			assert.Contains(t, access.String(), `"remoteIP":"`+tt.remote+`"`)
		})
	}
}
