package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"
	"gopkg.in/guregu/null.v4"
	"gopkg.in/guregu/null.v4/zero"

	"github.com/stashapp/stash/pkg/librarylimit"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/utils"
)

const (
	sceneTable              = "scenes"
	scenesFilesTable        = "scenes_files"
	sceneIDColumn           = "scene_id"
	sceneDateColumn         = "date"
	performersScenesTable   = "performers_scenes"
	scenesTagsTable         = "scenes_tags"
	scenesGalleriesTable    = "scenes_galleries"
	groupsScenesTable       = "groups_scenes"
	scenesURLsTable         = "scene_urls"
	sceneURLColumn          = "url"
	scenesLockedFieldsTable = "scene_locked_fields"
	sceneLockedFieldColumn  = "field"
	scenesViewDatesTable    = "scenes_view_dates"
	sceneViewDateColumn     = "view_date"
	scenesODatesTable       = "scenes_o_dates"
	sceneODateColumn        = "o_date"
	scenesUserDataTable     = "scenes_user_data"

	sceneCoverBlobColumn = "cover_blob"
)

var sceneUserData = userDataTable{
	table:       scenesUserDataTable,
	idColumn:    sceneIDColumn,
	objectTable: sceneTable,
}

// sceneAgeDateExpr is the scene date used when calculating a performer's age
// for a scene. The production date is when the scene was actually shot, so it
// is preferred over the release date where one is set. NULLIF is needed because
// dates are stored as empty strings in some older databases, and an empty
// production date must not mask a valid release date.
const sceneAgeDateExpr = "COALESCE(scenes.production_date, scenes.date)"

type sceneRow struct {
	ID                      int         `db:"id" goqu:"skipinsert"`
	Title                   zero.String `db:"title"`
	Code                    zero.String `db:"code"`
	Details                 zero.String `db:"details"`
	Director                zero.String `db:"director"`
	Date                    NullDate    `db:"date"`
	DatePrecision           null.Int    `db:"date_precision"`
	ProductionDate          NullDate    `db:"production_date"`
	ProductionDatePrecision null.Int    `db:"production_date_precision"`
	Organized               bool        `db:"organized"`
	StudioID                null.Int    `db:"studio_id,omitempty"`
	CreatedAt               Timestamp   `db:"created_at"`
	UpdatedAt               Timestamp   `db:"updated_at"`
	CoverGenerated          bool        `db:"cover_generated"`

	// not used in resolutions or updates
	CoverBlob zero.String `db:"cover_blob" goqu:"skipupdate"`
}

func (r *sceneRow) fromScene(o models.Scene) {
	r.ID = o.ID
	r.Title = zero.StringFrom(o.Title)
	r.Code = zero.StringFrom(o.Code)
	r.Details = zero.StringFrom(o.Details)
	r.Director = zero.StringFrom(o.Director)
	r.Date = NullDateFromDatePtr(o.Date)
	r.DatePrecision = datePrecisionFromDatePtr(o.Date)
	r.ProductionDate = NullDateFromDatePtr(o.ProductionDate)
	r.ProductionDatePrecision = datePrecisionFromDatePtr(o.ProductionDate)
	r.Organized = o.Organized
	r.CoverGenerated = o.CoverGenerated
	r.StudioID = intFromPtr(o.StudioID)
	r.CreatedAt = Timestamp{Timestamp: o.CreatedAt}
	r.UpdatedAt = Timestamp{Timestamp: o.UpdatedAt}
}

// sceneUserDataRow is a row of a user's data for a scene.
type sceneUserDataRow struct {
	Favorite bool `db:"favorite"`
	SceneID  int  `db:"scene_id"`
	UserID   int  `db:"user_id"`
	// expressed as 1-100
	Rating       null.Int `db:"rating"`
	ResumeTime   float64  `db:"resume_time"`
	PlayDuration float64  `db:"play_duration"`
	// when the user added the scene to their watch later list
	WatchLaterAt NullTimestamp `db:"watch_later_at"`
}

func (r sceneUserDataRow) apply(s *models.Scene) {
	s.Favorite = r.Favorite
	s.Rating = nullIntPtr(r.Rating)
	s.ResumeTime = r.ResumeTime
	s.PlayDuration = r.PlayDuration
	s.WatchLaterAt = r.WatchLaterAt.TimePtr()
}

func sceneUserDataRecord(o models.Scene) goqu.Record {
	return goqu.Record{
		"favorite":      o.Favorite,
		"rating":        intFromPtr(o.Rating),
		"resume_time":   o.ResumeTime,
		"play_duration": o.PlayDuration,
	}
}

func sceneUserDataPartialRecord(o models.ScenePartial) goqu.Record {
	r := updateRecord{
		Record: make(exp.Record),
	}
	r.setNullInt("rating", o.Rating)
	r.setBool("favorite", o.Favorite)
	r.setFloat64("resume_time", o.ResumeTime)
	r.setFloat64("play_duration", o.PlayDuration)
	return goqu.Record(r.Record)
}

type sceneQueryRow struct {
	sceneRow
	PrimaryFileID         null.Int    `db:"primary_file_id"`
	PrimaryFileFolderPath zero.String `db:"primary_file_folder_path"`
	PrimaryFileBasename   zero.String `db:"primary_file_basename"`
	PrimaryFileOshash     zero.String `db:"primary_file_oshash"`
	PrimaryFileChecksum   zero.String `db:"primary_file_checksum"`
	PrimaryFileStartTime  null.Float  `db:"primary_file_start_time"`
	PrimaryFileEndTime    null.Float  `db:"primary_file_end_time"`
	PrimaryFileDuration   null.Float  `db:"primary_file_duration"`
}

func (r *sceneQueryRow) resolve() *models.Scene {
	ret := &models.Scene{
		ID:             r.ID,
		Title:          r.Title.String,
		Code:           r.Code.String,
		Details:        r.Details.String,
		Director:       r.Director.String,
		Date:           r.Date.DatePtr(r.DatePrecision),
		ProductionDate: r.ProductionDate.DatePtr(r.ProductionDatePrecision),
		Organized:      r.Organized,
		CoverGenerated: r.CoverGenerated,
		StudioID:       nullIntPtr(r.StudioID),

		PrimaryFileID:       nullIntFileIDPtr(r.PrimaryFileID),
		OSHash:              r.PrimaryFileOshash.String,
		Checksum:            r.PrimaryFileChecksum.String,
		StartTime:           r.PrimaryFileStartTime.Ptr(),
		EndTime:             r.PrimaryFileEndTime.Ptr(),
		PrimaryFileDuration: r.PrimaryFileDuration.Float64,

		CreatedAt: r.CreatedAt.Timestamp.UTC(),
		UpdatedAt: r.UpdatedAt.Timestamp.UTC(),
	}

	if r.PrimaryFileFolderPath.Valid && r.PrimaryFileBasename.Valid {
		ret.Path = filepath.Join(r.PrimaryFileFolderPath.String, r.PrimaryFileBasename.String)
	}

	return ret
}

type sceneRowRecord struct {
	updateRecord
}

func (r *sceneRowRecord) fromPartial(o models.ScenePartial) {
	r.setNullString("title", o.Title)
	r.setNullString("code", o.Code)
	r.setNullString("details", o.Details)
	r.setNullString("director", o.Director)
	r.setNullDate("date", "date_precision", o.Date)
	r.setNullDate("production_date", "production_date_precision", o.ProductionDate)
	r.setBool("organized", o.Organized)
	r.setBool("cover_generated", o.CoverGenerated)
	r.setNullInt("studio_id", o.StudioID)
	r.setTimestamp("created_at", o.CreatedAt)
	r.setTimestamp("updated_at", o.UpdatedAt)
}

type sceneRepositoryType struct {
	repository
	galleries  joinRepository
	tags       joinRepository
	performers joinRepository
	groups     repository

	files filesRepository

	stashIDs stashIDRepository
}

var (
	sceneRepository = sceneRepositoryType{
		repository: repository{
			tableName: sceneTable,
			idColumn:  idColumn,
		},
		galleries: joinRepository{
			repository: repository{
				tableName: scenesGalleriesTable,
				idColumn:  sceneIDColumn,
			},
			fkColumn: galleryIDColumn,
		},
		tags: joinRepository{
			repository: repository{
				tableName: scenesTagsTable,
				idColumn:  sceneIDColumn,
			},
			fkColumn:     tagIDColumn,
			foreignTable: tagTable,
			orderBy:      tagTableSortSQL,
		},
		performers: joinRepository{
			repository: repository{
				tableName: performersScenesTable,
				idColumn:  sceneIDColumn,
			},
			fkColumn: performerIDColumn,
		},
		groups: repository{
			tableName: groupsScenesTable,
			idColumn:  sceneIDColumn,
		},
		files: filesRepository{
			repository: repository{
				tableName: scenesFilesTable,
				idColumn:  sceneIDColumn,
			},
		},
		stashIDs: stashIDRepository{
			repository{
				tableName: "scene_stash_ids",
				idColumn:  sceneIDColumn,
			},
		},
	}
)

type SceneStore struct {
	blobJoinQueryBuilder
	customFieldsStore

	tableMgr *table
	oDateManager
	viewDateManager

	repo *storeRepository
}

