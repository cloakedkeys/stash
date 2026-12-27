//go:build integration

package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestMarkStashIDSeen(t *testing.T) {
	runWithRollbackTxn(t, "seen", func(t *testing.T, ctx context.Context) {
		matched := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		s := models.Scene{Title: "seen", StashIDs: models.NewRelatedStashIDs([]models.StashID{
			{Endpoint: "https://box", StashID: "x", UpdatedAt: matched},
			{Endpoint: "https://other", StashID: "y", UpdatedAt: matched},
		})}
		require.NoError(t, db.Scene().Create(ctx, &s, nil))
		qb := db.Scene()
		times := func() map[string]time.Time {
			ids, err := qb.GetStashIDs(ctx, s.ID)
			require.NoError(t, err)
			ret := map[string]time.Time{}
			for _, id := range ids {
				ret[id.Endpoint] = id.UpdatedAt.UTC()
			}
			return ret
		}

		changed := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
		found, err := qb.MarkStashIDSeen(ctx, s.ID, "https://box", "x", changed)
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, map[string]time.Time{"https://box": changed, "https://other": matched}, times(), "only that match")

		found, err = qb.MarkStashIDSeen(ctx, s.ID, "https://box", "x", matched)
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, changed, times()["https://box"], "never goes back")

		found, err = qb.MarkStashIDSeen(ctx, s.ID, "https://box", "other entry", changed)
		require.NoError(t, err)
		assert.False(t, found, "matched with another entry since")
	})
}
