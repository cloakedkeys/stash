//go:build integration

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/session"
	"github.com/stashapp/stash/pkg/txn"
)

func gqlOperationRequest(t *testing.T, gql http.Handler, u models.User, query, operationName, variables string) string {
	t.Helper()
	body := fmt.Sprintf(`{"query":%q,"operationName":%q,"variables":%s}`, query, operationName, variables)
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(session.SetCurrentUser(req.Context(), u))
	w := httptest.NewRecorder()
	gql.ServeHTTP(w, req)
	return w.Body.String()
}

// A marker's own performers are set by sceneMarkerCreate and sceneMarkerUpdate,
// read back as performers, and filtered on by marker_performers. Runs on
// SQLite, or PostgreSQL when PGSQL_TEST is set.
func TestSceneMarkerPerformersOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openUserDataTestDatabase(ctx, t)

	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	sc := models.Scene{Title: "A scene"}
	tg := models.Tag{Name: "A tag"}
	p1 := models.Performer{Name: "P1"}
	p2 := models.Performer{Name: "P2"}
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &editor, ""))
		require.NoError(t, db.Scene().Create(ctx, &sc, nil))
		require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: &tg}))
		for _, p := range []*models.Performer{&p1, &p2} {
			require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: p}))
		}
		return nil
	}))

	p := paths.NewPaths(t.TempDir(), "")
	previous := newSceneFileDeleter
	newSceneFileDeleter = func() *scene.FileDeleter {
		return &scene.FileDeleter{Deleter: file.NewDeleter(), FileNamingAlgo: models.HashAlgorithmOshash, Paths: &p}
	}
	t.Cleanup(func() { newSceneFileDeleter = previous })

	repo := db.Repository()
	r := &Resolver{
		repository:   repo,
		hookExecutor: &mockHookExecutor{},
		sceneService: &scene.Service{File: repo.File, Repository: repo.Scene, MarkerRepository: repo.SceneMarker, Paths: &p},
	}
	srv := newTestGraphQLServer(r)
	srv.AroundFields(r.LibraryLimitMiddleware)
	gql := loaders.Middleware{Repository: repo}.Middleware(srv)
	request := func(query string) string {
		t.Helper()
		return customFieldsRequest(t, gql, editor, query, "{}")
	}
	f := fmt.Sprintf

	body := request(f(`mutation { sceneMarkerCreate(input:{title:"m",seconds:1,scene_id:"%d",primary_tag_id:"%d",performer_ids:["%d","%d"]}) { id performers { id } } }`,
		sc.ID, tg.ID, p2.ID, p1.ID))
	require.Contains(t, body, "sceneMarkerCreate", body)
	var markerID int
	require.NoError(t, txn.WithReadTxn(ctx, db, func(ctx context.Context) error {
		markers, err := db.SceneMarker().FindBySceneID(ctx, sc.ID)
		require.Len(t, markers, 1)
		markerID = markers[0].ID
		return err
	}))
	require.JSONEq(t, f(`{"data":{"sceneMarkerCreate":{"id":"%d","performers":[{"id":"%d"},{"id":"%d"}]}}}`, markerID, p1.ID, p2.ID), body)

	// an update that leaves performer_ids out keeps them
	body = request(f(`mutation { sceneMarkerUpdate(input:{id:"%d",title:"renamed"}) { performers { id } } }`, markerID))
	require.JSONEq(t, f(`{"data":{"sceneMarkerUpdate":{"performers":[{"id":"%d"},{"id":"%d"}]}}}`, p1.ID, p2.ID), body)

	// each update in one request sees what the one before it saved
	body = request(f(`mutation {
		a: sceneMarkerUpdate(input:{id:"%[1]d",performer_ids:["%[2]d"]}) { performers { id } }
		b: sceneMarkerUpdate(input:{id:"%[1]d",performer_ids:[]}) { performers { id } }
	}`, markerID, p2.ID))
	require.JSONEq(t, f(`{"data":{"a":{"performers":[{"id":"%d"}]},"b":{"performers":[]}}}`, p2.ID), body)

	body = request(f(`mutation { sceneMarkerUpdate(input:{id:"%d",performer_ids:["%d"]}) { id } }`, markerID, p1.ID))
	require.NotContains(t, body, "errors", body)

	// the scene doesn't have P1, but marker_performers finds the marker by it
	findQuery := `query { findSceneMarkers(scene_marker_filter:{%s:{value:["%d"],modifier:INCLUDES}}) { count scene_markers { id performers { name } } } }`
	body = request(f(findQuery, "marker_performers", p1.ID))
	require.JSONEq(t, f(`{"data":{"findSceneMarkers":{"count":1,"scene_markers":[{"id":"%d","performers":[{"name":"P1"}]}]}}}`, markerID), body)
	body = request(f(findQuery, "performers", p1.ID))
	require.JSONEq(t, `{"data":{"findSceneMarkers":{"count":0,"scene_markers":[]}}}`, body)

	// a performer that doesn't exist is refused by name
	body = request(f(`mutation { sceneMarkerUpdate(input:{id:"%d",performer_ids:["999"]}) { id } }`, markerID))
	require.Contains(t, body, `"message":"performer with id 999 not found"`)
	body = request(f(`mutation { sceneMarkerCreate(input:{title:"m",seconds:1,scene_id:"%d",primary_tag_id:"%d",performer_ids:["999"]}) { id } }`, sc.ID, tg.ID))
	require.Contains(t, body, `"message":"performer with id 999 not found"`)

	// Plugins call the UI's SceneMarkerUpdate document through pluginApi without
	// performer_ids; that must leave the marker's existing performers intact.
	uiMutations, err := os.ReadFile("../../ui/v2.5/graphql/mutations/scene-marker.graphql")
	require.NoError(t, err)
	uiDoc := string(uiMutations) + "\nfragment SceneMarkerData on SceneMarker { id title performers { id } }"

	body = gqlOperationRequest(t, gql, editor, uiDoc, "SceneMarkerUpdate",
		f(`{"id":"%d","title":"from plugin","seconds":3,"scene_id":"%d","primary_tag_id":"%d"}`, markerID, sc.ID, tg.ID))
	require.JSONEq(t, f(`{"data":{"sceneMarkerUpdate":{"id":"%d","title":"from plugin","performers":[{"id":"%d"}]}}}`, markerID, p1.ID), body)

	// Stash's marker form uses UpdateSceneMarker($input: SceneMarkerUpdateInput!) to set performers.
	body = gqlOperationRequest(t, gql, editor, uiDoc, "UpdateSceneMarker",
		f(`{"input":{"id":"%d","title":"from form","seconds":4,"scene_id":"%d","primary_tag_id":"%d","tag_ids":[],"performer_ids":["%d"]}}`, markerID, sc.ID, tg.ID, p2.ID))
	require.JSONEq(t, f(`{"data":{"sceneMarkerUpdate":{"id":"%d","title":"from form","performers":[{"id":"%d"}]}}}`, markerID, p2.ID), body)
}

