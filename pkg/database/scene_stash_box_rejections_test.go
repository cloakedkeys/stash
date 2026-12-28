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
	fpA := models.ReportedFingerprint{Algorithm: "OSHASH", Hash: "a", Duration: 60}
	fpB := models.ReportedFingerprint{Algorithm: "PHASH", Hash: "b", Duration: 61}
	fpC := models.ReportedFingerprint{Algorithm: "MD5", Hash: "c", Duration: 60}
	fpD := models.ReportedFingerprint{Algorithm: "OSHASH", Hash: "d", Duration: 62}
	fps := []models.ReportedFingerprint{fpA, fpB}

	runWithRollbackTxn(t, "rejection reports", func(t *testing.T, ctx context.Context) {
		qb := db.Scene()
		var ids []int
		for i := 0; i < 4; i++ {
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
		reportedFor := func(id int) map[string][]models.ReportedFingerprint {
			t.Helper()
			ret := map[string][]models.ReportedFingerprint{}
			for _, r := range get(id) {
				ret[r.StashID] = r.ReportedFingerprints
			}
			return ret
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
		assert.Equal(t, fps, reportedFor(ids[1])["x"])

		// merging scenes that both rejected the same match keeps and combines
		// reported fingerprints whether the destination or a source reported it
		dest, src1, src2 := ids[1], ids[2], ids[3]
		// dest rejected without reporting; src1 rejected and reported
		require.NoError(t, qb.RejectStashBoxMatch(ctx, dest, box, "source-reported"))
		require.NoError(t, qb.RejectStashBoxMatch(ctx, src1, box, "source-reported"))
		require.True(t, set(src1, "source-reported", fps))
		// dest rejected and reported; src1 rejected without reporting
		require.NoError(t, qb.RejectStashBoxMatch(ctx, dest, box, "dest-reported"))
		require.True(t, set(dest, "dest-reported", []models.ReportedFingerprint{fpA}))
		require.NoError(t, qb.RejectStashBoxMatch(ctx, src1, box, "dest-reported"))
		// dest and both sources reported overlapping fingerprints
		require.NoError(t, qb.RejectStashBoxMatch(ctx, dest, box, "both-reported"))
		require.True(t, set(dest, "both-reported", []models.ReportedFingerprint{fpA, fpB}))
		require.NoError(t, qb.RejectStashBoxMatch(ctx, src1, box, "both-reported"))
		require.True(t, set(src1, "both-reported", []models.ReportedFingerprint{fpB, fpC}))
		require.NoError(t, qb.RejectStashBoxMatch(ctx, src2, box, "both-reported"))
		require.True(t, set(src2, "both-reported", []models.ReportedFingerprint{fpD}))
		// only sources rejected: first source unreported, second source reported
		require.NoError(t, qb.RejectStashBoxMatch(ctx, src1, box, "second-source-reported"))
		require.NoError(t, qb.RejectStashBoxMatch(ctx, src2, box, "second-source-reported"))
		require.True(t, set(src2, "second-source-reported", []models.ReportedFingerprint{fpC}))
		// destination already has this stash ID: real match still wins
		partial := models.NewScenePartial()
		partial.StashIDs = &models.UpdateStashIDs{
			Mode:     models.RelationshipUpdateModeSet,
			StashIDs: []models.StashID{{Endpoint: box, StashID: "applied"}},
		}
		_, err := qb.UpdatePartial(ctx, dest, partial)
		require.NoError(t, err)
		require.NoError(t, qb.RejectStashBoxMatch(ctx, src1, box, "applied"))
		require.True(t, set(src1, "applied", fps))

		require.NoError(t, qb.MergeStashBoxRejections(ctx, dest, []int{src1, src2}))
		got := reportedFor(dest)
		assert.Equal(t, fps, got["source-reported"])
		assert.Equal(t, []models.ReportedFingerprint{fpA}, got["dest-reported"])
		assert.Equal(t, []models.ReportedFingerprint{fpA, fpB, fpC, fpD}, got["both-reported"])
		assert.Equal(t, []models.ReportedFingerprint{fpC}, got["second-source-reported"])
		_, hasApplied := got["applied"]
		assert.False(t, hasApplied)

		assert.True(t, set(ids[0], "x", nil))
		for _, r := range get(ids[0]) {
			assert.False(t, r.Reported())
			assert.Empty(t, r.ReportedFingerprints)
		}
	})
}
