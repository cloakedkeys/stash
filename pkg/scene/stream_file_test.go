package scene

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func TestWithFile(t *testing.T) {
	file := func(id models.FileID, path, oshash string, duration float64) *models.VideoFile {
		return &models.VideoFile{
			BaseFile: &models.BaseFile{ID: id, Path: path, Fingerprints: models.Fingerprints{
				{Type: models.FingerprintTypeOshash, Fingerprint: oshash},
			}},
			Duration: duration,
		}
	}
	first, second, third := file(1, "/a.mp4", "aa", 10), file(2, "/b.mkv", "bb", 20), file(3, "/c.mp4", "cc", 30)
	s := &models.Scene{ID: 5, Title: "Title", Path: first.Path, OSHash: "aa", Checksum: "md5", PrimaryFileID: &first.ID,
		Files: models.NewRelatedVideoFiles([]*models.VideoFile{first, second, third})}

	got := WithFile(s, 2)
	require.NotNil(t, got)
	assert.Equal(t, second, got.Files.Primary())
	assert.Equal(t, []*models.VideoFile{second, first, third}, got.Files.List())
	assert.Equal(t, models.FileID(2), *got.PrimaryFileID)
	assert.Equal(t, "/b.mkv", got.Path)
	assert.Equal(t, "bb", got.OSHash)
	assert.Empty(t, got.Checksum, "not the one of the primary file")
	assert.InDelta(t, 20, got.PrimaryFileDuration, 0)
	assert.Equal(t, 5, got.ID)

	// the scene stays as it is
	assert.Equal(t, "/a.mp4", s.Path)
	assert.Equal(t, []*models.VideoFile{first, second, third}, s.Files.List())

	assert.Nil(t, WithFile(s, 9), "a file of another scene")
}
