//go:build integration

package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
	"github.com/stretchr/testify/require"
)

// DF-8 part A: galleries in groups through the API, both ways round, with the
// count and its depth. Runs on SQLite, or PostgreSQL when PGSQL_TEST is set.
func TestGroupGalleriesOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openUserDataTestDatabase(ctx, t)

	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	parent := models.Group{Name: "Parent"}
	child := models.Group{Name: "Child"}
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &editor, ""))
		require.NoError(t, db.Group().Create(ctx, &parent))
		child.ContainingGroups = models.NewRelatedGroupDescriptions([]models.GroupIDDescription{{GroupID: parent.ID}})
		return db.Group().Create(ctx, &child)
	}))

	r := &Resolver{repository: db.Repository(), hookExecutor: &mockHookExecutor{}}
	srv := newTestGraphQLServer(r)
	srv.AroundFields(r.LibraryLimitMiddleware)
	gql := loaders.Middleware{Repository: r.repository}.Middleware(srv)
	f := fmt.Sprintf
	send := func(query string) string {
		t.Helper()
		return customFieldsRequest(t, gql, editor, query, "{}")
	}

	body := send(f(`mutation { galleryCreate(input:{title:"Photos",groups:[{group_id:"%d",gallery_index:2}]}) { id groups { group { id } gallery_index } } }`, parent.ID))
	require.JSONEq(t, f(`{"data":{"galleryCreate":{"id":"1","groups":[{"group":{"id":"%d"},"gallery_index":2}]}}}`, parent.ID), body)
	body = send(f(`mutation { galleryCreate(input:{title:"More photos",groups:[{group_id:"%d"}]}) { id } }`, child.ID))
	require.NotContains(t, body, `"errors"`)

	query := f(`{ findGroup(id:"%d") { galleries { title } gallery_count all: gallery_count(depth:-1) } }`, parent.ID)
	require.JSONEq(t, `{"data":{"findGroup":{"galleries":[{"title":"Photos"}],"gallery_count":1,"all":2}}}`, send(query))

	// an edit that doesn't send groups keeps them; one that does replaces them
	require.NotContains(t, send(`mutation { galleryUpdate(input:{id:"1",details:"x"}) { id } }`), `"errors"`)
	require.JSONEq(t, `{"data":{"findGallery":{"groups":[{"gallery_index":2}]}}}`, send(`{ findGallery(id:"1") { groups { gallery_index } } }`))
	require.NotContains(t, send(`mutation { galleryUpdate(input:{id:"1",groups:[]}) { id } }`), `"errors"`)
	require.JSONEq(t, `{"data":{"findGallery":{"groups":[]}}}`, send(`{ findGallery(id:"1") { groups { gallery_index } } }`))

	// bulk add, and the group filter on galleries
	require.NotContains(t, send(f(`mutation { bulkGalleryUpdate(input:{ids:["1","2"],group_ids:{ids:["%d"],mode:ADD}}) { id } }`, parent.ID)), `"errors"`)
	require.JSONEq(t, `{"data":{"findGalleries":{"count":2}}}`,
		send(f(`{ findGalleries(gallery_filter:{groups:{value:["%d"],modifier:INCLUDES}}) { count } }`, parent.ID)))
	require.JSONEq(t, `{"data":{"findGroups":{"count":2}}}`,
		send(`{ findGroups(group_filter:{gallery_count:{value:0,modifier:GREATER_THAN}}) { count } }`))

	// a reader may not change them
	reader := models.User{Username: "reader", Roles: models.Roles{models.RoleEnumRead}}
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		return db.User().Create(ctx, &reader, "")
	}))
	body = customFieldsRequest(t, gql, reader, f(`mutation { bulkGalleryUpdate(input:{ids:["1"],group_ids:{ids:["%d"],mode:REMOVE}}) { id } }`, parent.ID), "{}")
	require.Contains(t, body, `"errors"`)
}
