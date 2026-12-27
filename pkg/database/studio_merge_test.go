//go:build integration

package database_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/studio"
)

const mergeToken = "mergestudiotoken"

func createMergeStudio(ctx context.Context, t *testing.T, name string, edit func(s *models.CreateStudioInput)) *models.Studio {
	input := &models.CreateStudioInput{Studio: &models.Studio{Name: mergeToken + " " + name}}
	if edit != nil {
		edit(input)
	}
	require.NoError(t, db.Studio().Create(ctx, input))
	return input.Studio
}

func TestStudioMergeDetails(t *testing.T) {
	runWithRollbackTxn(t, "details", func(t *testing.T, ctx context.Context) {
		var other models.User
		other.Username = mergeToken
		require.NoError(t, db.User().Create(ctx, &other, "password"))
		otherCtx := models.WithUserID(ctx, other.ID)

		grandparent := createMergeStudio(ctx, t, "grandparent", nil)
		dest := createMergeStudio(ctx, t, "kept", func(s *models.CreateStudioInput) {
			s.Aliases = models.NewRelatedStrings([]string{"kept alias"})
			s.URLs = models.NewRelatedStrings([]string{"https://kept", "https://both"})
			s.TagIDs = models.NewRelatedIDs([]int{tagIDs[0], tagIDs[1]})
			s.StashIDs = models.NewRelatedStashIDs([]models.StashID{{Endpoint: "https://a", StashID: "kept"}})
			s.CustomFields = map[string]interface{}{"Field": "kept"}
		})
		first := createMergeStudio(ctx, t, "first", func(s *models.CreateStudioInput) {
			s.Details = "first details"
			s.Aliases = models.NewRelatedStrings([]string{"first alias"})
			s.URLs = models.NewRelatedStrings([]string{"https://both", "https://first"})
			s.TagIDs = models.NewRelatedIDs([]int{tagIDs[1], tagIDs[2]})
			s.StashIDs = models.NewRelatedStashIDs([]models.StashID{{Endpoint: "https://a", StashID: "first"}, {Endpoint: "https://b", StashID: "first"}})
			s.CustomFields = map[string]interface{}{"Field": "first", "field": "first", "other": "first", "Other": "FIRST"}
		})
		second := createMergeStudio(ctx, t, "second", func(s *models.CreateStudioInput) {
			s.Details = "second details"
			s.ParentID = &grandparent.ID
			s.StashIDs = models.NewRelatedStashIDs([]models.StashID{{Endpoint: "https://b", StashID: "second"}})
			s.CustomFields = map[string]interface{}{"other": "second"}
		})
		require.NoError(t, db.Studio().UpdateImage(ctx, second.ID, []byte("picture")))
		child := createMergeStudio(ctx, t, "child", func(s *models.CreateStudioInput) { s.ParentID = &first.ID })

		rate := func(ctx context.Context, id, rating int, favorite bool) {
			p := models.NewStudioPartial()
			p.ID = id
			if rating > 0 {
				p.Rating = models.NewOptionalInt(rating)
			}
			p.Favorite = models.NewOptionalBool(favorite)
			_, err := db.Studio().UpdatePartial(ctx, p)
			require.NoError(t, err)
		}
		rate(ctx, dest.ID, 80, false)
		rate(ctx, first.ID, 20, true)
		// this user only rated the merged-in ones
		rate(otherCtx, first.ID, 0, false)
		rate(otherCtx, second.ID, 40, false)

		require.NoError(t, studio.Merge(ctx, []int{first.ID, second.ID}, dest.ID, db.Studio()))

		for _, id := range []int{first.ID, second.ID} {
			s, err := db.Studio().Find(ctx, id)
			require.NoError(t, err)
			assert.Nil(t, s, "deleted")
		}

		got, err := db.Studio().Find(ctx, dest.ID)
		require.NoError(t, err)
		assert.Equal(t, dest.Name, got.Name)
		assert.Equal(t, "first details", got.Details)
		assert.Equal(t, &grandparent.ID, got.ParentID)
		assert.Equal(t, 80, *got.Rating)
		assert.True(t, got.Favorite)

		require.NoError(t, got.LoadAliases(ctx, db.Studio()))
		assert.ElementsMatch(t, []string{"kept alias", first.Name, "first alias", second.Name}, got.Aliases.List())
		require.NoError(t, got.LoadURLs(ctx, db.Studio()))
		assert.Equal(t, []string{"https://kept", "https://both", "https://first"}, got.URLs.List())
		require.NoError(t, got.LoadTagIDs(ctx, db.Studio()))
		assert.ElementsMatch(t, []int{tagIDs[0], tagIDs[1], tagIDs[2]}, got.TagIDs.List())

		require.NoError(t, got.LoadStashIDs(ctx, db.Studio()))
		stashIDs := map[string]string{}
		for _, s := range got.StashIDs.List() {
			stashIDs[s.Endpoint] = s.StashID
		}
		assert.Len(t, got.StashIDs.List(), 2)
		assert.Equal(t, map[string]string{"https://a": "kept", "https://b": "first"}, stashIDs)

		fields, err := db.Studio().GetCustomFields(ctx, dest.ID)
		require.NoError(t, err)
		assert.Equal(t, map[string]interface{}{"Field": "kept", "field": "first", "other": "first", "Other": "FIRST"}, fields)

		image, err := db.Studio().GetImage(ctx, dest.ID)
		require.NoError(t, err)
		assert.Equal(t, "picture", string(image))

		gotOther, err := db.Studio().Find(otherCtx, dest.ID)
		require.NoError(t, err)
		require.NotNil(t, gotOther.Rating)
		assert.Equal(t, 40, *gotOther.Rating)
		assert.False(t, gotOther.Favorite)

		gotChild, err := db.Studio().Find(ctx, child.ID)
		require.NoError(t, err)
		assert.Equal(t, &dest.ID, gotChild.ParentID)
	})
}

