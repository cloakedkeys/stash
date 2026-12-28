//go:build integration

package manager

import (
	"context"
	gojson "encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/database"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/sqlite"
	_ "github.com/stashapp/stash/pkg/sqlite/migrations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rejectionTestEndpoint = "https://stashbox.example/graphql"

func openRejectionTestDB(t *testing.T, name string) *sqlite.Database {
	t.Helper()
	db := sqlite.NewDatabase()
	require.NoError(t, db.Open(t.Context(), filepath.Join(t.TempDir(), name)))
	db.SetBlobStoreOptions(database.BlobStoreOptions{UseDatabase: true})
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func repoOf(db *sqlite.Database) *models.Repository {
	r := db.Repository()
	return &r
}

type rejectionTestScene struct {
	file       string
	start, end *float64
	stashIDs   []models.StashID
}

// rejectionState is what the database knows about rejections, by the scenes'
// files, so that two databases can be compared.
type rejectionState struct {
	StashBox     map[string][]jsonschema.RejectedStashID
	NotDuplicate map[[2]string]bool
}

func rejectionSceneKey(s *models.Scene) string {
	key := filepath.Base(s.Path)
	if s.StartTime != nil {
		key += "@start"
	}
	if s.EndTime != nil {
		key += "@end"
	}
	if key == "." {
		key = "no file"
	}
	return key
}

func readRejectionState(t *testing.T, db *sqlite.Database) rejectionState {
	t.Helper()
	ret := rejectionState{StashBox: map[string][]jsonschema.RejectedStashID{}, NotDuplicate: map[[2]string]bool{}}
	require.NoError(t, repoOf(db).WithReadTxn(t.Context(), func(ctx context.Context) error {
		scenes, err := db.Scene().All(ctx)
		if err != nil {
			return err
		}
		byID := map[int]string{}
		var ids []int
		for _, s := range scenes {
			byID[s.ID] = rejectionSceneKey(s)
			ids = append(ids, s.ID)
		}
		rejected, err := db.Scene().GetManyStashBoxRejections(ctx, ids)
		if err != nil {
			return err
		}
		for i, list := range rejected {
			for _, r := range list {
				ret.StashBox[byID[ids[i]]] = append(ret.StashBox[byID[ids[i]]], jsonschema.RejectedStashID{Endpoint: r.Endpoint, StashID: r.StashID})
			}
		}
		pairs, err := db.Scene().GetDuplicateRejections(ctx)
		if err != nil {
			return err
		}
		for _, p := range pairs {
			a, b := byID[p[0]], byID[p[1]]
			if a > b {
				a, b = b, a
			}
			ret.NotDuplicate[[2]string{a, b}] = true
		}
		return nil
	}))
	return ret
}

func exportRejectionTestScenes(t *testing.T, db *sqlite.Database, dir string) {
	t.Helper()
	task := ExportTask{repository: db.Repository(), full: true, baseDir: dir, json: jsonUtils{json: *paths.GetJSONPaths(dir)}}
	paths.EnsureJSONDirs(dir)
	require.NoError(t, repoOf(db).WithTxn(t.Context(), func(ctx context.Context) error {
		task.ExportScenes(ctx, 1)
		return nil
	}))
}

func importRejectionTestScenes(t *testing.T, db *sqlite.Database, dir string) {
	t.Helper()
	task := ImportTask{
		repository:          db.Repository(),
		BaseDir:             dir,
		json:                jsonUtils{json: *paths.GetJSONPaths(dir)},
		DuplicateBehaviour:  ImportDuplicateEnumFail,
		MissingRefBehaviour: models.ImportMissingRefEnumFail,
	}
	task.ImportFiles(t.Context())
	task.ImportScenes(t.Context())
}

// Rejected stash-box matches and scenes that aren't duplicates survive an
// export and an import into an empty database.
func TestSceneRejectionsExportImport(t *testing.T) {
	config.InitializeEmpty()
	previous := instance
	instance = &Manager{}
	t.Cleanup(func() { instance = previous })

	src := openRejectionTestDB(t, "source.sqlite")
	library := t.TempDir()
	ten, twenty := 10.0, 20.0

	// a, b, c and the two parts of one file, and one scene without a file
	specs := []rejectionTestScene{
		{file: "a.mp4", stashIDs: []models.StashID{{Endpoint: rejectionTestEndpoint, StashID: "real-match"}}},
		{file: "b.mp4"},
		{file: "c.mp4"},
		{file: "parts.mp4", end: &ten},
		{file: "parts.mp4", start: &ten, end: &twenty},
		{},
	}
	var ids []int
	require.NoError(t, repoOf(src).WithTxn(t.Context(), func(ctx context.Context) error {
		folder := &models.Folder{Path: library}
		if err := src.Folder().Create(ctx, folder); err != nil {
			return err
		}
		files := map[string]models.FileID{}
		for _, spec := range specs {
			s := models.NewScene()
			s.StashIDs = models.NewRelatedStashIDs(spec.stashIDs)
			s.StartTime, s.EndTime = spec.start, spec.end
			var fileIDs []models.FileID
			if spec.file != "" {
				if _, ok := files[spec.file]; !ok {
					f := &models.VideoFile{BaseFile: &models.BaseFile{Basename: spec.file, ParentFolderID: folder.ID}, Format: "mp4", Width: 1, Height: 1, Duration: 30}
					if err := src.File().Create(ctx, f); err != nil {
						return err
					}
					files[spec.file] = f.ID
				}
				fileIDs = []models.FileID{files[spec.file]}
			}
			if err := src.Scene().Create(ctx, &s, fileIDs); err != nil {
				return err
			}
			ids = append(ids, s.ID)
		}

		a, b, c, part1, part2, noFile := ids[0], ids[1], ids[2], ids[3], ids[4], ids[5]
		for _, r := range []struct {
			scene   int
			stashID string
		}{{a, "wrong-1"}, {a, "wrong-2"}, {part2, "wrong-3"}, {noFile, "wrong-4"}} {
			if err := src.Scene().RejectStashBoxMatch(ctx, r.scene, rejectionTestEndpoint, r.stashID); err != nil {
				return err
			}
		}
		_, err := src.Scene().RejectDuplicates(ctx, []models.ScenePair{
			models.NewScenePair(a, b),
			models.NewScenePair(a, c),
			models.NewScenePair(part1, part2),
			models.NewScenePair(b, part1),
			models.NewScenePair(c, noFile),
		})
		return err
	}))

	dir := t.TempDir()
	exportRejectionTestScenes(t, src, dir)

	dst := openRejectionTestDB(t, "destination.sqlite")
	importRejectionTestScenes(t, dst, dir)

	want := readRejectionState(t, src)
	got := readRejectionState(t, dst)

	// a scene without a file can't be named by another, but it can name one
	assert.Len(t, want.NotDuplicate, 5)
	assert.Len(t, want.StashBox, 3)

	assert.Equal(t, want, got)

	// importing again over the same scenes changes nothing. A scene without a
	// file can't be found again, so it is imported a second time.
	overwrite := ImportTask{
		repository:          dst.Repository(),
		BaseDir:             dir,
		json:                jsonUtils{json: *paths.GetJSONPaths(dir)},
		DuplicateBehaviour:  ImportDuplicateEnumOverwrite,
		MissingRefBehaviour: models.ImportMissingRefEnumFail,
	}
	overwrite.ImportScenes(t.Context())
	again := readRejectionState(t, dst)
	assert.Len(t, again.StashBox["no file"], 2)
	delete(again.StashBox, "no file")
	delete(want.StashBox, "no file")
	assert.Equal(t, want, again)
}

// An export written before rejections existed imports as before, and a scene
// that names a file that isn't there is still imported without that pair.
func TestSceneRejectionsImportOldAndMissing(t *testing.T) {
	config.InitializeEmpty()
	previous := instance
	instance = &Manager{}
	t.Cleanup(func() { instance = previous })

	library := t.TempDir()
	dir := t.TempDir()
	paths.EnsureJSONDirs(dir)
	j := jsonUtils{json: *paths.GetJSONPaths(dir)}

	for _, name := range []string{"a.mp4", "b.mp4"} {
		f := jsonschema.VideoFile{BaseFile: &jsonschema.BaseFile{BaseDirEntry: jsonschema.BaseDirEntry{Type: jsonschema.DirEntryTypeVideo, Path: filepath.Join(library, name)}}, Format: "mp4", Width: 1, Height: 1, Duration: 30}
		require.NoError(t, j.saveFile(f.Filename(), f))
	}

	// written by hand, as an older version wrote it
	path, err := gojson.Marshal(filepath.Join(library, "a.mp4"))
	require.NoError(t, err)
	old := `{"title":"old","files":[` + string(path) + `],"stash_ids":[{"endpoint":"` + rejectionTestEndpoint + `","stash_id":"x"}]}`
	require.NoError(t, os.WriteFile(filepath.Join(j.json.Scenes, "old.json"), []byte(old), 0o600))

	missing := jsonschema.Scene{
		Title: "names a missing file",
		Files: []string{filepath.Join(library, "b.mp4")},
		// a real match wins over a rejection of it
		StashIDs:         []models.StashID{{Endpoint: rejectionTestEndpoint, StashID: "y"}},
		RejectedStashIDs: []jsonschema.RejectedStashID{{Endpoint: rejectionTestEndpoint, StashID: "y"}, {Endpoint: rejectionTestEndpoint, StashID: "z"}},
		NotDuplicateOf: []jsonschema.SceneFileRef{
			{Path: filepath.Join(library, "missing.mp4")},
			{Path: filepath.Join(library, "a.mp4"), StartTime: new(float64)},
			{Path: filepath.Join(library, "a.mp4")},
		},
	}
	require.NoError(t, j.saveScene("missing.json", &missing))

	dst := openRejectionTestDB(t, "destination.sqlite")
	importRejectionTestScenes(t, dst, dir)

	got := readRejectionState(t, dst)
	assert.Equal(t, map[string][]jsonschema.RejectedStashID{"b.mp4": {{Endpoint: rejectionTestEndpoint, StashID: "z"}}}, got.StashBox)
	assert.Equal(t, map[[2]string]bool{{"a.mp4", "b.mp4"}: true}, got.NotDuplicate)

	require.NoError(t, repoOf(dst).WithReadTxn(t.Context(), func(ctx context.Context) error {
		n, err := dst.Scene().Count(ctx)
		require.Equal(t, 2, n)
		return err
	}))
}

// A scene whose import fails, here at a marker, leaves no pairs behind, even
// when the next scene is given its id. A scene skipped as already there adds
// none either.
func TestSceneRejectionsImportFailedScene(t *testing.T) {
	config.InitializeEmpty()
	previous := instance
	instance = &Manager{}
	t.Cleanup(func() { instance = previous })

	library := t.TempDir()
	dir := t.TempDir()
	paths.EnsureJSONDirs(dir)
	j := jsonUtils{json: *paths.GetJSONPaths(dir)}
	file := func(name string) string { return filepath.Join(library, name) }

	for _, name := range []string{"a.mp4", "b.mp4", "c.mp4"} {
		f := jsonschema.VideoFile{BaseFile: &jsonschema.BaseFile{BaseDirEntry: jsonschema.BaseDirEntry{Type: jsonschema.DirEntryTypeVideo, Path: file(name)}}, Format: "mp4", Width: 1, Height: 1, Duration: 30}
		require.NoError(t, j.saveFile(f.Filename(), f))
	}

	// scenes are imported in the order of their file names
	save := func(name string, s jsonschema.Scene) {
		t.Helper()
		require.NoError(t, j.saveScene(name, &s))
	}
	save("1.json", jsonschema.Scene{Files: []string{file("a.mp4")}})
	save("2.json", jsonschema.Scene{
		Files:          []string{file("b.mp4")},
		NotDuplicateOf: []jsonschema.SceneFileRef{{Path: file("a.mp4")}},
		Markers:        []jsonschema.SceneMarker{{Title: "fails", Seconds: "1", PrimaryTag: "missing tag"}},
	})
	save("3.json", jsonschema.Scene{Files: []string{file("c.mp4")}})

	dst := openRejectionTestDB(t, "destination.sqlite")
	importRejectionTestScenes(t, dst, dir)

	count := func() int {
		var n int
		require.NoError(t, repoOf(dst).WithReadTxn(t.Context(), func(ctx context.Context) error {
			var err error
			n, err = dst.Scene().Count(ctx)
			return err
		}))
		return n
	}
	require.Equal(t, 2, count(), "the scene with the failing marker isn't imported")
	assert.Empty(t, readRejectionState(t, dst).NotDuplicate)

	// again, skipping scenes that are there: only the new scene's pair is added
	save("2.json", jsonschema.Scene{Files: []string{file("b.mp4")}, NotDuplicateOf: []jsonschema.SceneFileRef{{Path: file("a.mp4")}}})
	save("3.json", jsonschema.Scene{Files: []string{file("c.mp4")}, NotDuplicateOf: []jsonschema.SceneFileRef{{Path: file("a.mp4")}}})
	ignore := ImportTask{
		repository:          dst.Repository(),
		BaseDir:             dir,
		json:                j,
		DuplicateBehaviour:  ImportDuplicateEnumIgnore,
		MissingRefBehaviour: models.ImportMissingRefEnumFail,
	}
	ignore.ImportScenes(t.Context())
	require.Equal(t, 3, count())
	assert.Equal(t, map[[2]string]bool{{"a.mp4", "b.mp4"}: true}, readRejectionState(t, dst).NotDuplicate)
}
