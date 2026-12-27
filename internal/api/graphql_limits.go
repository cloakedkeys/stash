package api

import (
	"context"
	"fmt"
	"math"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/vektah/gqlparser/v2/ast"
)

// useGraphQLLimits limits how much one request can ask for. 0 is no limit.
func useGraphQLLimits(srv *handler.Server, maxAliases, maxComplexity int) {
	if maxComplexity > 0 {
		srv.Use(extension.FixedComplexityLimit(maxComplexity))
	}
	srv.AroundOperations(graphqlAliasLimitMiddleware(maxAliases))
}

// graphqlAliasLimitMiddleware rejects operations that exceed maxAliases field
// aliases (mitigating alias-overloading DoS attacks such as repeated
// __typename or resolver aliases).
func graphqlAliasLimitMiddleware(maxAliases int) graphql.OperationMiddleware {
	return func(ctx context.Context, next graphql.OperationHandler) graphql.ResponseHandler {
		oc := graphql.GetOperationContext(ctx)
		if oc != nil && oc.Operation != nil && maxAliases > 0 {
			if count := countSelectionAliases(oc.Operation.SelectionSet, oc.Doc.Fragments); count > maxAliases {
				return func(ctx context.Context) *graphql.Response {
					return graphql.ErrorResponse(ctx, "%s", fmt.Sprintf("query exceeds maximum alias limit of %d", maxAliases))
				}
			}
		}
		return next(ctx)
	}
}

// countSelectionAliases counts the aliases that are resolved, so those of a
// fragment count each time it's used.
func countSelectionAliases(selections ast.SelectionSet, fragments ast.FragmentDefinitionList) int {
	return aliasCounter{fragments: fragments, counts: map[string]int{}}.count(selections)
}

type aliasCounter struct {
	fragments ast.FragmentDefinitionList
	// counts are of the fragments that were counted already. Without it,
	// fragments that use others twice would take very long to count.
	counts map[string]int
}

func (c aliasCounter) count(selections ast.SelectionSet) int {
	total := 0
	for _, sel := range selections {
		n := 0
		switch s := sel.(type) {
		case *ast.Field:
			if s.Alias != "" && s.Alias != s.Name {
				n = 1
			}
			n = int(min(int64(n)+int64(c.count(s.SelectionSet)), math.MaxInt32))
		case *ast.InlineFragment:
			n = c.count(s.SelectionSet)
		case *ast.FragmentSpread:
			n = c.fragment(s.Name)
		}
		// far above any limit, and can't overflow
		total = int(min(int64(total)+int64(n), math.MaxInt32))
	}
	return total
}

func (c aliasCounter) fragment(name string) int {
	if n, ok := c.counts[name]; ok {
		return n
	}
	// a fragment that uses itself is refused before this, but must not hang
	c.counts[name] = 0
	if frag := c.fragments.ForName(name); frag != nil {
		c.counts[name] = c.count(frag.SelectionSet)
	}
	return c.counts[name]
}
