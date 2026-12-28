//go:build integration

package manager

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/sqlite"
	_ "github.com/stashapp/stash/pkg/sqlite/migrations"
	"github.com/stretchr/testify/require"
)

// With "Create" for missing objects, an item skipped as a duplicate doesn't
// make the studio, performers, tags, groups or voice actors it links to. An
// item that is overwritten still does.
func TestImportSkippedItemsCreateNoRefs(t *testing.T) {
	config.InitializeEmpty()
	db := sqlite.NewDatabase()
	ctx := t.Context()
	require.NoError(t, db.Open(ctx, filepath.Join(t.TempDir(), "import.sqlite")))
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	// scenes are imported with the manager's paths
	p := paths.NewPaths(t.TempDir(), "")
	previous := instance
	instance = &Manager{Paths: &p}
	t.Cleanup(func() { instance = previous })

	task := ImportTask{repository: db.Repository(), MissingRefBehaviour: models.ImportMissingRefEnumCreate}

	// the items that are already there
	dir := filepath.Join(t.TempDir(), "library")
	videoPath, imagePath, audioPath := filepath.Join(dir, "a.mp4"), filepath.Join(dir, "a.jpg"), filepath.Join(dir, "a.mp3")
	require.NoError(t, task.repository.WithTxn(ctx, func(ctx context.Context) error {
		folder := &models.Folder{Path: dir}
		require.NoError(t, db.Folder().Create(ctx, folder))
		video := &models.VideoFile{BaseFile: &models.BaseFile{Basename: "a.mp4", ParentFolderID: folder.ID}, Format: "mp4", Width: 1, Height: 1, Duration: 1}
		require.NoError(t, db.File().Create(ctx, video))
		img := &models.ImageFile{BaseFile: &models.BaseFile{Basename: "a.jpg", ParentFolderID: folder.ID}, Format: "jpg", Width: 1, Height: 1}
		require.NoError(t, db.File().Create(ctx, img))
		audioFile := &models.AudioFile{BaseFile: &models.BaseFile{Basename: "a.mp3", ParentFolderID: folder.ID}, Format: "mp3", Duration: 1}
		require.NoError(t, db.File().Create(ctx, audioFile))
		require.NoError(t, db.Audio().Create(ctx, &models.Audio{Title: "Audio"}, []models.FileID{audioFile.ID}))
		require.NoError(t, db.Story().Create(ctx, &models.Story{Title: "Story"}, nil))

		require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: &models.Studio{Name: "Studio"}}))
		require.NoError(t, db.Group().Create(ctx, &models.Group{Name: "Group"}))
		require.NoError(t, db.Scene().Create(ctx, &models.Scene{Title: "Scene"}, []models.FileID{video.ID}))
		require.NoError(t, db.Image().Create(ctx, &models.CreateImageInput{Image: &models.Image{Title: "Image"}, FileIDs: []models.FileID{img.ID}}))
		return db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: &models.Gallery{Title: "Gallery"}})
	}))

	for _, d := range []*string{&task.json.json.Studios, &task.json.json.Groups, &task.json.json.Scenes, &task.json.json.Galleries, &task.json.json.Images, &task.json.json.Audios, &task.json.json.Stories} {
		*d = t.TempDir()
	}
	tags := []string{"New tag"}
	performers := []string{"New performer"}
	studio := jsonschema.Studio{Name: "Studio", ParentStudio: "New parent studio", Tags: tags}
	require.NoError(t, task.json.saveStudio(studio.Filename(), &studio))
	group := jsonschema.Group{Name: "Group", Studio: "New group studio", Tags: tags}
	require.NoError(t, task.json.saveGroup(group.Filename(), &group))
	scene := jsonschema.Scene{
		Title: "Scene", Files: []string{videoPath}, Studio: "New scene studio", Performers: performers, Tags: tags,
		Groups: []jsonschema.SceneGroup{{GroupName: "New group"}}, VoiceActors: []string{"New voice actor"},
	}
	require.NoError(t, task.json.saveScene("scene.json", &scene))
	gallery := jsonschema.Gallery{Title: "Gallery", Studio: "New gallery studio", Performers: performers, Tags: tags}
	require.NoError(t, task.json.saveGallery("gallery.json", &gallery))
	image := jsonschema.Image{Title: "Image", Files: []string{imagePath}, Studio: "New image studio", Performers: performers, Tags: tags}
	require.NoError(t, task.json.saveImage("image.json", &image))
	audio := jsonschema.Audio{
		Title: "Audio", Files: []string{audioPath}, Studio: "New audio studio", Performers: performers, Tags: tags,
		Groups: []jsonschema.AudioGroup{{GroupName: "New audio group"}},
	}
	require.NoError(t, task.json.saveAudio("audio.json", &audio))
	story := jsonschema.Story{Title: "Story", Tags: []string{"New story tag"}}
	require.NoError(t, task.json.saveStory("story.json", &story))

	importAll := func(duplicate ImportDuplicateEnum) {
		task.DuplicateBehaviour = duplicate
		task.ImportStudios(ctx)
		task.ImportGroups(ctx)
		task.ImportGalleries(ctx)
		task.ImportScenes(ctx)
		task.ImportImages(ctx)
		task.ImportAudios(ctx)
		task.ImportStories(ctx)
	}
	type names struct{ studios, groups, performers, tags, voiceActors []string }
	current := func() names {
		var ret names
		require.NoError(t, task.repository.WithReadTxn(ctx, func(ctx context.Context) error {
			studios, err := db.Studio().All(ctx)
			require.NoError(t, err)
			for _, s := range studios {
				ret.studios = append(ret.studios, s.Name)
			}
			groups, err := db.Group().All(ctx)
			require.NoError(t, err)
			for _, g := range groups {
				ret.groups = append(ret.groups, g.Name)
			}
			performers, err := db.Performer().All(ctx)
			require.NoError(t, err)
			for _, p := range performers {
				ret.performers = append(ret.performers, p.Name)
			}
			tags, err := db.Tag().All(ctx)
			require.NoError(t, err)
			for _, tg := range tags {
				ret.tags = append(ret.tags, tg.Name)
			}
			actor, err := db.VoiceActor().FindByName(ctx, "New voice actor")
			require.NoError(t, err)
			if actor != nil {
				ret.voiceActors = append(ret.voiceActors, actor.Name)
			}
			return nil
		}))
		return ret
	}

	importAll(ImportDuplicateEnumIgnore)
	got := current()
	require.ElementsMatch(t, []string{"Studio"}, got.studios)
	require.ElementsMatch(t, []string{"Group"}, got.groups)
	require.Empty(t, got.performers)
	require.Empty(t, got.tags)
	require.Empty(t, got.voiceActors)

	// overwriting writes the items, so their links are made
	importAll(ImportDuplicateEnumOverwrite)
	got = current()
	// a group with a missing studio isn't imported at all: groups are first
	// imported with "Fail", and only those waiting for a sub-group again
	require.ElementsMatch(t, []string{"Studio", "New parent studio", "New scene studio", "New gallery studio", "New image studio", "New audio studio"}, got.studios)
	require.ElementsMatch(t, []string{"Group", "New group", "New audio group"}, got.groups)
	require.ElementsMatch(t, performers, got.performers)
	require.ElementsMatch(t, []string{"New tag", "New story tag"}, got.tags)
	require.ElementsMatch(t, []string{"New voice actor"}, got.voiceActors)
}