func TestStudioMergeParents(t *testing.T) {
	runWithRollbackTxn(t, "parents", func(t *testing.T, ctx context.Context) {
		top := createMergeStudio(ctx, t, "top", nil)
		middle := createMergeStudio(ctx, t, "middle", func(s *models.CreateStudioInput) { s.ParentID = &top.ID })
		bottom := createMergeStudio(ctx, t, "bottom", func(s *models.CreateStudioInput) { s.ParentID = &middle.ID })

		require.ErrorIs(t, studio.Merge(ctx, []int{middle.ID}, bottom.ID, db.Studio()), studio.ErrMergeIntoChild)
		require.ErrorIs(t, studio.Merge(ctx, []int{top.ID}, bottom.ID, db.Studio()), studio.ErrMergeIntoChild)
		require.Error(t, studio.Merge(ctx, []int{top.ID}, invalidID, db.Studio()))
		require.Error(t, studio.Merge(ctx, []int{invalidID}, top.ID, db.Studio()))
		require.Error(t, studio.Merge(ctx, nil, top.ID, db.Studio()))

		// the other way around: the bottom one becomes a child of the top one
		require.NoError(t, studio.Merge(ctx, []int{middle.ID}, top.ID, db.Studio()))
		got, err := db.Studio().Find(ctx, bottom.ID)
		require.NoError(t, err)
		assert.Equal(t, &top.ID, got.ParentID)

		// the top one still has no parent
		got, err = db.Studio().Find(ctx, top.ID)
		require.NoError(t, err)
		assert.Nil(t, got.ParentID)
	})
}

// Two merges into the same studio at the same time must both keep their details.
func TestStudioMergeAtTheSameTime(t *testing.T) {
	var dest, first, second *models.Studio
	require.NoError(t, withTxn(func(ctx context.Context) error {
		dest = createMergeStudio(ctx, t, "same time", nil)
		first = createMergeStudio(ctx, t, "same time first", nil)
		second = createMergeStudio(ctx, t, "same time second", nil)
		return nil
	}))
	defer func() {
		require.NoError(t, withTxn(func(ctx context.Context) error { return db.Studio().Destroy(ctx, dest.ID) }))
	}()

	done := make(chan error)
	require.NoError(t, withTxn(func(ctx context.Context) error {
		if err := studio.Merge(ctx, []int{first.ID}, dest.ID, db.Studio()); err != nil {
			return err
		}
		go func() {
			done <- withTxn(func(ctx context.Context) error {
				return studio.Merge(ctx, []int{second.ID}, dest.ID, db.Studio())
			})
		}()
		// time for the other one to read the studio, if it doesn't wait
		time.Sleep(500 * time.Millisecond)
		return nil
	}))
	require.NoError(t, <-done)

	require.NoError(t, withTxn(func(ctx context.Context) error {
		aliases, err := db.Studio().GetAliases(ctx, dest.ID)
		assert.ElementsMatch(t, []string{first.Name, second.Name}, aliases)
		return err
	}))
}

