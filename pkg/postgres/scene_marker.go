package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"
	"gopkg.in/guregu/null.v4"

	"github.com/stashapp/stash/pkg/librarylimit"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
)

const (
	sceneMarkerTable      = "scene_markers"
	sceneMarkersTagsTable = "scene_markers_tags"
	// sceneMarkersPerformersTable holds the marker's own performers, apart
	// from the performers of its scene
	sceneMarkersPerformersTable = "scene_markers_performers"
	// sceneMarkersUserDataTable holds each user's rating and O-count of a marker
	sceneMarkersUserDataTable = "scene_markers_user_data"
	sceneMarkerIDColumn       = "scene_marker_id"
)

const countSceneMarkersForTagQuery = `
SELECT scene_markers.id FROM scene_markers
LEFT JOIN scene_markers_tags as tags_join on tags_join.scene_marker_id = scene_markers.id
WHERE tags_join.tag_id = ? OR scene_markers.primary_tag_id = ?
GROUP BY scene_markers.id
`

var sceneMarkerUserData = userDataTable{
	table:       sceneMarkersUserDataTable,
	idColumn:    sceneMarkerIDColumn,
	objectTable: sceneMarkerTable,
}

// sceneMarkerUserDataRow is a row of a user's data for a marker.
type sceneMarkerUserDataRow struct {
	SceneMarkerID int `db:"scene_marker_id"`
	UserID        int `db:"user_id"`
	// expressed as 1-100
	Rating   null.Int `db:"rating"`
	OCounter int      `db:"o_counter"`
}

func (r sceneMarkerUserDataRow) apply(m *models.SceneMarker) {
	m.Rating = nullIntPtr(r.Rating)
	m.OCounter = r.OCounter
}

type sceneMarkerRow struct {
	ID           int        `db:"id" goqu:"skipinsert"`
	Title        string     `db:"title"` // TODO: make db schema (and gql schema) nullable
	Seconds      float64    `db:"seconds"`
	PrimaryTagID int        `db:"primary_tag_id"`
	SceneID      int        `db:"scene_id"`
	CreatedAt    Timestamp  `db:"created_at"`
	UpdatedAt    Timestamp  `db:"updated_at"`
	EndSeconds   null.Float `db:"end_seconds"`
}

func (r *sceneMarkerRow) fromSceneMarker(o models.SceneMarker) {
	r.ID = o.ID
	r.Title = o.Title
	r.Seconds = o.Seconds
	if o.EndSeconds != nil {
		r.EndSeconds = null.FloatFrom(*o.EndSeconds)
	}
	r.PrimaryTagID = o.PrimaryTagID
	r.SceneID = o.SceneID
	r.CreatedAt = Timestamp{Timestamp: o.CreatedAt}
	r.UpdatedAt = Timestamp{Timestamp: o.UpdatedAt}
}

func (r *sceneMarkerRow) resolve() *models.SceneMarker {
	ret := &models.SceneMarker{
		ID:           r.ID,
		Title:        r.Title,
		Seconds:      r.Seconds,
		EndSeconds:   r.EndSeconds.Ptr(),
		PrimaryTagID: r.PrimaryTagID,
		SceneID:      r.SceneID,
		CreatedAt:    r.CreatedAt.Timestamp,
		UpdatedAt:    r.UpdatedAt.Timestamp,
	}

	return ret
}

type sceneMarkerRowRecord struct {
	updateRecord
}

func (r *sceneMarkerRowRecord) fromPartial(o models.SceneMarkerPartial) {
	// TODO: replace with setNullString after schema is made nullable
	// r.setNullString("title", o.Title)
	// saves a null input as the empty string
	if o.Title.Set {
		r.set("title", o.Title.Value)
	}
	r.setFloat64("seconds", o.Seconds)
	r.setNullFloat64("end_seconds", o.EndSeconds)
	r.setInt("primary_tag_id", o.PrimaryTagID)
	r.setInt("scene_id", o.SceneID)
	r.setTimestamp("created_at", o.CreatedAt)
	r.setTimestamp("updated_at", o.UpdatedAt)
}

type sceneMarkerRepositoryType struct {
	repository

	scenes repository
	tags   joinRepository
}

