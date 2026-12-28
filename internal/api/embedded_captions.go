package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/scene/embedded"
	"github.com/stashapp/stash/pkg/utils"
)

func embeddedCache(sceneID int, f *models.VideoFile) embedded.Cache {
	m := manager.GetInstance()
	c := embedded.Cache{Dir: m.Paths.Scene.GetEmbeddedSubtitleDir(sceneID), Source: f.Path, FileID: fmt.Sprint(f.ID)}
	if m.FFMpeg != nil {
		c.FFMpeg = m.FFMpeg.Path()
	}
	if m.FFProbe != nil {
		c.FFProbe = m.FFProbe.Path()
	}
	return c
}

func (r *sceneResolver) EmbeddedCaptions(ctx context.Context, obj *models.Scene) ([]*embedded.Track, error) {
	if scene.HasRange(obj) {
		return nil, nil
	}
	f, err := r.getPrimaryFile(ctx, obj)
	if err != nil || f == nil {
		return nil, err
	}
	tracks, err := embeddedCache(obj.ID, f).Tracks(ctx)
	if err != nil {
		return nil, err
	}
	ret := make([]*embedded.Track, len(tracks))
	for i := range tracks {
		ret[i] = &tracks[i]
	}
	return ret, nil
}

// EmbeddedCaption is reached through the same SceneCtx and authentication
// middleware as external captions. SceneCtx has already closed its transaction.
func (rs sceneRoutes) EmbeddedCaption(w http.ResponseWriter, r *http.Request, rawIndex string) {
	s := r.Context().Value(sceneKey).(*models.Scene)
	if scene.HasRange(s) {
		http.NotFound(w, r)
		return
	}
	index, err := strconv.Atoi(rawIndex)
	if err != nil || index < 0 {
		http.Error(w, "invalid stream index", http.StatusBadRequest)
		return
	}
	f := s.Files.Primary()
	if f == nil {
		http.NotFound(w, r)
		return
	}
	serveConvertedCaption(w, r, embeddedCache(s.ID, f), index)
}

// serveASSCaption serves the text of an .ass or .ssa file next to a scene. It
// has one subtitle stream, like the ones inside of a video.
func (rs sceneRoutes) serveASSCaption(w http.ResponseWriter, r *http.Request, path string) {
	s := r.Context().Value(sceneKey).(*models.Scene)
	c := embeddedCache(s.ID, s.Files.Primary())
	c.Source = path
	serveConvertedCaption(w, r, c, 0)
}

func serveConvertedCaption(w http.ResponseWriter, r *http.Request, c embedded.Cache, index int) {
	target, err := c.Extract(r.Context(), index)
	if errors.Is(err, embedded.ErrTrackNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		if r.Context().Err() == nil {
			http.Error(w, "could not convert caption", http.StatusInternalServerError)
		}
		return
	}
	// Always validate the current file version, including when a browser has a
	// previously cached URL for this stream index.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/vtt")
	utils.ServeStaticFile(w, r, target)
}