func NewSceneStore(r *storeRepository, blobStore *BlobStore) *SceneStore {
	return &SceneStore{
		blobJoinQueryBuilder: blobJoinQueryBuilder{
			blobStore: blobStore,
			joinTable: sceneTable,
		},
		customFieldsStore: customFieldsStore{
			table: scenesCustomFieldsTable,
			fk:    scenesCustomFieldsTable.Col(sceneIDColumn),
		},

		tableMgr:        sceneTableMgr,
		viewDateManager: viewDateManager{scenesViewTableMgr},
		oDateManager:    oDateManager{scenesOTableMgr},
		repo:            r,
	}
}

func (qb *SceneStore) table() exp.IdentifierExpression {
	return qb.tableMgr.table
}

func (qb *SceneStore) selectDataset() *goqu.SelectDataset {
	table := qb.table()
	files := fileTableMgr.table
	folders := folderTableMgr.table
	checksum := fingerprintTableMgr.table.As("fingerprint_md5")
	oshash := fingerprintTableMgr.table.As("fingerprint_oshash")

	return dialect.From(table).LeftJoin(
		scenesFilesJoinTable,
		goqu.On(
			scenesFilesJoinTable.Col(sceneIDColumn).Eq(table.Col(idColumn)),
			scenesFilesJoinTable.Col("primary").IsTrue(),
		),
	).LeftJoin(
		files,
		goqu.On(files.Col(idColumn).Eq(scenesFilesJoinTable.Col(fileIDColumn))),
	).LeftJoin(
		folders,
		goqu.On(folders.Col(idColumn).Eq(files.Col("parent_folder_id"))),
	).LeftJoin(
		checksum,
		goqu.On(
			checksum.Col(fileIDColumn).Eq(scenesFilesJoinTable.Col(fileIDColumn)),
			checksum.Col("type").Eq(models.FingerprintTypeMD5),
		),
	).LeftJoin(
		oshash,
		goqu.On(
			oshash.Col(fileIDColumn).Eq(scenesFilesJoinTable.Col(fileIDColumn)),
			oshash.Col("type").Eq(models.FingerprintTypeOshash),
		),
	).Select(
		qb.table().All(),
		scenesFilesJoinTable.Col(fileIDColumn).As("primary_file_id"),
		folders.Col("path").As("primary_file_folder_path"),
		files.Col("basename").As("primary_file_basename"),
		checksum.Col("fingerprint").As("primary_file_checksum"),
		oshash.Col("fingerprint").As("primary_file_oshash"),
		scenesFilesJoinTable.Col("start_time").As("primary_file_start_time"),
		scenesFilesJoinTable.Col("end_time").As("primary_file_end_time"),
		dialect.From(videoFileTableMgr.table).Select("duration").Where(videoFileTableMgr.table.Col("file_id").Eq(scenesFilesJoinTable.Col(fileIDColumn))).As("primary_file_duration"),
	)
}

func (qb *SceneStore) Create(ctx context.Context, newObject *models.Scene, fileIDs []models.FileID) error {
	var r sceneRow
	r.fromScene(*newObject)

	id, err := qb.tableMgr.insertID(ctx, r)
	if err != nil {
		return err
	}

	if err := sceneUserData.upsert(ctx, id, sceneUserDataRecord(*newObject)); err != nil {
		return err
	}

	if len(fileIDs) > 0 {
		const firstPrimary = true
		if err := scenesFilesTableMgr.insertJoins(ctx, id, firstPrimary, fileIDs); err != nil {
			return err
		}
		if newObject.StartTime != nil || newObject.EndTime != nil {
			if err := scenesFilesTableMgr.setPrimaryRange(ctx, id, models.NewOptionalFloat64Ptr(newObject.StartTime), models.NewOptionalFloat64Ptr(newObject.EndTime)); err != nil {
				return err
			}
		}
	}

	if newObject.URLs.Loaded() {
		const startPos = 0
		if err := scenesURLsTableMgr.insertJoins(ctx, id, startPos, newObject.URLs.List()); err != nil {
			return err
		}
	}

	if newObject.LockedFields.Loaded() {
		if err := scenesLockedFieldsTableMgr.insertJoins(ctx, id, lockedFieldStrings(newObject.LockedFields.List())); err != nil {
			return err
		}
	}

	if newObject.PerformerIDs.Loaded() {
		if err := scenesPerformersTableMgr.insertJoins(ctx, id, newObject.PerformerIDs.List()); err != nil {
			return err
		}
	}
	if newObject.TagIDs.Loaded() {
		if err := scenesTagsTableMgr.insertJoins(ctx, id, newObject.TagIDs.List()); err != nil {
			return err
		}
	}

	if newObject.GalleryIDs.Loaded() {
		if err := scenesGalleriesTableMgr.insertJoins(ctx, id, newObject.GalleryIDs.List()); err != nil {
			return err
		}
	}

	if newObject.StashIDs.Loaded() {
		if err := scenesStashIDsTableMgr.insertJoins(ctx, id, newObject.StashIDs.List()); err != nil {
			return err
		}
	}

	if newObject.Groups.Loaded() {
		if err := scenesGroupsTableMgr.insertJoins(ctx, id, newObject.Groups.List()); err != nil {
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

func (qb *SceneStore) UpdatePartial(ctx context.Context, id int, partial models.ScenePartial) (*models.Scene, error) {
	r := sceneRowRecord{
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

	if err := sceneUserData.upsert(ctx, id, sceneUserDataPartialRecord(partial)); err != nil {
		return nil, err
	}

	if partial.URLs != nil {
		if err := scenesURLsTableMgr.modifyJoins(ctx, id, partial.URLs.Values, partial.URLs.Mode); err != nil {
			return nil, err
		}
	}
	if partial.LockedFields != nil {
		if err := scenesLockedFieldsTableMgr.modifyJoins(ctx, id, lockedFieldStrings(partial.LockedFields.Values), partial.LockedFields.Mode); err != nil {
			return nil, err
		}
	}
	if partial.PerformerIDs != nil {
		if err := scenesPerformersTableMgr.modifyJoins(ctx, id, partial.PerformerIDs.IDs, partial.PerformerIDs.Mode); err != nil {
			return nil, err
		}
	}
	if partial.TagIDs != nil {
		if err := scenesTagsTableMgr.modifyJoins(ctx, id, partial.TagIDs.IDs, partial.TagIDs.Mode); err != nil {
			return nil, err
		}
	}
	if partial.GalleryIDs != nil {
		if err := scenesGalleriesTableMgr.modifyJoins(ctx, id, partial.GalleryIDs.IDs, partial.GalleryIDs.Mode); err != nil {
			return nil, err
		}
	}
	if partial.StashIDs != nil {
		if err := scenesStashIDsTableMgr.modifyJoins(ctx, id, partial.StashIDs.StashIDs, partial.StashIDs.Mode); err != nil {
			return nil, err
		}
		if err := qb.removeAppliedRejections(ctx, id); err != nil {
			return nil, err
		}
	}
	if partial.GroupIDs != nil {
		if err := scenesGroupsTableMgr.modifyJoins(ctx, id, partial.GroupIDs.Groups, partial.GroupIDs.Mode); err != nil {
			return nil, err
		}
	}
	if partial.PrimaryFileID != nil {
		if err := scenesFilesTableMgr.setPrimary(ctx, id, *partial.PrimaryFileID); err != nil {
			return nil, err
		}
	}
	if partial.StartTime.Set || partial.EndTime.Set {
		if err := scenesFilesTableMgr.setPrimaryRange(ctx, id, partial.StartTime, partial.EndTime); err != nil {
			return nil, err
		}
	}

	return qb.find(ctx, id)
}

func (qb *SceneStore) Update(ctx context.Context, updatedObject *models.Scene) error {
	var r sceneRow
	r.fromScene(*updatedObject)

	if err := qb.tableMgr.updateByID(ctx, updatedObject.ID, r); err != nil {
		return err
	}

	if err := sceneUserData.upsert(ctx, updatedObject.ID, sceneUserDataRecord(*updatedObject)); err != nil {
		return err
	}

	if updatedObject.URLs.Loaded() {
		if err := scenesURLsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.URLs.List()); err != nil {
			return err
		}
	}

	if updatedObject.LockedFields.Loaded() {
		if err := scenesLockedFieldsTableMgr.replaceJoins(ctx, updatedObject.ID, lockedFieldStrings(updatedObject.LockedFields.List())); err != nil {
			return err
		}
	}

	if updatedObject.PerformerIDs.Loaded() {
		if err := scenesPerformersTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.PerformerIDs.List()); err != nil {
			return err
		}
	}

	if updatedObject.TagIDs.Loaded() {
		if err := scenesTagsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.TagIDs.List()); err != nil {
			return err
		}
	}

	if updatedObject.GalleryIDs.Loaded() {
		if err := scenesGalleriesTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.GalleryIDs.List()); err != nil {
			return err
		}
	}

	if updatedObject.StashIDs.Loaded() {
		if err := scenesStashIDsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.StashIDs.List()); err != nil {
			return err
		}
		if err := qb.removeAppliedRejections(ctx, updatedObject.ID); err != nil {
			return err
		}
	}

	if updatedObject.Groups.Loaded() {
		if err := scenesGroupsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.Groups.List()); err != nil {
			return err
		}
	}

	if updatedObject.Files.Loaded() {
		fileIDs := make([]models.FileID, len(updatedObject.Files.List()))
		for i, f := range updatedObject.Files.List() {
			fileIDs[i] = f.ID
		}

		if err := scenesFilesTableMgr.replaceJoins(ctx, updatedObject.ID, fileIDs); err != nil {
			return err
		}
	}

	return nil
}