// A performer who appears in no scene visible to a library-limited account stays
// hidden when attached to a visible marker (neither returned in SceneMarker.performers
// nor discoverable through marker_performers filters), and cannot be wiped by the
// limited account because LibraryLimitMiddleware refuses marker write mutations
// (in addition to pkg/user forbidding MODIFY on limited accounts).
func TestSceneMarkerPerformersLibraryLimitOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openUserDataTestDatabase(ctx, t)

	allowedTag := models.Tag{Name: "Allowed"}
	primaryTag := models.Tag{Name: "Primary"}
	pVisible := models.Performer{Name: "VisiblePerformer"}
	pHidden := models.Performer{Name: "HiddenPerformer"}
	scVisible := models.Scene{Title: "Visible scene"}
	scHidden := models.Scene{Title: "Hidden scene"}
	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}

	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &editor, ""))
		for _, tg := range []*models.Tag{&allowedTag, &primaryTag} {
			require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: tg}))
		}
		for _, p := range []*models.Performer{&pVisible, &pHidden} {
			require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: p}))
		}
		scVisible.TagIDs = models.NewRelatedIDs([]int{allowedTag.ID})
		scVisible.PerformerIDs = models.NewRelatedIDs([]int{pVisible.ID})
		require.NoError(t, db.Scene().Create(ctx, &scVisible, nil))

		scHidden.PerformerIDs = models.NewRelatedIDs([]int{pHidden.ID})
		require.NoError(t, db.Scene().Create(ctx, &scHidden, nil))
		return nil
	}))

	limit := &models.LibraryLimit{TagIDs: []int{allowedTag.ID}}
	limitedReader := models.User{ID: editor.ID + 1, Username: "limited-reader", Roles: models.Roles{models.RoleEnumRead}, LibraryLimit: limit}
	limitedEditor := models.User{ID: editor.ID + 2, Username: "limited-editor", Roles: models.Roles{models.RoleEnumRead, models.RoleEnumModify}, LibraryLimit: limit}

	p := paths.NewPaths(t.TempDir(), "")
	previous := newSceneFileDeleter
	newSceneFileDeleter = func() *scene.FileDeleter {
		return &scene.FileDeleter{Deleter: file.NewDeleter(), FileNamingAlgo: models.HashAlgorithmOshash, Paths: &p}
	}
	t.Cleanup(func() { newSceneFileDeleter = previous })

	repo := db.Repository()
	r := &Resolver{
		repository:   repo,
		hookExecutor: &mockHookExecutor{},
		sceneService: &scene.Service{File: repo.File, Repository: repo.Scene, MarkerRepository: repo.SceneMarker, Paths: &p},
	}
	srv := newTestGraphQLServer(r)
	srv.AroundFields(r.LibraryLimitMiddleware)
	gql := loaders.Middleware{Repository: repo}.Middleware(srv)
	as := func(u models.User, query string) string {
		t.Helper()
		return customFieldsRequest(t, gql, u, query, "{}")
	}
	f := fmt.Sprintf

	// Create three markers as the unlimited editor:
	// - visibleBoth: on visible scene, with both pVisible and pHidden
	// - visibleHiddenOnly: on visible scene, with only pHidden
	// - hiddenMarker: on hidden scene, with pHidden
	var visibleBothID, visibleHiddenOnlyID, hiddenMarkerID int
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		m1 := models.SceneMarker{Title: "both", Seconds: 1, SceneID: scVisible.ID, PrimaryTagID: primaryTag.ID, PerformerIDs: models.NewRelatedIDs([]int{pVisible.ID, pHidden.ID})}
		m2 := models.SceneMarker{Title: "hidden-only", Seconds: 2, SceneID: scVisible.ID, PrimaryTagID: primaryTag.ID, PerformerIDs: models.NewRelatedIDs([]int{pHidden.ID})}
		m3 := models.SceneMarker{Title: "hidden-scene", Seconds: 3, SceneID: scHidden.ID, PrimaryTagID: primaryTag.ID, PerformerIDs: models.NewRelatedIDs([]int{pHidden.ID})}
		require.NoError(t, db.SceneMarker().Create(ctx, &m1))
		require.NoError(t, db.SceneMarker().Create(ctx, &m2))
		require.NoError(t, db.SceneMarker().Create(ctx, &m3))
		visibleBothID, visibleHiddenOnlyID, hiddenMarkerID = m1.ID, m2.ID, m3.ID
		return nil
	}))
	_ = hiddenMarkerID

	// SceneMarker.performers omits pHidden on both findSceneMarkers and Scene.scene_markers,
	// and never returns hiddenMarker.
	body := as(limitedReader, `query { findSceneMarkers(filter:{sort:"seconds",direction:ASC}) { count scene_markers { id performers { id name } } } }`)
	require.JSONEq(t, f(`{"data":{"findSceneMarkers":{"count":2,"scene_markers":[{"id":"%d","performers":[{"id":"%d","name":"VisiblePerformer"}]},{"id":"%d","performers":[]}]}}}`,
		visibleBothID, pVisible.ID, visibleHiddenOnlyID), body)

	body = as(limitedReader, f(`query { findScene(id:"%d") { scene_markers { id performers { id } } } }`, scVisible.ID))
	require.JSONEq(t, f(`{"data":{"findScene":{"scene_markers":[{"id":"%d","performers":[{"id":"%d"}]},{"id":"%d","performers":[]}]}}}`,
		visibleBothID, pVisible.ID, visibleHiddenOnlyID), body)

	// Filtering by marker_performers must not reveal pHidden through INCLUDES, EXCLUDES, EQUALS, IS_NULL or NOT_NULL.
	body = as(limitedReader, f(`query { findSceneMarkers(scene_marker_filter:{marker_performers:{value:["%d"],modifier:INCLUDES}}) { count scene_markers { id } } }`, pHidden.ID))
	require.JSONEq(t, `{"data":{"findSceneMarkers":{"count":0,"scene_markers":[]}}}`, body)

	body = as(limitedReader, f(`query { findSceneMarkers(scene_marker_filter:{marker_performers:{value:["%d"],modifier:EXCLUDES}},filter:{sort:"seconds",direction:ASC}) { count scene_markers { id } } }`, pHidden.ID))
	require.JSONEq(t, f(`{"data":{"findSceneMarkers":{"count":2,"scene_markers":[{"id":"%d"},{"id":"%d"}]}}}`, visibleBothID, visibleHiddenOnlyID), body)

	body = as(limitedReader, f(`query { findSceneMarkers(scene_marker_filter:{marker_performers:{value:["%d"],modifier:EQUALS}}) { count scene_markers { id } } }`, pVisible.ID))
	require.JSONEq(t, f(`{"data":{"findSceneMarkers":{"count":1,"scene_markers":[{"id":"%d"}]}}}`, visibleBothID), body)

	body = as(limitedReader, `query { findSceneMarkers(scene_marker_filter:{marker_performers:{modifier:IS_NULL}}) { count scene_markers { id } } }`)
	require.JSONEq(t, f(`{"data":{"findSceneMarkers":{"count":1,"scene_markers":[{"id":"%d"}]}}}`, visibleHiddenOnlyID), body)

	body = as(limitedReader, `query { findSceneMarkers(scene_marker_filter:{marker_performers:{modifier:NOT_NULL}}) { count scene_markers { id } } }`)
	require.JSONEq(t, f(`{"data":{"findSceneMarkers":{"count":1,"scene_markers":[{"id":"%d"}]}}}`, visibleBothID), body)

	// Marker writes are refused for any account with a library limit, even one holding MODIFY,
	// so saving only the visible performer cannot drop pHidden.
	for _, u := range []models.User{limitedReader, limitedEditor} {
		for _, mut := range []string{
			f(`sceneMarkerUpdate(input:{id:"%d",performer_ids:["%d"]}) { id }`, visibleBothID, pVisible.ID),
			f(`bulkSceneMarkerUpdate(input:{ids:["%d"],tag_ids:{ids:["%d"],mode:SET}}) { id }`, visibleBothID, primaryTag.ID),
			f(`sceneMarkerCreate(input:{title:"x",seconds:9,scene_id:"%d",primary_tag_id:"%d"}) { id }`, scVisible.ID, primaryTag.ID),
			f(`sceneMarkerDestroy(id:"%d")`, visibleBothID),
			f(`sceneMarkersDestroy(ids:["%d"])`, visibleBothID),
		} {
			resp := as(u, "mutation { "+mut+" }")
			require.Contains(t, resp, "unauthorized", "%s: %s", u.Username, mut)
		}
	}

	// Verify as the unlimited editor that pHidden is still attached to visibleBoth.
	body = as(editor, f(`query { findScene(id:"%d") { scene_markers { id performers { id } } } }`, scVisible.ID))
	require.JSONEq(t, f(`{"data":{"findScene":{"scene_markers":[{"id":"%d","performers":[{"id":"%d"},{"id":"%d"}]},{"id":"%d","performers":[{"id":"%d"}]}]}}}`,
		visibleBothID, pVisible.ID, pHidden.ID, visibleHiddenOnlyID, pHidden.ID), body)
}

