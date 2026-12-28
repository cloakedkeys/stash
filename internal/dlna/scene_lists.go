package dlna

import (
	"context"
	"strings"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/txn"
)

// withReadTxn runs fn in a transaction which reads the ratings and plays of the
// user that DLNA activity is recorded for. DLNA clients don't log in, so with
// several users there isn't one, and no scene has a rating or a play.
func (me *contentDirectoryService) withReadTxn(fn txn.TxnFunc) error {
	return me.repository.WithReadTxn(context.TODO(), func(ctx context.Context) error {
		if me.activityTracker != nil && me.activityTracker.userResolver != nil {
			userID, ok, err := me.activityTracker.userResolver.DLNAActivityUserID(ctx)
			if err != nil {
				return err
			}
			if ok {
				ctx = models.WithUserID(ctx, userID)
			}
		}

		return fn(ctx)
	})
}

// lacksUser returns true if the filter is about what the user has played, but
// it isn't known who that is. Every scene would be unplayed. A player can still
// ask for such a folder if it isn't in the list anymore.
func lacksUser(ctx context.Context, filter *models.SceneFilterType) bool {
	_, ok := models.UserIDFromContext(ctx)
	return filter.PlayCount != nil && !ok
}

// otherUser returns true if the list is an account's own, such as a saved
// filter, but the scenes would be found for another account or none, such as
// when a password was set in the meantime.
func (q sceneQuery) otherUser(ctx context.Context) bool {
	if q.userID == 0 {
		return false
	}
	id, ok := models.UserIDFromContext(ctx)
	return !ok || id != q.userID
}

func (me *contentDirectoryService) hasUser() bool {
	ret := false
	if me.activityTracker == nil || me.activityTracker.userResolver == nil {
		return false
	}

	if err := me.withReadTxn(func(ctx context.Context) error {
		_, ret = models.UserIDFromContext(ctx)
		return nil
	}); err != nil {
		return false
	}

	return ret
}

// sceneQuery is what the scenes of a folder are.
type sceneQuery struct {
	filter *models.SceneFilterType
	// the account whose list this is, if it's one's own
	userID int
	sort   string
	// direction depends on sort if it's empty
	direction models.SortDirectionEnum
	search    string
}

func (q sceneQuery) findFilter(page, perPage int) *models.FindFilterType {
	direction := q.direction
	if direction == "" {
		direction = models.SortDirectionEnumDesc
		if q.sort == "title" {
			direction = models.SortDirectionEnumAsc
		}
	}

	ret := &models.FindFilterType{
		Page:      &page,
		PerPage:   &perPage,
		Sort:      &q.sort,
		Direction: &direction,
	}
	if q.search != "" {
		ret.Q = &q.search
	}
	return ret
}

// sceneList is a folder of scenes with its own sorting.
type sceneList struct {
	id     string
	title  string
	filter *models.SceneFilterType
	sort   string
	// latest lists only have the first page, so that a new scene is a single
	// click away
	latest bool
	// needsUser is true if the list is about what the user has played
	needsUser bool
}

func playCountCriterion(modifier models.CriterionModifier) *models.SceneFilterType {
	return &models.SceneFilterType{
		PlayCount: &models.IntCriterionInput{Modifier: modifier, Value: 0},
	}
}

var sceneLists = []sceneList{
	{id: "recently-added", title: "recently added", filter: &models.SceneFilterType{}, sort: "created_at", latest: true},
	{id: "recently-viewed", title: "recently viewed", filter: playCountCriterion(models.CriterionModifierGreaterThan), sort: "last_played_at", latest: true, needsUser: true},
	{id: "unplayed", title: "unplayed", filter: playCountCriterion(models.CriterionModifierEquals), sort: "created_at", needsUser: true},
}

func getSceneList(id string) (sceneList, bool) {
	for _, l := range sceneLists {
		if l.id == id {
			return l, true
		}
	}

	return sceneList{}, false
}

func (me *contentDirectoryService) getSceneListScenes(l sceneList, paths []string, host string) []interface{} {
	q := sceneQuery{filter: l.filter, sort: l.sort}
	page := getPageFromID(paths)
	if len(paths) > 1 && (page == nil || l.latest) {
		return nil
	}

	if l.latest {
		return me.getQueryPageVideos(q, l.id, 1, host)
	}
	if page != nil {
		return me.getQueryPageVideos(q, strings.Join(paths, "/"), *page, host)
	}
	return me.getQueryVideos(q, l.id, host)
}

// ratingFolderCriterion returns the ratings which belong in the folder of a
// number of stars: from this number to just below the next one. Less than one
// star is in the folder of one star, so that every rated scene is in a folder.
func ratingFolderCriterion(stars int) *models.IntCriterionInput {
	from := models.Rating5To100(stars)
	to := models.Rating5To100(stars+1) - 1

	if stars <= 1 {
		from = 1
	}
	if stars >= 5 {
		to = models.Rating5To100(5)
	}

	return &models.IntCriterionInput{
		Modifier: models.CriterionModifierBetween,
		Value:    from,
		Value2:   &to,
	}
}
