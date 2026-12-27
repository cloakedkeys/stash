//go:build integration

package api

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
)

func TestSceneStashBoxMatchReject(t *testing.T) {
	ctx := context.Background()
	db := openUserDataTestDatabase(ctx, t)
	reader := models.User{Username: "reader", Roles: models.Roles{models.RoleEnumRead}}
	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	scene := models.NewScene()
	scene.StashIDs = models.NewRelatedStashIDs([]models.StashID{{Endpoint: "https://box", StashID: "own"}})
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		for _, u := range []*models.User{&reader, &editor} {
			if err := db.User().Create(ctx, u, ""); err != nil {
				return err
			}
		}
		return db.Scene().Create(ctx, &scene, nil)
	}))
	srv := loaders.Middleware{Repository: db.Repository()}.Middleware(newTestGraphQLServer(&Resolver{repository: db.Repository()}))

	reject := func(user models.User, id, endpoint, stashID string) string {
		return customFieldsRequest(t, srv, user, `mutation { sceneStashBoxMatchReject(input:{scene_id:"`+id+`",stash_box_endpoint:"`+endpoint+`",stash_id:"`+stashID+`"}) { rejection { endpoint stash_id } } }`, `{}`)
	}
	restore := func() string {
		return customFieldsRequest(t, srv, editor, `mutation { sceneStashBoxMatchRestore(input:{scene_id:"1",stash_box_endpoint:"https://box",stash_id:"wrong"}) }`, `{}`)
	}
	list := func(want string) {
		t.Helper()
		body := customFieldsRequest(t, srv, reader, `{ findScene(id:"1") { rejected_stash_box_matches { endpoint stash_id } } }`, `{}`)
		require.JSONEq(t, `{"data":{"findScene":{"rejected_stash_box_matches":[`+want+`]}}}`, body)
	}

	require.Equal(t, 1, scene.ID)
	list("")
	const wrong = `{"endpoint":"https://box","stash_id":"wrong"}`
	require.JSONEq(t, `{"data":{"sceneStashBoxMatchReject":{"rejection":`+wrong+`}}}`, reject(editor, "1", "https://box", "wrong"))
	list(wrong)

	require.Contains(t, reject(reader, "1", "https://box", "x"), "errors")
	require.Contains(t, reject(editor, "1", "https://box", "own"), "remove it from the scene first")
	require.Contains(t, reject(editor, "9", "https://box", "x"), "not found")
	require.Contains(t, reject(editor, "1", "", "x"), "needed")
	list(wrong)

	require.JSONEq(t, `{"data":{"sceneStashBoxMatchRestore":true}}`, restore())
	require.JSONEq(t, `{"data":{"sceneStashBoxMatchRestore":false}}`, restore())
	list("")
}