// A marker's rating and O-count are each user's own. Rating through the marker
// update needs MODIFY, as with scenes; sceneMarkerUserDataUpdate and the O
// mutations need only READ. Runs on SQLite, or PostgreSQL when PGSQL_TEST is
// set.
func TestSceneMarkerUserDataOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openUserDataTestDatabase(ctx, t)

	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	viewer := models.User{Username: "viewer", Roles: models.Roles{models.RoleEnumRead}}
	sc := models.Scene{Title: "A scene"}
	tg := models.Tag{Name: "A tag"}
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &editor, ""))
		require.NoError(t, db.User().Create(ctx, &viewer, ""))
		require.NoError(t, db.Scene().Create(ctx, &sc, nil))
		require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: &tg}))
		return nil
	}))

	p := paths.NewPaths(t.TempDir(), "")
	previous := newSceneFileDeleter
	newSceneFileDeleter = func() *scene.FileDeleter {
		return &scene.FileDeleter{Deleter: file.NewDeleter(), FileNamingAlgo: models.HashAlgorithmOshash, Paths: &p}
	}
	t.Cleanup(func() { newSceneFileDeleter = previous })

	repo := db.Repository()
	r := &Resolver{
		repository:   repo,
		hookExecutor: &mockHookExecutor{},
		sceneService: &scene.Service{File: repo.File, Repository: repo.Scene, MarkerRepository: repo.SceneMarker, Paths: &p},
	}
	srv := newTestGraphQLServer(r)
	srv.AroundFields(r.LibraryLimitMiddleware)
	gql := loaders.Middleware{Repository: repo}.Middleware(srv)
	request := func(u models.User, query string) string {
		t.Helper()
		return customFieldsRequest(t, gql, u, query, "{}")
	}
	f := fmt.Sprintf

	body := request(editor, f(`mutation { sceneMarkerCreate(input:{title:"m",seconds:1,scene_id:"%d",primary_tag_id:"%d",rating100:80}) { id rating100 o_counter } }`, sc.ID, tg.ID))
	require.Contains(t, body, `"rating100":80,"o_counter":0`, body)
	var markerID int
	require.NoError(t, txn.WithReadTxn(ctx, db, func(ctx context.Context) error {
		markers, err := db.SceneMarker().FindBySceneID(ctx, sc.ID)
		require.Len(t, markers, 1)
		markerID = markers[0].ID
		return err
	}))
	read := func(u models.User) string {
		t.Helper()
		return request(u, f(`query { findSceneMarker: findSceneMarkers(ids:["%d"]) { scene_markers { rating100 o_counter } } }`, markerID))
	}

	// the viewer can't edit the marker, but rates it for themselves
	body = request(viewer, f(`mutation { sceneMarkerUpdate(input:{id:"%d",rating100:10}) { id } }`, markerID))
	require.Contains(t, body, "errors", body)
	body = request(viewer, f(`mutation { sceneMarkerUserDataUpdate(input:{id:"%d",rating100:30}) { rating100 } }`, markerID))
	require.JSONEq(t, `{"data":{"sceneMarkerUserDataUpdate":{"rating100":30}}}`, body)
	require.Contains(t, read(viewer), `"rating100":30`)
	require.Contains(t, read(editor), `"rating100":80`)

	// the editor's update changes only the editor's rating
	body = request(editor, f(`mutation { sceneMarkerUpdate(input:{id:"%d",rating100:null}) { rating100 } }`, markerID))
	require.JSONEq(t, `{"data":{"sceneMarkerUpdate":{"rating100":null}}}`, body)
	require.Contains(t, read(viewer), `"rating100":30`)

	// O-count, never below zero
	o := func(u models.User, mutation string) string {
		t.Helper()
		return request(u, f(`mutation { %s(id:"%d") }`, mutation, markerID))
	}
	require.JSONEq(t, `{"data":{"sceneMarkerDecrementO":0}}`, o(viewer, "sceneMarkerDecrementO"))
	require.JSONEq(t, `{"data":{"sceneMarkerIncrementO":1}}`, o(viewer, "sceneMarkerIncrementO"))
	require.JSONEq(t, `{"data":{"sceneMarkerIncrementO":2}}`, o(viewer, "sceneMarkerIncrementO"))
	require.JSONEq(t, `{"data":{"sceneMarkerIncrementO":1}}`, o(editor, "sceneMarkerIncrementO"))
	require.Contains(t, read(viewer), `"o_counter":2`)
	require.JSONEq(t, `{"data":{"sceneMarkerResetO":0}}`, o(viewer, "sceneMarkerResetO"))
	require.Contains(t, read(editor), `"o_counter":1`)

	body = request(viewer, `mutation { sceneMarkerIncrementO(id:"999") }`)
	require.Contains(t, body, `"message":"scene marker with id 999 not found"`)
}

