//go:build integration

package database_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/models"
)

type mergeImages struct {
	*testing.T
	ctx     context.Context
	service *image.Service
	dir     string
	folder  *models.Folder
}

func newMergeImages(ctx context.Context, t *testing.T) *mergeImages {
	m := &mergeImages{T: t, ctx: ctx, dir: t.TempDir(), service: &image.Service{File: db.File(), Repository: db.Image()}}
	m.folder = &models.Folder{Path: m.dir}
	require.NoError(t, db.Folder().Create(ctx, m.folder))
	return m
}

func (m *mergeImages) file(name string) *models.ImageFile {
	m.Helper()
	path := filepath.Join(m.dir, name)
	require.NoError(m, os.WriteFile(path, []byte(name), 0600))
	f := &models.ImageFile{BaseFile: &models.BaseFile{Path: path, Basename: name, ParentFolderID: m.folder.ID}}
	require.NoError(m, db.File().Create(m.ctx, f))
	return f
}

func (m *mergeImages) image(title string, files ...*models.ImageFile) int {
	m.Helper()
	i := models.NewImage()
	i.Title = title
	var ids []models.FileID
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	require.NoError(m, db.Image().Create(m.ctx, &models.CreateImageInput{Image: &i, FileIDs: ids}))
	return i.ID
}

func (m *mergeImages) find(ctx context.Context, id int) *models.Image {
	m.Helper()
	i, err := db.Image().Find(ctx, id)
	require.NoError(m, err)
	if i != nil {
		require.NoError(m, i.LoadFiles(ctx, db.Image()))
		require.NoError(m, i.LoadGalleryIDs(ctx, db.Image()))
	}
	return i
}

func (m *mergeImages) fileNames(id int) []string {
	m.Helper()
	ret := []string{}
	for _, f := range m.find(m.ctx, id).Files.List() {
		ret = append(ret, f.Base().Basename)
	}
	return ret
}

func (m *mergeImages) onDisk(name string) bool {
	_, err := os.Stat(filepath.Join(m.dir, name))
	return err == nil
}

func (m *mergeImages) deleter() *image.FileDeleter {
	return &image.FileDeleter{Deleter: file.NewDeleter()}
}

func TestImageMergeFiles(t *testing.T) {
	runWithRollbackTxn(t, "move", func(t *testing.T, ctx context.Context) {
		m := newMergeImages(ctx, t)
		shared := m.file("shared.jpg")
		dest, a, b := m.image("dest", m.file("dest.jpg"), shared), m.image("a", m.file("a.jpg"), shared), m.image("b", m.file("b.jpg"))

		sources, _, err := m.service.Merge(ctx, []int{a, b, a}, dest, m.deleter(), db.Gallery(), image.MergeOptions{})
		require.NoError(t, err)
		assert.Len(t, sources, 2)
		assert.Nil(t, m.find(ctx, a))
		assert.Nil(t, m.find(ctx, b))
		names := m.fileNames(dest)
		assert.Equal(t, "dest.jpg", names[0], "stays the main file")
		assert.ElementsMatch(t, []string{"dest.jpg", "shared.jpg", "a.jpg", "b.jpg"}, names)
	})

	runWithRollbackTxn(t, "into one without a file", func(t *testing.T, ctx context.Context) {
		m := newMergeImages(ctx, t)
		dest, a := m.image("dest"), m.image("a", m.file("a.jpg"), m.file("a2.jpg"))

		_, _, err := m.service.Merge(ctx, []int{a}, dest, m.deleter(), db.Gallery(), image.MergeOptions{DeleteSourceFiles: true})
		require.ErrorContains(t, err, "would leave none")
		require.NotNil(t, m.find(ctx, a))

		_, _, err = m.service.Merge(ctx, []int{a}, dest, m.deleter(), db.Gallery(), image.MergeOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{"a.jpg", "a2.jpg"}, m.fileNames(dest))
		assert.NotNil(t, m.find(ctx, dest).PrimaryFileID)
	})

	runWithRollbackTxn(t, "delete", func(t *testing.T, ctx context.Context) {
		m := newMergeImages(ctx, t)
		shared, both, others := m.file("shared.jpg"), m.file("both.jpg"), m.file("others.jpg")
		dest, a, b := m.image("dest", m.file("dest.jpg"), shared), m.image("a", m.file("a.jpg"), shared, both), m.image("b", both, others)
		third := m.image("third", others)

		d := m.deleter()
		_, _, err := m.service.Merge(ctx, []int{a, b}, dest, d, db.Gallery(), image.MergeOptions{DeleteSourceFiles: true})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"dest.jpg", "shared.jpg"}, m.fileNames(dest))
		assert.Equal(t, []string{"others.jpg"}, m.fileNames(third))

		// if anything fails after this, nothing may be gone
		d.Rollback()
		for _, name := range []string{"dest.jpg", "shared.jpg", "a.jpg", "both.jpg", "others.jpg"} {
			assert.True(t, m.onDisk(name), name)
		}
	})

	runWithRollbackTxn(t, "delete and commit", func(t *testing.T, ctx context.Context) {
		m := newMergeImages(ctx, t)
		shared := m.file("shared.jpg")
		dest, a := m.image("dest", m.file("dest.jpg"), shared), m.image("a", m.file("a.jpg"), shared)
		d := m.deleter()
		_, _, err := m.service.Merge(ctx, []int{a}, dest, d, db.Gallery(), image.MergeOptions{DeleteSourceFiles: true})
		require.NoError(t, err)
		d.Commit()
		assert.False(t, m.onDisk("a.jpg"))
		assert.True(t, m.onDisk("shared.jpg"))
		assert.True(t, m.onDisk("dest.jpg"))
	})

	runWithRollbackTxn(t, "refused", func(t *testing.T, ctx context.Context) {
		m := newMergeImages(ctx, t)
		dest, a := m.image("dest"), m.image("a")
		for name, in := range map[string]struct {
			sources []int
			dest    int
		}{"itself": {[]int{a, dest}, dest}, "none": {nil, dest}, "no destination": {[]int{a}, invalidID}, "no source": {[]int{a, invalidID}, dest}} {
			_, _, err := m.service.Merge(ctx, in.sources, in.dest, m.deleter(), db.Gallery(), image.MergeOptions{})
			require.Error(t, err, name)
		}
		assert.NotNil(t, m.find(ctx, a))
	})
}