func (qb *SceneStore) Destroy(ctx context.Context, id int) error {
	// must handle image checksums manually
	if err := qb.destroyCover(ctx, id); err != nil {
		return err
	}

	// scene markers should be handled prior to calling destroy
	// galleries should be handled prior to calling destroy

	return qb.tableMgr.destroyExisting(ctx, []int{id})
}

// returns nil, nil if not found
func (qb *SceneStore) Find(ctx context.Context, id int) (*models.Scene, error) {
	ret, err := qb.find(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return ret, err
}

// FindByIDs finds multiple scenes by their IDs.
// No check is made to see if the scenes exist, and the order of the returned scenes
// is not guaranteed to be the same as the order of the input IDs.
func (qb *SceneStore) FindByIDs(ctx context.Context, ids []int) ([]*models.Scene, error) {
	scenes := make([]*models.Scene, 0, len(ids))

	if len(ids) == 0 {
		return scenes, nil
	}

	table := qb.table()
	if err := batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := qb.selectDataset().Prepared(true).Where(table.Col(idColumn).In(batch))
		unsorted, err := qb.getMany(ctx, q)
		if err != nil {
			return err
		}

		scenes = append(scenes, unsorted...)

		return nil
	}); err != nil {
		return nil, err
	}

	return scenes, nil
}

func (qb *SceneStore) FindMany(ctx context.Context, ids []int) ([]*models.Scene, error) {
	ids, limitErr := visibleIDs(ctx, librarylimit.Scenes, ids)
	if limitErr != nil {
		return nil, limitErr
	}

	scenes := make([]*models.Scene, len(ids))
	positions := sliceutil.KeyPositions(ids)

	if len(ids) == 0 {
		return scenes, nil
	}

	unsorted, err := qb.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	sliceutil.PlaceByKey(scenes, positions, unsorted, func(s *models.Scene) int { return s.ID })

	for i := range scenes {
		if scenes[i] == nil {
			return nil, fmt.Errorf("scene with id %d not found", ids[i])
		}
	}

	return scenes, nil
}

// returns nil, sql.ErrNoRows if not found
func (qb *SceneStore) find(ctx context.Context, id int) (*models.Scene, error) {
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

func (qb *SceneStore) findBySubquery(ctx context.Context, sq *goqu.SelectDataset) ([]*models.Scene, error) {
	table := qb.table()

	q := qb.selectDataset().Where(
		table.Col(idColumn).Eq(
			sq,
		),
	)

	return qb.getMany(ctx, q)
}

// returns nil, sql.ErrNoRows if not found
func (qb *SceneStore) get(ctx context.Context, q *goqu.SelectDataset) (*models.Scene, error) {
	ret, err := qb.getMany(ctx, q)
	if err != nil {
		return nil, err
	}

	if len(ret) == 0 {
		return nil, sql.ErrNoRows
	}

	return ret[0], nil
}

func (qb *SceneStore) getMany(ctx context.Context, q *goqu.SelectDataset) ([]*models.Scene, error) {
	q = librarylimit.Apply(ctx, q, librarylimit.Scenes)

	const single = false
	var ret []*models.Scene
	var lastID int
	if err := queryFunc(ctx, q, single, func(r *sqlx.Rows) error {
		var f sceneQueryRow
		if err := r.StructScan(&f); err != nil {
			return err
		}

		s := f.resolve()
		if s.ID == lastID {
			return fmt.Errorf("internal error: multiple rows returned for single scene id %d", s.ID)
		}
		lastID = s.ID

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

// loadUserData sets the current user's data on the provided scenes.
func (qb *SceneStore) loadUserData(ctx context.Context, scenes []*models.Scene) error {
	if _, ok := models.UserIDFromContext(ctx); !ok || len(scenes) == 0 {
		return nil
	}

	byID := make(map[int]*models.Scene, len(scenes))
	ids := make([]int, len(scenes))
	for i, s := range scenes {
		byID[s.ID] = s
		ids[i] = s.ID
	}

	return batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := sceneUserData.selectForUser(ctx, batch)
		const single = false
		return queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var r sceneUserDataRow
			if err := rows.StructScan(&r); err != nil {
				return err
			}

			if s := byID[r.SceneID]; s != nil {
				r.apply(s)
			}
			return nil
		})
	})
}

func (qb *SceneStore) GetFiles(ctx context.Context, id int) ([]*models.VideoFile, error) {
	fileIDs, err := sceneRepository.files.get(ctx, id)
	if err != nil {
		return nil, err
	}

	// use fileStore to load files
	files, err := qb.repo.File.Find(ctx, fileIDs...)
	if err != nil {
		return nil, err
	}

	ret := make([]*models.VideoFile, len(files))
	for i, f := range files {
		var ok bool
		ret[i], ok = f.(*models.VideoFile)
		if !ok {
			return nil, fmt.Errorf("expected file to be *file.VideoFile not %T", f)
		}
	}

	return ret, nil
}

func (qb *SceneStore) GetManyFileIDs(ctx context.Context, ids []int) ([][]models.FileID, error) {
	const primaryOnly = false
	return sceneRepository.files.getMany(ctx, ids, primaryOnly)
}

func (qb *SceneStore) FindByFileID(ctx context.Context, fileID models.FileID) ([]*models.Scene, error) {
	sq := dialect.From(scenesFilesJoinTable).Select(scenesFilesJoinTable.Col(sceneIDColumn)).Where(
		scenesFilesJoinTable.Col(fileIDColumn).Eq(fileID),
	)

	ret, err := qb.findBySubquery(ctx, sq)
	if err != nil {
		return nil, fmt.Errorf("getting scenes by file id %d: %w", fileID, err)
	}

	return ret, nil
}

func (qb *SceneStore) GetManyIDsByFileIDs(ctx context.Context, fileIDs []models.FileID) ([][]int, error) {
	sq := dialect.From(scenesFilesJoinTable).Select(scenesFilesJoinTable.Col(sceneIDColumn), scenesFilesJoinTable.Col(fileIDColumn)).Where(
		scenesFilesJoinTable.Col(fileIDColumn).In(fileIDs),
	)

	sql, args, err := sq.ToSQL()
	if err != nil {
		return nil, fmt.Errorf("building query: %w", err)
	}

	var results []struct {
		SceneID int           `db:"scene_id"`
		FileID  models.FileID `db:"file_id"`
	}

	if err := querySelect(ctx, sql, args, &results); err != nil {
		return nil, fmt.Errorf("getting scenes by file ids %v: %w", fileIDs, err)
	}

	retMap := make(map[models.FileID][]int)
	for _, r := range results {
		retMap[r.FileID] = append(retMap[r.FileID], r.SceneID)
	}

	ret := make([][]int, len(fileIDs))
	for i, id := range fileIDs {
		ret[i] = retMap[id]
	}

	return ret, nil
}

func (qb *SceneStore) FindByPrimaryFileID(ctx context.Context, fileID models.FileID) ([]*models.Scene, error) {
	sq := dialect.From(scenesFilesJoinTable).Select(scenesFilesJoinTable.Col(sceneIDColumn)).Where(
		scenesFilesJoinTable.Col(fileIDColumn).Eq(fileID),
		scenesFilesJoinTable.Col("primary").IsTrue(),
	)

	ret, err := qb.findBySubquery(ctx, sq)
	if err != nil {
		return nil, fmt.Errorf("getting scenes by primary file id %d: %w", fileID, err)
	}

	return ret, nil
}

func (qb *SceneStore) CountByFileID(ctx context.Context, fileID models.FileID) (int, error) {
	joinTable := scenesFilesJoinTable

	q := dialect.Select(goqu.COUNT("*")).From(joinTable).Where(joinTable.Col(fileIDColumn).Eq(fileID))
	return count(ctx, q)
}

func (qb *SceneStore) FindByFingerprints(ctx context.Context, fp []models.Fingerprint) ([]*models.Scene, error) {
	fingerprintTable := fingerprintTableMgr.table

	var ex []exp.Expression

	for _, v := range fp {
		ex = append(ex, goqu.And(
			fingerprintTable.Col("type").Eq(v.Type),
			fingerprintTable.Col("fingerprint").Eq(v.Fingerprint),
		))
	}

	sq := dialect.From(scenesFilesJoinTable).
		InnerJoin(
			fingerprintTable,
			goqu.On(fingerprintTable.Col(fileIDColumn).Eq(scenesFilesJoinTable.Col(fileIDColumn))),
		).
		Select(scenesFilesJoinTable.Col(sceneIDColumn)).Where(goqu.Or(ex...))

	ret, err := qb.findBySubquery(ctx, sq)
	if err != nil {
		return nil, fmt.Errorf("getting scenes by fingerprints: %w", err)
	}

	return ret, nil
}

