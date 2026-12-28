//go:build integration

package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestSceneStashBoxRejections(t *testing.T) {
	const box, other = "https://one", "https://two"

	runWithRollbackTxn(t, "rejections", func(t *testing.T, ctx context.Context) {
		qb := db.Scene()
		var ids []int
		for i := 0; i < 3; i++ {
			s := models.NewScene()
			require.NoError(t, qb.Create(ctx, &s, nil))
			ids = append(ids, s.ID)
		}
		reject := func(id int, endpoint, stashID string) {
			t.Helper()
			require.NoError(t, qb.RejectStashBoxMatch(ctx, id, endpoint, stashID))
		}
		want := func(id int, want ...string) {
			t.Helper()
			got, err := qb.GetManyStashBoxRejections(ctx, []int{ids[2], id})
			require.NoError(t, err)
			require.Len(t, got, 2)
			list := []string{}
			for _, r := range got[1] {
				assert.False(t, r.CreatedAt.IsZero())
				list = append(list, r.Endpoint+" "+r.StashID)
			}
			assert.ElementsMatch(t, want, list)
		}

		want(ids[0])
		reject(ids[0], box, "a")
		reject(ids[0], box, "a")
		reject(ids[0], box, "b")
		reject(ids[0], other, "a")
		want(ids[0], box+" a", box+" b", other+" a")

		found, err := qb.RestoreStashBoxMatch(ctx, ids[0], other, "a")
		require.NoError(t, err)
		assert.True(t, found)
		found, err = qb.RestoreStashBoxMatch(ctx, ids[0], other, "a")
		require.NoError(t, err)
		assert.False(t, found)

		// a real match wins, however the stash ID is saved
		partial := models.NewScenePartial()
		partial.StashIDs = &models.UpdateStashIDs{Mode: models.RelationshipUpdateModeSet, StashIDs: []models.StashID{{Endpoint: box, StashID: "a"}}}
		_, err = qb.UpdatePartial(ctx, ids[0], partial)
		require.NoError(t, err)
		want(ids[0], box+" b")

		s, err := qb.Find(ctx, ids[0])
		require.NoError(t, err)
		s.StashIDs = models.NewRelatedStashIDs([]models.StashID{{Endpoint: box, StashID: "b"}})
		require.NoError(t, qb.Update(ctx, s))
		want(ids[0])

		// the destination of a merge has "b" itself
		reject(ids[0], other, "both")
		reject(ids[1], other, "both")
		reject(ids[1], box, "b")
		reject(ids[1], box, "c")
		require.NoError(t, qb.MergeStashBoxRejections(ctx, ids[0], []int{ids[1]}))
		require.NoError(t, qb.Destroy(ctx, ids[1]))
		want(ids[0], other+" both", box+" c")
		want(ids[1])
	})
}

func TestSceneStashBoxRejectionReports(t *testing.T) {
	const box = "https://one"
	fps := []models.ReportedFingerprint{{Algorithm: "OSHASH", Hash: "a", Duration: 60}, {Algorithm: "PHASH", Hash: "b", Duration: 61}}

	runWithRollbackTxn(t, "rejection reports", func(t *testing.T, ctx context.Context) {
		qb := db.Scene()
		var ids []int
		for i := 0; i < 2; i++ {
			s := models.NewScene()
			require.NoError(t, qb.Create(ctx, &s, nil))
			ids = append(ids, s.ID)
		}
		get := func(id int) []models.StashBoxRejection {
			t.Helper()
			got, err := qb.GetManyStashBoxRejections(ctx, []int{id})
			require.NoError(t, err)
			return got[0]
		}

		require.NoError(t, qb.RejectStashBoxMatch(ctx, ids[0], box, "x"))
		require.NoError(t, qb.RejectStashBoxMatch(ctx, ids[0], box, "y"))
		require.Len(t, get(ids[0]), 2)
		assert.False(t, get(ids[0])[0].Reported())

		set := func(id int, stashID string, fps []models.ReportedFingerprint) bool {
			t.Helper()
			stored, err := qb.SetStashBoxMatchReport(ctx, id, box, stashID, fps)
			require.NoError(t, err)
			return stored
		}
		assert.True(t, set(ids[0], "x", fps))
		// no such rejection: nothing to store it on
		assert.False(t, set(ids[0], "missing", fps))
		assert.False(t, set(ids[1], "x", fps))
		for _, r := range get(ids[0]) {
			if r.StashID == "x" {
				assert.True(t, r.Reported())
				assert.Equal(t, fps, r.ReportedFingerprints)
			} else {
				assert.False(t, r.Reported(), "only that rejection")
			}
		}

		// a merge keeps what was reported
		require.NoError(t, qb.MergeStashBoxRejections(ctx, ids[1], []int{ids[0]}))
		for _, r := range get(ids[1]) {
			if r.StashID == "x" {
				assert.Equal(t, fps, r.ReportedFingerprints)
			}
		}

		assert.True(t, set(ids[0], "x", nil))
		for _, r := range get(ids[0]) {
			assert.False(t, r.Reported())
			assert.Empty(t, r.ReportedFingerprints)
		}
	})
}
