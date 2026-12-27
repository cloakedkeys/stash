package file

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// metadataDecorator replaces the metadata of a video, as reading it again does.
type metadataDecorator struct{ new models.VideoFile }

func (d metadataDecorator) Decorate(ctx context.Context, fs models.FS, f models.File) (models.File, error) {
	ret := d.new
	ret.BaseFile = f.Base()
	return &ret, nil
}

func (d metadataDecorator) IsMissingMetadata(ctx context.Context, fs models.FS, f models.File) bool {
	vf := f.(*models.VideoFile)
	return vf.Interactive != d.new.Interactive || vf.VideoCodec != d.new.VideoCodec
}

type oldFileHandler struct {
	calls   int
	oldFile models.File
}

func (h *oldFileHandler) Handle(ctx context.Context, f models.File, oldFile models.File) error {
	h.calls++
	h.oldFile = oldFile
	return nil
}

// #1235: a scene is updated when a funscript is added to its file or removed
// from it. The handlers do that if they get the old file.
func TestScannerFunscriptChanged(t *testing.T) {
	modTime := time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name     string
		old, new models.VideoFile
		// otherwise, the handlers don't run
		wantUpdate bool
	}{
		{"added", models.VideoFile{}, models.VideoFile{Interactive: true}, true},
		{"removed", models.VideoFile{Interactive: true}, models.VideoFile{}, true},
		{"unchanged", models.VideoFile{Interactive: true}, models.VideoFile{Interactive: true}, false},
		{"other metadata", models.VideoFile{VideoCodec: "unset"}, models.VideoFile{VideoCodec: "h264"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := mocks.NewDatabase()
			existing := tc.old
			existing.BaseFile = &models.BaseFile{
				ID:           1,
				Path:         filepath.Join("Test", "video.mp4"),
				Basename:     "video.mp4",
				Size:         100,
				DirEntry:     models.DirEntry{ModTime: modTime},
				Fingerprints: []models.Fingerprint{{Type: models.FingerprintTypeOshash, Fingerprint: "oshash"}},
			}

			h := &oldFileHandler{}
			scanner := Scanner{
				Repository:             Repository{TxnManager: db.Repository().TxnManager, File: db.File},
				FingerprintCalculator:  scanTestFingerprintCalculator{fingerprints: existing.Fingerprints},
				FileDecorators:         []Decorator{metadataDecorator{tc.new}},
				FileHandlers:           []Handler{h},
				HandlerRequiredFilters: []Filter{rejectAllFilter{}},
			}

			db.File.On("FindByPath", mock.Anything, existing.Path, true).Return(&existing, nil).Once()
			db.File.On("Update", mock.Anything, mock.Anything).Return(nil).Maybe()

			_, err := scanner.ScanFile(context.Background(), ScannedFile{
				BaseFile: &models.BaseFile{Path: existing.Path, Basename: existing.Basename, Size: existing.Size, DirEntry: models.DirEntry{ModTime: modTime}},
				FS:       scanTestFS{caseSensitive: true},
				Info:     scanTestFileInfo{name: existing.Basename, size: existing.Size, modTime: modTime},
			})
			require.NoError(t, err)

			if !tc.wantUpdate {
				assert.Zero(t, h.calls)
				return
			}
			assert.Equal(t, 1, h.calls)
			if assert.NotNil(t, h.oldFile) {
				assert.Equal(t, tc.old.Interactive, h.oldFile.(*models.VideoFile).Interactive)
			}
		})
	}
}
