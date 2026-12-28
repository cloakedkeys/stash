//go:build integration

package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/gallery"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/plugin"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/txn"
	"github.com/stretchr/testify/require"
)

// A destroy mutation given the same object twice, such as ["1", "2", "1"] or
// "1" and "01", deletes each object once instead of failing as not found on
// the repeat and deleting nothing.
// Runs on SQLite, or PostgreSQL when PGSQL_TEST is set.
func TestDestroyMutationsAcceptRepeatedIDs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := openUserDataTestDatabase(ctx, t)
	cfg := config.GetInstance()

	editor := models.User{Username: "editor", Roles: models.Roles{models.RoleEnumModify}}
	img1, img2 := models.Image{Title: "I1"}, models.Image{Title: "I2"}
	gal1, gal2 := models.Gallery{Title: "G1"}, models.Gallery{Title: "G2"}
	sc := models.Scene{Title: "A scene"}
	p1, p2 := models.Performer{Name: "P1"}, models.Performer{Name: "P2"}
	st1, st2 := models.Studio{Name: "S1"}, models.Studio{Name: "S2"}
	t1, t2, markerTag := models.Tag{Name: "T1"}, models.Tag{Name: "T2"}, models.Tag{Name: "Marker tag"}
	gr1, gr2, mv1, mv2 := models.Group{Name: "Gr1"}, models.Group{Name: "Gr2"}, models.Group{Name: "M1"}, models.Group{Name: "M2"}
	s1, s2 := models.Story{Title: "Story 1"}, models.Story{Title: "Story 2"}
	var m1, m2 models.SceneMarker
	require.NoError(t, txn.WithTxn(ctx, db, func(ctx context.Context) error {
		require.NoError(t, db.User().Create(ctx, &editor, ""))
		for _, i := range []*models.Image{&img1, &img2} {
			require.NoError(t, db.Image().Create(ctx, &models.CreateImageInput{Image: i}))
		}
		for _, g := range []*models.Gallery{&gal1, &gal2} {
			require.NoError(t, db.Gallery().Create(ctx, &models.CreateGalleryInput{Gallery: g}))
		}
		require.NoError(t, db.Scene().Create(ctx, &sc, nil))
		for _, p := range []*models.Performer{&p1, &p2} {
			require.NoError(t, db.Performer().Create(ctx, &models.CreatePerformerInput{Performer: p}))
		}
		for _, s := range []*models.Studio{&st1, &st2} {
			require.NoError(t, db.Studio().Create(ctx, &models.CreateStudioInput{Studio: s}))
		}
		for _, tg := range []*models.Tag{&t1, &t2, &markerTag} {
			require.NoError(t, db.Tag().Create(ctx, &models.CreateTagInput{Tag: tg}))
		}
		for _, g := range []*models.Group{&gr1, &gr2, &mv1, &mv2} {
			require.NoError(t, db.Group().Create(ctx, g))
		}
		for _, s := range []*models.Story{&s1, &s2} {
			require.NoError(t, db.Story().Create(ctx, s, nil))
		}
		m1 = models.SceneMarker{SceneID: sc.ID, PrimaryTagID: markerTag.ID, Title: "M1"}
		m2 = models.SceneMarker{SceneID: sc.ID, PrimaryTagID: markerTag.ID, Title: "M2"}
		require.NoError(t, db.SceneMarker().Create(ctx, &m1))
		return db.SceneMarker().Create(ctx, &m2)
	}))

	repo := db.Repository()
	p := paths.NewPaths(t.TempDir(), "")
	imageService := &image.Service{File: repo.File, Repository: repo.Image}
	r := &Resolver{
		repository:     repo,
		hookExecutor:   &mockHookExecutor{},
		sceneService:   &scene.Service{File: repo.File, Repository: repo.Scene, MarkerRepository: repo.SceneMarker, PluginCache: plugin.NewCache(cfg), Paths: &p, Config: cfg},
		imageService:   imageService,
		galleryService: &gallery.Service{Repository: repo.Gallery, ImageFinder: repo.Image, ImageService: imageService, File: repo.File, Folder: repo.Folder},
	}
	gql := newTestGraphQLServer(r)

	// the deleters take their settings from the manager, which the tests don't start
	prevScene, prevImage := newSceneFileDeleter, newImageFileDeleter
	newSceneFileDeleter = func() *scene.FileDeleter {
		return &scene.FileDeleter{Deleter: file.NewDeleter(), FileNamingAlgo: models.HashAlgorithmOshash, Paths: &p}
	}
	newImageFileDeleter = func() *image.FileDeleter {
		return &image.FileDeleter{Deleter: file.NewDeleter(), Paths: &p}
	}
	t.Cleanup(func() { newSceneFileDeleter, newImageFileDeleter = prevScene, prevImage })

	f := fmt.Sprintf
	mutations := []string{
		f(`imagesDestroy(input:{ids:["%d","%d","%d"]})`, img1.ID, img2.ID, img1.ID),
		f(`galleryDestroy(input:{ids:["%d","%d","0%d"]})`, gal1.ID, gal2.ID, gal1.ID),
		f(`sceneMarkersDestroy(ids:["%d","%d","%d"])`, m1.ID, m2.ID, m1.ID),
		f(`performersDestroy(ids:["%d","%d","%d"])`, p1.ID, p2.ID, p1.ID),
		f(`studiosDestroy(ids:["%d","%d","%d"])`, st1.ID, st2.ID, st1.ID),
		f(`tagsDestroy(ids:["%d","%d","%d"])`, t1.ID, t2.ID, t1.ID),
		f(`groupsDestroy(ids:["%d","%d","%d"])`, gr1.ID, gr2.ID, gr1.ID),
		f(`moviesDestroy(ids:["%d","%d","%d"])`, mv1.ID, mv2.ID, mv1.ID),
		f(`storiesDestroy(input:{ids:["%d","%d","%d"]})`, s1.ID, s2.ID, s1.ID),
	}
	for _, mutation := range mutations {
		t.Run(mutation, func(t *testing.T) {
			body := storyRequest(t, gql, editor, "mutation { "+mutation+" }")
			require.NotContains(t, body, `"errors"`)
		})
	}

	// every object is gone
	require.NoError(t, txn.WithReadTxn(ctx, db, func(ctx context.Context) error {
		gone := func(name string, found any, err error) {
			require.NoError(t, err, name)
			require.Nil(t, found, name)
		}
		for _, id := range []int{img1.ID, img2.ID} {
			i, err := db.Image().Find(ctx, id)
			gone("image", i, err)
		}
		for _, id := range []int{gal1.ID, gal2.ID} {
			g, err := db.Gallery().Find(ctx, id)
			gone("gallery", g, err)
		}
		for _, id := range []int{m1.ID, m2.ID} {
			m, err := db.SceneMarker().Find(ctx, id)
			gone("marker", m, err)
		}
		for _, id := range []int{p1.ID, p2.ID} {
			pf, err := db.Performer().Find(ctx, id)
			gone("performer", pf, err)
		}
		for _, id := range []int{st1.ID, st2.ID} {
			s, err := db.Studio().Find(ctx, id)
			gone("studio", s, err)
		}
		for _, id := range []int{t1.ID, t2.ID} {
			tg, err := db.Tag().Find(ctx, id)
			gone("tag", tg, err)
		}
		for _, id := range []int{gr1.ID, gr2.ID, mv1.ID, mv2.ID} {
			g, err := db.Group().Find(ctx, id)
			gone("group", g, err)
		}
		for _, id := range []int{s1.ID, s2.ID} {
			s, err := db.Story().Find(ctx, id)
			gone("story", s, err)
		}
		return nil
	}))
}
