package sqlite

import (
	"context"
	"fmt"

	"github.com/doug-martin/goqu/v9"
)

// MergeUserData gives the destination every user's rating and favorite of the
// source images, and their O-counts if includeOCounter is true. A rating of the
// destination stays, or else the first source with one is used.
func (qb *ImageStore) MergeUserData(ctx context.Context, destinationID int, sourceIDs []int, includeOCounter bool) error {
	table := imageUserData.goquTable()

	for _, sourceID := range sourceIDs {
		var oCounter interface{} = goqu.V(0)
		if includeOCounter {
			oCounter = table.Col("o_counter")
		}

		q := dialect.Insert(table).Cols(imageIDColumn, userIDColumn, "rating", "favorite", "o_counter").FromQuery(
			dialect.From(table).Select(
				goqu.V(destinationID),
				table.Col(userIDColumn),
				table.Col("rating"),
				table.Col("favorite"),
				oCounter,
			).Where(table.Col(imageIDColumn).Eq(sourceID)),
		).OnConflict(goqu.DoUpdate(imageIDColumn+", "+userIDColumn, goqu.Record{
			"rating":    goqu.L("COALESCE(rating, excluded.rating)"),
			"favorite":  goqu.L("favorite OR excluded.favorite"),
			"o_counter": goqu.L("o_counter + excluded.o_counter"),
		}))

		if _, err := exec(ctx, q); err != nil {
			return fmt.Errorf("merging %s: %w", imagesUserDataTable, err)
		}
	}

	return nil
}

// LockForMerge does nothing: SQLite has one writer at a time.
func (qb *ImageStore) LockForMerge(ctx context.Context, ids []int) error {
	return nil
}
