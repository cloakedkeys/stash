//go:build integration

package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/database"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/plugin"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/txn"
	"github.com/stretchr/testify/require"
)

type performerCreditsFixture struct {
	db         database.Database
	gql        http.Handler
	editor     models.User
	sceneID    int
	performers [3]int
	tags       [2]int
}

func newPerformerCreditsFixture(ctx context.Context, t *testing.T) *performerCreditsFixture {
	t.Helper()
	f := &performerCreditsFixture{db: openUserDataTestDatabase(ctx, t)}
	db := f.db

	f.editor = models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		if err := db.User().Create(ctx, &f.editor, ""); err != nil {
			return err
		}
		for i, name := range []string{"Jane Doe", "John Roe", "Sam Poe"} {
			p := models.NewPerformer()
			p.Name = name
			if err := db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: &p}); err != nil {
				return err
			}
			f.performers[i] = p.ID
		}
		for i, name := range []string{"Blonde", "Tall"} {
			tag := models.NewTag()
			tag.Name = name
			if err := db.Tag().Create(ctx, &models.CreateTagInput{Tag: &tag}); err != nil {
				return err
			}
			f.tags[i] = tag.ID
		}
		s := models.Scene{Title: "A scene"}
		if err := db.Scene().Create(ctx, &s, nil); err != nil {
			return err
		}
		f.sceneID = s.ID
		return nil
	}))

	r := &Resolver{
		repository:   db.Repository(),
		hookExecutor: &mockHookExecutor{},
		sceneService: &scene.Service{File: db.File(), Repository: db.Scene(), MarkerRepository: db.SceneMarker(), PluginCache: plugin.NewCache(config.GetInstance()), Config: config.GetInstance()},
	}
	srv := newTestGraphQLServer(r)
	srv.AroundFields(r.LibraryLimitMiddleware)
	f.gql = loaders.Middleware{Repository: r.repository}.Middleware(srv)
	return f
}

func (f *performerCreditsFixture) request(t *testing.T, query string) string {
	t.Helper()
	return customFieldsRequest(t, f.gql, f.editor, query, "{}")
}

// credits returns the scene's credits, with performers and tags written as P
// and T and their index.
func (f *performerCreditsFixture) credits(t *testing.T, sceneID int) string {
	t.Helper()
	body := f.request(t, fmt.Sprintf(`{ findScene(id:"%d") { performer_credits { performer { name } credited_as role main tags { name } } } }`, sceneID))
	for i, name := range []string{"Jane Doe", "John Roe", "Sam Poe"} {
		body = strings.ReplaceAll(body, fmt.Sprintf(`{"name":%q}`, name), fmt.Sprintf(`"P%d"`, i))
	}
	for i, name := range []string{"Blonde", "Tall"} {
		body = strings.ReplaceAll(body, fmt.Sprintf(`{"name":%q}`, name), fmt.Sprintf(`"T%d"`, i))
	}
	return body
}

// tagRows counts the per-performer tag rows of a performer in the scene.
func (f *performerCreditsFixture) tagRows(ctx context.Context, t *testing.T, performerID int) int {
	t.Helper()
	var n int
	require.NoError(t, txn.WithReadTxn(ctx, f.db, func(ctx context.Context) error {
		credits, err := f.db.Scene().GetManyPerformerCredits(ctx, []int{f.sceneID})
		for _, c := range credits[0] {
			if c.PerformerID == performerID {
				n = len(c.TagIDs)
			}
		}
		return err
	}))
	return n
}

func (f *performerCreditsFixture) setCredits(t *testing.T) {
	t.Helper()
	p, tg := f.performers, f.tags
	body := f.request(t, fmt.Sprintf(`mutation { sceneUpdate(input:{id:"%d",performer_credits:[
		{performer_id:"%d",credited_as:"  Jane  ",role:"Lead",main:true,tag_ids:["%d","%d","%d"]},
		{performer_id:"%d",credited_as:"",role:" ",tag_ids:["%d"]}
	]}) { id } }`, f.sceneID, p[0], tg[0], tg[1], tg[0], p[1], tg[1]))
	require.NotContains(t, body, "errors")
}

