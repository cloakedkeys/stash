package api

import (
	"context"
	"fmt"

	"github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/ast"
)

const (
	defaultGraphQLComplexityLimit = 2000
	defaultGraphQLMaxAliases      = 50
)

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

func countSelectionAliases(selections ast.SelectionSet, fragments ast.FragmentDefinitionList) int {
	return countSelectionAliasesVisited(selections, fragments, map[string]bool{})
}

func countSelectionAliasesVisited(selections ast.SelectionSet, fragments ast.FragmentDefinitionList, visited map[string]bool) int {
	total := 0
	for _, sel := range selections {
		switch s := sel.(type) {
		case *ast.Field:
			if s.Alias != "" && s.Alias != s.Name {
				total++
			}
			total += countSelectionAliasesVisited(s.SelectionSet, fragments, visited)
		case *ast.InlineFragment:
			total += countSelectionAliasesVisited(s.SelectionSet, fragments, visited)
		case *ast.FragmentSpread:
			if visited[s.Name] {
				continue
			}
			visited[s.Name] = true
			if frag := fragments.ForName(s.Name); frag != nil {
				total += countSelectionAliasesVisited(frag.SelectionSet, fragments, visited)
			}
		}
	}
	return total
}