var (
	sceneMarkerRepository = sceneMarkerRepositoryType{
		repository: repository{
			tableName: sceneMarkerTable,
			idColumn:  idColumn,
		},
		scenes: repository{
			tableName: sceneTable,
			idColumn:  idColumn,
		},
		tags: joinRepository{
			repository: repository{
				tableName: sceneMarkersTagsTable,
				idColumn:  sceneMarkerIDColumn,
			},
			fkColumn: tagIDColumn,
		},
	}
)

type SceneMarkerStore struct {
	oCounterManager
}

func NewSceneMarkerStore() *SceneMarkerStore {
	return &SceneMarkerStore{
		oCounterManager: oCounterManager{tableMgr: sceneMarkerTableMgr, userData: sceneMarkerUserData},
	}
}

func (qb *SceneMarkerStore) table() exp.IdentifierExpression {
	return sceneMarkerTableMgr.table
}

func (qb *SceneMarkerStore) selectDataset() *goqu.SelectDataset {
	return dialect.From(qb.table()).Select(qb.table().All())
}

func (qb *SceneMarkerStore) Create(ctx context.Context, newObject *models.SceneMarker) error {
	var r sceneMarkerRow
	r.fromSceneMarker(*newObject)

	id, err := sceneMarkerTableMgr.insertID(ctx, r)
	if err != nil {
		return err
	}

	if newObject.PerformerIDs.Loaded() {
		if err := sceneMarkersPerformersTableMgr.insertJoins(ctx, id, newObject.PerformerIDs.List()); err != nil {
			return err
		}
	}

	if newObject.Rating != nil {
		if err := sceneMarkerUserData.upsert(ctx, id, goqu.Record{"rating": *newObject.Rating}); err != nil {
			return err
		}
	}

	updated, err := qb.find(ctx, id)
	if err != nil {
		return fmt.Errorf("finding after create: %w", err)
	}

	*newObject = *updated

	return nil
}

func (qb *SceneMarkerStore) UpdatePartial(ctx context.Context, id int, partial models.SceneMarkerPartial) (*models.SceneMarker, error) {
	r := sceneMarkerRowRecord{
		updateRecord{
			Record: make(exp.Record),
		},
	}

	r.fromPartial(partial)

	if len(r.Record) > 0 {
		if err := sceneMarkerTableMgr.updateByID(ctx, id, r.Record); err != nil {
			return nil, err
		}
	}

	if partial.TagIDs != nil {
		if err := sceneMarkersTagsTableMgr.modifyJoins(ctx, id, partial.TagIDs.IDs, partial.TagIDs.Mode); err != nil {
			return nil, fmt.Errorf("modifying scene marker tags: %w", err)
		}
	}

	if partial.PerformerIDs != nil {
		if err := sceneMarkersPerformersTableMgr.modifyJoins(ctx, id, partial.PerformerIDs.IDs, partial.PerformerIDs.Mode); err != nil {
			return nil, fmt.Errorf("modifying scene marker performers: %w", err)
		}
	}

	// the current user's own
	userData := updateRecord{Record: make(exp.Record)}
	userData.setNullInt("rating", partial.Rating)
	userData.setInt("o_counter", partial.OCounter)
	if err := sceneMarkerUserData.upsert(ctx, id, goqu.Record(userData.Record)); err != nil {
		return nil, err
	}

	return qb.find(ctx, id)
}

func (qb *SceneMarkerStore) Update(ctx context.Context, updatedObject *models.SceneMarker) error {
	var r sceneMarkerRow
	r.fromSceneMarker(*updatedObject)

	if err := sceneMarkerTableMgr.updateByID(ctx, updatedObject.ID, r); err != nil {
		return err
	}

	if updatedObject.PerformerIDs.Loaded() {
		if err := sceneMarkersPerformersTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.PerformerIDs.List()); err != nil {
			return err
		}
	}

	return nil
}

func (qb *SceneMarkerStore) Destroy(ctx context.Context, id int) error {
	return sceneMarkerRepository.destroyExisting(ctx, []int{id})
}