// bulkSceneMarkerUpdate adds, removes and sets the markers' own performers, and
// sets the caller's rating of each. Runs on SQLite, or PostgreSQL when
// PGSQL_TEST is set.
func TestBulkSceneMarkerPerformersAndRatingOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openUserDataTestDatabase(ctx, t)

	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	other := models.User{Username: "other", Roles: models.Roles{models.RoleEnumModify}}
	sc := models.Scene{Title: "A scene"}
	tg := models.Tag{Name: "A tag"}
	p1 := models.Performer{Name: "P1"}
	p2 := models.Performer{Name: "P2"}
	var m1, m2 models.SceneMarker
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &editor, ""))
		require.NoError(t, db.User().Create(ctx, &other, ""))
		require.NoError(t, db.Scene().Create(ctx, &sc, nil))
		require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: &tg}))
		for _, p := range []*models.Performer{&p1, &p2} {
			require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: p}))
		}
		m1 = models.SceneMarker{SceneID: sc.ID, PrimaryTagID: tg.ID, Seconds: 1, PerformerIDs: models.NewRelatedIDs([]int{p1.ID})}
		m2 = models.SceneMarker{SceneID: sc.ID, PrimaryTagID: tg.ID, Seconds: 2}
		require.NoError(t, db.SceneMarker().Create(ctx, &m1))
		return db.SceneMarker().Create(ctx, &m2)
	}))

	repo := db.Repository()
	r := &Resolver{repository: repo, hookExecutor: &mockHookExecutor{}}
	srv := newTestGraphQLServer(r)
	srv.AroundFields(r.LibraryLimitMiddleware)
	gql := loaders.Middleware{Repository: repo}.Middleware(srv)
	f := fmt.Sprintf
	bulk := func(u models.User, input string) string {
		t.Helper()
		return customFieldsRequest(t, gql, u, f(`mutation { bulkSceneMarkerUpdate(input:{ids:["%d","%d"],%s}) { performers { name } rating100 } }`, m1.ID, m2.ID, input), "{}")
	}

	body := bulk(editor, f(`performer_ids:{ids:["%d"],mode:ADD}`, p2.ID))
	require.JSONEq(t, `{"data":{"bulkSceneMarkerUpdate":[{"performers":[{"name":"P1"},{"name":"P2"}],"rating100":null},{"performers":[{"name":"P2"}],"rating100":null}]}}`, body)

	body = bulk(editor, f(`performer_ids:{ids:["%d"],mode:REMOVE},rating100:40`, p1.ID))
	require.JSONEq(t, `{"data":{"bulkSceneMarkerUpdate":[{"performers":[{"name":"P2"}],"rating100":40},{"performers":[{"name":"P2"}],"rating100":40}]}}`, body)

	// the other user's rating is their own
	body = bulk(other, `rating100:90`)
	require.JSONEq(t, `{"data":{"bulkSceneMarkerUpdate":[{"performers":[{"name":"P2"}],"rating100":90},{"performers":[{"name":"P2"}],"rating100":90}]}}`, body)

	body = bulk(editor, f(`performer_ids:{ids:["%d"],mode:SET}`, p1.ID))
	require.JSONEq(t, `{"data":{"bulkSceneMarkerUpdate":[{"performers":[{"name":"P1"}],"rating100":40},{"performers":[{"name":"P1"}],"rating100":40}]}}`, body)

	body = bulk(editor, `performer_ids:{ids:["999"],mode:ADD}`)
	require.Contains(t, body, `"message":"performer with id 999 not found"`)
	body = bulk(editor, `performer_ids:{ids:["999"],mode:REMOVE}`)
	require.NotContains(t, body, "errors", body)
}