func (qb *SceneStore) FindByChecksum(ctx context.Context, checksum string) ([]*models.Scene, error) {
	return qb.FindByFingerprints(ctx, []models.Fingerprint{
		{
			Type:        models.FingerprintTypeMD5,
			Fingerprint: checksum,
		},
	})
}

func (qb *SceneStore) FindByOSHash(ctx context.Context, oshash string) ([]*models.Scene, error) {
	return qb.FindByFingerprints(ctx, []models.Fingerprint{
		{
			Type:        models.FingerprintTypeOshash,
			Fingerprint: oshash,
		},
	})
}

func (qb *SceneStore) FindByPath(ctx context.Context, p string) ([]*models.Scene, error) {
	filesTable := fileTableMgr.table
	foldersTable := folderTableMgr.table
	basename := filepath.Base(p)
	dir := filepath.Dir(p)

	sq := dialect.From(scenesFilesJoinTable).InnerJoin(
		filesTable,
		goqu.On(filesTable.Col(idColumn).Eq(scenesFilesJoinTable.Col(fileIDColumn))),
	).InnerJoin(
		foldersTable,
		goqu.On(foldersTable.Col(idColumn).Eq(filesTable.Col("parent_folder_id"))),
	).Select(scenesFilesJoinTable.Col(sceneIDColumn))

	if pathHasWildcard(basename) || pathHasWildcard(dir) {
		sq = sq.Where(
			pathLike(foldersTable.Col("path"), dir),
			pathLike(filesTable.Col("basename"), basename),
		)
	} else {
		sq = sq.Where(
			pathEqNoCase(foldersTable.Col("path"), dir),
			pathEqNoCase(filesTable.Col("basename"), basename),
		)
	}

	ret, err := qb.findBySubquery(ctx, sq)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getting scene by path %s: %w", p, err)
	}

	return ret, nil
}

func (qb *SceneStore) FindByPerformerID(ctx context.Context, performerID int) ([]*models.Scene, error) {
	sq := dialect.From(scenesPerformersJoinTable).Select(scenesPerformersJoinTable.Col(sceneIDColumn)).Where(
		scenesPerformersJoinTable.Col(performerIDColumn).Eq(performerID),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting scenes for performer %d: %w", performerID, err)
	}

	return ret, nil
}

func (qb *SceneStore) FindByGalleryID(ctx context.Context, galleryID int) ([]*models.Scene, error) {
	sq := dialect.From(galleriesScenesJoinTable).Select(galleriesScenesJoinTable.Col(sceneIDColumn)).Where(
		galleriesScenesJoinTable.Col(galleryIDColumn).Eq(galleryID),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting scenes for gallery %d: %w", galleryID, err)
	}

	return ret, nil
}

// GetManyGroupSceneCount counts direct scenes for each group, in input order.
func (qb *SceneStore) GetManyGroupSceneCount(ctx context.Context, groupIDs []int) ([]int, error) {
	ret := make([]int, len(groupIDs))
	if len(groupIDs) == 0 {
		return ret, nil
	}
	joinTable := scenesGroupsJoinTable
	q := dialect.From(joinTable).InnerJoin(goqu.T(sceneTable), goqu.On(
		goqu.T(sceneTable).Col(idColumn).Eq(joinTable.Col(sceneIDColumn)),
	)).Select(joinTable.Col(groupIDColumn), goqu.COUNT("*").As("count")).
		Where(joinTable.Col(groupIDColumn).In(groupIDs)).GroupBy(joinTable.Col(groupIDColumn))
	q = librarylimit.Apply(ctx, q, librarylimit.Scenes)
	counts := make(map[int]int, len(groupIDs))
	const single = false
	if err := queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
		var id, count int
		if err := rows.Scan(&id, &count); err != nil {
			return err
		}
		counts[id] = count
		return nil
	}); err != nil {
		return nil, err
	}
	for i, id := range groupIDs {
		ret[i] = counts[id]
	}
	return ret, nil
}

func (qb *SceneStore) CountByPerformerID(ctx context.Context, performerID int) (int, error) {
	joinTable := scenesPerformersJoinTable

	q := dialect.Select(goqu.COUNT("*")).From(joinTable).Where(joinTable.Col(performerIDColumn).Eq(performerID))
	return count(ctx, q)
}

func (qb *SceneStore) OCountByPerformerID(ctx context.Context, performerID int) (int, error) {
	table := qb.table()
	joinTable := scenesPerformersJoinTable
	oHistoryTable := goqu.T(scenesODatesTable)

	q := dialect.Select(goqu.COUNT("*")).From(table).InnerJoin(
		oHistoryTable,
		goqu.On(
			table.Col(idColumn).Eq(oHistoryTable.Col(sceneIDColumn)),
			oHistoryTable.Col(userIDColumn).Eq(currentUserID(ctx)),
		),
	).InnerJoin(
		joinTable,
		goqu.On(
			table.Col(idColumn).Eq(joinTable.Col(sceneIDColumn)),
		),
	).Where(joinTable.Col(performerIDColumn).Eq(performerID))

	var ret int
	if err := querySimple(ctx, q, &ret); err != nil {
		return 0, err
	}

	return ret, nil
}

func (qb *SceneStore) OCountByGroupID(ctx context.Context, groupID int) (int, error) {
	table := qb.table()
	joinTable := scenesGroupsJoinTable
	oHistoryTable := goqu.T(scenesODatesTable)

	q := dialect.Select(goqu.COUNT("*")).From(table).InnerJoin(
		oHistoryTable,
		goqu.On(
			table.Col(idColumn).Eq(oHistoryTable.Col(sceneIDColumn)),
			oHistoryTable.Col(userIDColumn).Eq(currentUserID(ctx)),
		),
	).InnerJoin(
		joinTable,
		goqu.On(
			table.Col(idColumn).Eq(joinTable.Col(sceneIDColumn)),
		),
	).Where(joinTable.Col(groupIDColumn).Eq(groupID))

	var ret int
	if err := querySimple(ctx, q, &ret); err != nil {
		return 0, err
	}

	return ret, nil
}

func (qb *SceneStore) OCountByStudioID(ctx context.Context, studioID int, depth int) (int, error) {
	var ret int

	if depth != 0 {
		return qb.oCountByStudioIDRecursive(ctx, studioID, depth)
	}

	table := qb.table()
	oHistoryTable := goqu.T(scenesODatesTable)

	q := dialect.Select(goqu.COUNT("*")).From(table).InnerJoin(
		oHistoryTable,
		goqu.On(
			table.Col(idColumn).Eq(oHistoryTable.Col(sceneIDColumn)),
			oHistoryTable.Col(userIDColumn).Eq(currentUserID(ctx)),
		),
	).Where(table.Col(studioIDColumn).Eq(studioID))

	if err := querySimple(ctx, q, &ret); err != nil {
		return 0, err
	}

	return ret, nil
}

