package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"
	"github.com/stashapp/stash/pkg/librarylimit"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/utils"
	"gopkg.in/guregu/null.v4"
	"gopkg.in/guregu/null.v4/zero"
)

const (
	performerTable         = "performers"
	performerIDColumn      = "performer_id"
	performersAliasesTable = "performer_aliases"
	performerAliasColumn   = "alias"
	performersTagsTable    = "performers_tags"

	performerURLsTable = "performer_urls"
	performerURLColumn = "url"

	performerImageBlobColumn = "image_blob"

	performersUserDataTable = "performers_user_data"
)

var performerUserData = userDataTable{
	table:       performersUserDataTable,
	idColumn:    performerIDColumn,
	objectTable: performerTable,
}

type performerRow struct {
	ID                   int         `db:"id" goqu:"skipinsert"`
	Name                 null.String `db:"name"` // TODO: make schema non-nullable
	Disambigation        zero.String `db:"disambiguation"`
	Gender               zero.String `db:"gender"`
	Birthdate            NullDate    `db:"birthdate"`
	BirthdatePrecision   null.Int    `db:"birthdate_precision"`
	Ethnicity            zero.String `db:"ethnicity"`
	Country              zero.String `db:"country"`
	EyeColor             zero.String `db:"eye_color"`
	Height               null.Int    `db:"height"`
	Measurements         zero.String `db:"measurements"`
	FakeTits             zero.String `db:"fake_tits"`
	PenisLength          null.Float  `db:"penis_length"`
	Circumcised          zero.String `db:"circumcised"`
	CareerStart          NullDate    `db:"career_start"`
	CareerStartPrecision null.Int    `db:"career_start_precision"`
	CareerEnd            NullDate    `db:"career_end"`
	CareerEndPrecision   null.Int    `db:"career_end_precision"`
	Tattoos              zero.String `db:"tattoos"`
	Piercings            zero.String `db:"piercings"`
	CreatedAt            Timestamp   `db:"created_at"`
	UpdatedAt            Timestamp   `db:"updated_at"`
	Details              zero.String `db:"details"`
	DeathDate            NullDate    `db:"death_date"`
	DeathDatePrecision   null.Int    `db:"death_date_precision"`
	HairColor            zero.String `db:"hair_color"`
	Weight               null.Int    `db:"weight"`
	IgnoreAutoTag        bool        `db:"ignore_auto_tag"`
	Organized            bool        `db:"organized"`
	SortName             zero.String `db:"sort_name"`

	// not used in resolution or updates
	ImageBlob zero.String `db:"image_blob"`
}

func (r *performerRow) fromPerformer(o models.Performer) {
	r.ID = o.ID
	r.Name = null.StringFrom(o.Name)
	r.Disambigation = zero.StringFrom(o.Disambiguation)
	if o.Gender != nil && o.Gender.IsValid() {
		r.Gender = zero.StringFrom(o.Gender.String())
	}
	r.Birthdate = NullDateFromDatePtr(o.Birthdate)
	r.BirthdatePrecision = datePrecisionFromDatePtr(o.Birthdate)
	r.Ethnicity = zero.StringFrom(o.Ethnicity)
	r.Country = zero.StringFrom(o.Country)
	r.EyeColor = zero.StringFrom(o.EyeColor)
	r.Height = intFromPtr(o.Height)
	r.Measurements = zero.StringFrom(o.Measurements)
	r.FakeTits = zero.StringFrom(o.FakeTits)
	r.PenisLength = null.FloatFromPtr(o.PenisLength)
	if o.Circumcised != nil && o.Circumcised.IsValid() {
		r.Circumcised = zero.StringFrom(o.Circumcised.String())
	}
	r.CareerStart = NullDateFromDatePtr(o.CareerStart)
	r.CareerStartPrecision = datePrecisionFromDatePtr(o.CareerStart)
	r.CareerEnd = NullDateFromDatePtr(o.CareerEnd)
	r.CareerEndPrecision = datePrecisionFromDatePtr(o.CareerEnd)
	r.Tattoos = zero.StringFrom(o.Tattoos)
	r.Piercings = zero.StringFrom(o.Piercings)
	r.CreatedAt = Timestamp{Timestamp: o.CreatedAt}
	r.UpdatedAt = Timestamp{Timestamp: o.UpdatedAt}
	r.Details = zero.StringFrom(o.Details)
	r.DeathDate = NullDateFromDatePtr(o.DeathDate)
	r.DeathDatePrecision = datePrecisionFromDatePtr(o.DeathDate)
	r.HairColor = zero.StringFrom(o.HairColor)
	r.Weight = intFromPtr(o.Weight)
	r.IgnoreAutoTag = o.IgnoreAutoTag
	r.Organized = o.Organized
	r.SortName = zero.StringFrom(o.SortName)
}

