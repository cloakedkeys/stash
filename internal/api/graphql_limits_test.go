package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gqlExtension "github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stretchr/testify/require"
)

func TestGraphQLAliasAndComplexityLimits(t *testing.T) {
	db := mocks.NewDatabase()
	r := newResolver(db)
	gql := newTestGraphQLServer(r)
	gql.Use(gqlExtension.Introspection{})
	gql.Use(gqlExtension.FixedComplexityLimit(defaultGraphQLComplexityLimit))
	gql.AroundOperations(graphqlAliasLimitMiddleware(defaultGraphQLMaxAliases))

	t.Run("rejects 100+ aliases", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("query cop { ")
		for i := 0; i <= 100; i++ {
			fmt.Fprintf(&b, "alias%d:__typename ", i)
		}
		b.WriteString("}")

		body, err := json.Marshal(map[string]string{"query": b.String()})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		gql.ServeHTTP(w, req)

		require.Contains(t, w.Body.String(), "maximum alias limit")
	})

	t.Run("allows normal query with few aliases", func(t *testing.T) {
		body, err := json.Marshal(map[string]string{"query": "query ok { a:__typename b:__typename }"})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		gql.ServeHTTP(w, req)

		require.NotContains(t, w.Body.String(), "maximum alias limit")
		require.Contains(t, w.Body.String(), `"a":"Query"`)
	})

	t.Run("allows standard introspection query", func(t *testing.T) {
		body, err := json.Marshal(map[string]string{"query": "query { __schema { types { name } } }"})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		gql.ServeHTTP(w, req)

		require.NotContains(t, w.Body.String(), "errors")
		require.Contains(t, w.Body.String(), `"__schema"`)
	})
}
