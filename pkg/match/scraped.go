package match

import (
	"context"
	"strconv"
	"strings"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/performer"
	"github.com/stashapp/stash/pkg/studio"
	"github.com/stashapp/stash/pkg/tag"
)

type PerformerFinder interface {
	models.PerformerQueryer
	FindByNames(ctx context.Context, names []string, nocase bool) ([]*models.Performer, error)
	FindByStashID(ctx context.Context, stashID models.StashID) ([]*models.Performer, error)
}

type GroupNamesFinder interface {
	FindByNames(ctx context.Context, names []string, nocase bool) ([]*models.Group, error)
}

type SceneRelationships struct {
	PerformerFinder PerformerFinder
	TagFinder       models.TagNameFinder
	StudioFinder    StudioFinder
}

// MatchRelationships accepts a scraped scene and attempts to match its relationships to existing stash models.
func (r SceneRelationships) MatchRelationships(ctx context.Context, s *models.ScrapedScene, endpoint string) error {
	thisStudio := s.Studio
	for thisStudio != nil {
		if err := ScrapedStudio(ctx, r.StudioFinder, thisStudio, endpoint); err != nil {
			return err
		}

		thisStudio = thisStudio.Parent
	}

	for _, p := range s.Performers {
		err := ScrapedPerformer(ctx, r.PerformerFinder, p, endpoint)
		if err != nil {
			return err
		}
	}

	var err error
	s.Tags, err = ScrapedTags(ctx, r.TagFinder, s.Tags, endpoint)
	if err != nil {
		return err
	}

	return nil
}

// ScrapedPerformer matches the provided performer with the
// performers in the database and sets the ID field if one is found.
func ScrapedPerformer(ctx context.Context, qb PerformerFinder, p *models.ScrapedPerformer, stashBoxEndpoint string) error {
	if p.StoredID != nil || p.Name == nil {
		return nil
	}

	// Check if a performer with the StashID already exists
	if stashBoxEndpoint != "" && p.RemoteSiteID != nil {
		performers, err := qb.FindByStashID(ctx, models.StashID{
			StashID:  *p.RemoteSiteID,
			Endpoint: stashBoxEndpoint,
		})
		if err != nil {
			return err
		}
		if len(performers) > 0 {
			id := strconv.Itoa(performers[0].ID)
			p.StoredID = &id
			return nil
		}
	}

	// Match the name that ToPerformer will use when creating the performer.
	name := strings.TrimSpace(*p.Name)
	performers, err := qb.FindByNames(ctx, []string{name}, true)
	if err != nil {
		return err
	}

	if len(performers) > 1 {
		// Names can differ only in case, or be shared by performers with
		// different disambiguations. Prefer the exact pair creation would
		// otherwise insert rather than treating that existing pair as missing.
		disambiguation := ""
		if p.Disambiguation != nil {
			disambiguation = *p.Disambiguation
		}
		for _, candidate := range performers {
			if candidate.Name == name && candidate.Disambiguation == disambiguation {
				id := strconv.Itoa(candidate.ID)
				p.StoredID = &id
				return nil
			}
		}
	}

	if len(performers) == 0 {
		// if no names matched, try match an exact alias
		performers, err = performer.ByAlias(ctx, qb, name)
		if err != nil {
			return err
		}
	}

	if len(performers) != 1 {
		// ignore - cannot match
		return nil
	}

	id := strconv.Itoa(performers[0].ID)
	p.StoredID = &id
	return nil
}

type StudioFinder interface {
	models.StudioQueryer
	FindByStashID(ctx context.Context, stashID models.StashID) ([]*models.Studio, error)
}

// ScrapedStudio matches the provided studio with the studios
// in the database and sets the ID field if one is found.
func ScrapedStudio(ctx context.Context, qb StudioFinder, s *models.ScrapedStudio, stashBoxEndpoint string) error {
	if s.Parent != nil {
		if err := ScrapedStudio(ctx, qb, s.Parent, stashBoxEndpoint); err != nil {
			return err
		}
	}

	if s.StoredID != nil {
		return nil
	}

	// Check if a studio with the StashID already exists
	if stashBoxEndpoint != "" && s.RemoteSiteID != nil {
		studios, err := qb.FindByStashID(ctx, models.StashID{
			StashID:  *s.RemoteSiteID,
			Endpoint: stashBoxEndpoint,
		})
		if err != nil {
			return err
		}
		if len(studios) > 0 {
			id := strconv.Itoa(studios[0].ID)
			s.StoredID = &id
			return nil
		}
	}

	// Match the name that ToStudio will use when creating the studio.
	name := strings.TrimSpace(s.Name)
	st, err := studio.ByName(ctx, qb, name)

	if err != nil {
		return err
	}

	if st == nil {
		// try matching by alias
		st, err = studio.ByAlias(ctx, qb, name)
		if err != nil {
			return err
		}
	}

	if st == nil {
		// ignore - cannot match
		return nil
	}

	id := strconv.Itoa(st.ID)
	s.StoredID = &id
	return nil
}