func (r *performerRow) resolve() *models.Performer {
	ret := &models.Performer{
		ID:             r.ID,
		Name:           r.Name.String,
		Disambiguation: r.Disambigation.String,
		Birthdate:      r.Birthdate.DatePtr(r.BirthdatePrecision),
		Ethnicity:      r.Ethnicity.String,
		Country:        r.Country.String,
		EyeColor:       r.EyeColor.String,
		Height:         nullIntPtr(r.Height),
		Measurements:   r.Measurements.String,
		FakeTits:       r.FakeTits.String,
		PenisLength:    nullFloatPtr(r.PenisLength),
		CareerStart:    r.CareerStart.DatePtr(r.CareerStartPrecision),
		CareerEnd:      r.CareerEnd.DatePtr(r.CareerEndPrecision),
		Tattoos:        r.Tattoos.String,
		Piercings:      r.Piercings.String,
		CreatedAt:      r.CreatedAt.Timestamp.UTC(),
		UpdatedAt:      r.UpdatedAt.Timestamp.UTC(),
		Details:        r.Details.String,
		DeathDate:      r.DeathDate.DatePtr(r.DeathDatePrecision),
		HairColor:      r.HairColor.String,
		Weight:         nullIntPtr(r.Weight),
		IgnoreAutoTag:  r.IgnoreAutoTag,
		Organized:      r.Organized,
		SortName:       r.SortName.String,
	}

	if r.Gender.ValueOrZero() != "" {
		v := models.GenderEnum(r.Gender.String)
		ret.Gender = &v
	}

	if r.Circumcised.ValueOrZero() != "" {
		v := models.CircumcisedEnum(r.Circumcised.String)
		ret.Circumcised = &v
	}

	return ret
}

// performerUserDataRow is a row of a user's data for a performer.
type performerUserDataRow struct {
	PerformerID int `db:"performer_id"`
	UserID      int `db:"user_id"`
	// expressed as 1-100
	Rating   null.Int `db:"rating"`
	Favorite bool     `db:"favorite"`
}

func (r performerUserDataRow) apply(p *models.Performer) {
	p.Rating = nullIntPtr(r.Rating)
	p.Favorite = r.Favorite
}

func performerUserDataRecord(o models.Performer) goqu.Record {
	return goqu.Record{
		"rating":   intFromPtr(o.Rating),
		"favorite": o.Favorite,
	}
}

func performerUserDataPartialRecord(o models.PerformerPartial) goqu.Record {
	r := updateRecord{
		Record: make(exp.Record),
	}
	r.setNullInt("rating", o.Rating)
	r.setBool("favorite", o.Favorite)
	return goqu.Record(r.Record)
}

type performerRowRecord struct {
	updateRecord
}

func (r *performerRowRecord) fromPartial(o models.PerformerPartial) {
	r.setString("name", o.Name)
	r.setNullString("disambiguation", o.Disambiguation)
	r.setNullString("gender", o.Gender)
	r.setNullDate("birthdate", "birthdate_precision", o.Birthdate)
	r.setNullString("ethnicity", o.Ethnicity)
	r.setNullString("country", o.Country)
	r.setNullString("eye_color", o.EyeColor)
	r.setNullInt("height", o.Height)
	r.setNullString("measurements", o.Measurements)
	r.setNullString("fake_tits", o.FakeTits)
	r.setNullFloat64("penis_length", o.PenisLength)
	r.setNullString("circumcised", o.Circumcised)
	r.setNullDate("career_start", "career_start_precision", o.CareerStart)
	r.setNullDate("career_end", "career_end_precision", o.CareerEnd)
	r.setNullString("tattoos", o.Tattoos)
	r.setNullString("piercings", o.Piercings)
	r.setTimestamp("created_at", o.CreatedAt)
	r.setTimestamp("updated_at", o.UpdatedAt)
	r.setNullString("details", o.Details)
	r.setNullDate("death_date", "death_date_precision", o.DeathDate)
	r.setNullString("hair_color", o.HairColor)
	r.setNullInt("weight", o.Weight)
	r.setBool("ignore_auto_tag", o.IgnoreAutoTag)
	r.setBool("organized", o.Organized)
	r.setNullString("sort_name", o.SortName)
}

type performerRepositoryType struct {
	repository

	tags     joinRepository
	stashIDs stashIDRepository

	scenes    joinRepository
	audios    joinRepository
	images    joinRepository
	galleries joinRepository
}

var (
	performerRepository = performerRepositoryType{
		repository: repository{
			tableName: performerTable,
			idColumn:  idColumn,
		},
		tags: joinRepository{
			repository: repository{
				tableName: performersTagsTable,
				idColumn:  performerIDColumn,
			},
			fkColumn:     tagIDColumn,
			foreignTable: tagTable,
			orderBy:      tagTableSortSQL,
		},
		stashIDs: stashIDRepository{
			repository{
				tableName: "performer_stash_ids",
				idColumn:  performerIDColumn,
			},
		},
		scenes: joinRepository{
			repository: repository{
				tableName: performersScenesTable,
				idColumn:  performerIDColumn,
			},
			fkColumn:     sceneIDColumn,
			foreignTable: sceneTable,
		},
		audios: joinRepository{
			repository: repository{
				tableName: performersAudiosTable,
				idColumn:  performerIDColumn,
			},
			fkColumn:     audioIDColumn,
			foreignTable: audioTable,
		},
		images: joinRepository{
			repository: repository{
				tableName: performersImagesTable,
				idColumn:  performerIDColumn,
			},
			fkColumn:     imageIDColumn,
			foreignTable: imageTable,
		},
		galleries: joinRepository{
			repository: repository{
				tableName: performersGalleriesTable,
				idColumn:  performerIDColumn,
			},
			fkColumn:     galleryIDColumn,
			foreignTable: galleryTable,
		},
	}
)

type PerformerStore struct {
	blobJoinQueryBuilder
	customFieldsStore

	tableMgr *table
}

