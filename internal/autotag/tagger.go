// Package autotag provides methods to auto-tag scenes with performers,
// studios and tags.
//
// The autotag engine tags scenes with performers/studios/tags if the scene's
// path matches the performer/studio/tag name. A scene's path is considered
// a match if it contains the performer/studio/tag's full name, ignoring any
// '.', '-', '_' characters in the path.
//
// For example, for a performer "foo bar", the following paths would be
// considered a match: "foo bar.mp4", "foobar.mp4", "foo.bar.mp4",
// "foo-bar.mp4", "aaa.foo bar.bbb.mp4".
// The following would not be considered a match:
// "aafoo bar.mp4", "foo barbb.mp4", "foo/bar.mp4"
package autotag

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/match"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
)

type Tagger struct {
	// PerformerOptions apply in both directions, from files and from performers.
	// The cache must be preloaded with aliases if they are used.
	PerformerOptions match.PerformerOptions
	// PerformerReader supplies competing matches for performer-based longest matching.
	PerformerReader models.PerformerAutoTagQueryer
	TxnManager      txn.Manager
	Cache           *match.Cache
}

type tagger struct {
	performerOptions match.PerformerOptions
	performerReader  models.PerformerAutoTagQueryer
	ID               int
	Type             string
	Name             string
	Path             string
	trimExt          bool

	cache *match.Cache
}

type addLinkFunc func(subjectID, otherID int) (bool, error)
type addImageLinkFunc func(o *models.Image) (bool, error)
type addGalleryLinkFunc func(o *models.Gallery) (bool, error)
type addSceneLinkFunc func(o *models.Scene) (bool, error)
type addAudioLinkFunc func(o *models.Audio) (bool, error)

func (t *tagger) addError(otherType, otherName string, err error) error {
	return fmt.Errorf("error adding %s '%s' to %s '%s': %s", otherType, otherName, t.Type, t.Name, err.Error())
}

func (t *tagger) addLog(otherType, otherName string) {
	logger.Infof("Added %s '%s' to %s '%s'", otherType, otherName, t.Type, t.Name)
}

func (t *tagger) tagPerformers(ctx context.Context, performerReader models.PerformerAutoTagQueryer, addFunc addLinkFunc) error {
	others, err := match.PathToPerformersWithOptions(ctx, t.Path, performerReader, t.cache, t.trimExt, t.performerOptions)
	if err != nil {
		return err
	}

	for _, p := range others {
		added, err := addFunc(t.ID, p.ID)

		if err != nil {
			return t.addError("performer", p.Name, err)
		}

		if added {
			t.addLog("performer", p.Name)
		}
	}

	return nil
}

func (t *tagger) tagStudios(ctx context.Context, studioReader models.StudioAutoTagQueryer, addFunc addLinkFunc) error {
	studio, err := match.PathToStudio(ctx, t.Path, studioReader, t.cache, t.trimExt)
	if err != nil {
		return err
	}

	if studio != nil {
		added, err := addFunc(t.ID, studio.ID)

		if err != nil {
			return t.addError("studio", studio.Name, err)
		}

		if added {
			t.addLog("studio", studio.Name)
		}
	}

	return nil
}

func (t *tagger) tagTags(ctx context.Context, tagReader models.TagAutoTagQueryer, addFunc addLinkFunc) error {
	others, err := match.PathToTags(ctx, t.Path, tagReader, t.cache, t.trimExt)
	if err != nil {
		return err
	}

	for _, p := range others {
		added, err := addFunc(t.ID, p.ID)

		if err != nil {
			return t.addError("tag", p.Name, err)
		}

		if added {
			t.addLog("tag", p.Name)
		}
	}

	return nil
}

type lockedSceneQueryer interface {
	models.SceneQueryer
	models.LockedFieldLoader
}