// ScrapedStudioHierarchy executes ScrapedStudio for the provided studio and its parents recursively.
func ScrapedStudioHierarchy(ctx context.Context, qb StudioFinder, s *models.ScrapedStudio, stashBoxEndpoint string) error {
	if err := ScrapedStudio(ctx, qb, s, stashBoxEndpoint); err != nil {
		return err
	}

	if s.Parent == nil {
		return nil
	}

	return ScrapedStudioHierarchy(ctx, qb, s.Parent, stashBoxEndpoint)
}

// ScrapedGroup matches the provided movie with the movies
// in the database and returns the ID field if one is found.
func ScrapedGroup(ctx context.Context, qb GroupNamesFinder, storedID *string, name *string) (matchedID *string, err error) {
	if storedID != nil || name == nil {
		return
	}

	movies, err := qb.FindByNames(ctx, []string{*name}, true)

	if err != nil {
		return
	}

	if len(movies) != 1 {
		// ignore - cannot match
		return
	}

	id := strconv.Itoa(movies[0].ID)
	matchedID = &id
	return
}

// ScrapedTagHierarchy executes ScrapedTag for the provided tag and its parent.
func ScrapedTagHierarchy(ctx context.Context, qb models.TagNameFinder, s *models.ScrapedTag, stashBoxEndpoint string) error {
	if err := ScrapedTag(ctx, qb, s, stashBoxEndpoint); err != nil {
		return err
	}

	if s.Parent == nil {
		return nil
	}

	// Match parent by name only (categories don't have StashDB tag IDs)
	return ScrapedTag(ctx, qb, s.Parent, "")
}

// ScrapedTags matches each scraped tag with the tags in the database, sets
// StoredID when a match is found, and drops any tag that matches a tag hidden
// from pickers.
func ScrapedTags(ctx context.Context, qb models.TagNameFinder, scrapedTags []*models.ScrapedTag, stashBoxEndpoint string) ([]*models.ScrapedTag, error) {
	if len(scrapedTags) == 0 {
		return scrapedTags, nil
	}

	ret := make([]*models.ScrapedTag, 0, len(scrapedTags))
	for _, t := range scrapedTags {
		matched, err := matchScrapedTag(ctx, qb, t, stashBoxEndpoint)
		if err != nil {
			return nil, err
		}
		if matched != nil && matched.HideFromPickers {
			continue
		}
		ret = append(ret, t)
	}
	return ret, nil
}

// ScrapedTag matches the provided tag with the tags
// in the database and sets the ID field if one is found.
func ScrapedTag(ctx context.Context, qb models.TagNameFinder, s *models.ScrapedTag, stashBoxEndpoint string) error {
	_, err := matchScrapedTag(ctx, qb, s, stashBoxEndpoint)
	return err
}

func matchScrapedTag(ctx context.Context, qb models.TagNameFinder, s *models.ScrapedTag, stashBoxEndpoint string) (*models.Tag, error) {
	if qb == nil {
		return nil, nil
	}

	if s.StoredID != nil {
		if getter, ok := qb.(models.TagGetter); ok {
			if id, err := strconv.Atoi(*s.StoredID); err == nil {
				return getter.Find(ctx, id)
			}
		}
		return nil, nil
	}

	// Check if a tag with the StashID already exists
	if stashBoxEndpoint != "" && s.RemoteSiteID != nil {
		if finder, ok := qb.(models.TagFinder); ok {
			tags, err := finder.FindByStashID(ctx, models.StashID{
				StashID:  *s.RemoteSiteID,
				Endpoint: stashBoxEndpoint,
			})
			if err != nil {
				return nil, err
			}
			if len(tags) > 0 {
				id := strconv.Itoa(tags[0].ID)
				s.StoredID = &id
				return tags[0], nil
			}
		}
	}

	t, err := tag.ByName(ctx, qb, s.Name)

	if err != nil {
		return nil, err
	}

	if t == nil {
		// try matching by alias
		t, err = tag.ByAlias(ctx, qb, s.Name)
		if err != nil {
			return nil, err
		}
	}

	if t == nil {
		// ignore - cannot match
		return nil, nil
	}

	id := strconv.Itoa(t.ID)
	s.StoredID = &id
	return t, nil
}