// returns nil, nil if not found
func (qb *SceneMarkerStore) Find(ctx context.Context, id int) (*models.SceneMarker, error) {
	ret, err := qb.find(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return ret, err
}

func (qb *SceneMarkerStore) FindMany(ctx context.Context, ids []int) ([]*models.SceneMarker, error) {
	ids, limitErr := visibleIDs(ctx, librarylimit.SceneMarkers, ids)
	if limitErr != nil {
		return nil, limitErr
	}

	ret := make([]*models.SceneMarker, len(ids))
	positions := sliceutil.KeyPositions(ids)

	if len(ids) == 0 {
		return ret, nil
	}

	table := qb.table()
	q := qb.selectDataset().Prepared(true).Where(table.Col(idColumn).In(ids))
	unsorted, err := qb.getMany(ctx, q)
	if err != nil {
		return nil, err
	}

	sliceutil.PlaceByKey(ret, positions, unsorted, func(s *models.SceneMarker) int { return s.ID })

	for i := range ret {
		if ret[i] == nil {
			return nil, fmt.Errorf("scene marker with id %d not found", ids[i])
		}
	}

	return ret, nil
}

// returns nil, sql.ErrNoRows if not found
func (qb *SceneMarkerStore) find(ctx context.Context, id int) (*models.SceneMarker, error) {
	if idOutOfRange(id) {
		return nil, sql.ErrNoRows
	}

	q := qb.selectDataset().Prepared(true).Where(sceneMarkerTableMgr.byID(id))

	ret, err := qb.get(ctx, q)
	if err != nil {
		return nil, err
	}

	return ret, nil
}

// returns nil, sql.ErrNoRows if not found
func (qb *SceneMarkerStore) get(ctx context.Context, q *goqu.SelectDataset) (*models.SceneMarker, error) {
	ret, err := qb.getMany(ctx, q)
	if err != nil {
		return nil, err
	}

	if len(ret) == 0 {
		return nil, sql.ErrNoRows
	}

	return ret[0], nil
}

func (qb *SceneMarkerStore) getMany(ctx context.Context, q *goqu.SelectDataset) ([]*models.SceneMarker, error) {
	q = librarylimit.Apply(ctx, q, librarylimit.SceneMarkers)

	const single = false
	var ret []*models.SceneMarker
	if err := queryFunc(ctx, q, single, func(r *sqlx.Rows) error {
		var f sceneMarkerRow
		if err := r.StructScan(&f); err != nil {
			return err
		}

		s := f.resolve()

		ret = append(ret, s)
		return nil
	}); err != nil {
		return nil, err
	}

	if err := qb.loadUserData(ctx, ret); err != nil {
		return nil, err
	}

	return ret, nil
}

// loadUserData sets the current user's data on the provided markers.
func (qb *SceneMarkerStore) loadUserData(ctx context.Context, markers []*models.SceneMarker) error {
	if _, ok := models.UserIDFromContext(ctx); !ok || len(markers) == 0 {
		return nil
	}

	byID := make(map[int]*models.SceneMarker, len(markers))
	ids := make([]int, len(markers))
	for i, m := range markers {
		byID[m.ID] = m
		ids[i] = m.ID
	}

	return batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := sceneMarkerUserData.selectForUser(ctx, batch)
		const single = false
		return queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var r sceneMarkerUserDataRow
			if err := rows.StructScan(&r); err != nil {
				return err
			}

			if m := byID[r.SceneMarkerID]; m != nil {
				r.apply(m)
			}
			return nil
		})
	})
}

func (qb *SceneMarkerStore) FindBySceneID(ctx context.Context, sceneID int) ([]*models.SceneMarker, error) {
	query := `
		SELECT scene_markers.* FROM scene_markers
		WHERE scene_markers.scene_id = ?
		GROUP BY scene_markers.id
		ORDER BY scene_markers.seconds ASC
	`
	args := []interface{}{sceneID}
	return qb.querySceneMarkers(ctx, query, args)
}

func (qb *SceneMarkerStore) CountByTagID(ctx context.Context, tagID int) (int, error) {
	args := []interface{}{tagID, tagID}
	return sceneMarkerRepository.runCountQuery(ctx, sceneMarkerRepository.buildCountQuery(countSceneMarkersForTagQuery), args)
}

func (qb *SceneMarkerStore) GetMarkerStrings(ctx context.Context, q *string, sort *string) ([]*models.MarkerStringsResultType, error) {
	query := "SELECT count(*) as `count`, scene_markers.id as id, scene_markers.title as title FROM scene_markers"
	if q != nil {
		query += " WHERE title ILIKE '%" + *q + "%'"
	}
	query += " GROUP BY title"
	if sort != nil && *sort == "count" {
		query += " ORDER BY `count` DESC"
	} else {
		query += " ORDER BY title ASC"
	}
	var args []interface{}
	return qb.queryMarkerStringsResultType(ctx, query, args)
}