func NewPerformerStore(blobStore *BlobStore) *PerformerStore {
	return &PerformerStore{
		blobJoinQueryBuilder: blobJoinQueryBuilder{
			blobStore: blobStore,
			joinTable: performerTable,
		},
		customFieldsStore: customFieldsStore{
			table: performersCustomFieldsTable,
			fk:    performersCustomFieldsTable.Col(performerIDColumn),
		},
		tableMgr: performerTableMgr,
	}
}

func (qb *PerformerStore) table() exp.IdentifierExpression {
	return qb.tableMgr.table
}

func (qb *PerformerStore) selectDataset() *goqu.SelectDataset {
	return dialect.From(qb.table()).Select(qb.table().All())
}

func (qb *PerformerStore) Create(ctx context.Context, newObject *models.CreatePerformerInput) error {
	var r performerRow
	r.fromPerformer(*newObject.Performer)

	id, err := qb.tableMgr.insertID(ctx, r)
	if err != nil {
		return err
	}

	if err := performerUserData.upsert(ctx, id, performerUserDataRecord(*newObject.Performer)); err != nil {
		return err
	}

	if newObject.Aliases.Loaded() {
		if err := performersAliasesTableMgr.insertJoins(ctx, id, newObject.Aliases.List()); err != nil {
			return err
		}
	}

	if newObject.URLs.Loaded() {
		const startPos = 0
		if err := performersURLsTableMgr.insertJoins(ctx, id, startPos, newObject.URLs.List()); err != nil {
			return err
		}
	}

	if newObject.TagIDs.Loaded() {
		if err := performersTagsTableMgr.insertJoins(ctx, id, newObject.TagIDs.List()); err != nil {
			return err
		}
	}

	if newObject.StashIDs.Loaded() {
		if err := performersStashIDsTableMgr.insertJoins(ctx, id, newObject.StashIDs.List()); err != nil {
			return err
		}
	}

	const partial = false
	if err := qb.setCustomFields(ctx, id, newObject.CustomFields, partial); err != nil {
		return err
	}

	updated, err := qb.find(ctx, id)
	if err != nil {
		return fmt.Errorf("finding after create: %w", err)
	}

	*newObject.Performer = *updated

	return nil
}

func (qb *PerformerStore) UpdatePartial(ctx context.Context, id int, partial models.PerformerPartial) (*models.Performer, error) {
	r := performerRowRecord{
		updateRecord{
			Record: make(exp.Record),
		},
	}

	r.fromPartial(partial)

	if len(r.Record) > 0 {
		if err := qb.tableMgr.updateByID(ctx, id, r.Record); err != nil {
			return nil, err
		}
	}

	if err := performerUserData.upsert(ctx, id, performerUserDataPartialRecord(partial)); err != nil {
		return nil, err
	}

	if partial.Aliases != nil {
		if err := performersAliasesTableMgr.modifyJoins(ctx, id, partial.Aliases.Values, partial.Aliases.Mode); err != nil {
			return nil, err
		}
	}

	if partial.URLs != nil {
		if err := performersURLsTableMgr.modifyJoins(ctx, id, partial.URLs.Values, partial.URLs.Mode); err != nil {
			return nil, err
		}
	}

	if partial.TagIDs != nil {
		if err := performersTagsTableMgr.modifyJoins(ctx, id, partial.TagIDs.IDs, partial.TagIDs.Mode); err != nil {
			return nil, err
		}
	}
	if partial.StashIDs != nil {
		if err := performersStashIDsTableMgr.modifyJoins(ctx, id, partial.StashIDs.StashIDs, partial.StashIDs.Mode); err != nil {
			return nil, err
		}
	}

	if err := qb.SetCustomFields(ctx, id, partial.CustomFields); err != nil {
		return nil, err
	}

	return qb.find(ctx, id)
}

func (qb *PerformerStore) Update(ctx context.Context, updatedObject *models.UpdatePerformerInput) error {
	var r performerRow
	r.fromPerformer(*updatedObject.Performer)

	if err := qb.tableMgr.updateByID(ctx, updatedObject.ID, r); err != nil {
		return err
	}

	if err := performerUserData.upsert(ctx, updatedObject.ID, performerUserDataRecord(*updatedObject.Performer)); err != nil {
		return err
	}

	if updatedObject.Aliases.Loaded() {
		if err := performersAliasesTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.Aliases.List()); err != nil {
			return err
		}
	}

	if updatedObject.URLs.Loaded() {
		if err := performersURLsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.URLs.List()); err != nil {
			return err
		}
	}

	if updatedObject.TagIDs.Loaded() {
		if err := performersTagsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.TagIDs.List()); err != nil {
			return err
		}
	}

	if updatedObject.StashIDs.Loaded() {
		if err := performersStashIDsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.StashIDs.List()); err != nil {
			return err
		}
	}

	if err := qb.SetCustomFields(ctx, updatedObject.ID, updatedObject.CustomFields); err != nil {
		return err
	}

	return nil
}

func (qb *PerformerStore) Destroy(ctx context.Context, id int) error {
	if _, err := qb.lockImageReferences(ctx, id); err != nil {
		return err
	}
	images, err := qb.GetAlternateImages(ctx, id)
	if err != nil {
		return err
	}
	// must handle image checksums manually
	if err := qb.destroyImage(ctx, id); err != nil {
		return err
	}

	if err := performerRepository.destroyExisting(ctx, []int{id}); err != nil {
		return err
	}
	// The foreign key has removed the alternates; only delete blobs no longer shared.
	for _, image := range images {
		if err := qb.blobStore.Delete(ctx, image.Checksum); err != nil {
			return err
		}
	}
	return nil
}