// A studio listed before its parent waits for it, now that the parent is only
// looked up when the studio is written.
func TestImportStudioBeforeItsParent(t *testing.T) {
	config.InitializeEmpty()
	db := sqlite.NewDatabase()
	ctx := t.Context()
	require.NoError(t, db.Open(ctx, filepath.Join(t.TempDir(), "import.sqlite")))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	task := ImportTask{repository: db.Repository(), MissingRefBehaviour: models.ImportMissingRefEnumCreate, DuplicateBehaviour: ImportDuplicateEnumIgnore}
	task.json.json.Studios = t.TempDir()

	child := jsonschema.Studio{Name: "Child", ParentStudio: "Parent", Details: "the child"}
	require.NoError(t, task.json.saveStudio("a.json", &child))
	parent := jsonschema.Studio{Name: "Parent", Details: "the parent"}
	require.NoError(t, task.json.saveStudio("b.json", &parent))
	task.ImportStudios(ctx)

	require.NoError(t, task.repository.WithReadTxn(ctx, func(ctx context.Context) error {
		studios, err := db.Studio().All(ctx)
		require.NoError(t, err)
		require.Len(t, studios, 2)
		p, err := db.Studio().FindByName(ctx, "Parent", false)
		require.NoError(t, err)
		require.Equal(t, "the parent", p.Details)
		c, err := db.Studio().FindByName(ctx, "Child", false)
		require.NoError(t, err)
		require.NotNil(t, c)
		require.Equal(t, &p.ID, c.ParentID)
		return nil
	}))
}