func (qb *SceneMarkerStore) Wall(ctx context.Context, q *string) ([]*models.SceneMarker, error) {
	s := ""
	if q != nil {
		s = *q
	}

	table := qb.table()
	qq := qb.selectDataset().Prepared(true).Where(goqu.L("? ILIKE ? ESCAPE '\\'", table.Col("title"), like(s))).Order(goqu.L("RANDOM()").Asc()).Limit(80)
	return qb.getMany(ctx, qq)
}

func (qb *SceneMarkerStore) makeQuery(ctx context.Context, sceneMarkerFilter *models.SceneMarkerFilterType, findFilter *models.FindFilterType) (*queryBuilder, error) {
	if sceneMarkerFilter == nil {
		sceneMarkerFilter = &models.SceneMarkerFilterType{}
	}
	if findFilter == nil {
		findFilter = &models.FindFilterType{}
	}

	query := sceneMarkerRepository.newQuery()
	if where, ok := librarylimit.Where(ctx, librarylimit.SceneMarkers); ok {
		query.addWhere(where)
	}
	distinctIDs(&query, sceneMarkerTable)

	if q := findFilter.Q; q != nil && *q != "" {
		query.join(sceneTable, "", "scenes.id = scene_markers.scene_id")
		query.join(tagTable, "", "scene_markers.primary_tag_id = tags.id")
		searchColumns := []string{"scene_markers.title", "scenes.title", "tags.name"}
		query.parseQueryString(searchColumns, *q)
	}

	filter := filterBuilderFromHandler(ctx, &sceneMarkerFilterHandler{
		sceneMarkerFilter: sceneMarkerFilter,
	})

	if err := query.addFilter(filter); err != nil {
		return nil, err
	}

	if err := qb.setSceneMarkerSort(ctx, &query, findFilter); err != nil {
		return nil, err
	}
	query.pagination = getPagination(findFilter)

	return &query, nil
}

func (qb *SceneMarkerStore) Query(ctx context.Context, sceneMarkerFilter *models.SceneMarkerFilterType, findFilter *models.FindFilterType) ([]*models.SceneMarker, int, error) {
	query, err := qb.makeQuery(ctx, sceneMarkerFilter, findFilter)
	if err != nil {
		return nil, 0, err
	}

	idsResult, countResult, err := query.executeFind(ctx)
	if err != nil {
		return nil, 0, err
	}

	sceneMarkers, err := qb.FindMany(ctx, idsResult)
	if err != nil {
		return nil, 0, err
	}

	return sceneMarkers, countResult, nil
}

func (qb *SceneMarkerStore) QueryCount(ctx context.Context, sceneMarkerFilter *models.SceneMarkerFilterType, findFilter *models.FindFilterType) (int, error) {
	query, err := qb.makeQuery(ctx, sceneMarkerFilter, findFilter)
	if err != nil {
		return 0, err
	}

	return query.executeCount(ctx)
}

var sceneMarkerSortOptions = sortOptions{
	"created_at",
	"id",
	"title",
	"random",
	"scene_id",
	"scenes_updated_at",
	"seconds",
	"updated_at",
	"duration",
	"rating",
	"o_counter",
}

func (qb *SceneMarkerStore) setSceneMarkerSort(ctx context.Context, query *queryBuilder, findFilter *models.FindFilterType) error {
	sorts, err := findFilter.GetSortsOr("title")
	if err != nil || len(sorts) == 0 {
		return err
	}

	sort, err := orderBy(sorts, sceneMarkerSortOptions, func(sort, direction string) (string, error) {
		return qb.sceneMarkerSortKey(ctx, query, sort, direction), nil
	})
	if err != nil {
		return err
	}
	query.sort += sort

	query.sort += ", scene_markers.scene_id ASC, scene_markers.seconds ASC"

	return nil
}