// Two merges of different studios must not together make a loop of parents.
func TestStudioMergeNoLoopAtTheSameTime(t *testing.T) {
	var ids []int
	parents := map[int]*int{}
	require.NoError(t, withTxn(func(ctx context.Context) error {
		child := func(name string, parent *models.Studio) *models.Studio {
			s := createMergeStudio(ctx, t, "loop "+name, func(s *models.CreateStudioInput) {
				if parent != nil {
					s.ParentID = &parent.ID
				}
			})
			ids = append(ids, s.ID)
			return s
		}
		a := child("a", nil)
		child("x", child("p", a))
		b := child("b", nil)
		child("y", child("q", b))
		return nil
	}))
	a, p, x, b, q, y := ids[0], ids[1], ids[2], ids[3], ids[4], ids[5]
	defer func() {
		require.NoError(t, withTxn(func(ctx context.Context) error {
			for _, id := range []int{q, p, b, a} {
				if err := db.Studio().Destroy(ctx, id); err != nil {
					return err
				}
			}
			return nil
		}))
	}()

	done := make(chan error)
	require.NoError(t, withTxn(func(ctx context.Context) error {
		if err := studio.Merge(ctx, []int{x}, b, db.Studio()); err != nil {
			return err
		}
		go func() {
			done <- withTxn(func(ctx context.Context) error { return studio.Merge(ctx, []int{y}, a, db.Studio()) })
		}()
		time.Sleep(500 * time.Millisecond)
		return nil
	}))
	require.NoError(t, <-done)

	require.NoError(t, withTxn(func(ctx context.Context) error {
		for _, id := range []int{a, p, b, q} {
			s, err := db.Studio().Find(ctx, id)
			if err != nil {
				return err
			}
			parents[id] = s.ParentID
		}
		return nil
	}))
	assert.Equal(t, &p, parents[b], "b is under p now")
	assert.Nil(t, parents[a], "so a can't be under q, which is under b")
}

// studioReferences returns "table.column" of everything in the database that
// points to a studio.
func studioReferences(ctx context.Context, t *testing.T) []string {
	query := `SELECT kcu.table_name, kcu.column_name FROM information_schema.referential_constraints rc
JOIN information_schema.key_column_usage kcu ON kcu.constraint_name = rc.constraint_name AND kcu.constraint_schema = rc.constraint_schema
JOIN information_schema.table_constraints tc ON tc.constraint_name = rc.unique_constraint_name AND tc.constraint_schema = rc.unique_constraint_schema
WHERE tc.table_name = 'studios'`
	if os.Getenv("PGSQL_TEST") == "" {
		query = `SELECT m.name, f."from" FROM sqlite_master m JOIN pragma_foreign_key_list(m.name) f WHERE m.type = 'table' AND f."table" = 'studios'`
	}
	_, rows, err := db.QuerySQL(ctx, query, nil)
	require.NoError(t, err)
	var ret []string
	for _, row := range rows {
		ret = append(ret, fmt.Sprintf("%s.%s", row[0], row[1]))
	}
	return ret
}

// Everything that can have a studio must move. If this fails for a new table,
// add it to studioContentTables of both databases.
func TestStudioMergeMovesAllTables(t *testing.T) {
	// the studio's own details, which TestStudioMergeDetails checks
	own := []string{"studio_aliases", "studio_custom_fields", "studio_stash_ids", "studio_urls", "studios_image", "studios_tags", "studios_user_data"}

	runWithRollbackTxn(t, "tables", func(t *testing.T, ctx context.Context) {
		src, dest := createMergeStudio(ctx, t, "src", nil), createMergeStudio(ctx, t, "dest", nil)

		var content []string
		for _, ref := range studioReferences(ctx, t) {
			if table, _, _ := strings.Cut(ref, "."); !slices.Contains(own, table) {
				content = append(content, ref)
			}
		}
		require.GreaterOrEqual(t, len(content), 6)

		count := func(ref string, id int) string {
			table, column, _ := strings.Cut(ref, ".")
			_, rows, err := db.QuerySQL(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = %d", table, column, id), nil)
			require.NoError(t, err)
			return fmt.Sprint(rows[0][0])
		}

		for _, ref := range content {
			table, column, _ := strings.Cut(ref, ".")
			_, _, err := db.ExecSQL(ctx, fmt.Sprintf("UPDATE %s SET %s = %d WHERE id = (SELECT MAX(id) FROM %s WHERE id NOT IN (%d, %d))", table, column, src.ID, table, src.ID, dest.ID), nil)
			require.NoError(t, err)
			require.Equal(t, "1", count(ref, src.ID), ref)
		}

		require.NoError(t, studio.Merge(ctx, []int{src.ID}, dest.ID, db.Studio()))
		for _, ref := range content {
			assert.Equal(t, "1", count(ref, dest.ID), ref)
		}
	})
}