func (qb *SceneStore) oCountByStudioIDRecursive(ctx context.Context, studioID int, depth int) (int, error) {
	// With no depth limit the level stays 0, so UNION drops a studio it has
	// already found and a loop of parent studios ends (#2217).
	q := `
	WITH RECURSIVE sub_studios AS (
		SELECT id, 0 AS level FROM studios WHERE id = ?
		UNION
		SELECT s.id, CASE WHEN ? < 0 THEN 0 ELSE ss.level + 1 END FROM studios s
		INNER JOIN sub_studios ss ON s.parent_id = ss.id
		WHERE ss.level < ? OR ? < 0
	)
	SELECT COUNT(*) FROM scenes
	INNER JOIN scenes_o_dates ON scenes.id = scenes_o_dates.scene_id AND scenes_o_dates.user_id = ?
	WHERE scenes.studio_id IN (SELECT id FROM sub_studios)`

	rows, err := dbWrapper.QueryxContext(ctx, q, studioID, depth, depth, depth, currentUserID(ctx))
	if err != nil {
		return 0, fmt.Errorf("querying scene o_count by studio: %w", err)
	}
	defer rows.Close()

	var ret int
	for rows.Next() {
		if err := rows.Scan(&ret); err != nil {
			return 0, fmt.Errorf("scanning scene o_count: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterating scene o_count rows: %w", err)
	}
	return ret, nil
}

func (qb *SceneStore) FindByGroupID(ctx context.Context, groupID int) ([]*models.Scene, error) {
	sq := dialect.From(scenesGroupsJoinTable).Select(scenesGroupsJoinTable.Col(sceneIDColumn)).Where(
		scenesGroupsJoinTable.Col(groupIDColumn).Eq(groupID),
	)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil {
		return nil, fmt.Errorf("getting scenes for group %d: %w", groupID, err)
	}

	return ret, nil
}

func (qb *SceneStore) Count(ctx context.Context) (int, error) {
	q := dialect.Select(goqu.COUNT("*")).From(qb.table())
	return count(ctx, q)
}

func (qb *SceneStore) Size(ctx context.Context) (float64, error) {
	// a file shared by several scenes counts once
	fileTable := fileTableMgr.table
	q := dialect.Select(
		goqu.COALESCE(goqu.SUM(fileTable.Col("size")), 0),
	).From(fileTable).Where(
		fileTable.Col(idColumn).In(dialect.From(scenesFilesJoinTable).Select(scenesFilesJoinTable.Col(fileIDColumn))),
	)
	var ret float64
	if err := querySimple(ctx, q, &ret); err != nil {
		return 0, err
	}

	return ret, nil
}

func (qb *SceneStore) Duration(ctx context.Context) (float64, error) {
	videoFileTable := videoFileTableMgr.table

	// a scene that's part of a file adds the length of its part
	q := dialect.Select(
		goqu.L("COALESCE(SUM("+sceneFileDurationSQL+"), 0)"),
	).From(scenesFilesJoinTable).InnerJoin(
		videoFileTable,
		goqu.On(videoFileTable.Col("file_id").Eq(scenesFilesJoinTable.Col("file_id"))),
	)

	var ret float64
	if err := querySimple(ctx, q, &ret); err != nil {
		return 0, err
	}

	return ret, nil
}

func (qb *SceneStore) PlayDuration(ctx context.Context) (float64, error) {
	table := sceneUserData.goquTable()

	q := dialect.Select(goqu.COALESCE(goqu.SUM("play_duration"), 0)).From(table).Where(
		table.Col(userIDColumn).Eq(currentUserID(ctx)),
	)

	var ret float64
	if err := querySimple(ctx, q, &ret); err != nil {
		return 0, err
	}

	return ret, nil
}

// TODO - currently only used by unit test
func (qb *SceneStore) CountByStudioID(ctx context.Context, studioID int) (int, error) {
	table := qb.table()

	q := dialect.Select(goqu.COUNT("*")).From(table).Where(table.Col(studioIDColumn).Eq(studioID))
	return count(ctx, q)
}

func (qb *SceneStore) countMissingFingerprints(ctx context.Context, fpType string) (int, error) {
	fpTable := fingerprintTableMgr.table.As("fingerprints_temp")

	q := dialect.From(scenesFilesJoinTable).LeftJoin(
		fpTable,
		goqu.On(
			scenesFilesJoinTable.Col(fileIDColumn).Eq(fpTable.Col(fileIDColumn)),
			fpTable.Col("type").Eq(fpType),
		),
	).Select(goqu.COUNT(goqu.DISTINCT(scenesFilesJoinTable.Col(sceneIDColumn)))).Where(fpTable.Col("fingerprint").IsNull())

	return count(ctx, q)
}

// CountMissingChecksum returns the number of scenes missing a checksum value.
func (qb *SceneStore) CountMissingChecksum(ctx context.Context) (int, error) {
	return qb.countMissingFingerprints(ctx, "md5")
}

// CountMissingOSHash returns the number of scenes missing an oshash value.
func (qb *SceneStore) CountMissingOSHash(ctx context.Context) (int, error) {
	return qb.countMissingFingerprints(ctx, "oshash")
}

func (qb *SceneStore) Wall(ctx context.Context, q *string) ([]*models.Scene, error) {
	s := ""
	if q != nil {
		s = *q
	}

	table := qb.table()
	qq := qb.selectDataset().Prepared(true).Where(goqu.L("? ILIKE ? ESCAPE '\\'", table.Col("details"), like(s))).Order(goqu.L("RANDOM()").Asc()).Limit(80)
	return qb.getMany(ctx, qq)
}

func (qb *SceneStore) All(ctx context.Context) ([]*models.Scene, error) {
	table := qb.table()
	fileTable := fileTableMgr.table
	folderTable := folderTableMgr.table

	return qb.getMany(ctx, qb.selectDataset().Order(
		folderTable.Col("path").Asc(),
		fileTable.Col("basename").Asc(),
		table.Col("date").Asc(),
	))
}

func (qb *SceneStore) makeQuery(ctx context.Context, sceneFilter *models.SceneFilterType, findFilter *models.FindFilterType) (*queryBuilder, error) {
	if sceneFilter == nil {
		sceneFilter = &models.SceneFilterType{}
	}
	if findFilter == nil {
		findFilter = &models.FindFilterType{}
	}

	query := sceneRepository.newQuery()
	if where, ok := librarylimit.Where(ctx, librarylimit.Scenes); ok {
		query.addWhere(where)
	}
	distinctIDs(&query, sceneTable)

	if q := findFilter.Q; q != nil && *q != "" {
		query.addJoins(
			join{
				table:    scenesFilesTable,
				onClause: "scenes_files.scene_id = scenes.id",
			},
			join{
				table:    fileTable,
				onClause: "scenes_files.file_id = files.id",
			},
			join{
				table:    folderTable,
				onClause: "files.parent_folder_id = folders.id",
			},
			join{
				table:    fingerprintTable,
				onClause: "files_fingerprints.file_id = scenes_files.file_id",
			},
			join{
				table:    sceneMarkerTable,
				onClause: "scene_markers.scene_id = scenes.id",
			},
			// the names performers were credited under
			join{
				table:    performersScenesTable,
				as:       "performers_scenes_search",
				onClause: "performers_scenes_search.scene_id = scenes.id",
			},
		)

		filepathColumn := "COALESCE(folders.path, '') || '" + string(filepath.Separator) + "' || COALESCE(files.basename, '')"
		searchColumns := []string{"scenes.title", "scenes.details", filepathColumn, "files_fingerprints.fingerprint", "scene_markers.title", "performers_scenes_search.credited_as"}
		query.parseQueryString(searchColumns, *q)
	}

	filter := filterBuilderFromHandler(ctx, &sceneFilterHandler{
		sceneFilter: sceneFilter,
	})

	if err := query.addFilter(filter); err != nil {
		return nil, err
	}

	if err := qb.setSceneSort(ctx, &query, findFilter); err != nil {
		return nil, err
	}
	query.pagination = getPagination(findFilter)

	return &query, nil
}

func (qb *SceneStore) Query(ctx context.Context, options models.SceneQueryOptions) (*models.SceneQueryResult, error) {
	query, err := qb.makeQuery(ctx, options.SceneFilter, options.FindFilter)
	if err != nil {
		return nil, err
	}

	result, err := qb.queryGroupedFields(ctx, options, *query)
	if err != nil {
		return nil, fmt.Errorf("error querying aggregate fields: %w", err)
	}

	idsResult, err := query.findIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("error finding IDs: %w", err)
	}

	result.IDs = idsResult
	return result, nil
}

func (qb *SceneStore) queryGroupedFields(ctx context.Context, options models.SceneQueryOptions, query queryBuilder) (*models.SceneQueryResult, error) {
	if !options.Count && !options.TotalDuration && !options.TotalSize {
		// nothing to do - return empty result
		return models.NewSceneQueryResult(qb), nil
	}

	aggregateQuery := sceneRepository.newQuery()

	if options.Count {
		aggregateQuery.addColumn("COUNT(DISTINCT temp.id) as total")
	}

	if options.TotalDuration {
		query.addJoins(
			join{
				table:    scenesFilesTable,
				onClause: "scenes_files.scene_id = scenes.id",
			},
			join{
				table:    videoFileTable,
				onClause: "scenes_files.file_id = video_files.file_id",
			},
		)
		query.addColumn("COALESCE(" + sceneFileDurationSQL + ", 0) as duration")
		aggregateQuery.addColumn("SUM(temp.duration) as duration")
	}

	if options.TotalSize {
		query.addJoins(
			join{
				table:    scenesFilesTable,
				onClause: "scenes_files.scene_id = scenes.id",
			},
			join{
				table:    fileTable,
				onClause: "scenes_files.file_id = files.id",
			},
		)
		query.addColumn("COALESCE(files.size, 0) as size")
		// a file shared by several scenes counts once
		aggregateQuery.addColumn("SUM(CASE WHEN temp.file_row = 1 THEN temp.size ELSE 0 END) as size")
	}

	// #5503 - select the file id so equal-sized/duration files aren't collapsed by DISTINCT
	if options.TotalDuration || options.TotalSize {
		query.addColumn(scenesFilesTable + ".file_id")
	}

	const includeSortPagination = false
	if options.TotalDuration {
		query.addGroupBy("video_files.duration", "scenes_files.start_time", "scenes_files.end_time")
	}
	if options.TotalSize {
		query.addGroupBy("files.size")
	}
	if options.TotalDuration || options.TotalSize {
		query.addGroupBy("scenes_files.file_id")
	}
	aggregateQuery.from = fmt.Sprintf("(%s) as temp", query.toSQL(includeSortPagination))
	if options.TotalSize {
		aggregateQuery.from = fmt.Sprintf("(SELECT temp.*, ROW_NUMBER() OVER (PARTITION BY temp.file_id) AS file_row FROM %s) as temp", aggregateQuery.from)
	}

	out := struct {
		Total    int
		Duration null.Float
		Size     null.Float
	}{}
	if err := sceneRepository.queryStruct(ctx, aggregateQuery.toSQL(includeSortPagination), query.allArgs(), &out); err != nil {
		return nil, err
	}

	ret := models.NewSceneQueryResult(qb)
	ret.Count = out.Total
	ret.TotalDuration = out.Duration.Float64
	ret.TotalSize = out.Size.Float64
	return ret, nil
}