// Rule 1: performer_credits is the whole list of performers, each with a
// credit. Runs on SQLite, or PostgreSQL when PGSQL_TEST is set.
func TestScenePerformerCreditsSetOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := newPerformerCreditsFixture(ctx, t)
	p, tg := f.performers, f.tags

	f.setCredits(t)
	// trimmed, an empty one is null, and a tag given twice is stored once
	require.JSONEq(t, `{"data":{"findScene":{"performer_credits":[
		{"performer":"P0","credited_as":"Jane","role":"Lead","main":true,"tags":["T0","T1"]},
		{"performer":"P1","credited_as":null,"role":null,"main":null,"tags":["T1"]}
	]}}}`, f.credits(t, f.sceneID))

	// a second list replaces the first: a performer left out leaves the scene
	body := f.request(t, fmt.Sprintf(`mutation { sceneUpdate(input:{id:"%d",performer_credits:[
		{performer_id:"%d",role:"Lead",main:false},
		{performer_id:"%d",credited_as:"Sam"}
	]}) { id } }`, f.sceneID, p[0], p[2]))
	require.NotContains(t, body, "errors")
	require.JSONEq(t, `{"data":{"findScene":{"performer_credits":[
		{"performer":"P0","credited_as":null,"role":"Lead","main":false,"tags":[]},
		{"performer":"P2","credited_as":"Sam","role":null,"main":null,"tags":[]}
	]}}}`, f.credits(t, f.sceneID))
	require.Zero(t, f.tagRows(ctx, t, p[1]))

	// errors change nothing
	before := f.credits(t, f.sceneID)
	for query, want := range map[string]string{
		fmt.Sprintf(`sceneUpdate(input:{id:"%d",performer_ids:["%d"],performer_credits:[{performer_id:"%d"}]}) { id }`, f.sceneID, p[0], p[0]):                 errPerformerCreditsWithIDs.Error(),
		fmt.Sprintf(`sceneUpdate(input:{id:"%d",performer_credits:[{performer_id:"%d"},{performer_id:"%d"}]}) { id }`, f.sceneID, p[0], p[0]):                  fmt.Sprintf("performer with id %d is given more than once", p[0]),
		fmt.Sprintf(`sceneUpdate(input:{id:"%d",performer_credits:[{performer_id:"%d",role:"%s"}]}) { id }`, f.sceneID, p[0], strings.Repeat("é", 256)):        "role must be at most 255 characters",
		fmt.Sprintf(`sceneUpdate(input:{id:"%d",performer_credits:[{performer_id:"%d",tag_ids:["999999"]}]}) { id }`, f.sceneID, p[0]):                         "tag with id 999999 not found",
		fmt.Sprintf(`sceneCreate(input:{title:"New",performer_ids:["%d"],performer_credits:[{performer_id:"%d"}]}) { id }`, p[0], p[0]):                        errPerformerCreditsWithIDs.Error(),
		fmt.Sprintf(`sceneUpdate(input:{id:"%d",performer_credits:[{performer_id:"%d",credited_as:"%s"}]}) { id }`, f.sceneID, p[0], strings.Repeat("a", 256)): "credited_as must be at most 255 characters",
	} {
		body := f.request(t, "mutation { "+query+" }")
		require.Contains(t, body, want, query)
	}
	require.Equal(t, before, f.credits(t, f.sceneID))

	// 255 characters is allowed
	body = f.request(t, fmt.Sprintf(`mutation { sceneUpdate(input:{id:"%d",performer_credits:[{performer_id:"%d",role:"%s"}]}) { id } }`, f.sceneID, p[0], strings.Repeat("é", 255)))
	require.NotContains(t, body, "errors")

	// an empty list removes every performer
	body = f.request(t, fmt.Sprintf(`mutation { sceneUpdate(input:{id:"%d",performer_credits:[]}) { id } }`, f.sceneID))
	require.NotContains(t, body, "errors")
	require.JSONEq(t, `{"data":{"findScene":{"performer_credits":[]}}}`, f.credits(t, f.sceneID))

	// a new scene can be made with credits
	body = f.request(t, fmt.Sprintf(`mutation { sceneCreate(input:{title:"New",performer_credits:[{performer_id:"%d",credited_as:"Janey",tag_ids:["%d"]}]}) { id } }`, p[0], tg[0]))
	require.NotContains(t, body, "errors")
	var newID int
	_, err := fmt.Sscanf(body[strings.Index(body, `"id":"`)+len(`"id":"`):], "%d", &newID)
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"findScene":{"performer_credits":[
		{"performer":"P0","credited_as":"Janey","role":null,"main":null,"tags":["T0"]}
	]}}}`, f.credits(t, newID))
}

// Rule 2 and 3: a client that only knows performer_ids changes who is in the
// scene, and the performers who stay keep their credit. Runs on SQLite, or
// PostgreSQL when PGSQL_TEST is set.
func TestScenePerformerCreditsKeptByPerformerIDsOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := newPerformerCreditsFixture(ctx, t)
	p := f.performers
	janeCredit := `{"performer":"P0","credited_as":"Jane","role":"Lead","main":true,"tags":["T0","T1"]}`

	update := func(input string) {
		t.Helper()
		body := f.request(t, fmt.Sprintf(`mutation { sceneUpdate(input:{id:"%d",%s}) { id } }`, f.sceneID, input))
		require.NotContains(t, body, "errors")
	}
	bulk := func(mode string, ids ...int) {
		t.Helper()
		var s []string
		for _, id := range ids {
			s = append(s, fmt.Sprintf(`"%d"`, id))
		}
		body := f.request(t, fmt.Sprintf(`mutation { bulkSceneUpdate(input:{ids:["%d"],performer_ids:{mode:%s,ids:[%s]}}) { id } }`, f.sceneID, mode, strings.Join(s, ",")))
		require.NotContains(t, body, "errors")
	}

	// update: P1 leaves, P2 joins
	f.setCredits(t)
	update(fmt.Sprintf(`performer_ids:["%d","%d"]`, p[2], p[0]))
	require.JSONEq(t, `{"data":{"findScene":{"performer_credits":[`+janeCredit+`,
		{"performer":"P2","credited_as":null,"role":null,"main":null,"tags":[]}
	]}}}`, f.credits(t, f.sceneID))
	require.Zero(t, f.tagRows(ctx, t, p[1]))

	// an update that doesn't touch the performers
	update(`title:"Renamed"`)
	require.Contains(t, f.credits(t, f.sceneID), janeCredit)

	// bulk set, add and remove
	f.setCredits(t)
	bulk("SET", p[0], p[2])
	require.Contains(t, f.credits(t, f.sceneID), janeCredit)
	bulk("ADD", p[1])
	require.Contains(t, f.credits(t, f.sceneID), janeCredit)
	bulk("REMOVE", p[1])
	require.Contains(t, f.credits(t, f.sceneID), janeCredit)

	// a performer who is removed loses their credit, and comes back without it
	bulk("REMOVE", p[0])
	require.Zero(t, f.tagRows(ctx, t, p[0]))
	bulk("ADD", p[0])
	require.Contains(t, f.credits(t, f.sceneID), `{"performer":"P0","credited_as":null,"role":null,"main":null,"tags":[]}`)

	// a full save from the store, as an import of an existing scene does
	f.setCredits(t)
	require.NoError(t, txn.WithTxn(ctx, f.db, func(ctx context.Context) error {
		s, err := f.db.Scene().Find(ctx, f.sceneID)
		if err != nil {
			return err
		}
		s.PerformerIDs = models.NewRelatedIDs([]int{p[0], p[2]})
		return f.db.Scene().Update(ctx, s)
	}))
	require.JSONEq(t, `{"data":{"findScene":{"performer_credits":[`+janeCredit+`,
		{"performer":"P2","credited_as":null,"role":null,"main":null,"tags":[]}
	]}}}`, f.credits(t, f.sceneID))
	require.Zero(t, f.tagRows(ctx, t, p[1]))

	// locked performers keep their credits too
	update(`locked_fields:[PERFORMERS]`)
	update(fmt.Sprintf(`performer_credits:[{performer_id:"%d"},{performer_id:"%d"}]`, p[0], p[2]))
	require.Contains(t, f.credits(t, f.sceneID), janeCredit)
	// unless they are unlocked in the same save
	update(fmt.Sprintf(`locked_fields:[],performer_credits:[{performer_id:"%d",credited_as:"J"},{performer_id:"%d"}]`, p[0], p[2]))
	require.Contains(t, f.credits(t, f.sceneID), `{"performer":"P0","credited_as":"J","role":null,"main":null,"tags":[]}`)
}

// A reader limited to part of the library sees the tags on the credits of the
// scenes they can see. Runs on SQLite, or PostgreSQL when PGSQL_TEST is set.
func TestScenePerformerCreditTagsWithLibraryLimitOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := newPerformerCreditsFixture(ctx, t)
	p, tg := f.performers, f.tags

	// the scene is visible for its own tag, T0; T1 is only on a credit
	body := f.request(t, fmt.Sprintf(`mutation { sceneUpdate(input:{id:"%d",tag_ids:["%d"],performer_credits:[{performer_id:"%d",tag_ids:["%d"]}]}) { id } }`, f.sceneID, tg[0], p[0], tg[1]))
	require.NotContains(t, body, "errors")

	reader := models.User{Username: "reader", Roles: models.Roles{models.RoleEnumRead}, LibraryLimit: &models.LibraryLimit{TagIDs: []int{tg[0]}}}
	body = customFieldsRequest(t, f.gql, reader, fmt.Sprintf(`{ findScene(id:"%d") { performer_credits { tags { name } } } }`, f.sceneID), "{}")
	require.JSONEq(t, `{"data":{"findScene":{"performer_credits":[{"tags":[{"name":"Tall"}]}]}}}`, body)
}

// The edit form offers the roles in use, the most used first, and only from
// scenes a limited reader can see. Runs on SQLite, or PostgreSQL when
// PGSQL_TEST is set.
func TestScenePerformerRolesOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := newPerformerCreditsFixture(ctx, t)
	p, tg := f.performers, f.tags

	require.JSONEq(t, `{"data":{"scenePerformerRoles":[]}}`, f.request(t, `{ scenePerformerRoles }`))

	body := f.request(t, fmt.Sprintf(`mutation { sceneUpdate(input:{id:"%d",tag_ids:["%d"],performer_credits:[
		{performer_id:"%d",role:"Extra"},{performer_id:"%d",role:"Lead"},{performer_id:"%d"}
	]}) { id } }`, f.sceneID, tg[0], p[0], p[1], p[2]))
	require.NotContains(t, body, "errors")
	body = f.request(t, fmt.Sprintf(`mutation { sceneCreate(input:{title:"Another",performer_credits:[{performer_id:"%d",role:"Lead"},{performer_id:"%d",role:"Hidden"}]}) { id } }`, p[0], p[1]))
	require.NotContains(t, body, "errors")

	require.JSONEq(t, `{"data":{"scenePerformerRoles":["Lead","Extra","Hidden"]}}`, f.request(t, `{ scenePerformerRoles }`))

	reader := models.User{Username: "reader", Roles: models.Roles{models.RoleEnumRead}, LibraryLimit: &models.LibraryLimit{TagIDs: []int{tg[0]}}}
	body = customFieldsRequest(t, f.gql, reader, `{ scenePerformerRoles }`, "{}")
	require.JSONEq(t, `{"data":{"scenePerformerRoles":["Extra","Lead"]}}`, body)
}

// performer_credit matches a scene when one performer's credit meets every
// part of the criterion: a performer with the tag and another without it, in
// the same scene, in both orders. Runs on SQLite, or PostgreSQL when
// PGSQL_TEST is set.
func TestScenePerformerCreditFilterOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := newPerformerCreditsFixture(ctx, t)
	p, tg := f.performers, f.tags

	create := func(title, input string) {
		t.Helper()
		body := f.request(t, fmt.Sprintf(`mutation { sceneCreate(input:{title:%q,%s}) { id } }`, title, input))
		require.NotContains(t, body, "errors")
	}
	// A: P0 is the blonde one. B: P1 is, with P0 there too. C: the scene is
	// tagged blonde, and P0 has no tags. D: P0 alone, a main role.
	create("A", fmt.Sprintf(`performer_credits:[{performer_id:"%d",tag_ids:["%d"],role:"Lead"},{performer_id:"%d"}]`, p[0], tg[0], p[1]))
	create("B", fmt.Sprintf(`performer_credits:[{performer_id:"%d"},{performer_id:"%d",tag_ids:["%d"]}]`, p[0], p[1], tg[0]))
	create("C", fmt.Sprintf(`tag_ids:["%d"],performer_credits:[{performer_id:"%d",credited_as:"Janey"}]`, tg[0], p[0]))
	create("D", fmt.Sprintf(`performer_credits:[{performer_id:"%d",main:true,tag_ids:["%d","%d"]}]`, p[0], tg[0], tg[1]))

	find := func(filter string) string {
		t.Helper()
		body := f.request(t, fmt.Sprintf(`{ findScenes(scene_filter:%s, filter:{sort:"title",direction:ASC,per_page:-1}) { scenes { title } } }`, filter))
		require.NotContains(t, body, "errors")
		var titles []string
		for _, part := range strings.Split(body, `"title":"`)[1:] {
			title, _, _ := strings.Cut(part, `"`)
			titles = append(titles, title)
		}
		return strings.Join(titles, ",")
	}
	credit := func(fields string) string {
		return "{performer_credit:{" + fields + "}}"
	}

	p0, p1 := fmt.Sprintf(`performer_ids:["%d"]`, p[0]), fmt.Sprintf(`performer_ids:["%d"]`, p[1])
	blonde, both := fmt.Sprintf(`tag_ids:["%d"]`, tg[0]), fmt.Sprintf(`tag_ids:["%d","%d"]`, tg[0], tg[1])

	require.Equal(t, "A,D", find(credit(p0+","+blonde)))
	require.Equal(t, "B", find(credit(p1+","+blonde)))
	require.Equal(t, "A,C,D", find(credit(p0+","+blonde+",include_scene_tags:true")))
	require.Equal(t, "D", find(credit(p0+","+both)))
	require.Equal(t, "A,B,C,D", find(credit(p0)))
	require.Equal(t, "A,B,D", find(credit(fmt.Sprintf(`performer_ids:["%d","%d"],%s`, p[0], p[1], blonde))))
	require.Equal(t, "A", find(credit(p0+`,role:{value:"lead",modifier:EQUALS}`)))
	require.Equal(t, "C", find(credit(p0+`,credited_as:{value:"jan",modifier:INCLUDES}`)))
	require.Equal(t, "D", find(credit(p0+",main:true")))
	require.Equal(t, "A,B,C", find(credit(p0+",main:false")))
	require.Equal(t, "", find(credit(`performer_ids:[]`)))
	// inside NOT, as any other criterion
	require.Equal(t, "A scene,B,C", find(`{NOT:`+credit(p0+","+blonde)+`}`))

	// the search box finds a credited name
	body := f.request(t, `{ findScenes(filter:{q:"Janey"}) { scenes { title } } }`)
	require.JSONEq(t, `{"data":{"findScenes":{"scenes":[{"title":"C"}]}}}`, body)
}
