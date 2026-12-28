package autotag

import (
	"context"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/match"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
)

// setDate sets the date in the name of the object's file, if it has no date yet.
func (tagger *Tagger) setDate(ctx context.Context, kind, name, path string, existing *models.Date, set func(ctx context.Context, date models.OptionalDate) error) error {
	if existing != nil || path == "" {
		return nil
	}

	date := match.PathToDate(path)
	if date == nil {
		return nil
	}

	run := func(ctx context.Context) error {
		return set(ctx, models.NewOptionalDate(*date))
	}
	var err error
	if tagger.TxnManager == nil {
		// already in a transaction
		err = run(ctx)
	} else {
		err = txn.WithTxn(ctx, tagger.TxnManager, run)
	}
	if err != nil {
		return err
	}

	logger.Infof("Set date of %s '%s' to %s", kind, name, date)
	return nil
}

type SceneDateUpdater interface {
	models.LockedFieldLoader
	models.SceneUpdater
}

// SceneDateAtPath sets the date of a scene from the name of its file.
func (tagger *Tagger) SceneDateAtPath(ctx context.Context, s *models.Scene, rw SceneDateUpdater) error {
	locked, err := s.LoadIsLocked(ctx, rw, models.SceneLockableFieldDate)
	if err != nil || locked {
		return err
	}

	return tagger.setDate(ctx, "scene", s.DisplayName(), s.Path, s.Date, func(ctx context.Context, date models.OptionalDate) error {
		partial := models.NewScenePartial()
		partial.Date = date
		_, err := rw.UpdatePartial(ctx, s.ID, partial)
		return err
	})
}

// ImageDateAtPath sets the date of an image from the name of its file.
func (tagger *Tagger) ImageDateAtPath(ctx context.Context, i *models.Image, rw models.ImageUpdater) error {
	return tagger.setDate(ctx, "image", i.DisplayName(), i.Path, i.Date, func(ctx context.Context, date models.OptionalDate) error {
		partial := models.NewImagePartial()
		partial.Date = date
		_, err := rw.UpdatePartial(ctx, i.ID, partial)
		return err
	})
}

// GalleryDateAtPath sets the date of a gallery from the name of its folder or
// zip file.
func (tagger *Tagger) GalleryDateAtPath(ctx context.Context, g *models.Gallery, rw models.GalleryUpdater) error {
	return tagger.setDate(ctx, "gallery", g.DisplayName(), g.Path, g.Date, func(ctx context.Context, date models.OptionalDate) error {
		partial := models.NewGalleryPartial()
		partial.Date = date
		_, err := rw.UpdatePartial(ctx, g.ID, partial)
		return err
	})
}

// AudioDateAtPath sets the date of an audio from the name of its file.
func (tagger *Tagger) AudioDateAtPath(ctx context.Context, a *models.Audio, rw models.AudioUpdater) error {
	return tagger.setDate(ctx, "audio", a.DisplayName(), a.Path, a.Date, func(ctx context.Context, date models.OptionalDate) error {
		partial := models.NewAudioPartial()
		partial.Date = date
		_, err := rw.UpdatePartial(ctx, a.ID, partial)
		return err
	})
}
