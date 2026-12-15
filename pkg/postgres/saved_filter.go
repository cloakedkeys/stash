package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"

	"github.com/stashapp/stash/pkg/database"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
)

const (
	savedFilterTable       = "saved_filters"
	savedFilterDefaultName = ""
)

type savedFilterRow struct {
	ID           int               `db:"id" goqu:"skipinsert"`
	UserID       int               `db:"user_id"`
	Mode         models.FilterMode `db:"mode"`
	Name         string            `db:"name"`
	FindFilter   string            `db:"find_filter"`
	ObjectFilter string            `db:"object_filter"`
	UIOptions    string            `db:"ui_options"`
}

func encodeJSONOrEmpty(v interface{}) string {
	if v == nil {
		return ""
	}

	encoded, err := json.Marshal(v)
	if err != nil {
		logger.Errorf("error encoding json %v: %v", v, err)
	}

	return string(encoded)
}

func decodeJSON(s string, v interface{}) {
	if s == "" {
		return
	}

	if err := json.Unmarshal([]byte(s), v); err != nil {
		logger.Errorf("error decoding json %q: %v", s, err)
	}
}

func (r *savedFilterRow) fromSavedFilter(o models.SavedFilter) {
	r.ID = o.ID
	r.Mode = o.Mode
	r.Name = o.Name

	// encode the filters as json
	r.FindFilter = encodeJSONOrEmpty(o.FindFilter)
	r.ObjectFilter = encodeJSONOrEmpty(o.ObjectFilter)
	r.UIOptions = encodeJSONOrEmpty(o.UIOptions)
}

func (r *savedFilterRow) resolve() *models.SavedFilter {
	ret := &models.SavedFilter{
		ID:   r.ID,
		Mode: r.Mode,
		Name: r.Name,
	}

	// decode the filters from json
	if r.FindFilter != "" {
		ret.FindFilter = &models.FindFilterType{}
		decodeJSON(r.FindFilter, &ret.FindFilter)
	}
	if r.ObjectFilter != "" {
		var err error
		ret.ObjectFilter, err = database.DecodeSavedFilterMap(r.ObjectFilter)
		if err != nil {
			logger.Errorf("error decoding saved filter ObjectFilter: %v", err)
		}
	}
	if r.UIOptions != "" {
		var err error
		ret.UIOptions, err = database.DecodeSavedFilterMap(r.UIOptions)
		if err != nil {
			logger.Errorf("error decoding saved filter UIOptions: %v", err)
		}
	}

	return ret
}

type SavedFilterStore struct {
	repository
	tableMgr *table
}

func NewSavedFilterStore() *SavedFilterStore {
	return &SavedFilterStore{
		repository: repository{
			tableName: savedFilterTable,
			idColumn:  idColumn,
		},
		tableMgr: savedFilterTableMgr,
	}
}

func (qb *SavedFilterStore) table() exp.IdentifierExpression {
	return qb.tableMgr.table
}

// selectDataset returns a dataset selecting the saved filters of the current user.
// Saved filters are private to the user that created them.
func (qb *SavedFilterStore) selectDataset(ctx context.Context) *goqu.SelectDataset {
	table := qb.table()
	return dialect.From(table).Select(table.All()).Where(table.Col(userIDColumn).Eq(currentUserID(ctx)))
}

// checkOwned returns an error if the saved filter does not exist or is not owned by the current user.
func (qb *SavedFilterStore) checkOwned(ctx context.Context, id int) error {
	if _, err := qb.find(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("saved filter with id %d not found", id)
		}
		return err
	}

	return nil
}

func (qb *SavedFilterStore) Create(ctx context.Context, newObject *models.SavedFilter) error {
	userID, ok := models.UserIDFromContext(ctx)
	if !ok {
		return fmt.Errorf("creating saved filter: %w", errNoCurrentUser)
	}

	var r savedFilterRow
	r.fromSavedFilter(*newObject)
	r.UserID = userID

	id, err := qb.tableMgr.insertID(ctx, r)
	if err != nil {
		return err
	}

	updated, err := qb.Find(ctx, id)
	if err != nil {
		return fmt.Errorf("finding after create: %w", err)
	}

	*newObject = *updated

	return nil
}

func (qb *SavedFilterStore) Update(ctx context.Context, updatedObject *models.SavedFilter) error {
	if err := qb.checkOwned(ctx, updatedObject.ID); err != nil {
		return err
	}

	var r savedFilterRow
	r.fromSavedFilter(*updatedObject)
	r.UserID = currentUserID(ctx)

	if err := qb.tableMgr.updateByID(ctx, updatedObject.ID, r); err != nil {
		return err
	}

	return nil
}