func TestImageMergeDetails(t *testing.T) {
	for _, deleteFiles := range []bool{false, true} {
		runWithRollbackTxn(t, map[bool]string{false: "move files", true: "delete files"}[deleteFiles], func(t *testing.T, ctx context.Context) {
			m := newMergeImages(ctx, t)
			other := models.User{Username: "image-merge", Roles: models.Roles{models.RoleEnumRead}}
			require.NoError(t, db.User().Create(ctx, &other, ""))
			otherCtx := models.WithUserID(ctx, other.ID)
			dest, a, b := m.image("dest", m.file("dest.jpg")), m.image("a", m.file("a.jpg")), m.image("b", m.file("b.jpg"))

			gallery := func(folderID *models.FolderID) int {
				g := models.NewGallery()
				g.Title = "merge"
				g.FolderID = folderID
				require.NoError(t, db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &g}))
				return g.ID
			}
			made, folder := gallery(nil), gallery(&m.folder.ID)

			update := func(ctx context.Context, id int, edit func(p *models.ImagePartial)) {
				p := models.NewImagePartial()
				edit(&p)
				_, err := db.Image().UpdatePartial(ctx, id, p)
				require.NoError(t, err)
			}
			update(ctx, dest, func(p *models.ImagePartial) {
				p.CustomFields.Full = map[string]interface{}{"Field": "dest"}
				p.Rating = models.NewOptionalInt(20)
			})
			update(ctx, a, func(p *models.ImagePartial) {
				p.CustomFields.Full = map[string]interface{}{"field": "a", "other": "a"}
				p.Rating = models.NewOptionalInt(80)
				p.Favorite = models.NewOptionalBool(true)
				p.GalleryIDs = &models.UpdateIDs{IDs: []int{made, folder}, Mode: models.RelationshipUpdateModeSet}
			})
			update(otherCtx, a, func(p *models.ImagePartial) { p.Rating = models.NewOptionalInt(40) })
			update(otherCtx, b, func(p *models.ImagePartial) { p.Rating = models.NewOptionalInt(60) })
			o := func(ctx context.Context, id, times int) {
				for range times {
					_, err := db.Image().IncrementOCounter(ctx, id)
					require.NoError(t, err)
				}
			}
			o(ctx, dest, 1)
			o(ctx, a, 2)
			o(otherCtx, b, 3)

			_, added, err := m.service.Merge(ctx, []int{a, b}, dest, m.deleter(), db.Gallery(), image.MergeOptions{DeleteSourceFiles: deleteFiles, IncludeOCounter: !deleteFiles})
			require.NoError(t, err)

			got, gotOther := m.find(ctx, dest), m.find(otherCtx, dest)
			assert.Equal(t, 20, *got.Rating)
			assert.True(t, got.Favorite)
			assert.Equal(t, 40, *gotOther.Rating, "of the first one")
			assert.False(t, gotOther.Favorite)

			fields, err := db.Image().GetCustomFields(ctx, dest)
			require.NoError(t, err)
			assert.Equal(t, map[string]interface{}{"Field": "dest", "other": "a"}, fields)

			// the gallery of the folder has it because of its file
			galleries, oCounts := []int{made, folder}, []int{3, 3}
			if deleteFiles {
				galleries, oCounts = []int{made}, []int{1, 0}
			}
			assert.ElementsMatch(t, galleries, got.GalleryIDs.List())
			assert.ElementsMatch(t, galleries, added)
			assert.Equal(t, oCounts, []int{got.OCounter, gotOther.OCounter})
		})
	}
}