// returns nil, nil if not found
func (qb *PerformerStore) Find(ctx context.Context, id int) (*models.Performer, error) {
	ret, err := qb.find(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return ret, err
}

func (qb *PerformerStore) FindMany(ctx context.Context, ids []int) ([]*models.Performer, error) {
	ids, limitErr := visibleIDs(ctx, librarylimit.Performers, ids)
	if limitErr != nil {
		return nil, limitErr
	}

	tableMgr := performerTableMgr
	ret := make([]*models.Performer, len(ids))
	positions := sliceutil.KeyPositions(ids)

	if len(ids) == 0 {
		return ret, nil
	}

	if err := batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := goqu.Select("*").From(tableMgr.table).Where(tableMgr.byIDInts(batch...))
		unsorted, err := qb.getMany(ctx, q)
		if err != nil {
			return err
		}

		sliceutil.PlaceByKey(ret, positions, unsorted, func(s *models.Performer) int { return s.ID })

		return nil
	}); err != nil {
		return nil, err
	}

	for i := range ret {
		if ret[i] == nil {
			return nil, fmt.Errorf("performer with id %d not found", ids[i])
		}
	}

	return ret, nil
}

// returns nil, sql.ErrNoRows if not found
func (qb *PerformerStore) find(ctx context.Context, id int) (*models.Performer, error) {
	if idOutOfRange(id) {
		return nil, sql.ErrNoRows
	}

	q := qb.selectDataset().Prepared(true).Where(qb.tableMgr.byID(id))

	ret, err := qb.get(ctx, q)
	if err != nil {
		return nil, err
	}

	return ret, nil
}

func (qb *PerformerStore) findBySubquery(ctx context.Context, sq *goqu.SelectDataset) ([]*models.Performer, error) {
	table := qb.table()

	q := qb.selectDataset().Where(
		table.Col(idColumn).Eq(
			sq,
		),
	)

	return qb.getMany(ctx, q)
}

// returns nil, sql.ErrNoRows if not found
func (qb *PerformerStore) get(ctx context.Context, q *goqu.SelectDataset) (*models.Performer, error) {
	ret, err := qb.getMany(ctx, q)
	if err != nil {
		return nil, err
	}

	if len(ret) == 0 {
		return nil, sql.ErrNoRows
	}

	return ret[0], nil
}

func (qb *PerformerStore) getMany(ctx context.Context, q *goqu.SelectDataset) ([]*models.Performer, error) {
	q = librarylimit.Apply(ctx, q, librarylimit.Performers)

	const single = false
	var ret []*models.Performer
	if err := queryFunc(ctx, q, single, func(r *sqlx.Rows) error {
		var f performerRow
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

// loadUserData sets the current user's data on the provided performers.
func (qb *PerformerStore) loadUserData(ctx context.Context, performers []*models.Performer) error {
	if _, ok := models.UserIDFromContext(ctx); !ok || len(performers) == 0 {
		return nil
	}

	byID := make(map[int]*models.Performer, len(performers))
	ids := make([]int, len(performers))
	for i, p := range performers {
		byID[p.ID] = p
		ids[i] = p.ID
	}

	return batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := performerUserData.selectForUser(ctx, batch)
		const single = false
		return queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var r performerUserDataRow
			if err := rows.StructScan(&r); err != nil {
				return err
			}

			if p := byID[r.PerformerID]; p != nil {
				r.apply(p)
			}
			return nil
		})
	})
}

func (qb *PerformerStore) FindBySceneID(ctx context.Context, sceneID int) ([]*models.Performer, error) {
	sq := dialect.From(scenesPerformersJoinTable).Select(scenesPerformersJoinTable.Col(performerIDColumn)).Where(
		scenesPerformersJoinTable.Col(sceneIDColumn).Eq(sceneID),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers for scene %d: %w", sceneID, err)
	}

	return ret, nil
}

func (qb *PerformerStore) FindByAudioID(ctx context.Context, audioID int) ([]*models.Performer, error) {
	sq := dialect.From(audiosPerformersJoinTable).Select(audiosPerformersJoinTable.Col(performerIDColumn)).Where(
		audiosPerformersJoinTable.Col(audioIDColumn).Eq(audioID),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers for audio %d: %w", audioID, err)
	}

	return ret, nil
}

func (qb *PerformerStore) FindByImageID(ctx context.Context, imageID int) ([]*models.Performer, error) {
	sq := dialect.From(performersImagesJoinTable).Select(performersImagesJoinTable.Col(performerIDColumn)).Where(
		performersImagesJoinTable.Col(imageIDColumn).Eq(imageID),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers for image %d: %w", imageID, err)
	}

	return ret, nil
}

func (qb *PerformerStore) FindByGalleryID(ctx context.Context, galleryID int) ([]*models.Performer, error) {
	sq := dialect.From(performersGalleriesJoinTable).Select(performersGalleriesJoinTable.Col(performerIDColumn)).Where(
		performersGalleriesJoinTable.Col(galleryIDColumn).Eq(galleryID),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers for gallery %d: %w", galleryID, err)
	}

	return ret, nil
}

func (qb *PerformerStore) FindByNames(ctx context.Context, names []string, nocase bool) ([]*models.Performer, error) {
	clause := "name "
	if nocase {
		clause += "COLLATE \"nocase\" "
	}
	clause += "IN " + getInBinding(len(names))

	var args []interface{}
	for _, name := range names {
		args = append(args, name)
	}

	sq := qb.selectDataset().Prepared(true).Where(
		goqu.L(clause, args...),
	)
	ret, err := qb.getMany(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers by names: %w", err)
	}

	return ret, nil
}

