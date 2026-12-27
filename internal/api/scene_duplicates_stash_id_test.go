//go:build integration

package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
	"github.com/stretchr/testify/require"
)

func TestFindDuplicateScenesByStashID(t *testing.T) {
	ctx := context.Background()
	db := openUserDataTestDatabase(ctx, t)
	user := models.User{Username: "duplicate-reader", Roles: models.Roles{models.RoleEnumRead}}
	ids := make([]int, 3)
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		if err := db.User().Create(ctx, &user, ""); err != nil {
			return err
		}
		for i := range ids {
			s := models.NewScene()
			s.Organized = i == 2
			s.StashIDs = models.NewRelatedStashIDs([]models.StashID{{Endpoint: "https://one.example/graphql", StashID: "shared"}})
			if err := db.Scene().Create(ctx, &s, nil); err != nil {
				return err
			}
			ids[i] = s.ID
		}
		return nil
	}))
	r := &Resolver{repository: db.Repository()}
	srv := newTestGraphQLServer(r)
	query := `query($stashID: Boolean) { findDuplicateScenes(stash_id:$stashID, distance:0, duration_diff:0, scene_filter:{organized:false}) { id } }`
	body := customFieldsRequest(t, srv, user, query, `{"stashID":true}`)
	require.JSONEq(t, fmt.Sprintf(`{"data":{"findDuplicateScenes":[[{"id":"%d"},{"id":"%d"}]]}}`, ids[0], ids[1]), body)
	for _, variables := range []string{`{}`, `{"stashID":false}`, `{"stashID":null}`} {
		body = customFieldsRequest(t, srv, user, query, variables)
		require.JSONEq(t, `{"data":{"findDuplicateScenes":[]}}`, body)
	}
}

func TestSceneDuplicatesReject(t *testing.T) {
	ctx := context.Background()
	db := openUserDataTestDatabase(ctx, t)
	reader := models.User{Username: "reader", Roles: models.Roles{models.RoleEnumRead}}
	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	var ids []int
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		for _, u := range []*models.User{&reader, &editor} {
			if err := db.User().Create(ctx, u, ""); err != nil {
				return err
			}
		}
		for range 3 {
			s := models.NewScene()
			s.StashIDs = models.NewRelatedStashIDs([]models.StashID{{Endpoint: "https://one.example/graphql", StashID: "shared"}})
			if err := db.Scene().Create(ctx, &s, nil); err != nil {
				return err
			}
			ids = append(ids, s.ID)
		}
		return nil
	}))
	srv := loaders.Middleware{Repository: db.Repository()}.Middleware(newTestGraphQLServer(&Resolver{repository: db.Repository(), hookExecutor: &mockHookExecutor{}}))

	find := func(args string, want ...string) {
		t.Helper()
		body := customFieldsRequest(t, srv, reader, `{ findDuplicateScenes(stash_id:true`+args+`) { id } }`, `{}`)
		require.JSONEq(t, `{"data":{"findDuplicateScenes":[`+strings.Join(want, ",")+`]}}`, body)
	}
	change := func(user models.User, mutation, input string) string {
		return customFieldsRequest(t, srv, user, `mutation($i: SceneDuplicatePairsInput!) { `+mutation+`(input:$i) }`, `{"i":`+input+`}`)
	}
	all := fmt.Sprintf(`[{"id":"%d"},{"id":"%d"},{"id":"%d"}]`, ids[0], ids[1], ids[2])

	find("", all)
	first := fmt.Sprintf(`{"scene_ids":["%d"],"other_scene_ids":["%d","%d"]}`, ids[0], ids[1], ids[2])
	require.Contains(t, change(reader, "sceneDuplicatesReject", first), "errors")
	require.JSONEq(t, `{"data":{"sceneDuplicatesReject":2}}`, change(editor, "sceneDuplicatesReject", first))
	find("", fmt.Sprintf(`[{"id":"%d"},{"id":"%d"}]`, ids[1], ids[2]))
	find(",include_rejected:true", all)

	body := customFieldsRequest(t, srv, reader, `{ findScenes(filter:{sort:"id"}) { scenes { not_duplicate_of { id } } } }`, `{}`)
	require.JSONEq(t, fmt.Sprintf(`{"data":{"findScenes":{"scenes":[{"not_duplicate_of":[{"id":"%d"},{"id":"%d"}]},{"not_duplicate_of":[{"id":"%[3]d"}]},{"not_duplicate_of":[{"id":"%[3]d"}]}]}}}`, ids[1], ids[2], ids[0]), body)

	// several in one request, where the first answer is cached
	pairs := `sceneUserDataUpdate(input:{id:"%[1]d"}) { not_duplicate_of { id } }`
	body = customFieldsRequest(t, srv, editor, fmt.Sprintf(`mutation($i: SceneDuplicatePairsInput!) { a:`+pairs+` sceneDuplicatesRestore(input:$i) b:`+pairs+` sceneDuplicatesReject(input:$i) c:`+pairs+` }`, ids[1]), `{"i":`+first+`}`)
	require.JSONEq(t, fmt.Sprintf(`{"data":{"a":{"not_duplicate_of":[{"id":"%[1]d"}]},"sceneDuplicatesRestore":2,"b":{"not_duplicate_of":[]},"sceneDuplicatesReject":2,"c":{"not_duplicate_of":[{"id":"%[1]d"}]}}}`, ids[0]), body)

	require.JSONEq(t, `{"data":{"sceneDuplicatesRestore":2}}`, change(editor, "sceneDuplicatesRestore", first))
	find("", all)
	require.Contains(t, change(editor, "sceneDuplicatesReject", fmt.Sprintf(`{"scene_ids":["%d","999"]}`, ids[0])), "not found")
}
