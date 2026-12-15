package manager

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
)

// A missing encoder skips only the video assets that need it, with no fallback to another codec.
func TestGenerateJobResolveCodecs(t *testing.T) {
	config.InitializeEmpty()

	hevc := models.GeneratedVideoCodecHevc
	av1 := models.GeneratedVideoCodecAv1
	onlyH264 := func(c models.GeneratedVideoCodec) bool { return c == models.GeneratedVideoCodecH264 }

	scene := &models.Scene{
		ID:    1,
		Path:  "scene.mp4",
		Files: models.NewRelatedVideoFiles([]*models.VideoFile{{BaseFile: &models.BaseFile{ID: 1}}}),
	}

	t.Run("defaults to H264 and keeps everything", func(t *testing.T) {
		j := &GenerateJob{input: GenerateMetadataInput{Previews: true, Markers: true, Transcodes: true}}
		j.resolveCodecs(onlyH264)
		assert.Equal(t, models.GeneratedVideoCodecH264, j.previewCodec)
		assert.Equal(t, models.GeneratedVideoCodecH264, j.transcodeCodec)
		assert.False(t, j.skipVideoPreviews)
		assert.True(t, j.input.Markers)
		assert.True(t, j.input.Transcodes)
	})

	t.Run("unsupported preview codec skips previews and marker previews only", func(t *testing.T) {
		j := &GenerateJob{input: GenerateMetadataInput{
			Previews: true, ImagePreviews: true, Markers: true, MarkerScreenshots: true, Transcodes: true,
			PreviewOptions: &GeneratePreviewOptionsInput{PreviewCodec: &hevc},
		}, overwrite: true}
		j.resolveCodecs(onlyH264)
		assert.Equal(t, hevc, j.previewCodec, "no silent fallback")
		assert.True(t, j.skipVideoPreviews)
		assert.False(t, j.input.Markers)
		assert.True(t, j.input.MarkerScreenshots)
		assert.True(t, j.input.Transcodes)

		// the image preview is cut from the video preview; with none on disk (no hash) it is not queued
		db := mocks.NewDatabase()
		db.SceneMarker.On("FindBySceneID", mock.Anything, scene.ID).Return([]*models.SceneMarker{}, nil)
		j.repository = db.Repository()
		queue := make(chan Task, 10)
		j.queueSceneJobs(context.Background(), nil, scene, queue)
		close(queue)
		for task := range queue {
			_, isPreview := task.(*GeneratePreviewTask)
			assert.False(t, isPreview, "no preview task without a source video preview")
		}
		assert.Equal(t, int64(0), j.totals.previews)
		assert.Equal(t, int64(0), j.totals.imagePreviews)
	})

	t.Run("unsupported transcode codec skips transcodes only", func(t *testing.T) {
		j := &GenerateJob{input: GenerateMetadataInput{Previews: true, Transcodes: true, TranscodeCodec: &av1}}
		j.resolveCodecs(onlyH264)
		assert.Equal(t, av1, j.transcodeCodec)
		assert.False(t, j.input.Transcodes)
		assert.False(t, j.skipVideoPreviews)
	})
}