func (qb *PerformerStore) CountByTagID(ctx context.Context, tagID int) (int, error) {
	joinTable := performersTagsJoinTable

	q := dialect.Select(goqu.COUNT("*")).From(joinTable).Where(joinTable.Col(tagIDColumn).Eq(tagID))
	return count(ctx, q)
}

func (qb *PerformerStore) Count(ctx context.Context) (int, error) {
	q := dialect.Select(goqu.COUNT("*")).From(qb.table())
	return count(ctx, q)
}

func (qb *PerformerStore) All(ctx context.Context) ([]*models.Performer, error) {
	table := qb.table()
	return qb.getMany(ctx, qb.selectDataset().Order(table.Col("name").Asc()))
}

func (qb *PerformerStore) QueryForAutoTag(ctx context.Context, words []string) ([]*models.Performer, error) {
	// TODO - Query needs to be changed to support queries of this type, and
	// this method should be removed
	table := qb.table()
	sq := dialect.From(table).Select(table.Col(idColumn))
	// TODO - disabled alias matching until we get finer control over it
	// .LeftJoin(
	// 	performersAliasesJoinTable,
	// 	goqu.On(performersAliasesJoinTable.Col(performerIDColumn).Eq(table.Col(idColumn))),
	// )

	var whereClauses []exp.Expression

	for _, w := range words {
		whereClauses = append(whereClauses, goqu.L("? ILIKE ? ESCAPE '\\'", table.Col("name"), escapeLikeValue(w)+"%"))
		// TODO - see above
		// whereClauses = append(whereClauses, performersAliasesJoinTable.Col("alias").ILike(w+"%"))
	}

	sq = sq.Where(
		goqu.Or(whereClauses...),
		table.Col("ignore_auto_tag").IsFalse(),
	)

	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers for autotag: %w", err)
	}

	return ret, nil
}

func (qb *PerformerStore) makeQuery(ctx context.Context, performerFilter *models.PerformerFilterType, findFilter *models.FindFilterType) (*queryBuilder, error) {
	if performerFilter == nil {
		performerFilter = &models.PerformerFilterType{}
	}
	if findFilter == nil {
		findFilter = &models.FindFilterType{}
	}

	query := performerRepository.newQuery()
	if where, ok := librarylimit.Where(ctx, librarylimit.Performers); ok {
		query.addWhere(where)
	}
	distinctIDs(&query, performerTable)

	if q := findFilter.Q; q != nil && *q != "" {
		query.join(performersAliasesTable, "", "performer_aliases.performer_id = performers.id")
		searchColumns := []string{"performers.name", "performer_aliases.alias"}
		query.parseQueryString(searchColumns, *q)
	}

	filter := filterBuilderFromHandler(ctx, &performerFilterHandler{
		performerFilter: performerFilter,
	})

	if err := query.addFilter(filter); err != nil {
		return nil, err
	}

	var err error
	var agg []string
	query.sort, agg, err = qb.getPerformerSort(ctx, findFilter, performerFilter.StudioScope)
	if err != nil {
		return nil, err
	}
	query.pagination = getPagination(findFilter)
	query.addGroupBy(agg...)

	return &query, nil
}

func (qb *PerformerStore) Query(ctx context.Context, performerFilter *models.PerformerFilterType, findFilter *models.FindFilterType) ([]*models.Performer, int, error) {
	query, err := qb.makeQuery(ctx, performerFilter, findFilter)
	if err != nil {
		return nil, 0, err
	}

	idsResult, countResult, err := query.executeFind(ctx)
	if err != nil {
		return nil, 0, err
	}

	performers, err := qb.FindMany(ctx, idsResult)
	if err != nil {
		return nil, 0, err
	}

	return performers, countResult, nil
}

func (qb *PerformerStore) QueryCount(ctx context.Context, performerFilter *models.PerformerFilterType, findFilter *models.FindFilterType) (int, error) {
	query, err := qb.makeQuery(ctx, performerFilter, findFilter)
	if err != nil {
		return 0, err
	}

	return query.executeCount(ctx)
}

// used for sorting on performer last o_date.
// Must be formatted with the current user ID.
var selectPerformerLastOAtSQL = utils.StrFormat(
	"SELECT MAX(o_date) FROM ("+
		"SELECT {o_date} FROM {performers_scenes} s "+
		"LEFT JOIN {scenes} ON {scenes}.id = s.{scene_id} "+
		"LEFT JOIN {scenes_o_dates} ON {scenes_o_dates}.{scene_id} = {scenes}.id AND {scenes_o_dates}.user_id = %[1]d "+
		"WHERE s.{performer_id} = {performers}.id"+
		")",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_scenes": performersScenesTable,
		"scenes":            sceneTable,
		"scene_id":          sceneIDColumn,
		"scenes_o_dates":    scenesODatesTable,
		"o_date":            sceneODateColumn,
	},
)

func (qb *PerformerStore) sortByLastOAt(ctx context.Context, direction string) string {
	// need to get the o_dates from scenes
	return " ORDER BY (" + fmt.Sprintf(selectPerformerLastOAtSQL, currentUserID(ctx)) + ") " + getSortDirection(direction)
}

