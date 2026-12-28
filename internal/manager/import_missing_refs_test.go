//go:build integration

package manager

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/database"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/postgres"
	"github.com/stashapp/stash/pkg/sqlite"
	_ "github.com/stashapp/stash/pkg/sqlite/migrations"
	"github.com/stashapp/stash/pkg/tag"
	"github.com/stashapp/stash/pkg/txn"
)

func openImportTestDatabase(ctx context.Context, t *testing.T) database.Database {
	t.Helper()
	config.InitializeEmpty()

	dsn := os.Getenv("PGSQL_TEST")
	if dsn == "" {
		db := sqlite.NewDatabase()
		require.NoError(t, db.Open(ctx, filepath.Join(t.TempDir(), "import.sqlite")))
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		return db
	}

	admin, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	require.NoError(t, err)
	name := fmt.Sprintf("mgr_import_%d", time.Now().UnixNano())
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
	q := u.Query()
	q.Del("dbname")
	q.Del("database")
	u.RawQuery = q.Encode()

	db := postgres.NewDatabase()
	require.NoError(t, db.Open(ctx, u.String()))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func TestImportGroupsWithMissingLinks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openImportTestDatabase(ctx, t)

	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.Group().Create(ctx, &models.Group{Name: "Existing Sub", Synopsis: "kept sub"}))
		return db.Group().Create(ctx, &models.Group{Name: "Already Here", Synopsis: "kept duplicate"})
	}))

	task := ImportTask{
		repository:          db.Repository(),
		MissingRefBehaviour: models.ImportMissingRefEnumCreate,
		DuplicateBehaviour:  ImportDuplicateEnumIgnore,
	}
	task.json.json.Groups = t.TempDir()

	// 1. No sub-groups, missing studio and tag.
	standalone := jsonschema.Group{
		Name:     "Standalone",
		Synopsis: "standalone group",
		Studio:   "Created Standalone Studio",
		Tags:     []string{"Created Standalone Tag"},
	}
	require.NoError(t, task.json.saveGroup("01_standalone.json", &standalone))

	// 2. Existing sub-group, missing studio and tag.
	withExistingSub := jsonschema.Group{
		Name:      "With Existing Sub",
		Studio:    "Created Existing-Sub Studio",
		Tags:      []string{"Created Existing-Sub Tag"},
		SubGroups: []jsonschema.SubGroupDescription{{Group: "Existing Sub", Description: "first"}},
	}
	require.NoError(t, task.json.saveGroup("02_with_existing_sub.json", &withExistingSub))

	// 3. Containing group listed before two sub-groups that come later, plus a
	// sub-group that isn't in the export at all, with missing studio and tag.
	series := jsonschema.Group{
		Name:     "Series",
		Synopsis: "full series",
		Studio:   "Created Series Studio",
		Tags:     []string{"Created Series Tag"},
		SubGroups: []jsonschema.SubGroupDescription{
			{Group: "Volume 1", Description: "vol 1"},
			{Group: "Volume 2", Description: "vol 2"},
		},
	}
	require.NoError(t, task.json.saveGroup("03_series.json", &series))

	vol1 := jsonschema.Group{
		Name:     "Volume 1",
		Synopsis: "real volume 1",
		Studio:   "Created Volume 1 Studio",
		Tags:     []string{"Created Volume 1 Tag"},
	}
	require.NoError(t, task.json.saveGroup("04_vol1.json", &vol1))

	// Volume 2 itself waits on a sub-group not in the export, so both Volume 2
	// and Series end up pending, and Volume 2 must be created with its real
	// synopsis before Series links to it.
	vol2 := jsonschema.Group{
		Name:      "Volume 2",
		Synopsis:  "real volume 2",
		SubGroups: []jsonschema.SubGroupDescription{{Group: "Bonus Stub"}},
	}
	require.NoError(t, task.json.saveGroup("05_vol2.json", &vol2))

	// 4. Duplicate group skipped with DuplicateBehaviour=Ignore must not create
	// its missing studio, tag, or sub-group (#2523).
	skipped := jsonschema.Group{
		Name:      "Already Here",
		Studio:    "Skipped Group Studio",
		Tags:      []string{"Skipped Group Tag"},
		SubGroups: []jsonschema.SubGroupDescription{{Group: "Skipped Sub"}},
	}
	require.NoError(t, task.json.saveGroup("06_skipped.json", &skipped))

	task.ImportGroups(ctx)

	require.NoError(t, task.repository.WithReadTxn(ctx, func(ctx context.Context) error {
		findGroup := func(name string) *models.Group {
			t.Helper()
			g, err := db.Group().FindByName(ctx, name, false)
			require.NoError(t, err)
			require.NotNil(t, g, "group %q should exist", name)
			return g
		}
		assertStudio := func(g *models.Group, want string) {
			t.Helper()
			require.NotNil(t, g.StudioID, "group %q should have studio %q", g.Name, want)
			s, err := db.Studio().Find(ctx, *g.StudioID)
			require.NoError(t, err)
			require.NotNil(t, s)
			assert.Equal(t, want, s.Name)
		}
		assertTags := func(g *models.Group, want ...string) {
			t.Helper()
			tags, err := db.Tag().FindByGroupID(ctx, g.ID)
			require.NoError(t, err)
			assert.ElementsMatch(t, want, tag.GetNames(tags))
		}

		gStandalone := findGroup("Standalone")
		assert.Equal(t, "standalone group", gStandalone.Synopsis)
		assertStudio(gStandalone, "Created Standalone Studio")
		assertTags(gStandalone, "Created Standalone Tag")

		gExistingSub := findGroup("With Existing Sub")
		assertStudio(gExistingSub, "Created Existing-Sub Studio")
		assertTags(gExistingSub, "Created Existing-Sub Tag")
		subs, err := db.Group().GetSubGroupDescriptions(ctx, gExistingSub.ID)
		require.NoError(t, err)
		require.Len(t, subs, 1)

		gVol1 := findGroup("Volume 1")
		assert.Equal(t, "real volume 1", gVol1.Synopsis)
		assertStudio(gVol1, "Created Volume 1 Studio")
		assertTags(gVol1, "Created Volume 1 Tag")

		gVol2 := findGroup("Volume 2")
		assert.Equal(t, "real volume 2", gVol2.Synopsis)
		findGroup("Bonus Stub")

		gSeries := findGroup("Series")
		assert.Equal(t, "full series", gSeries.Synopsis)
		assertStudio(gSeries, "Created Series Studio")
		assertTags(gSeries, "Created Series Tag")
		seriesSubs, err := db.Group().GetSubGroupDescriptions(ctx, gSeries.ID)
		require.NoError(t, err)
		assert.Len(t, seriesSubs, 2)

		// Skipped duplicate created nothing.
		skippedStudio, err := db.Studio().FindByName(ctx, "Skipped Group Studio", false)
		require.NoError(t, err)
		assert.Nil(t, skippedStudio)
		skippedTags, err := db.Tag().FindByNames(ctx, []string{"Skipped Group Tag"}, false)
		require.NoError(t, err)
		assert.Empty(t, skippedTags)
		skippedSub, err := db.Group().FindByName(ctx, "Skipped Sub", false)
		require.NoError(t, err)
		assert.Nil(t, skippedSub)
		return nil
	}))

	// With "Ignore" for missing references, a group with a missing studio and
	// tag is still imported without creating them.
	task.MissingRefBehaviour = models.ImportMissingRefEnumIgnore
	task.json.json.Groups = t.TempDir()
	ignoredRefs := jsonschema.Group{
		Name:     "Ignored Refs Group",
		Synopsis: "imported without refs",
		Studio:   "Missing Ignored Studio",
		Tags:     []string{"Missing Ignored Tag"},
	}
	require.NoError(t, task.json.saveGroup("ignored.json", &ignoredRefs))
	task.ImportGroups(ctx)

	require.NoError(t, task.repository.WithReadTxn(ctx, func(ctx context.Context) error {
		g, err := db.Group().FindByName(ctx, "Ignored Refs Group", false)
		require.NoError(t, err)
		require.NotNil(t, g)
		assert.Equal(t, "imported without refs", g.Synopsis)
		assert.Nil(t, g.StudioID)
		s, err := db.Studio().FindByName(ctx, "Missing Ignored Studio", false)
		require.NoError(t, err)
		assert.Nil(t, s)
		return nil
	}))
}