// tagScenes calls addFunc for each matching scene, skipping scenes that have
// field locked.
func (t *tagger) tagScenes(ctx context.Context, paths []string, sceneReader lockedSceneQueryer, field models.SceneLockableField, addFunc addSceneLinkFunc) error {
	find := match.PathToScenesFn
	if t.Type == "performer" {
		find = match.PathToScenesCandidatesFn
	}
	return find(ctx, t.Name, paths, sceneReader, func(ctx context.Context, p *models.Scene) error {
		if t.Type == "performer" {
			matched, err := t.performerMatchesPathWithOptions(ctx, p.Path, false)
			if err != nil {
				return err
			}
			if !matched {
				return nil
			}
		}
		locked, err := p.LoadIsLocked(ctx, sceneReader, field)
		if err != nil {
			return t.addError("scene", p.DisplayName(), err)
		}
		if locked {
			return nil
		}

		added, err := addFunc(p)

		if err != nil {
			return t.addError("scene", p.DisplayName(), err)
		}

		if added {
			t.addLog("scene", p.DisplayName())
		}

		return nil
	})
}

func (t *tagger) tagAudios(ctx context.Context, paths []string, audioReader models.AudioQueryer, addFunc addAudioLinkFunc) error {
	find := match.PathToAudiosFn
	if t.Type == "performer" {
		find = match.PathToAudiosCandidatesFn
	}
	return find(ctx, t.Name, paths, audioReader, func(ctx context.Context, p *models.Audio) error {
		if t.Type == "performer" {
			matched, err := t.performerMatchesPathWithOptions(ctx, p.Path, false)
			if err != nil {
				return err
			}
			if !matched {
				return nil
			}
		}
		added, err := addFunc(p)

		if err != nil {
			return t.addError("audio", p.DisplayName(), err)
		}

		if added {
			t.addLog("audio", p.DisplayName())
		}

		return nil
	})
}

func (t *tagger) tagImages(ctx context.Context, paths []string, imageReader models.ImageQueryer, addFunc addImageLinkFunc) error {
	find := match.PathToImagesFn
	if t.Type == "performer" {
		find = match.PathToImagesCandidatesFn
	}
	return find(ctx, t.Name, paths, imageReader, func(ctx context.Context, p *models.Image) error {
		if t.Type == "performer" {
			matched, err := t.performerMatchesPathWithOptions(ctx, p.Path, false)
			if err != nil {
				return err
			}
			if !matched {
				return nil
			}
		}
		added, err := addFunc(p)

		if err != nil {
			return t.addError("image", p.DisplayName(), err)
		}

		if added {
			t.addLog("image", p.DisplayName())
		}

		return nil
	})
}

func (t *tagger) tagGalleries(ctx context.Context, paths []string, galleryReader models.GalleryQueryer, addFunc addGalleryLinkFunc) error {
	find := match.PathToGalleriesFn
	if t.Type == "performer" {
		find = match.PathToGalleriesCandidatesFn
	}
	return find(ctx, t.Name, paths, galleryReader, func(ctx context.Context, p *models.Gallery) error {
		if t.Type == "performer" {
			matched, err := t.performerMatchesPathWithOptions(ctx, p.Path, p.PrimaryFileID != nil)
			if err != nil {
				return err
			}
			if !matched {
				return nil
			}
		}
		added, err := addFunc(p)

		if err != nil {
			return t.addError("gallery", p.DisplayName(), err)
		}

		if added {
			t.addLog("gallery", p.DisplayName())
		}

		return nil
	})
}

// performerMatchesPath delegates the final decision to the same matcher as file-based tagging.
func (t *tagger) performerMatchesPath(path string) bool {
	performers := []*models.Performer{{ID: t.ID, Name: t.Name}}
	for _, m := range match.PerformersForPath(path, performers, t.cache) {
		if m.Performer.ID == t.ID {
			return true
		}
	}
	return false
}

func (t *tagger) performerMatchesPathWithOptions(ctx context.Context, path string, trimExt bool) (bool, error) {
	if t.performerOptions == (match.PerformerOptions{}) {
		return t.performerMatchesPath(path), nil
	}
	performers, err := match.PathToPerformersWithOptions(ctx, path, t.performerReader, t.cache, trimExt, t.performerOptions)
	if err != nil {
		return false, err
	}
	for _, p := range performers {
		if p.ID == t.ID {
			return true, nil
		}
	}
	return false, nil
}
