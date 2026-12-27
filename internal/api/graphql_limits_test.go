package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gqlExtension "github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stretchr/testify/require"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
)

func TestGraphQLAliasAndComplexityLimits(t *testing.T) {
	const maxAliases, maxComplexity = 50, 2000
	db := mocks.NewDatabase()
	r := newResolver(db)
	gql := newTestGraphQLServer(r)
	gql.Use(gqlExtension.Introspection{})
	useGraphQLLimits(gql, maxAliases, maxComplexity)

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

func TestCountSelectionAliases(t *testing.T) {
	count := func(query string) int {
		doc, err := parser.ParseQuery(&ast.Source{Input: query})
		require.NoError(t, err)
		return countSelectionAliases(doc.Operations[0].SelectionSet, doc.Fragments)
	}

	require.Equal(t, 0, count("{ a b { c } }"))
	require.Equal(t, 3, count("{ x:a y:b { z:c } }"))
	require.Equal(t, 1, count("{ ... on Query { x:a } }"))
	// #2450: a fragment counts each time it's used
	require.Equal(t, 4, count("{ ...F q { ...F } } fragment F on Query { x:a y:a }"))
	// only refused by the validation, but must end
	require.Equal(t, 1, count("{ ...F } fragment F on Query { x:a ...F }"))

	// each fragment uses the next one twice, which makes 2^60
	var b strings.Builder
	b.WriteString("{ ...F0 }")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, " fragment F%d on Query { ...F%d ...F%[2]d }", i, i+1)
	}
	b.WriteString(" fragment F60 on Query { x:a }")
	require.Equal(t, math.MaxInt32, count(b.String()))
}

func TestGraphQLLimitSettings(t *testing.T) {
	c := config.InitializeEmpty()
	ask := func(aliases int) string {
		srv := newTestGraphQLServer(newResolver(mocks.NewDatabase()))
		useGraphQLLimits(srv, c.GetGraphQLMaxAliases(), c.GetGraphQLMaxComplexity())
		var b strings.Builder
		for i := range aliases {
			fmt.Fprintf(&b, "a%d:__typename ", i)
		}
		body, err := json.Marshal(map[string]string{"query": "{" + b.String() + "}"})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w.Body.String()
	}
	set := func(key string, value interface{}) {
		c.SetInterface(key, value)
		t.Cleanup(func() { c.SetInterface(key, nil) })
	}

	const refused = "query exceeds maximum alias limit"
	// the default, and what a mistake falls back to
	for _, value := range []interface{}{nil, "typo", -1} {
		set(config.GraphQLMaxAliases, value)
		require.NotContains(t, ask(1000), "errors", value)
		require.Contains(t, ask(1001), refused, value)
	}
	set(config.GraphQLMaxAliases, 5)
	require.NotContains(t, ask(5), "errors")
	require.Contains(t, ask(6), refused)
	set(config.GraphQLMaxAliases, 0)
	require.NotContains(t, ask(1500), "errors")

	require.Equal(t, 10000, c.GetGraphQLMaxComplexity())
	set(config.GraphQLMaxComplexity, "20")
	require.NotContains(t, ask(20), "errors")
	require.Contains(t, ask(21), "complexity")
	set(config.GraphQLMaxComplexity, 0)
	require.NotContains(t, ask(12000), "errors")
}