func TestImportStudiosWithMissingLinks(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openImportTestDatabase(ctx, t)

	var existingParentID int
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		parent := models.Studio{Name: "Existing Parent"}
		require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: &parent}))
		existingParentID = parent.ID
		dup := models.Studio{Name: "Already Here", Details: "kept"}
		return db.Studio().Create(ctx, &models.CreateStudioInput{Studio: &dup})
	}))

	task := ImportTask{
		repository:          db.Repository(),
		MissingRefBehaviour: models.ImportMissingRefEnumCreate,
		DuplicateBehaviour:  ImportDuplicateEnumIgnore,
	}
	task.json.json.Studios = t.TempDir()

	// 1. No parent, missing tag.
	standalone := jsonschema.Studio{
		Name:    "Standalone Studio",
		Details: "standalone",
		Tags:    []string{"Created Standalone Studio Tag"},
	}
	require.NoError(t, task.json.saveStudio("01_standalone.json", &standalone))

	// 2. Existing parent, missing tag (reported in #2527).
	withExistingParent := jsonschema.Studio{
		Name:         "Child Of Existing",
		Details:      "has existing parent",
		ParentStudio: "Existing Parent",
		Tags:         []string{"Created Existing-Parent Tag"},
	}
	require.NoError(t, task.json.saveStudio("02_child_existing.json", &withExistingParent))

	// 3. Grandchild listed before Child, where Child's parent is missing from
	// the export altogether, and both have missing tags.
	grandchild := jsonschema.Studio{
		Name:         "Grandchild",
		Details:      "real grandchild",
		ParentStudio: "Child",
		Tags:         []string{"Created Grandchild Tag"},
	}
	require.NoError(t, task.json.saveStudio("03_grandchild.json", &grandchild))

	child := jsonschema.Studio{
		Name:         "Child",
		Details:      "real child",
		ParentStudio: "Missing Root Studio",
		Tags:         []string{"Created Child Tag"},
	}
	require.NoError(t, task.json.saveStudio("04_child.json", &child))

	// 4. Duplicate studio skipped with DuplicateBehaviour=Ignore creates no
	// missing parent or tag (#2523).
	skipped := jsonschema.Studio{
		Name:         "Already Here",
		ParentStudio: "Skipped Parent Studio",
		Tags:         []string{"Skipped Studio Tag"},
	}
	require.NoError(t, task.json.saveStudio("05_skipped.json", &skipped))

	task.ImportStudios(ctx)

	require.NoError(t, task.repository.WithReadTxn(ctx, func(ctx context.Context) error {
		findStudio := func(name string) *models.Studio {
			t.Helper()
			s, err := db.Studio().FindByName(ctx, name, false)
			require.NoError(t, err)
			require.NotNil(t, s, "studio %q should exist", name)
			return s
		}
		assertTags := func(s *models.Studio, want ...string) {
			t.Helper()
			tags, err := db.Tag().FindByStudioID(ctx, s.ID)
			require.NoError(t, err)
			assert.ElementsMatch(t, want, tag.GetNames(tags))
		}

		sStandalone := findStudio("Standalone Studio")
		assert.Equal(t, "standalone", sStandalone.Details)
		assertTags(sStandalone, "Created Standalone Studio Tag")

		sExisting := findStudio("Child Of Existing")
		assert.Equal(t, "has existing parent", sExisting.Details)
		require.NotNil(t, sExisting.ParentID)
		assert.Equal(t, existingParentID, *sExisting.ParentID)
		assertTags(sExisting, "Created Existing-Parent Tag")

		sRoot := findStudio("Missing Root Studio")
		sChild := findStudio("Child")
		assert.Equal(t, "real child", sChild.Details)
		require.NotNil(t, sChild.ParentID)
		assert.Equal(t, sRoot.ID, *sChild.ParentID)
		assertTags(sChild, "Created Child Tag")

		sGrandchild := findStudio("Grandchild")
		assert.Equal(t, "real grandchild", sGrandchild.Details)
		require.NotNil(t, sGrandchild.ParentID)
		assert.Equal(t, sChild.ID, *sGrandchild.ParentID)
		assertTags(sGrandchild, "Created Grandchild Tag")

		skippedParent, err := db.Studio().FindByName(ctx, "Skipped Parent Studio", false)
		require.NoError(t, err)
		assert.Nil(t, skippedParent)
		skippedTags, err := db.Tag().FindByNames(ctx, []string{"Skipped Studio Tag"}, false)
		require.NoError(t, err)
		assert.Empty(t, skippedTags)
		return nil
	}))

	// With "Ignore" for missing references, a studio whose parent exists and
	// whose tag is missing is still imported without creating the tag.
	task.MissingRefBehaviour = models.ImportMissingRefEnumIgnore
	task.json.json.Studios = t.TempDir()
	ignoredTagStudio := jsonschema.Studio{
		Name:         "Ignored Tag Studio",
		Details:      "imported without tag",
		ParentStudio: "Existing Parent",
		Tags:         []string{"Missing Ignored Studio Tag"},
	}
	require.NoError(t, task.json.saveStudio("ignored.json", &ignoredTagStudio))
	task.ImportStudios(ctx)

	require.NoError(t, task.repository.WithReadTxn(ctx, func(ctx context.Context) error {
		s, err := db.Studio().FindByName(ctx, "Ignored Tag Studio", false)
		require.NoError(t, err)
		require.NotNil(t, s)
		assert.Equal(t, "imported without tag", s.Details)
		require.NotNil(t, s.ParentID)
		assert.Equal(t, existingParentID, *s.ParentID)
		tags, err := db.Tag().FindByNames(ctx, []string{"Missing Ignored Studio Tag"}, false)
		require.NoError(t, err)
		assert.Empty(t, tags)
		return nil
	}))
}
