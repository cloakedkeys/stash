package file

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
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

// rollbackDatabase keeps a saved video only if the transaction is committed.
type rollbackDatabase struct {
	*mocks.Database
	saved, pending models.VideoFile
}

func (d *rollbackDatabase) Begin(ctx context.Context, exclusive bool) (context.Context, error) {
	d.pending = d.saved
	return ctx, nil
}

func (d *rollbackDatabase) Commit(ctx context.Context) error {
	d.saved = d.pending
	return nil
}

type failingFingerprints struct{ fails *bool }

func (c failingFingerprints) CalculateFingerprints(f *models.BaseFile, o Opener, useExisting bool) ([]models.Fingerprint, error) {
	if *c.fails {
		return nil, errors.New("read error")
	}
	// a new kind of fingerprint, which has to be saved as well
	return append(slices.Clone(f.Fingerprints), models.Fingerprint{Type: models.FingerprintTypeMD5, Fingerprint: "md5"}), nil
}

type failingHandler struct {
	oldFileHandler
	fails *bool
}

func (h *failingHandler) Handle(ctx context.Context, f models.File, oldFile models.File) error {
	if *h.fails {
		return errors.New("handler error")
	}
	return h.oldFileHandler.Handle(ctx, f, oldFile)
}

// If a scan fails after it noticed the funscript, the next one has to notice it
// again. Otherwise the scene is never updated.
func TestScannerFunscriptChangedAfterFailedScan(t *testing.T) {
	for _, failing := range []string{"fingerprints", "handler"} {
		t.Run(failing, func(t *testing.T) {
			modTime := time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC)
			path := filepath.Join("Test", "video.mp4")
			base := models.BaseFile{ID: 1, Path: path, Basename: "video.mp4", Size: 100, DirEntry: models.DirEntry{ModTime: modTime}}

			db := &rollbackDatabase{Database: mocks.NewDatabase()}
			db.saved.BaseFile = &base
			db.File.On("FindByPath", mock.Anything, path, true).Return(func(context.Context, string, bool) models.File {
				ret, b := db.saved, *db.saved.BaseFile
				ret.BaseFile = &b
				return &ret
			}, nil)
			db.File.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				f := *args.Get(1).(*models.VideoFile)
				b := *f.BaseFile
				f.BaseFile = &b
				db.pending = f
			}).Return(nil)

			fails, never := true, false
			h := &failingHandler{fails: &never}
			fp := failingFingerprints{&never}
			if failing == "handler" {
				h.fails = &fails
			} else {
				fp.fails = &fails
			}
			scanner := Scanner{
				Repository:             Repository{TxnManager: models.TxnManager{Manager: db, DatabaseProvider: db}, File: db.File},
				FingerprintCalculator:  fp,
				FileDecorators:         []Decorator{metadataDecorator{models.VideoFile{Interactive: true}}},
				FileHandlers:           []Handler{h},
				HandlerRequiredFilters: []Filter{rejectAllFilter{}},
			}
			scan := func() error {
				_, err := scanner.ScanFile(context.Background(), ScannedFile{
					BaseFile: &models.BaseFile{Path: path, Basename: base.Basename, Size: base.Size, DirEntry: models.DirEntry{ModTime: modTime}},
					FS:       scanTestFS{caseSensitive: true},
					Info:     scanTestFileInfo{name: base.Basename, size: base.Size, modTime: modTime},
				})
				return err
			}

			require.Error(t, scan())
			assert.False(t, db.saved.Interactive)

			fails = false
			require.NoError(t, scan())
			assert.True(t, db.saved.Interactive)
			assert.Equal(t, 1, h.calls)
			assert.NotNil(t, h.oldFile)
			assert.Len(t, db.saved.Fingerprints, 1)
		})
	}
}