func (qb *SavedFilterStore) Destroy(ctx context.Context, id int) error {
	if err := qb.checkOwned(ctx, id); err != nil {
		return err
	}

	return qb.destroyExisting(ctx, []int{id})
}

// returns nil, nil if not found
func (qb *SavedFilterStore) Find(ctx context.Context, id int) (*models.SavedFilter, error) {
	ret, err := qb.find(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return ret, err
}

func (qb *SavedFilterStore) FindMany(ctx context.Context, ids []int, ignoreNotFound bool) ([]*models.SavedFilter, error) {
	ret := make([]*models.SavedFilter, len(ids))
	positions := sliceutil.KeyPositions(ids)

	if len(ids) == 0 {
		return ret, nil
	}

	table := qb.table()
	q := qb.selectDataset(ctx).Prepared(true).Where(table.Col(idColumn).In(ids))
	unsorted, err := qb.getMany(ctx, q)
	if err != nil {
		return nil, err
	}

	sliceutil.PlaceByKey(ret, positions, unsorted, func(s *models.SavedFilter) int { return s.ID })

	if !ignoreNotFound {
		for i := range ret {
			if ret[i] == nil {
				return nil, fmt.Errorf("filter with id %d not found", ids[i])
			}
		}
	}

	return ret, nil
}

// returns nil, sql.ErrNoRows if not found
func (qb *SavedFilterStore) find(ctx context.Context, id int) (*models.SavedFilter, error) {
	if idOutOfRange(id) {
		return nil, sql.ErrNoRows
	}

	q := qb.selectDataset(ctx).Prepared(true).Where(qb.tableMgr.byID(id))

	ret, err := qb.get(ctx, q)
	if err != nil {
		return nil, err
	}

	return ret, nil
}

func (qb *SavedFilterStore) get(ctx context.Context, q *goqu.SelectDataset) (*models.SavedFilter, error) {
	ret, err := qb.getMany(ctx, q)
	if err != nil {
		return nil, err
	}

	if len(ret) == 0 {
		return nil, sql.ErrNoRows
	}

	return ret[0], nil
}

func (qb *SavedFilterStore) getMany(ctx context.Context, q *goqu.SelectDataset) ([]*models.SavedFilter, error) {
	const single = false
	var ret []*models.SavedFilter
	if err := queryFunc(ctx, q, single, func(r *sqlx.Rows) error {
		var f savedFilterRow
		if err := r.StructScan(&f); err != nil {
			return err
		}

		s := f.resolve()

		ret = append(ret, s)
		return nil
	}); err != nil {
		return nil, err
	}

	return ret, nil
}

func (qb *SavedFilterStore) FindByMode(ctx context.Context, mode models.FilterMode) ([]*models.SavedFilter, error) {
	// SELECT * FROM %s WHERE mode = ? AND name != ? ORDER BY name ASC
	table := qb.table()

	// TODO - querying on groups needs to include movies
	// remove this when we migrate to remove the movies filter mode in the database
	var whereClause exp.Expression

	if mode == models.FilterModeGroups || mode == models.FilterModeMovies {
		whereClause = goqu.Or(
			table.Col("mode").Eq(models.FilterModeGroups),
			table.Col("mode").Eq(models.FilterModeMovies),
		)
	} else {
		whereClause = table.Col("mode").Eq(mode)
	}

	sq := qb.selectDataset(ctx).Prepared(true).Where(whereClause).Order(savedFilterByteOrder(table.Col("name")).Asc())
	ret, err := qb.getMany(ctx, sq)

	if err != nil {
		return nil, err
	}

	return ret, nil
}

// savedFilterByteOrder sorts col by its bytes, as SQLite's BINARY collation
// does, rather than by the database's language collation. So SCENES comes
// before SCENE_MARKERS, capitals before lower case, and _ and accented letters
// are not skipped or folded, as on SQLite.
func savedFilterByteOrder(col exp.IdentifierExpression) exp.LiteralExpression {
	return goqu.L(`? COLLATE "C"`, col)
}

// All returns the current user's saved filters ordered by mode and then name,
// on both databases.
func (qb *SavedFilterStore) All(ctx context.Context) ([]*models.SavedFilter, error) {
	table := qb.table()
	return qb.getMany(ctx, qb.selectDataset(ctx).Order(savedFilterByteOrder(table.Col("mode")).Asc(), savedFilterByteOrder(table.Col("name")).Asc()))
}