func (qb *SceneStore) QueryCount(ctx context.Context, sceneFilter *models.SceneFilterType, findFilter *models.FindFilterType) (int, error) {
	query, err := qb.makeQuery(ctx, sceneFilter, findFilter)
	if err != nil {
		return 0, err
	}

	return query.executeCount(ctx)
}

var sceneSortOptions = sortOptions{
	"bitrate",
	"created_at",
	"code",
	"date",
	"production_date",
	"file_count",
	"filesize",
	"duration",
	"file_mod_time",
	"framerate",
	"group_scene_number",
	"id",
	"interactive",
	"interactive_speed",
	"last_o_at",
	"last_played_at",
	"movie_scene_number",
	"o_counter",
	"organized",
	"performer_count",
	"play_count",
	"play_duration",
	"resume_time",
	"path",
	"perceptual_similarity",
	"random",
	"rating",
	"favorite",
	"resolution",
	"studio",
	"tag_count",
	"title",
	"updated_at",
	"performer_age",
	"watch_later_at",
}

func (qb *SceneStore) setSceneSort(ctx context.Context, query *queryBuilder, findFilter *models.FindFilterType) error {
	sorts, err := findFilter.GetSorts()
	if err != nil || len(sorts) == 0 {
		return err
	}

	for i, s := range sorts {
		// CVE-2024-32231 - ensure sort is in the list of allowed sorts
		if err := sceneSortOptions.validateSort(s.Sort); err != nil {
			return err
		}

		key := qb.sceneSortKey(ctx, query, s.Sort, s.GetDirection())
		if i < len(sorts)-1 {
			key = sortBeforeAnother(key)
		}
		if i > 0 {
			key = ", " + strings.TrimPrefix(key, " ORDER BY ")
		}
		query.sort += key
	}

	// Whatever the sorting, always use title/id as a final sort
	query.sort += ", COALESCE(scenes.title, CAST(scenes.id as text)) COLLATE \"natural_ci\" ASC"
	query.addGroupBy("scenes.title", "scenes.id")

	return nil
}

// sceneSortKey returns the ORDER BY clause of one scene sort, and adds what it
// needs to the query. The sort must be one of sceneSortOptions.
func (qb *SceneStore) sceneSortKey(ctx context.Context, query *queryBuilder, sort, direction string) string {
	addFileTable := func() {
		query.addJoins(
			join{
				sort:     true,
				table:    scenesFilesTable,
				onClause: "scenes_files.scene_id = scenes.id",
			},
			join{
				sort:     true,
				table:    fileTable,
				onClause: "scenes_files.file_id = files.id",
			},
		)
	}

	addVideoFileTable := func() {
		addFileTable()
		query.addJoins(
			join{
				sort:     true,
				table:    videoFileTable,
				onClause: "video_files.file_id = scenes_files.file_id",
			},
		)
	}

	addFolderTable := func() {
		query.addJoins(
			join{
				sort:     true,
				table:    folderTable,
				onClause: "files.parent_folder_id = folders.id",
			},
		)
	}

	switch sort {
	case "movie_scene_number":
		query.joinSort(groupsScenesTable, "", "scenes.id = groups_scenes.scene_id")
		add, group := getSort("scene_index", direction, groupsScenesTable)
		query.addGroupBy(group...)
		return add
	case "group_scene_number":
		query.joinSort(groupsScenesTable, "scene_group", "scenes.id = scene_group.scene_id")
		add, group := getSort("scene_index", direction, "scene_group")
		query.addGroupBy(group...)
		return add
	case "tag_count":
		return getCountSort(sceneTable, scenesTagsTable, sceneIDColumn, direction)
	case "performer_count":
		return getCountSort(sceneTable, performersScenesTable, sceneIDColumn, direction)
	case "file_count":
		return getCountSort(sceneTable, scenesFilesTable, sceneIDColumn, direction)
	case "path":
		// special handling for path
		addFileTable()
		addFolderTable()
		query.addGroupBy("folders.path", "files.basename")
		return fmt.Sprintf(" ORDER BY COALESCE(folders.path, '') || COALESCE(files.basename, '') COLLATE \"natural_ci\" %s", direction)
	case "perceptual_similarity":
		// special handling for phash
		addFileTable()
		query.addJoins(
			join{
				sort:     true,
				table:    fingerprintTable,
				as:       "fingerprints_phash",
				onClause: "scenes_files.file_id = fingerprints_phash.file_id AND fingerprints_phash.type = 'phash'",
			},
		)

		query.addGroupBy("fingerprints_phash.type", "fingerprints_phash.fingerprint", "files.size")
		return " ORDER BY " + phashColumn("fingerprints_phash") + " " + direction + ", files.size DESC"
	case "bitrate":
		sort = "bit_rate"
		addVideoFileTable()
		add, group := getSort(sort, direction, videoFileTable)
		query.addGroupBy(group...)
		return add
	case "file_mod_time":
		sort = "mod_time"
		addFileTable()
		add, agg := getSort(sort, direction, fileTable)
		query.addGroupBy(agg...)
		return add
	case "framerate":
		sort = "frame_rate"
		addVideoFileTable()
		add, agg := getSort(sort, direction, videoFileTable)
		query.addGroupBy(agg...)
		return add
	case "resolution":
		addVideoFileTable()
		query.addGroupBy(videoFileTable+".width", videoFileTable+".height")
		return fmt.Sprintf(" ORDER BY LEAST(%s.width, %s.height) %s", videoFileTable, videoFileTable, getSortDirection(direction))
	case "filesize":
		return getFileSizeSort(sceneTable, scenesFilesTable, sceneIDColumn, direction)
	case "duration":
		// a part of a file sorts by the part's length
		addVideoFileTable()
		query.addGroupBy("video_files.duration", "scenes_files.start_time", "scenes_files.end_time")
		return " ORDER BY " + sceneFileDurationSQL + " " + getSortDirection(direction)
	case "interactive", "interactive_speed":
		addVideoFileTable()
		add, agg := getSort(sort, direction, videoFileTable)
		query.addGroupBy(agg...)
		return add
	case "title":
		addFileTable()
		addFolderTable()
		query.addGroupBy("scenes.title", "files.basename", "folders.path")
		return " ORDER BY COALESCE(scenes.title, files.basename) COLLATE \"natural_ci\" " + direction + ", folders.path COLLATE \"natural_ci\" " + direction
	case "play_count":
		return getUserCountSort(sceneTable, scenesViewDatesTable, sceneIDColumn, currentUserID(ctx), direction)
	case "last_played_at":
		return fmt.Sprintf(" ORDER BY (SELECT MAX(view_date) FROM %s AS sort WHERE sort.%s = %s.id AND sort.%s = %d) %s", scenesViewDatesTable, sceneIDColumn, sceneTable, userIDColumn, currentUserID(ctx), getSortDirection(direction))
	case "last_o_at":
		return fmt.Sprintf(" ORDER BY (SELECT MAX(o_date) FROM %s AS sort WHERE sort.%s = %s.id AND sort.%s = %d) %s", scenesODatesTable, sceneIDColumn, sceneTable, userIDColumn, currentUserID(ctx), getSortDirection(direction))
	case "o_counter":
		return getUserCountSort(sceneTable, scenesODatesTable, sceneIDColumn, currentUserID(ctx), direction)
	case "performer_age":
		// Looking at the youngest performer by default
		aggregation := "MIN"
		if direction == "DESC" {
			// When sorting by performer_'s age DESC, I should consider the oldest performer instead
			aggregation = "MAX"
		}
		fallback := "NULL"
		if direction == "ASC" {
			// When sorting ascending, NULLs are first by default. Coalescing to the MAX int value supported by sqlite
			fallback = "9223372036854775807"
		}
		return fmt.Sprintf(
			" ORDER BY (SELECT COALESCE(%s((%s::date - performers.birthdate::date)), %s) FROM %s as performers INNER JOIN %s AS aggregation ON performers.id = aggregation.%s AND aggregation.%s = %s.id) %s",
			aggregation,
			sceneAgeDateExpr,
			fallback,
			performerTable,
			performersScenesTable,
			performerIDColumn,
			sceneIDColumn,
			sceneTable,
			getSortDirection(direction),
		)
	case "studio":
		query.joinSort(studioTable, "", "scenes.studio_id = studios.id")
		add, agg := getSort("name", direction, studioTable)
		query.addGroupBy(agg...)
		return add
	case "favorite":
		sceneUserData.joinSort(ctx, query)
		return " ORDER BY " + sceneUserData.columnOrDefault(sort, "false") + " " + getSortDirection(direction)
	case "rating":
		sceneUserData.joinSort(ctx, query)
		add, agg := getSort(sort, direction, scenesUserDataTable)
		query.addGroupBy(agg...)
		return add
	case "watch_later_at":
		sceneUserData.joinSort(ctx, query)
		add, agg := getSort(sort, direction, scenesUserDataTable)
		query.addGroupBy(agg...)
		return add
	case "resume_time", "play_duration":
		sceneUserData.joinSort(ctx, query)
		query.addGroupBy("scenes_user_data.resume_time", "scenes_user_data.play_duration")
		return " ORDER BY " + sceneUserData.columnOrDefault(sort, "0") + " " + getSortDirection(direction)
	default:
		add, agg := getSort(sort, direction, "scenes")
		query.addGroupBy(agg...)
		return add
	}
}

