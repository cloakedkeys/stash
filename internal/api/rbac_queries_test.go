package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/session"
	"github.com/stretchr/testify/require"
)

func TestAdminOnlyQueriesRequireAdminRole(t *testing.T) {
	db := mocks.NewDatabase()
	r := newResolver(db)
	gql := newTestGraphQLServer(r)

	queries := []struct {
		name  string
		query string
	}{
		{
			name:  "dlnaStatus",
			query: `query { dlnaStatus { running } }`,
		},
		{
			name:  "directory",
			query: `query { directory { path } }`,
		},
		{
			name:  "jobQueue",
			query: `query { jobQueue { id } }`,
		},
		{
			name:  "findJob",
			query: `query { findJob(input: { id: "1" }) { id } }`,
		},
	}

	nonAdmins := []models.User{
		{ID: 2, Username: "editor", Roles: models.Roles{models.RoleEnumModify}},
		{ID: 3, Username: "reader", Roles: models.Roles{models.RoleEnumRead}},
	}

	for _, q := range queries {
		for _, u := range nonAdmins {
			t.Run(q.name+"/"+u.Username, func(t *testing.T) {
				body, err := json.Marshal(map[string]string{"query": q.query})
				require.NoError(t, err)
				req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(string(body)))
				req.Header.Set("Content-Type", "application/json")
				req = req.WithContext(session.SetCurrentUser(req.Context(), u))
				w := httptest.NewRecorder()
				gql.ServeHTTP(w, req)
				require.Contains(t, w.Body.String(), "unauthorized")
			})
		}
	}
}

func TestDownloadsRouteRequiresAdminRole(t *testing.T) {
	r := downloadsRoutes{}.Routes()

	for _, u := range []models.User{
		{ID: 2, Username: "editor", Roles: models.Roles{models.RoleEnumModify}},
		{ID: 3, Username: "reader", Roles: models.Roles{models.RoleEnumRead}},
	} {
		t.Run(u.Username, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/abc123/backup.sqlite", nil)
			req = req.WithContext(session.SetCurrentUser(req.Context(), u))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusForbidden, w.Code)
		})
	}
}
