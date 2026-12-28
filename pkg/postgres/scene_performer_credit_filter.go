package postgres

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
)

// performerCreditCriterionHandler matches scenes where a single performer's
// credit meets every part of the criterion, so "this performer, blonde" isn't
// matched by another performer being the blonde one.
func (qb *sceneFilterHandler) performerCreditCriterionHandler(c *models.PerformerCreditCriterionInput) criterionHandlerFunc {
	return func(ctx context.Context, f *filterBuilder) {
		if c == nil {
			return
		}

		performerIDs, err := stringslice.StringSliceToIntSlice(c.PerformerIds)
		if err != nil {
			f.setError(fmt.Errorf("converting performer_credit performer ids: %w", err))
			return
		}
		tagIDs, err := stringslice.StringSliceToIntSlice(c.TagIds)
		if err != nil {
			f.setError(fmt.Errorf("converting performer_credit tag ids: %w", err))
			return
		}
		// ids out of range match nothing, and can't be sent
		performerIDs = idsInRange(performerIDs)
		if len(tagIDs) != len(idsInRange(tagIDs)) {
			f.addWhere("1 = 0")
			return
		}
		if len(performerIDs) == 0 {
			f.addWhere("1 = 0")
			return
		}

		sub := &filterBuilder{}
		args := make([]interface{}, len(performerIDs))
		for i, id := range performerIDs {
			args[i] = id
		}
		sub.addWhere("ps.performer_id IN "+getInBinding(len(performerIDs)), args...)

		includeSceneTags := c.IncludeSceneTags != nil && *c.IncludeSceneTags
		for _, tagID := range tagIDs {
			clause := "EXISTS (SELECT 1 FROM performers_scenes_tags pst WHERE pst.scene_id = ps.scene_id AND pst.performer_id = ps.performer_id AND pst.tag_id = ?)"
			args := []interface{}{tagID}
			if includeSceneTags {
				clause = "(" + clause + " OR EXISTS (SELECT 1 FROM scenes_tags st WHERE st.scene_id = ps.scene_id AND st.tag_id = ?))"
				args = append(args, tagID)
			}
			sub.addWhere(clause, args...)
		}

		stringCriterionHandler(c.Role, "ps.role")(ctx, sub)
		stringCriterionHandler(c.CreditedAs, "ps.credited_as")(ctx, sub)

		if c.Main != nil {
			if *c.Main {
				sub.addWhere("ps.main = ?", true)
			} else {
				// not a main role: false, or not said
				sub.addWhere("(ps.main IS NULL OR ps.main = ?)", false)
			}
		}

		if err := sub.getError(); err != nil {
			f.setError(err)
			return
		}

		where, whereArgs := sub.andClauses(sub.whereClauses)
		f.addWhere("scenes.id IN (SELECT ps.scene_id FROM performers_scenes ps WHERE "+where+")", whereArgs...)
	}
}