func (qb *SceneStore) SaveActivity(ctx context.Context, id int, resumeTime *float64, playDuration *float64) (bool, error) {
	if err := qb.tableMgr.checkIDExists(ctx, id); err != nil {
		return false, err
	}

	values := goqu.Record{}
	updates := goqu.Record{}

	if resumeTime != nil {
		values["resume_time"] = *resumeTime
		updates["resume_time"] = goqu.I("excluded.resume_time")
	}

	if playDuration != nil {
		values["play_duration"] = *playDuration
		updates["play_duration"] = goqu.L("scenes_user_data.play_duration + excluded.play_duration")
	}

	if err := sceneUserData.upsertWith(ctx, id, values, updates); err != nil {
		return false, err
	}

	return true, nil
}

func (qb *SceneStore) ResetActivity(ctx context.Context, id int, resetResume bool, resetDuration bool) (bool, error) {
	if err := qb.tableMgr.checkIDExists(ctx, id); err != nil {
		return false, err
	}

	values := goqu.Record{}

	if resetResume {
		values["resume_time"] = 0.0
	}

	if resetDuration {
		values["play_duration"] = 0.0
	}

	if err := sceneUserData.upsert(ctx, id, values); err != nil {
		return false, err
	}

	return true, nil
}

// MergeUserData moves the per-user data of all users from the source scenes to the destination scene.
// History is moved if the corresponding include flag is set.
// For each user, the destination rating and resume time are kept if set, otherwise the source values are used.
// Play durations are added together.
func (qb *SceneStore) MergeUserData(ctx context.Context, destinationID int, sourceIDs []int, includeViewHistory bool, includeOHistory bool) error {
	if len(sourceIDs) == 0 {
		return nil
	}

	moveHistory := func(tableName string) error {
		table := goqu.T(tableName)
		q := dialect.Update(table).Set(goqu.Record{sceneIDColumn: destinationID}).Where(table.Col(sceneIDColumn).In(sourceIDs))
		if _, err := exec(ctx, q); err != nil {
			return fmt.Errorf("moving %s: %w", tableName, err)
		}
		return nil
	}

	if includeViewHistory {
		if err := moveHistory(scenesViewDatesTable); err != nil {
			return err
		}
	}

	if includeOHistory {
		if err := moveHistory(scenesODatesTable); err != nil {
			return err
		}
	}

	table := sceneUserData.goquTable()
	for _, sourceID := range sourceIDs {
		q := dialect.Insert(table).Cols(sceneIDColumn, userIDColumn, "rating", "favorite", "resume_time", "play_duration", "watch_later_at").FromQuery(
			dialect.From(table).Select(
				goqu.V(destinationID),
				table.Col(userIDColumn),
				table.Col("rating"),
				table.Col("favorite"),
				table.Col("resume_time"),
				table.Col("play_duration"),
				table.Col("watch_later_at"),
			).Where(table.Col(sceneIDColumn).Eq(sourceID)),
		).OnConflict(goqu.DoUpdate(sceneIDColumn+", "+userIDColumn, goqu.Record{
			"rating":        goqu.L("COALESCE(scenes_user_data.rating, excluded.rating)"),
			"resume_time":   goqu.L("CASE WHEN scenes_user_data.resume_time = 0 THEN excluded.resume_time ELSE scenes_user_data.resume_time END"),
			"play_duration": goqu.L("scenes_user_data.play_duration + excluded.play_duration"),
			"favorite":      goqu.L("scenes_user_data.favorite OR excluded.favorite"),
			// on the list if one of them was, since the first time
			"watch_later_at": goqu.L("LEAST(scenes_user_data.watch_later_at, excluded.watch_later_at)"),
		}))

		if _, err := exec(ctx, q); err != nil {
			return fmt.Errorf("merging %s: %w", scenesUserDataTable, err)
		}

	}
	return nil
}

func (qb *SceneStore) GetURLs(ctx context.Context, sceneID int) ([]string, error) {
	return scenesURLsTableMgr.get(ctx, sceneID)
}

func (qb *SceneStore) GetLockedFields(ctx context.Context, sceneID int) ([]models.SceneLockableField, error) {
	v, err := scenesLockedFieldsTableMgr.get(ctx, sceneID)
	if err != nil {
		return nil, err
	}
	return sliceutil.Map(v, func(f string) models.SceneLockableField { return models.SceneLockableField(f) }), nil
}

func lockedFieldStrings(v []models.SceneLockableField) []string {
	return sliceutil.Map(v, models.SceneLockableField.String)
}

func (qb *SceneStore) GetCover(ctx context.Context, sceneID int) ([]byte, error) {
	return qb.GetImage(ctx, sceneID, sceneCoverBlobColumn)
}

func (qb *SceneStore) HasCover(ctx context.Context, sceneID int) (bool, error) {
	return qb.HasImage(ctx, sceneID, sceneCoverBlobColumn)
}

func (qb *SceneStore) UpdateCover(ctx context.Context, sceneID int, image []byte) error {
	if err := qb.UpdateImage(ctx, sceneID, sceneCoverBlobColumn, image); err != nil {
		return err
	}
	// Cover writes from uploads, scraping and imports are protected by default.
	// The generator marks its own write explicitly in the same transaction.
	_, err := dbWrapper.Exec(ctx, "UPDATE scenes SET cover_generated = false WHERE id = ?", sceneID)
	return err
}

func (qb *SceneStore) destroyCover(ctx context.Context, sceneID int) error {
	return qb.DestroyImage(ctx, sceneID, sceneCoverBlobColumn)
}

func (qb *SceneStore) AssignFiles(ctx context.Context, sceneID int, fileIDs []models.FileID) error {
	// assuming a file can only be assigned to a single scene
	if err := scenesFilesTableMgr.destroyJoins(ctx, fileIDs); err != nil {
		return err
	}

	// assign primary only if destination has no files
	existingFileIDs, err := sceneRepository.files.get(ctx, sceneID)
	if err != nil {
		return err
	}

	firstPrimary := len(existingFileIDs) == 0
	return scenesFilesTableMgr.insertJoins(ctx, sceneID, firstPrimary, fileIDs)
}

func (qb *SceneStore) GetGroups(ctx context.Context, id int) (ret []models.GroupsScenes, err error) {
	ret = []models.GroupsScenes{}

	if err := sceneRepository.groups.getAll(ctx, id, func(rows *sqlx.Rows) error {
		var ms groupsScenesRow
		if err := rows.StructScan(&ms); err != nil {
			return err
		}

		ret = append(ret, ms.resolve(id))
		return nil
	}); err != nil {
		return nil, err
	}

	return ret, nil
}

func (qb *SceneStore) AddFileID(ctx context.Context, id int, fileID models.FileID) error {
	const firstPrimary = false
	return scenesFilesTableMgr.insertJoins(ctx, id, firstPrimary, []models.FileID{fileID})
}

func (qb *SceneStore) GetPerformerIDs(ctx context.Context, id int) ([]int, error) {
	return sceneRepository.performers.getIDs(ctx, id)
}

func (qb *SceneStore) GetTagIDs(ctx context.Context, id int) ([]int, error) {
	return sceneRepository.tags.getIDs(ctx, id)
}

func (qb *SceneStore) GetGalleryIDs(ctx context.Context, id int) ([]int, error) {
	return sceneRepository.galleries.getIDs(ctx, id)
}

func (qb *SceneStore) AddGalleryIDs(ctx context.Context, sceneID int, galleryIDs []int) error {
	return scenesGalleriesTableMgr.addJoins(ctx, sceneID, galleryIDs)
}

func (qb *SceneStore) GetStashIDs(ctx context.Context, sceneID int) ([]models.StashID, error) {
	return sceneRepository.stashIDs.get(ctx, sceneID)
}

// QueueFingerprintSubmissions marks the fingerprints of sceneIDs as pending
// submission to endpoint. Scenes without a stash ID for endpoint are ignored.
func (qb *SceneStore) QueueFingerprintSubmissions(ctx context.Context, endpoint string, sceneIDs []int) error {
	if len(sceneIDs) == 0 {
		return nil
	}
	userID, ok := models.UserIDFromContext(ctx)
	if !ok {
		return errNoCurrentUser
	}

	t := scenesStashIDsJoinTable
	return batchExec(sceneIDs, defaultBatchSize, func(batch []int) error {
		matches := dialect.From(t).Select(goqu.V(userID), t.Col("endpoint"), t.Col(sceneIDColumn)).
			Where(t.Col("endpoint").Eq(endpoint), t.Col(sceneIDColumn).In(batch))
		if where, limited := librarylimit.Where(ctx, librarylimit.Scenes); limited {
			visible := dialect.From(sceneTable).Select(idColumn).Where(goqu.L(where))
			matches = matches.Where(t.Col(sceneIDColumn).In(visible))
		}

		q := dialect.Insert("pending_fingerprint_submissions").
			Cols(userIDColumn, "endpoint", sceneIDColumn).
			FromQuery(matches).OnConflict(goqu.DoNothing()).Prepared(true)
		if _, err := exec(ctx, q); err != nil {
			return fmt.Errorf("queueing fingerprint submissions: %w", err)
		}
		return nil
	})
}

