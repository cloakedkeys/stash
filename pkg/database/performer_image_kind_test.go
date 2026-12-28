//go:build integration

package database_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stashapp/stash/pkg/hash/md5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func kindOf(s string) *string { return &s }

// DF-7: what kind each of a performer's other pictures is
func TestPerformerAlternateImageKinds(t *testing.T) {
	runWithRollbackTxn(t, "kinds", func(t *testing.T, ctx context.Context) {
		qb := db.Performer()
		id := createPortraitPerformer(ctx, t, t.Name())
		other := createPortraitPerformer(ctx, t, t.Name()+" other")
		require.NoError(t, qb.UpdateImage(ctx, id, []byte("kind primary")))
		a := addPortrait(ctx, t, id, "kind a")
		b := addPortrait(ctx, t, id, "kind b")
		c := addPortrait(ctx, t, id, "kind c")

		// none has a kind yet: the route serves the main picture
		data, err := qb.GetImageByKind(ctx, id, "face")
		require.NoError(t, err)
		assert.Nil(t, data)

		// stored trimmed and lower case
		require.NoError(t, qb.SetAlternateImageKind(ctx, id, b, kindOf("  Face ")))
		require.NoError(t, qb.SetAlternateImageKind(ctx, id, c, kindOf("face")))
		require.NoError(t, qb.SetAlternateImageKind(ctx, id, a, kindOf("full body")))
		images, err := qb.GetAlternateImages(ctx, id)
		require.NoError(t, err)
		var kinds []string
		for _, image := range images {
			require.NotNil(t, image.Kind, image.Checksum)
			kinds = append(kinds, *image.Kind)
		}
		assert.Equal(t, []string{"full body", "face", "face"}, kinds)

		// the first of a kind by position, asked for in any case
		data, err = qb.GetImageByKind(ctx, id, "FACE")
		require.NoError(t, err)
		assert.Equal(t, []byte("kind b"), data)
		require.NoError(t, qb.ReorderAlternateImages(ctx, id, []string{c, b, a}))
		data, err = qb.GetImageByKind(ctx, id, "face")
		require.NoError(t, err)
		assert.Equal(t, []byte("kind c"), data, "position decides")
		images, err = qb.GetAlternateImages(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, "face", *images[0].Kind, "reordering keeps kinds")

		// a kind no picture can have finds nothing
		data, err = qb.GetImageByKind(ctx, id, "face!")
		require.NoError(t, err)
		assert.Nil(t, data)
		data, err = qb.GetImageByKind(ctx, other, "face")
		require.NoError(t, err)
		assert.Nil(t, data, "another performer's pictures")

		kindsInUse, err := qb.GetAlternateImageKinds(ctx)
		require.NoError(t, err)
		assert.Subset(t, kindsInUse, []string{"face", "full body"})

		// refused kinds and checksums change nothing
		for _, kind := range []string{"face!", "a/b", "this kind is much longer than thirty-two"} {
			assert.Error(t, qb.SetAlternateImageKind(ctx, id, a, kindOf(kind)), kind)
		}
		assert.ErrorIs(t, qb.SetAlternateImageKind(ctx, other, a, kindOf("face")), sql.ErrNoRows)
		assert.ErrorIs(t, qb.SetAlternateImageKind(ctx, id, md5.FromBytes([]byte("kind primary")), kindOf("face")), sql.ErrNoRows, "the main picture has no kind")

		// empty clears it
		require.NoError(t, qb.SetAlternateImageKind(ctx, id, a, kindOf(" ")))
		require.NoError(t, qb.SetAlternateImageKind(ctx, id, b, nil))
		images, err = qb.GetAlternateImages(ctx, id)
		require.NoError(t, err)
		assert.Nil(t, images[1].Kind)
		assert.Nil(t, images[2].Kind)

		// the picture that becomes the main one has no kind any more, and the
		// old main one takes its place without one
		require.NoError(t, qb.SetPrimaryImage(ctx, id, c))
		data, err = qb.GetImageByKind(ctx, id, "face")
		require.NoError(t, err)
		assert.Nil(t, data)

		bulk, err := qb.GetAlternateImagesBulk(ctx, []int{id})
		require.NoError(t, err)
		for _, image := range bulk[0] {
			assert.Nil(t, image.Kind)
		}
		require.NoError(t, qb.SetAlternateImageKind(ctx, id, a, kindOf("back")))
		bulk, err = qb.GetAlternateImagesBulk(ctx, []int{other, id})
		require.NoError(t, err)
		assert.Empty(t, bulk[0])
		var found bool
		for _, image := range bulk[1] {
			if image.Checksum == a {
				found = true
				assert.Equal(t, "back", *image.Kind)
			}
		}
		assert.True(t, found)
	})
}