// used for sorting on performer latest scene
var selectPerformerLatestSceneSQL = utils.StrFormat(
	"SELECT MAX(date) FROM ("+
		"SELECT {date} FROM {performers_scenes} s "+
		"LEFT JOIN {scenes} ON {scenes}.id = s.{scene_id} "+
		"WHERE s.{performer_id} = {performers}.id"+
		")",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_scenes": performersScenesTable,
		"scenes":            sceneTable,
		"scene_id":          sceneIDColumn,
		"date":              sceneDateColumn,
	},
)

func (qb *PerformerStore) sortByLatestScene(direction string) string {
	// need to get the latest date from scenes
	return " ORDER BY (" + selectPerformerLatestSceneSQL + ") " + getSortDirection(direction)
}

// used for sorting on performer last view_date.
// Must be formatted with the current user ID.
var selectPerformerLastPlayedAtSQL = utils.StrFormat(
	"SELECT MAX(view_date) FROM ("+
		"SELECT {view_date} FROM {performers_scenes} s "+
		"LEFT JOIN {scenes} ON {scenes}.id = s.{scene_id} "+
		"LEFT JOIN {scenes_view_dates} ON {scenes_view_dates}.{scene_id} = {scenes}.id AND {scenes_view_dates}.user_id = %[1]d "+
		"WHERE s.{performer_id} = {performers}.id"+
		")",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_scenes": performersScenesTable,
		"scenes":            sceneTable,
		"scene_id":          sceneIDColumn,
		"scenes_view_dates": scenesViewDatesTable,
		"view_date":         sceneViewDateColumn,
	},
)

func (qb *PerformerStore) sortByLastPlayedAt(ctx context.Context, direction string) string {
	// need to get the view_dates from scenes
	return " ORDER BY (" + fmt.Sprintf(selectPerformerLastPlayedAtSQL, currentUserID(ctx)) + ") " + getSortDirection(direction)
}

// used for sorting by total scene duration
var selectPerformerScenesDurationSQL = utils.StrFormat(
	"SELECT COALESCE(SUM("+sceneFileDurationSQL+"), 0) FROM {performers_scenes} s "+
		"LEFT JOIN {scenes} ON {scenes}.id = s.{scene_id} "+
		"LEFT JOIN {scenes_files} ON {scenes_files}.{scene_id} = {scenes}.id "+
		"LEFT JOIN video_files ON video_files.file_id = {scenes_files}.file_id "+
		"WHERE s.{performer_id} = {performers}.id %[4]s",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_scenes": performersScenesTable,
		"scenes":            sceneTable,
		"scene_id":          sceneIDColumn,
		"scenes_files":      scenesFilesTable,
	},
)

// used for sorting by total scene file size
var selectPerformerScenesSizeSQL = utils.StrFormat(
	"SELECT COALESCE(SUM({files}.size), 0) FROM {performers_scenes} s "+
		"LEFT JOIN {scenes} ON {scenes}.id = s.{scene_id} "+
		"LEFT JOIN {scenes_files} ON {scenes_files}.{scene_id} = {scenes}.id "+
		"LEFT JOIN {files} ON {files}.id = {scenes_files}.file_id "+
		"WHERE s.{performer_id} = {performers}.id %[4]s",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_scenes": performersScenesTable,
		"scenes":            sceneTable,
		"scene_id":          sceneIDColumn,
		"scenes_files":      scenesFilesTable,
		"files":             fileTable,
	},
)

// Audio
// used for sorting on performer latest audio
var selectPerformerLatestAudioSQL = utils.StrFormat(
	"SELECT MAX(date) FROM ("+
		"SELECT {date} FROM {performers_audios} s "+
		"LEFT JOIN {audios} ON {audios}.id = s.{audio_id} "+
		"WHERE s.{performer_id} = {performers}.id"+
		")",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_audios": performersAudiosTable,
		"audios":            audioTable,
		"audio_id":          audioIDColumn,
		"date":              audioDateColumn,
	},
)

func (qb *PerformerStore) sortByLatestAudio(direction string) string {
	// need to get the latest date from audios
	return " ORDER BY (" + selectPerformerLatestAudioSQL + ") " + getSortDirection(direction)
}

// used for sorting by total audio duration
var selectPerformerAudiosDurationSQL = utils.StrFormat(
	"SELECT COALESCE(SUM({audio_files}.duration), 0) FROM {performers_audios} s "+
		"LEFT JOIN {audios} ON {audios}.id = s.{audio_id} "+
		"LEFT JOIN {audios_files} ON {audios_files}.{audio_id} = {audios}.id "+
		"LEFT JOIN {audio_files} ON {audio_files}.file_id = {audios_files}.file_id "+
		"WHERE s.{performer_id} = {performers}.id %[5]s",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_audios": performersAudiosTable,
		"audios":            audioTable,
		"audio_id":          audioIDColumn,
		"audios_files":      audiosFilesTable,
		"audio_files":       audioFileTable,
	},
)

// used for sorting by total audio file size
var selectPerformerAudiosSizeSQL = utils.StrFormat(
	"SELECT COALESCE(SUM({files}.size), 0) FROM {performers_audios} s "+
		"LEFT JOIN {audios} ON {audios}.id = s.{audio_id} "+
		"LEFT JOIN {audios_files} ON {audios_files}.{audio_id} = {audios}.id "+
		"LEFT JOIN {files} ON {files}.id = {audios_files}.file_id "+
		"WHERE s.{performer_id} = {performers}.id %[5]s",
	map[string]interface{}{
		"performer_id":      performerIDColumn,
		"performers":        performerTable,
		"performers_audios": performersAudiosTable,
		"audios":            audioTable,
		"audio_id":          audioIDColumn,
		"audios_files":      audiosFilesTable,
		"files":             fileTable,
	},
)

