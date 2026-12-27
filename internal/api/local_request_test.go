package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/session"
)

// Files can only be shown in the file manager from the computer that Stash is
// on. The mark for it has to get through the authentication.
func TestLocalRequest(t *testing.T) {
	for _, single := range []bool{true, false} {
		cfg := originTestConfig{Config: config.InitializeEmpty()}
		cfg.SetString(config.SessionStoreKey, "secret")
		users := &originTestUsers{single: single, apiTestUsers: &apiTestUsers{keys: map[string]*models.User{
			"admin-key": {ID: 1, Username: "admin", Roles: models.Roles{models.RoleEnumAdmin}},
		}}}
		tx := mocks.NewDatabase().Repository().TxnManager
		sessions := session.NewStore(cfg, users, &tx)

		for _, tt := range []struct {
			remote, header, value string
			want                  bool
		}{
			{"127.0.0.1:1234", "", "", true},
			{"[::1]:1234", "", "", true},
			{"192.168.1.20:1234", "", "", false},
			// through a proxy on the same computer
			{"127.0.0.1:1234", "X-Forwarded-For", "192.168.1.20", false},
			{"127.0.0.1:1234", "X-Forwarded-For", "127.0.0.1", false},
			{"127.0.0.1:1234", "X-Real-IP", "192.168.1.20", false},
			{"127.0.0.1:1234", "Forwarded", "for=192.168.1.20", false},
			// a second header, after an empty one from the visitor
			{"127.0.0.1:1234", "Forwarded", "", false},
		} {
			called, local := false, false
			h := RequestIPMiddleware(authenticateHandlerWithServices(tx, cfg, func() UserAuthenticator { return users }, sessions)(
				http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					called, local = true, session.IsLocalRequest(r.Context())
				})))
			r := httptest.NewRequest(http.MethodPost, "/graphql", nil)
			r.RemoteAddr = tt.remote
			if !single {
				r.Header.Set("ApiKey", "admin-key")
			}
			if tt.header != "" {
				r.Header.Set(tt.header, tt.value)
				if tt.value == "" {
					r.Header.Add(tt.header, "for=192.168.1.20")
				}
			}
			h.ServeHTTP(httptest.NewRecorder(), r)
			assert.True(t, called, tt)
			assert.Equal(t, tt.want, local, "single %v, %v", single, tt)
		}
	}
}
