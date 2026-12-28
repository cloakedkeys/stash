package sqlite

import (
	"context"
	"time"

	"github.com/doug-martin/goqu/v9"
	"github.com/jmoiron/sqlx"
)

// SetWatchLater adds the scenes to the current user's watch later list, in the
// given order, or removes them. A scene that's on the list already keeps its
// place.
func (qb *SceneStore) SetWatchLater(ctx context.Context, ids []int, value bool) error {
	t, err := qb.nextWatchLaterTime(ctx)
	if err != nil {
		return err
	}

	for i, id := range ids {
		if err := qb.tableMgr.checkIDExists(ctx, id); err != nil {
			return err
		}

		if !value {
			if err := qb.removeWatchLater(ctx, id); err != nil {
				return err
			}
			continue
		}

		// The time is also the order of the list, so it needs more than seconds.
		t := t.Add(time.Duration(i) * time.Microsecond)
		if err := sceneUserData.upsertWith(ctx, id, goqu.Record{"watch_later_at": t.UTC().Format("2006-01-02T15:04:05.000000Z")}, goqu.Record{
			"watch_later_at": goqu.L("COALESCE(watch_later_at, excluded.watch_later_at)"),
		}); err != nil {
			return err
		}
	}
	return nil
}

// nextWatchLaterTime returns the current time, or one after the last scene of
// the list if that's later: the clock can be too coarse, or be set back.
func (qb *SceneStore) nextWatchLaterTime(ctx context.Context) (time.Time, error) {
	table := sceneUserData.goquTable()
	q := dialect.From(table).Prepared(true).Select("watch_later_at").Where(
		table.Col(userIDColumn).Eq(currentUserID(ctx)),
		table.Col("watch_later_at").IsNotNull(),
	).Order(table.Col("watch_later_at").Desc()).Limit(1)

	ret := time.Now()
	const single = true
	err := queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
		var last NullTimestamp
		if err := rows.Scan(&last); err != nil {
			return err
		}
		if next := last.Timestamp.Add(time.Microsecond); last.Valid && next.After(ret) {
			ret = next
		}
		return nil
	})
	return ret, err
}

func (qb *SceneStore) removeWatchLater(ctx context.Context, id int) error {
	table := sceneUserData.goquTable()
	_, err := exec(ctx, dialect.Update(table).Prepared(true).Set(goqu.Record{"watch_later_at": nil}).Where(
		table.Col(sceneIDColumn).Eq(id),
		table.Col(userIDColumn).Eq(currentUserID(ctx)),
	))
	return err
}
