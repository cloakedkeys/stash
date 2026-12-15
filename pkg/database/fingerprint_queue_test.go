//go:build integration
// +build integration

package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSceneFingerprintSubmissionQueue(t *testing.T) {
	runRollbackTxn(t, func(ctx context.Context) error {
		epochTime := time.Unix(0, 0).UTC()
		qb := db.Scene()
		const ep1, ep2 = "fpq-endpoint-1", "fpq-endpoint-2"

		scene := &models.Scene{Title: "TestSceneFingerprintSubmissionQueue"}
		if err := qb.Create(ctx, scene, nil); err != nil {
			t.Fatalf("creating scene: %v", err)
		}

		setStashIDs := func(ids ...models.StashID) {
			scene.StashIDs = models.NewRelatedStashIDs(ids)
			if err := qb.Update(ctx, scene); err != nil {
				t.Fatalf("updating scene: %v", err)
			}
		}
		countPending := func(endpoint string) int {
			n, err := qb.CountPendingFingerprintSubmissions(ctx, endpoint)
			if err != nil {
				t.Fatalf("counting pending: %v", err)
			}
			return n
		}

		a := models.StashID{Endpoint: ep1, StashID: "eeeeeeee-1111-4222-a333-000000000000", UpdatedAt: epochTime}
		b := models.StashID{Endpoint: ep2, StashID: "eeeeeeee-1111-4222-a333-000000000001", UpdatedAt: epochTime}
		setStashIDs(a, b)

		// queueing a scene without a stash ID for the endpoint does nothing
		if err := qb.QueueFingerprintSubmissions(ctx, "fpq-unlinked", []int{scene.ID}); err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, 0, countPending("fpq-unlinked"))

		if err := qb.QueueFingerprintSubmissions(ctx, ep1, []int{scene.ID}); err != nil {
			t.Fatal(err)
		}
		if err := qb.QueueFingerprintSubmissions(ctx, ep2, []int{scene.ID}); err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, 1, countPending(ep1))
		assert.Equal(t, 1, countPending(ep2))

		other := models.User{Username: "other-queue", Roles: models.Roles{models.RoleEnumModify}}
		require.NoError(t, db.User().Create(ctx, &other, ""))
		otherCtx := models.WithUserID(ctx, other.ID)
		limited := models.WithLibraryLimit(otherCtx, &models.LibraryLimit{})
		require.NoError(t, qb.QueueFingerprintSubmissions(limited, ep1, []int{scene.ID}))
		n, err := qb.CountPendingFingerprintSubmissions(otherCtx, ep1)
		require.NoError(t, err)
		assert.Zero(t, n, "neither another user's selections nor hidden scenes can be queued here")
		require.NoError(t, qb.QueueFingerprintSubmissions(otherCtx, ep1, []int{scene.ID, scene.ID}))
		require.NoError(t, qb.QueueFingerprintSubmissions(otherCtx, ep1, []int{scene.ID}))
		hidden, err := qb.FindPendingFingerprintSubmissions(limited, ep1)
		require.NoError(t, err)
		assert.Empty(t, hidden)

		// re-saving unchanged stash IDs keeps the flag
		a.UpdatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		setStashIDs(a, b)
		assert.Equal(t, 1, countPending(ep1))
		assert.Equal(t, 1, countPending(ep2))

		// changing the stash ID for an endpoint resets its flag only
		setStashIDs(a, models.StashID{Endpoint: ep2, StashID: "eeeeeeee-1111-4222-a333-000000000002", UpdatedAt: epochTime})
		assert.Equal(t, 1, countPending(ep1))
		assert.Equal(t, 0, countPending(ep2))

		ids, err := qb.FindPendingFingerprintSubmissions(ctx, ep1)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, map[int]string{scene.ID: a.StashID}, ids)

		got, err := qb.GetStashIDs(ctx, scene.ID)
		if err != nil {
			t.Fatal(err)
		}
		assert.ElementsMatch(t, []models.StashID{a, {Endpoint: ep2, StashID: "eeeeeeee-1111-4222-a333-000000000002", UpdatedAt: epochTime}}, got)

		if err := qb.ClearFingerprintSubmissions(ctx, ep1, map[int]string{scene.ID: "eeeeeeee-1111-4222-a333-000000000000"}); err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, 0, countPending(ep1))
		n, err = qb.CountPendingFingerprintSubmissions(otherCtx, ep1)
		require.NoError(t, err)
		assert.Equal(t, 1, n, "clearing one user's selection preserves the other user's queue")

		// a scene re-matched to another stash ID while its old one was submitted stays pending
		if err := qb.QueueFingerprintSubmissions(ctx, ep2, []int{scene.ID}); err != nil {
			t.Fatal(err)
		}
		if err := qb.ClearFingerprintSubmissions(ctx, ep2, map[int]string{scene.ID: "eeeeeeee-1111-4222-a333-000000000001"}); err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, 1, countPending(ep2))

		return nil
	})
}

func TestPerformerReplaceStashIDs(t *testing.T) {
	runRollbackTxn(t, func(ctx context.Context) error {
		epochTime := time.Unix(0, 0).UTC()
		qb := db.Performer()

		performer := &models.Performer{Name: "TestPerformerReplaceStashIDs"}
		if err := qb.Create(ctx, &models.CreatePerformerInput{Performer: performer}); err != nil {
			t.Fatalf("creating performer: %v", err)
		}

		set := func(ids ...models.StashID) []models.StashID {
			if _, err := qb.UpdatePartial(ctx, performer.ID, models.PerformerPartial{
				StashIDs: &models.UpdateStashIDs{StashIDs: ids, Mode: models.RelationshipUpdateModeSet},
			}); err != nil {
				t.Fatalf("updating stash ids: %v", err)
			}
			got, err := qb.GetStashIDs(ctx, performer.ID)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}

		a := models.StashID{Endpoint: "ep1", StashID: "eeeeeeee-1111-4222-a333-000000000000", UpdatedAt: epochTime}
		b := models.StashID{Endpoint: "ep2", StashID: "eeeeeeee-1111-4222-a333-000000000001", UpdatedAt: epochTime}
		assert.ElementsMatch(t, []models.StashID{a, b}, set(a, b))

		// unchanged stash id keeps its row but takes the new updated_at; changed one is replaced
		a.UpdatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		c := models.StashID{Endpoint: "ep2", StashID: "eeeeeeee-1111-4222-a333-000000000002", UpdatedAt: epochTime}
		assert.ElementsMatch(t, []models.StashID{a, c}, set(a, c))

		assert.Empty(t, set())
		return nil
	})
}