var performerSortOptions = sortOptions{
	"birthdate",
	"career_start",
	"career_end",
	"created_at",
	"galleries_count",
	"height",
	"id",
	"images_count",
	"last_o_at",
	"last_played_at",
	"latest_scene",
	"latest_audio",
	"measurements",
	"name",
	"organized",
	"o_counter",
	"penis_length",
	"play_count",
	"random",
	"rating",
	"favorite",
	"scenes_count",
	"scenes_duration",
	"scenes_size",
	"audios_count",
	"audios_duration",
	"audios_size",
	"tag_count",
	"updated_at",
	"weight",
}

func (qb *PerformerStore) getPerformerSort(ctx context.Context, findFilter *models.FindFilterType, studioScope *models.StudioScopeInput) (string, []string, error) {
	sorts, err := findFilter.GetSortsOr("name")
	if err != nil {
		return "", nil, err
	}
	var group []string
	sortQuery, err := orderBy(sorts, performerSortOptions, func(sort, direction string) (string, error) {
		key, g, err := qb.performerSortKey(ctx, studioScope, sort, direction)
		group = append(group, g...)
		return key, err
	})
	if err != nil {
		return "", nil, err
	}

	// Whatever the sorting, always use sort_name/name/id as a final sort
	sortQuery += ", COALESCE(performers.sort_name, performers.name, CAST(performers.id as text)) COLLATE \"natural_ci\" ASC"
	group = append(group, "performers.sort_name", "performers.name", "performers.id")
	return sortQuery, group, nil
}

// performerSortKey returns the ORDER BY clause of one performer sort, and the
// columns it needs to group by.
// The sort must be one of performerSortOptions.
func (qb *PerformerStore) performerSortKey(ctx context.Context, studioScope *models.StudioScopeInput, sort, direction string) (string, []string, error) {
	switch sort {
	case "tag_count":
		return getCountSort(performerTable, performersTagsTable, performerIDColumn, direction), nil, nil
	case "scenes_count":
		lhs, err := performerMediaCountSQL(ctx, sceneTable, performersScenesTable, sceneIDColumn, studioScope)
		if err != nil {
			return "", nil, err
		}
		return " ORDER BY " + lhs + " " + getSortDirection(direction), nil, nil
	case "o_counter", "play_count", "scenes_duration", "scenes_size", "audios_duration", "audios_size":
		templates := map[string]string{
			"o_counter":       selectPerformerOCountSQL,
			"play_count":      selectPerformerPlayCountSQL,
			"scenes_duration": selectPerformerScenesDurationSQL,
			"scenes_size":     selectPerformerScenesSizeSQL,
			"audios_duration": selectPerformerAudiosDurationSQL,
			"audios_size":     selectPerformerAudiosSizeSQL,
		}
		lhs, err := performerStatisticSQL(ctx, templates[sort], studioScope)
		if err != nil {
			return "", nil, err
		}
		return " ORDER BY (" + lhs + ") " + getSortDirection(direction), nil, nil
	case "audios_count":
		lhs, err := performerMediaCountSQL(ctx, audioTable, performersAudiosTable, audioIDColumn, studioScope)
		if err != nil {
			return "", nil, err
		}
		return " ORDER BY " + lhs + " " + getSortDirection(direction), nil, nil
	case "images_count":
		lhs, err := performerMediaCountSQL(ctx, imageTable, performersImagesTable, imageIDColumn, studioScope)
		if err != nil {
			return "", nil, err
		}
		return " ORDER BY " + lhs + " " + getSortDirection(direction), nil, nil
	case "galleries_count":
		lhs, err := performerMediaCountSQL(ctx, galleryTable, performersGalleriesTable, galleryIDColumn, studioScope)
		if err != nil {
			return "", nil, err
		}
		return " ORDER BY " + lhs + " " + getSortDirection(direction), nil, nil
	case "last_played_at":
		return qb.sortByLastPlayedAt(ctx, direction), nil, nil
	case "last_o_at":
		return qb.sortByLastOAt(ctx, direction), nil, nil
	case "latest_scene":
		return qb.sortByLatestScene(direction), nil, nil
	case "birthdate":
		colName := getColumn(performerTable, "birthdate")
		return " ORDER BY " + colName + " IS NULL, " + colName + " " + getSortDirection(direction), nil, nil
	case "rating", "favorite":
		return performerUserData.orderBy(ctx, sort, direction), nil, nil
	case "latest_audio":
		return qb.sortByLatestAudio(direction), nil, nil
	case "name":
		return " ORDER BY COALESCE(performers.sort_name, performers.name) COLLATE \"natural_ci\" " + getSortDirection(direction), nil, nil
	default:
		add, group := getSort(sort, direction, "performers")
		return add, group, nil
	}
}

func (qb *PerformerStore) GetTagIDs(ctx context.Context, id int) ([]int, error) {
	return performerRepository.tags.getIDs(ctx, id)
}

func (qb *PerformerStore) GetImage(ctx context.Context, performerID int) ([]byte, error) {
	return qb.blobJoinQueryBuilder.GetImage(ctx, performerID, performerImageBlobColumn)
}

