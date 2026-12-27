package dlna

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/savedfilter"
)

const savedFiltersID = "saved-filters"

// savedFilterQuery returns the scenes of a saved filter, in its order.
func (me *contentDirectoryService) savedFilterQuery(f *models.SavedFilter) (*sceneQuery, error) {
	filter, err := savedfilter.SceneFilter(f.ObjectFilter)
	if err != nil {
		return nil, err
	}

	ret := &sceneQuery{filter: filter, sort: me.VideoSortOrder}
	ff := f.FindFilter
	if ff == nil {
		return ret, nil
	}

	if ff.Sort != nil && *ff.Sort != "" {
		ret.sort = *ff.Sort
		ret.direction = models.SortDirectionEnumAsc
		if ff.Direction != nil {
			ret.direction = *ff.Direction
		}
	}
	if isRandomSort(ret.sort) {
		// the same order for a day, so that every scene is on one of the pages,
		// and another one the next day
		ret.sort = "random_" + time.Now().Format("20060102")
	}
	if ff.Q != nil {
		ret.search = *ff.Q
	}
	return ret, nil
}

// isRandomSort returns true for a random order, which the interface saves with
// the number it was shuffled with.
func isRandomSort(sort string) bool {
	if sort == "random" {
		return true
	}
	seed, ok := strings.CutPrefix(sort, "random_")
	if !ok || seed == "" {
		return false
	}
	_, err := strconv.ParseUint(seed, 10, 64)
	return err == nil
}

// getSavedFilters returns a folder for each filter for scenes that the user has
// saved.
func (me *contentDirectoryService) getSavedFilters() []interface{} {
	var objs []interface{}

	if err := me.withReadTxn(func(ctx context.Context) error {
		filters, err := me.repository.SavedFilterFinder.FindByMode(ctx, models.FilterModeScenes)
		if err != nil {
			return err
		}

		for _, f := range filters {
			if _, err := me.savedFilterQuery(f); err != nil {
				logger.Warnf("[DLNA] saved filter %q can't be shown: %v", f.Name, err)
				continue
			}
			objs = append(objs, makeStorageFolder(savedFiltersID+"/"+strconv.Itoa(f.ID), f.Name, savedFiltersID))
		}
		return nil
	}); err != nil {
		logger.Errorf("[DLNA] error getting saved filters: %v", err)
	}

	return objs
}

func (me *contentDirectoryService) getSavedFilterScenes(paths []string, host string) []interface{} {
	id, err := strconv.Atoi(paths[0])
	if err != nil {
		return nil
	}

	var q *sceneQuery
	if err := me.withReadTxn(func(ctx context.Context) error {
		f, err := me.repository.SavedFilterFinder.Find(ctx, id)
		if err != nil {
			return err
		}
		if f == nil || f.Mode != models.FilterModeScenes {
			return fmt.Errorf("saved filter %d for scenes not found", id)
		}

		q, err = me.savedFilterQuery(f)
		if err != nil {
			return err
		}
		// the filter is this account's, so its scenes are only for it as well
		q.userID, _ = models.UserIDFromContext(ctx)
		return nil
	}); err != nil {
		logger.Errorf("[DLNA] error getting saved filter: %v", err)
		return nil
	}

	parentID := savedFiltersID + "/" + strings.Join(paths, "/")
	if page := getPageFromID(paths); page != nil {
		return me.getQueryPageVideos(*q, parentID, *page, host)
	}
	return me.getQueryVideos(*q, parentID, host)
}