// Clear only rows still linked to the match that was submitted. The user may
// have re-matched this scene and queued it again while the job was running.
func (qb *SceneStore) ClearFingerprintSubmissions(ctx context.Context, endpoint string, stashIDs map[int]string) error {
	userID, ok := models.UserIDFromContext(ctx)
	if !ok {
		return errNoCurrentUser
	}

	t := scenesStashIDsJoinTable
	p := goqu.T("pending_fingerprint_submissions")
	for sceneID, stashID := range stashIDs {
		current := dialect.From(t).Select(t.Col(sceneIDColumn)).Where(
			t.Col("endpoint").Eq(endpoint),
			t.Col(sceneIDColumn).Eq(sceneID),
			t.Col("stash_id").Eq(stashID),
		)
		q := dialect.Delete(p).Prepared(true).Where(
			p.Col(userIDColumn).Eq(userID),
			p.Col("endpoint").Eq(endpoint),
			p.Col(sceneIDColumn).In(current),
		)
		if _, err := exec(ctx, q); err != nil {
			return fmt.Errorf("clearing fingerprint submissions: %w", err)
		}
	}
	return nil
}

func (qb *SceneStore) pendingFingerprintsQuery(ctx context.Context, endpoint string) *goqu.SelectDataset {
	p := goqu.T("pending_fingerprint_submissions")
	q := dialect.From(p).Prepared(true).Where(
		p.Col(userIDColumn).Eq(currentUserID(ctx)),
		p.Col("endpoint").Eq(endpoint),
	)
	if where, limited := librarylimit.Where(ctx, librarylimit.Scenes); limited {
		visible := dialect.From(sceneTable).Select(idColumn).Where(goqu.L(where))
		q = q.Where(p.Col(sceneIDColumn).In(visible))
	}
	return q
}

// FindPendingFingerprintSubmissions returns each queued scene ID and its current stash-box match.
func (qb *SceneStore) FindPendingFingerprintSubmissions(ctx context.Context, endpoint string) (map[int]string, error) {
	p := goqu.T("pending_fingerprint_submissions")
	t := scenesStashIDsJoinTable
	q := qb.pendingFingerprintsQuery(ctx, endpoint).
		Join(t, goqu.On(t.Col(sceneIDColumn).Eq(p.Col(sceneIDColumn)), t.Col("endpoint").Eq(p.Col("endpoint")))).
		Select(p.Col(sceneIDColumn), t.Col("stash_id"))
	const single = false
	ret := make(map[int]string)
	if err := queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
		var id int
		var stashID string
		if err := rows.Scan(&id, &stashID); err != nil {
			return err
		}
		ret[id] = stashID
		return nil
	}); err != nil {
		return nil, fmt.Errorf("finding pending fingerprint submissions: %w", err)
	}
	return ret, nil
}

// CountPendingFingerprintSubmissions returns the number of scenes with fingerprints pending submission to endpoint.
func (qb *SceneStore) CountPendingFingerprintSubmissions(ctx context.Context, endpoint string) (int, error) {
	return count(ctx, qb.pendingFingerprintsQuery(ctx, endpoint).Select(goqu.COUNT("*")))
}

func (qb *SceneStore) FindDuplicates(ctx context.Context, distance int, durationDiff float64, filter *models.SceneFilterType, stashID bool, rejected []models.ScenePair) ([][]*models.Scene, error) {
	if stashID {
		return qb.findDuplicatesByStashID(ctx, filter)
	}

	var dupeIds [][]int

	query, err := qb.makeQuery(ctx, filter, nil)
	if err != nil {
		return nil, err
	}

	// Add necessary joins for duplicate checking
	query.pagination = nil
	query.addJoins(
		join{
			table:    scenesFilesTable,
			onClause: "scenes.id = scenes_files.scene_id",
		},
		join{
			table:    fileTable,
			onClause: "scenes_files.file_id = files.id",
		},
		join{
			table:    fingerprintTable,
			onClause: "scenes_files.file_id = files_fingerprints.file_id AND files_fingerprints.type = 'phash'",
		},
		join{
			table:    videoFileTable,
			onClause: "files.id = video_files.file_id",
		},
	)
	// a scene that's part of a file has the fingerprints of the whole of it, so it isn't
	// compared with other scenes
	query.addWhere(sceneUsesWholeFileWhere)

	query.addGroupBy("video_files.duration", "files.size", "files_fingerprints.fingerprint")
	if distance == 0 {
		query.columns = []string{
			"scenes.id as scene_id",
			"video_files.duration as file_duration",
			"files.size as file_size",
			"files_fingerprints.fingerprint as phash",
			"abs(max(video_files.duration) OVER (PARTITION by files_fingerprints.fingerprint) - video_files.duration) as durationDiff",
		}

		sqlStr := query.toSQL(false)

		finalQuery := `
SELECT string_agg(DISTINCT scene_id::text, ',') as ids
FROM (` + sqlStr + `)
WHERE phash IS NOT NULL
    AND (durationDiff <= ?
    OR ? < 0)  -- Always TRUE if the parameter is negative.
               -- That will disable the durationDiff checking.
GROUP BY phash
HAVING COUNT(phash) > 1
	AND COUNT(DISTINCT scene_id) > 1
ORDER BY SUM(file_size) DESC;
`

		var ids []string
		args := append(query.allArgs(), durationDiff, durationDiff)
		if err := dbWrapper.Select(ctx, &ids, finalQuery, args...); err != nil {
			return nil, err
		}

		for _, id := range ids {
			strIds := strings.Split(id, ",")
			var sceneIds []int
			for _, strId := range strIds {
				if intId, err := strconv.Atoi(strId); err == nil {
					sceneIds = sliceutil.AppendUnique(sceneIds, intId)
				}
			}
			// filter out
			if len(sceneIds) > 1 {
				dupeIds = append(dupeIds, sceneIds)
			}
		}
	} else {
		query.columns = []string{
			"scenes.id as id",
			"files_fingerprints.fingerprint as phash",
			"video_files.duration as duration",
		}
		query.addWhere("files_fingerprints.fingerprint IS NOT NULL")
		query.sort = " ORDER BY files.size DESC"

		sqlStr := query.toSQL(true)

		var hashes []*utils.Phash

		if err := sceneRepository.queryFunc(ctx, sqlStr, query.allArgs(), false, func(rows *sqlx.Rows) error {
			phash := utils.Phash{
				Bucket:   -1,
				Duration: -1,
			}
			if err := rows.StructScan(&phash); err != nil {
				return err
			}

			hashes = append(hashes, &phash)
			return nil
		}); err != nil {
			return nil, err
		}

		dupeIds = utils.FindDuplicates(hashes, distance, durationDiff, models.ScenePairFilter(rejected))
	}

	var duplicates [][]*models.Scene
	for _, sceneIds := range dupeIds {
		if scenes, err := qb.FindMany(ctx, sceneIds); err == nil {
			duplicates = append(duplicates, scenes)
		}
	}

	sortByPath(duplicates)

	return duplicates, nil
}

// findDuplicatesByStashID groups filtered scenes by endpoint and ID, including
// scenes without files or generated phashes.
func (qb *SceneStore) findDuplicatesByStashID(ctx context.Context, filter *models.SceneFilterType) ([][]*models.Scene, error) {
	query, err := qb.makeQuery(ctx, filter, nil)
	if err != nil {
		return nil, err
	}
	query.columns = []string{"scenes.id"}
	sqlStr := `SELECT string_agg(DISTINCT scene_id::text, ',') AS ids
FROM scene_stash_ids
WHERE scene_id IN (` + query.toSQL(false) + `)
GROUP BY endpoint, stash_id
HAVING COUNT(DISTINCT scene_id) > 1
ORDER BY endpoint, stash_id`
	var groups []string
	if err := dbWrapper.Select(ctx, &groups, sqlStr, query.allArgs()...); err != nil {
		return nil, err
	}
	var duplicates [][]*models.Scene
	for _, group := range groups {
		var ids []int
		for _, id := range strings.Split(group, ",") {
			parsed, err := strconv.Atoi(id)
			if err != nil {
				return nil, err
			}
			ids = append(ids, parsed)
		}
		scenes, err := qb.FindMany(ctx, ids)
		if err != nil {
			return nil, err
		}
		duplicates = append(duplicates, scenes)
	}
	sortByPath(duplicates)
	return duplicates, nil
}

func sortByPath(scenes [][]*models.Scene) {
	lessFunc := func(i int, j int) bool {
		firstPathI := getFirstPath(scenes[i])
		firstPathJ := getFirstPath(scenes[j])
		return firstPathI < firstPathJ
	}
	sort.SliceStable(scenes, lessFunc)
}

func getFirstPath(scenes []*models.Scene) string {
	var firstPath string
	for i, scene := range scenes {
		if i == 0 || scene.Path < firstPath {
			firstPath = scene.Path
		}
	}
	return firstPath
}