func (qb *PerformerStore) HasImage(ctx context.Context, performerID int) (bool, error) {
	return qb.blobJoinQueryBuilder.HasImage(ctx, performerID, performerImageBlobColumn)
}

func (qb *PerformerStore) UpdateImage(ctx context.Context, performerID int, image []byte) error {
	if _, err := qb.lockImageReferences(ctx, performerID); err != nil {
		return err
	}
	if err := qb.blobJoinQueryBuilder.UpdateImage(ctx, performerID, performerImageBlobColumn, image); err != nil {
		return err
	}
	_, err := dbWrapper.Exec(ctx, "DELETE FROM performer_images WHERE performer_id = ? AND image_blob = (SELECT image_blob FROM performers WHERE id = ?)", performerID, performerID)
	return err
}

func (qb *PerformerStore) destroyImage(ctx context.Context, performerID int) error {
	return qb.blobJoinQueryBuilder.DestroyImage(ctx, performerID, performerImageBlobColumn)
}

func (qb *PerformerStore) GetAliases(ctx context.Context, performerID int) ([]string, error) {
	return performersAliasesTableMgr.get(ctx, performerID)
}

// GetAllAliases returns a map of performer id to its aliases. Lets callers that
// need aliases for many performers avoid N+1 per-id lookups.
func (qb *PerformerStore) GetAllAliases(ctx context.Context) (map[int][]string, error) {
	return performersAliasesTableMgr.getAll(ctx)
}

func (qb *PerformerStore) GetURLs(ctx context.Context, performerID int) ([]string, error) {
	return performersURLsTableMgr.get(ctx, performerID)
}

func (qb *PerformerStore) GetStashIDs(ctx context.Context, performerID int) ([]models.StashID, error) {
	return performersStashIDsTableMgr.get(ctx, performerID)
}

func (qb *PerformerStore) FindByStashID(ctx context.Context, stashID models.StashID) ([]*models.Performer, error) {
	sq := dialect.From(performersStashIDsJoinTable).Select(performersStashIDsJoinTable.Col(performerIDColumn)).Where(
		performersStashIDsJoinTable.Col("stash_id").Eq(stashID.StashID),
		performersStashIDsJoinTable.Col("endpoint").Eq(stashID.Endpoint),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers for stash ID %s: %w", stashID.StashID, err)
	}

	return ret, nil
}

func (qb *PerformerStore) FindByStashIDStatus(ctx context.Context, hasStashID bool, stashboxEndpoint string) ([]*models.Performer, error) {
	table := qb.table()
	sq := dialect.From(table).LeftJoin(
		performersStashIDsJoinTable,
		goqu.On(table.Col(idColumn).Eq(performersStashIDsJoinTable.Col(performerIDColumn))),
	).Select(table.Col(idColumn))

	if hasStashID {
		sq = sq.Where(
			performersStashIDsJoinTable.Col("stash_id").IsNotNull(),
			performersStashIDsJoinTable.Col("endpoint").Eq(stashboxEndpoint),
		)
	} else {
		sq = sq.Where(
			performersStashIDsJoinTable.Col("stash_id").IsNull(),
		)
	}

	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting performers for stash-box endpoint %s: %w", stashboxEndpoint, err)
	}

	return ret, nil
}

func (qb *PerformerStore) Merge(ctx context.Context, source []int, destination int) error {
	if len(source) == 0 {
		return nil
	}

	inBinding := getInBinding(len(source))

	args := []interface{}{destination}
	srcArgs := make([]interface{}, len(source))
	for i, id := range source {
		if id == destination {
			return errors.New("cannot merge where source == destination")
		}
		srcArgs[i] = id
	}

	args = append(args, srcArgs...)

	// Attach every portrait before any source can be destroyed.
	if err := qb.mergeImageReferences(ctx, source, destination); err != nil {
		return err
	}

	performerTables := map[string]string{
		performersScenesTable:       sceneIDColumn,
		performersGalleriesTable:    galleryIDColumn,
		performersImagesTable:       imageIDColumn,
		performersTagsTable:         tagIDColumn,
		sceneMarkersPerformersTable: sceneMarkerIDColumn,
	}

	// Copy relations before removing the sources so overlapping source rows
	// and existing destination rows are both retained exactly once.
	for table, idColumn := range performerTables {
		_, err := dbWrapper.Exec(ctx, `INSERT INTO `+table+` (performer_id, `+idColumn+`)
SELECT ?, `+idColumn+` FROM `+table+` WHERE performer_id IN `+inBinding+`
ON CONFLICT DO NOTHING`,
			args...,
		)
		if err != nil {
			return err
		}

		// delete source performer ids from the table where they couldn't be set
		if _, err := dbWrapper.Exec(ctx, `DELETE FROM `+table+` WHERE performer_id IN `+inBinding, srcArgs...); err != nil {
			return err
		}
	}

	for _, id := range source {
		err := qb.Destroy(ctx, id)
		if err != nil {
			return err
		}
	}

	return nil
}

// OCount sums the current user's counts from media in the requested studio.
func (qb *PerformerStore) OCount(ctx context.Context, performerID int, scope *models.StudioScopeInput) (int, error) {
	expression, err := performerStatisticSQL(ctx, selectPerformerOCountSQL, scope)
	if err != nil {
		return 0, err
	}
	q := dialect.From(qb.table()).Select(goqu.L("COALESCE((" + expression + "), 0)")).Where(qb.tableMgr.byID(performerID))
	var ret int
	if err := querySimple(ctx, q, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}
