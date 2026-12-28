//go:build integration

package dlna

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/anacrolix/dms/upnpav"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/database"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/postgres"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/txn"

	// registers the SQLite post-migrations
	_ "github.com/stashapp/stash/pkg/sqlite/migrations"
)

// openTestDatabase opens a new SQLite database, or a throwaway PostgreSQL
// database when PGSQL_TEST is set.
func openTestDatabase(ctx context.Context, t *testing.T) database.Database {
	t.Helper()
	config.InitializeEmpty()

	dsn := os.Getenv("PGSQL_TEST")
	if dsn == "" {
		db := sqlite.NewDatabase()
		require.NoError(t, db.Open(ctx, filepath.Join(t.TempDir(), "stash.sqlite")))
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		return db
	}

	admin, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	require.NoError(t, err)
	name := fmt.Sprintf("dlna_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec("DROP DATABASE " + name)
		require.NoError(t, err)
		require.NoError(t, admin.Close())
	})
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	u.Path = "/" + name
	// these would win over the path
	q := u.Query()
	q.Del("dbname")
	q.Del("database")
	u.RawQuery = q.Encode()

	db := postgres.NewDatabase()
	require.NoError(t, db.Open(ctx, u.String()))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

type testUserResolver struct{ id int }

func (r testUserResolver) DLNAActivityUserID(context.Context) (int, bool, error) {
	return r.id, r.id != 0, nil
}

// leavingUserResolver has a user only the first time, like when a password is set
// while a player asks for a folder.
type leavingUserResolver struct {
	id    int
	calls *int
}

func (r leavingUserResolver) DLNAActivityUserID(context.Context) (int, bool, error) {
	*r.calls++
	return r.id, *r.calls == 1, nil
}

func titles(objs []interface{}) []string {
	ret := []string{}
	for _, o := range objs {
		switch o := o.(type) {
		case upnpav.Item:
			ret = append(ret, o.Title)
		case upnpav.Container:
			ret = append(ret, o.Title)
		}
	}
	return ret
}

func TestSceneListsOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openTestDatabase(ctx, t)

	user := models.User{Username: "viewer", Roles: models.Roles{models.RoleEnumAdmin}}
	other := models.User{Username: "other", Roles: models.Roles{models.RoleEnumRead}}
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	// the oldest first
	scenes := []struct {
		title  string
		rating int
		played int // hours after start, 0 if never played
	}{
		{"five", 100, 0},
		{"four and a half", 90, 3},
		{"four", 80, 5},
		{"three point nine", 79, 0},
		{"half", 10, 4},
		{"none", 0, 0},
	}

	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &user, ""))
		require.NoError(t, db.User().Create(ctx, &other, ""))
		asUser := models.WithUserID(ctx, user.ID)

		for i, s := range scenes {
			scene := models.NewScene()
			scene.Title = s.title
			scene.CreatedAt = start.Add(time.Duration(i) * time.Minute)
			if s.rating > 0 {
				scene.Rating = &s.rating
			}
			require.NoError(t, db.Scene().Create(asUser, &scene, nil))

			if s.played > 0 {
				_, err := db.Scene().AddViews(asUser, scene.ID, []time.Time{start.Add(time.Duration(s.played) * time.Hour)})
				require.NoError(t, err)
			}
			// must not be used
			otherPlayed := start
			if s.title == "four and a half" {
				// later than all others
				otherPlayed = start.Add(9 * time.Hour)
			}
			_, err := db.Scene().AddViews(models.WithUserID(ctx, other.ID), scene.ID, []time.Time{otherPlayed})
			require.NoError(t, err)
		}
		return nil
	}))

	service := func(userID int) *contentDirectoryService {
		return &contentDirectoryService{Server: &Server{
			repository:      NewRepository(db.Repository()),
			activityTracker: &ActivityTracker{userResolver: testUserResolver{userID}},
			VideoSortOrder:  "title",
		}}
	}
	browse := func(me *contentDirectoryService, path string) []string {
		if l, ok := getSceneList(path); ok {
			return titles(me.getSceneListScenes(l, []string{path}, ""))
		}
		return titles(me.getRatingScenes([]string{path}, ""))
	}

	me := service(user.ID)
	assert.Equal(t, []string{"half"}, browse(me, "1"))
	assert.Empty(t, browse(me, "2"))
	assert.Equal(t, []string{"three point nine"}, browse(me, "3"))
	assert.Equal(t, []string{"four", "four and a half"}, browse(me, "4"))
	assert.Equal(t, []string{"five"}, browse(me, "5"))

	assert.Equal(t, []string{"none", "half", "three point nine", "four", "four and a half", "five"}, browse(me, "recently-added"))
	assert.Equal(t, []string{"four", "half", "four and a half"}, browse(me, "recently-viewed"))
	assert.Equal(t, []string{"none", "three point nine", "five"}, browse(me, "unplayed"))
	assert.Subset(t, titles(me.getRootObjects()), []string{"all", "recently added", "recently viewed", "unplayed", "rating"})

	// too many for one page
	defer func(size int) { pageSize = size }(pageSize)
	pageSize = 2
	assert.Equal(t, []string{"none", "half"}, browse(me, "recently-added"))
	assert.Equal(t, []string{"Page 1", "Page 2"}, browse(me, "unplayed"))
	unplayed, _ := getSceneList("unplayed")
	page := me.getSceneListScenes(unplayed, []string{"unplayed", "page", "2"}, "")
	assert.Equal(t, []string{"five"}, titles(page))
	assert.Equal(t, "unplayed/page/2", page[0].(upnpav.Item).ParentID)
	// these only have the latest ones
	for _, id := range []string{"recently-added", "recently-viewed"} {
		l, _ := getSceneList(id)
		assert.Empty(t, me.getSceneListScenes(l, []string{id, "page", "2"}, ""), id)
	}

	assert.Empty(t, me.getSceneListScenes(unplayed, []string{"unplayed", "page", "x"}, ""))
	assert.Empty(t, me.getSceneListScenes(unplayed, []string{"unplayed", "x"}, ""))

	// DLNA can't know who is watching, if there are several users
	me = service(0)
	root := titles(me.getRootObjects())
	assert.Contains(t, root, "recently added")
	assert.NotContains(t, root, "recently viewed")
	assert.NotContains(t, root, "unplayed")
	// also not for a player that remembers them
	assert.Empty(t, browse(me, "recently-viewed"))
	assert.Empty(t, browse(me, "unplayed"))
	me.activityTracker.userResolver = leavingUserResolver{user.ID, new(int)}
	require.True(t, me.hasUser())
	assert.Empty(t, browse(me, "unplayed"))
	assert.Empty(t, me.getSceneListScenes(unplayed, []string{"unplayed", "page", "1"}, ""))
	assert.Empty(t, browse(me, "5"))
}

func TestSavedFiltersOnDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openTestDatabase(ctx, t)

	user := models.User{Username: "viewer", Roles: models.Roles{models.RoleEnumAdmin}}
	other := models.User{Username: "other", Roles: models.Roles{models.RoleEnumRead}}
	ids := map[string]int{}
	str := func(s string) *string { return &s }

	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &user, ""))
		require.NoError(t, db.User().Create(ctx, &other, ""))
		asUser := models.WithUserID(ctx, user.ID)

		parent := models.NewTag()
		parent.Name = "parent"
		require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: &parent}))
		child := models.NewTag()
		child.Name = "child"
		child.ParentIDs = models.NewRelatedIDs([]int{parent.ID})
		require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: &child}))

		for i, title := range []string{"a one", "a two", "a three", "b four"} {
			scene := models.NewScene()
			scene.Title = title
			rating := (i + 1) * 20
			scene.Rating = &rating
			if title != "a three" {
				scene.TagIDs = models.NewRelatedIDs([]int{child.ID})
			}
			require.NoError(t, db.Scene().Create(asUser, &scene, nil))
		}

		desc := models.SortDirectionEnumDesc
		tagged := map[string]interface{}{"tags": map[string]interface{}{
			"modifier": "INCLUDES",
			"value": map[string]interface{}{
				"items": []interface{}{map[string]interface{}{"id": strconv.Itoa(parent.ID), "label": "parent"}},
				"depth": -1,
			},
		}}
		for _, f := range []struct {
			as models.SavedFilter
			by int
		}{
			{models.SavedFilter{Name: "tagged", ObjectFilter: tagged, FindFilter: &models.FindFilterType{Sort: str("rating"), Direction: &desc}}, user.ID},
			{models.SavedFilter{Name: "tied", FindFilter: &models.FindFilterType{
				Sort:      str("tag_count"),
				Direction: &desc,
				Sorts: []models.FindSort{
					{Sort: "tag_count", Direction: &desc},
					{Sort: "rating", Direction: &desc},
				},
			}}, user.ID},
			{models.SavedFilter{Name: "search", ObjectFilter: tagged, FindFilter: &models.FindFilterType{Q: str("a"), Sort: str("title")}}, user.ID},
			{models.SavedFilter{Name: "random", FindFilter: &models.FindFilterType{Sort: str("random")}}, user.ID},
			{models.SavedFilter{Name: "bad sorts", FindFilter: &models.FindFilterType{
				Sorts: []models.FindSort{{Sort: "random_1"}, {Sort: "rating"}},
			}}, user.ID},
			{models.SavedFilter{Name: "unknown", ObjectFilter: map[string]interface{}{"future": map[string]interface{}{"value": "x"}}}, user.ID},
			{models.SavedFilter{Name: "images", Mode: models.FilterModeImages}, user.ID},
			{models.SavedFilter{Name: "private"}, other.ID},
		} {
			if f.as.Mode == "" {
				f.as.Mode = models.FilterModeScenes
			}
			require.NoError(t, db.SavedFilter().Create(models.WithUserID(ctx, f.by), &f.as))
			ids[f.as.Name] = f.as.ID
		}
		return nil
	}))

	service := func(userID int) *contentDirectoryService {
		return &contentDirectoryService{Server: &Server{
			repository:      NewRepository(db.Repository()),
			activityTracker: &ActivityTracker{userResolver: testUserResolver{userID}},
			VideoSortOrder:  "title",
		}}
	}
	me := service(user.ID)
	browse := func(name string, more ...string) []string {
		return titles(me.getSavedFilterScenes(append([]string{strconv.Itoa(ids[name])}, more...), ""))
	}

	assert.Contains(t, titles(me.getRootObjects()), "saved filters")
	assert.Equal(t, []string{"random", "search", "tagged", "tied"}, titles(me.getSavedFilters()))
	assert.Equal(t, []string{"b four", "a two", "a one"}, browse("tagged"), "by rating, with the sub-tag")
	assert.Equal(t, []string{"b four", "a two", "a one", "a three"}, browse("tied"), "by tag count, then by rating")
	assert.Equal(t, []string{"a one", "a two"}, browse("search"))
	assert.ElementsMatch(t, []string{"a one", "a two", "a three", "b four"}, browse("random"))
	for _, name := range []string{"bad sorts", "unknown", "images", "private"} {
		assert.Empty(t, browse(name), name)
	}

	// too many for one page
	defer func(size int) { pageSize = size }(pageSize)
	pageSize = 3
	assert.Equal(t, []string{"b four", "a two", "a one"}, browse("tagged"))
	assert.Equal(t, []string{"Page 1", "Page 2"}, browse("tied"))
	assert.Equal(t, []string{"b four", "a two", "a one"}, browse("tied", "page", "1"))
	assert.Equal(t, []string{"a three"}, browse("tied", "page", "2"))
	assert.Equal(t, []string{"Page 1", "Page 2"}, browse("random"))
	assert.ElementsMatch(t, []string{"a one", "a two", "a three", "b four"}, append(browse("random", "page", "1"), browse("random", "page", "2")...))

	// a random order saved by the interface is shuffled again each day
	todayRandom := "random_" + time.Now().Format("20060102")
	q, err := me.savedFilterQuery(&models.SavedFilter{FindFilter: &models.FindFilterType{Sort: str("random_12345678")}})
	require.NoError(t, err)
	assert.Equal(t, todayRandom, q.sort)
	desc := models.SortDirectionEnumDesc
	savedSorts := []models.FindSort{{Sort: "tag_count", Direction: &desc}, {Sort: "random_12345678"}}
	q, err = me.savedFilterQuery(&models.SavedFilter{FindFilter: &models.FindFilterType{Sorts: savedSorts}})
	require.NoError(t, err)
	assert.Equal(t, []models.FindSort{{Sort: "tag_count", Direction: &desc}, {Sort: todayRandom}}, q.findFilter(1, 25).Sorts)
	assert.Equal(t, "random_12345678", savedSorts[1].Sort)

	// a password is set while a player opens a filter, or one of its pages
	for _, more := range [][]string{nil, {"page", "1"}} {
		me = service(0)
		me.activityTracker.userResolver = leavingUserResolver{user.ID, new(int)}
		assert.Empty(t, browse("tagged", more...), more)
	}

	// filters belong to an account
	me = service(0)
	assert.NotContains(t, titles(me.getRootObjects()), "saved filters")
	assert.Empty(t, me.getSavedFilters())
	assert.Empty(t, browse("tagged"))
}