// sceneMarkerSortKey returns the ORDER BY clause of one marker sort, and adds what it
// needs to the query. The sort must be one of sceneMarkerSortOptions.
func (qb *SceneMarkerStore) sceneMarkerSortKey(ctx context.Context, query *queryBuilder, sort, direction string) string {
	switch sort {
	case "scenes_updated_at":
		sort = "updated_at"
		query.joinSort(sceneTable, "", "scenes.id = scene_markers.scene_id")
		add, agg := getSort(sort, direction, sceneTable)
		query.addGroupBy(agg...)
		return add
	case "rating":
		sceneMarkerUserData.joinSort(ctx, query)
		add, agg := getSort(sort, direction, sceneMarkersUserDataTable)
		query.addGroupBy(agg...)
		return add
	case "o_counter":
		sceneMarkerUserData.joinSort(ctx, query)
		query.addGroupBy(sceneMarkerUserData.column(sort))
		return " ORDER BY " + sceneMarkerUserData.columnOrDefault(sort, "0") + " " + getSortDirection(direction)
	case "title":
		query.joinSort(tagTable, "", "scene_markers.primary_tag_id = tags.id")
		query.addGroupBy("scene_markers.title", "tags.name")
		return " ORDER BY COALESCE(NULLIF(scene_markers.title,''), tags.name) COLLATE \"natural_ci\" " + direction
	case "duration":
		sort = "(scene_markers.end_seconds - scene_markers.seconds)"
		add, _ := getSort(sort, direction, sceneMarkerTable)
		query.addGroupBy("scene_markers.end_seconds", "scene_markers.seconds")
		return add
	default:
		add, agg := getSort(sort, direction, sceneMarkerTable)
		query.addGroupBy(agg...)
		return add
	}
}

func (qb *SceneMarkerStore) querySceneMarkers(ctx context.Context, query string, args []interface{}) ([]*models.SceneMarker, error) {
	query = librarylimit.WrapQuery(ctx, query, librarylimit.SceneMarkers)

	const single = false
	var ret []*models.SceneMarker
	if err := sceneMarkerRepository.queryFunc(ctx, query, args, single, func(r *sqlx.Rows) error {
		var f sceneMarkerRow
		if err := r.StructScan(&f); err != nil {
			return err
		}

		s := f.resolve()

		ret = append(ret, s)
		return nil
	}); err != nil {
		return nil, err
	}

	if err := qb.loadUserData(ctx, ret); err != nil {
		return nil, err
	}

	return ret, nil
}

func (qb *SceneMarkerStore) queryMarkerStringsResultType(ctx context.Context, query string, args []interface{}) ([]*models.MarkerStringsResultType, error) {
	rows, err := dbWrapper.Queryx(ctx, query, args...)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	defer rows.Close()

	markerStrings := make([]*models.MarkerStringsResultType, 0)
	for rows.Next() {
		markerString := models.MarkerStringsResultType{}
		if err := rows.StructScan(&markerString); err != nil {
			return nil, err
		}
		markerStrings = append(markerStrings, &markerString)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return markerStrings, nil
}

func (qb *SceneMarkerStore) GetTagIDs(ctx context.Context, id int) ([]int, error) {
	return sceneMarkerRepository.tags.getIDs(ctx, id)
}

func (qb *SceneMarkerStore) UpdateTags(ctx context.Context, id int, tagIDs []int) error {
	// Delete the existing joins and then create new ones
	return sceneMarkerRepository.tags.replace(ctx, id, tagIDs)
}

// GetPerformerIDs returns the marker's own performers.
func (qb *SceneMarkerStore) GetPerformerIDs(ctx context.Context, id int) ([]int, error) {
	return sceneMarkersPerformersTableMgr.get(ctx, id)
}

// GetManyPerformerIDs returns the own performers of each of the markers, in the order of ids.
func (qb *SceneMarkerStore) GetManyPerformerIDs(ctx context.Context, ids []int) ([][]int, error) {
	byID := make(map[int][]int, len(ids))
	table := sceneMarkersPerformersJoinTable
	if err := batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := dialect.From(table).Prepared(true).
			Select(table.Col(sceneMarkerIDColumn), table.Col(performerIDColumn)).
			Where(table.Col(sceneMarkerIDColumn).In(batch)).
			Order(table.Col(performerIDColumn).Asc())
		const single = false
		return queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var markerID, performerID int
			if err := rows.Scan(&markerID, &performerID); err != nil {
				return err
			}
			byID[markerID] = append(byID[markerID], performerID)
			return nil
		})
	}); err != nil {
		return nil, err
	}

	ret := make([][]int, len(ids))
	for i, id := range ids {
		ret[i] = byID[id]
	}
	return ret, nil
}

func (qb *SceneMarkerStore) Count(ctx context.Context) (int, error) {
	q := dialect.Select(goqu.COUNT("*")).From(qb.table())
	return count(ctx, q)
}

func (qb *SceneMarkerStore) All(ctx context.Context) ([]*models.SceneMarker, error) {
	return qb.getMany(ctx, qb.selectDataset())
}
