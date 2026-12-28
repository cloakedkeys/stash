package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"
	"gopkg.in/guregu/null.v4"
	"gopkg.in/guregu/null.v4/zero"

	"github.com/stashapp/stash/pkg/librarylimit"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil"
)

const (
	tagTable        = "tags"
	tagIDColumn     = "tag_id"
	tagAliasesTable = "tag_aliases"
	tagAliasColumn  = "alias"

	tagImageBlobColumn = "image_blob"

	tagRelationsTable = "tags_relations"
	tagParentIDColumn = "parent_id"
	tagChildIDColumn  = "child_id"

	tagsUserDataTable = "tags_user_data"
)

var tagUserData = userDataTable{
	table:       tagsUserDataTable,
	idColumn:    tagIDColumn,
	objectTable: tagTable,
}

type tagRow struct {
	ID              int         `db:"id" goqu:"skipinsert"`
	Name            null.String `db:"name"` // TODO: make schema non-nullable
	SortName        zero.String `db:"sort_name"`
	Description     zero.String `db:"description"`
	IgnoreAutoTag   bool        `db:"ignore_auto_tag"`
	Color           zero.String `db:"color"`
	HideFromPickers bool        `db:"hide_from_pickers"`
	Rating          null.Int    `db:"rating"`
	CreatedAt       Timestamp   `db:"created_at"`
	UpdatedAt       Timestamp   `db:"updated_at"`
	Organized       bool        `db:"organized"`

	// not used in resolutions or updates
	ImageBlob zero.String `db:"image_blob"`
}

func (r *tagRow) fromTag(o models.Tag) {
	r.ID = o.ID
	r.Name = null.StringFrom(o.Name)
	r.SortName = zero.StringFrom((o.SortName))
	r.Description = zero.StringFrom(o.Description)
	r.IgnoreAutoTag = o.IgnoreAutoTag
	r.Color = zero.StringFrom(o.Color)
	r.HideFromPickers = o.HideFromPickers
	r.Organized = o.Organized
	r.Rating = intFromPtr(o.Rating)
	r.CreatedAt = Timestamp{Timestamp: o.CreatedAt}
	r.UpdatedAt = Timestamp{Timestamp: o.UpdatedAt}
}

func (r *tagRow) resolve() *models.Tag {
	ret := &models.Tag{
		ID:              r.ID,
		Name:            r.Name.String,
		SortName:        r.SortName.String,
		Description:     r.Description.String,
		IgnoreAutoTag:   r.IgnoreAutoTag,
		Color:           r.Color.String,
		HideFromPickers: r.HideFromPickers,
		Rating:          nullIntPtr(r.Rating),
		CreatedAt:       r.CreatedAt.Timestamp.UTC(),
		UpdatedAt:       r.UpdatedAt.Timestamp.UTC(),
		Organized:       r.Organized,
	}

	return ret
}

type tagPathRow struct {
	tagRow
	Path string `db:"path"`
}

func (r *tagPathRow) resolve() *models.TagPath {
	ret := &models.TagPath{
		Tag:  *r.tagRow.resolve(),
		Path: r.Path,
	}

	return ret
}

// tagUserDataRow is a row of a user's data for a tag.
type tagUserDataRow struct {
	TagID    int  `db:"tag_id"`
	UserID   int  `db:"user_id"`
	Favorite bool `db:"favorite"`
}

func (r tagUserDataRow) apply(t *models.Tag) {
	t.Favorite = r.Favorite
}

func tagUserDataRecord(o models.Tag) goqu.Record {
	return goqu.Record{
		"favorite": o.Favorite,
	}
}

func tagUserDataPartialRecord(o models.TagPartial) goqu.Record {
	r := updateRecord{
		Record: make(exp.Record),
	}
	r.setBool("favorite", o.Favorite)
	return goqu.Record(r.Record)
}

type tagRowRecord struct {
	updateRecord
}

func (r *tagRowRecord) fromPartial(o models.TagPartial) {
	r.setString("name", o.Name)
	r.setNullString("sort_name", o.SortName)
	r.setNullString("description", o.Description)
	r.setBool("ignore_auto_tag", o.IgnoreAutoTag)
	r.setNullString("color", o.Color)
	r.setBool("hide_from_pickers", o.HideFromPickers)
	r.setBool("organized", o.Organized)
	r.setNullInt("rating", o.Rating)
	r.setTimestamp("created_at", o.CreatedAt)
	r.setTimestamp("updated_at", o.UpdatedAt)
}

type tagRepositoryType struct {
	repository

	aliases  stringRepository
	stashIDs stashIDRepository

	scenes     joinRepository
	audios     joinRepository
	images     joinRepository
	galleries  joinRepository
	groups     joinRepository
	performers joinRepository
	studios    joinRepository
}

var (
	tagRepository = tagRepositoryType{
		repository: repository{
			tableName: tagTable,
			idColumn:  idColumn,
		},
		aliases: stringRepository{
			repository: repository{
				tableName: tagAliasesTable,
				idColumn:  tagIDColumn,
			},
			stringColumn: tagAliasColumn,
		},
		stashIDs: stashIDRepository{
			repository{
				tableName: "tag_stash_ids",
				idColumn:  tagIDColumn,
			},
		},
		scenes: joinRepository{
			repository: repository{
				tableName: scenesTagsTable,
				idColumn:  tagIDColumn,
			},
			fkColumn:     sceneIDColumn,
			foreignTable: sceneTable,
		},
		audios: joinRepository{
			repository: repository{
				tableName: audiosTagsTable,
				idColumn:  tagIDColumn,
			},
			fkColumn:     audioIDColumn,
			foreignTable: audioTable,
		},
		images: joinRepository{
			repository: repository{
				tableName: imagesTagsTable,
				idColumn:  tagIDColumn,
			},
			fkColumn:     imageIDColumn,
			foreignTable: imageTable,
		},
		galleries: joinRepository{
			repository: repository{
				tableName: galleriesTagsTable,
				idColumn:  tagIDColumn,
			},
			fkColumn:     galleryIDColumn,
			foreignTable: galleryTable,
		},
		groups: joinRepository{
			repository: repository{
				tableName: groupsTagsTable,
				idColumn:  tagIDColumn,
			},
			fkColumn:     groupIDColumn,
			foreignTable: groupTable,
		},
		performers: joinRepository{
			repository: repository{
				tableName: performersTagsTable,
				idColumn:  tagIDColumn,
			},
			fkColumn:     performerIDColumn,
			foreignTable: performerTable,
		},
		studios: joinRepository{
			repository: repository{
				tableName: studiosTagsTable,
				idColumn:  tagIDColumn,
			},
			fkColumn:     studioIDColumn,
			foreignTable: studioTable,
		},
	}
)

type TagStore struct {
	blobJoinQueryBuilder
	customFieldsStore

	tableMgr *table
}

func NewTagStore(blobStore *BlobStore) *TagStore {
	return &TagStore{
		blobJoinQueryBuilder: blobJoinQueryBuilder{
			blobStore: blobStore,
			joinTable: tagTable,
		},
		customFieldsStore: customFieldsStore{
			table: tagsCustomFieldsTable,
			fk:    tagsCustomFieldsTable.Col(tagIDColumn),
		},
		tableMgr: tagTableMgr,
	}
}

func (qb *TagStore) table() exp.IdentifierExpression {
	return qb.tableMgr.table
}

func (qb *TagStore) selectDataset() *goqu.SelectDataset {
	return dialect.From(qb.table()).Select(qb.table().All())
}

func (qb *TagStore) Create(ctx context.Context, newObject *models.CreateTagInput) error {
	var r tagRow
	r.fromTag(*newObject.Tag)

	id, err := qb.tableMgr.insertID(ctx, r)
	if err != nil {
		return err
	}

	if err := tagUserData.upsert(ctx, id, tagUserDataRecord(*newObject.Tag)); err != nil {
		return err
	}

	if newObject.Aliases.Loaded() {
		if err := tagsAliasesTableMgr.insertJoins(ctx, id, newObject.Aliases.List()); err != nil {
			return err
		}
	}

	if newObject.ParentIDs.Loaded() {
		if err := tagsParentTagsTableMgr.insertJoins(ctx, id, newObject.ParentIDs.List()); err != nil {
			return err
		}
	}

	if newObject.ChildIDs.Loaded() {
		if err := tagsChildTagsTableMgr.insertJoins(ctx, id, newObject.ChildIDs.List()); err != nil {
			return err
		}
	}

	if newObject.AppliesTo.Loaded() {
		if err := tagsObjectTypesTableMgr.insertJoins(ctx, id, objectTypeStrings(newObject.AppliesTo.List())); err != nil {
			return err
		}
	}

	if newObject.StashIDs.Loaded() {
		if err := tagsStashIDsTableMgr.insertJoins(ctx, id, newObject.StashIDs.List()); err != nil {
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

	*newObject.Tag = *updated

	return nil
}

func (qb *TagStore) UpdatePartial(ctx context.Context, id int, partial models.TagPartial) (*models.Tag, error) {
	r := tagRowRecord{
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

	if err := tagUserData.upsert(ctx, id, tagUserDataPartialRecord(partial)); err != nil {
		return nil, err
	}

	if partial.Aliases != nil {
		if err := tagsAliasesTableMgr.modifyJoins(ctx, id, partial.Aliases.Values, partial.Aliases.Mode); err != nil {
			return nil, err
		}
	}

	if partial.ParentIDs != nil {
		if err := tagsParentTagsTableMgr.modifyJoins(ctx, id, partial.ParentIDs.IDs, partial.ParentIDs.Mode); err != nil {
			return nil, err
		}
	}

	if partial.ChildIDs != nil {
		if err := tagsChildTagsTableMgr.modifyJoins(ctx, id, partial.ChildIDs.IDs, partial.ChildIDs.Mode); err != nil {
			return nil, err
		}
	}

	if partial.AppliesTo != nil {
		if err := tagsObjectTypesTableMgr.modifyJoins(ctx, id, objectTypeStrings(partial.AppliesTo.Values), partial.AppliesTo.Mode); err != nil {
			return nil, err
		}
	}

	if partial.StashIDs != nil {
		if err := tagsStashIDsTableMgr.modifyJoins(ctx, id, partial.StashIDs.StashIDs, partial.StashIDs.Mode); err != nil {
			return nil, err
		}
	}

	if err := qb.SetCustomFields(ctx, id, partial.CustomFields); err != nil {
		return nil, err
	}

	return qb.find(ctx, id)
}

func (qb *TagStore) Update(ctx context.Context, updatedObject *models.UpdateTagInput) error {
	var r tagRow
	r.fromTag(*updatedObject.Tag)

	if err := qb.tableMgr.updateByID(ctx, updatedObject.ID, r); err != nil {
		return err
	}

	if err := tagUserData.upsert(ctx, updatedObject.ID, tagUserDataRecord(*updatedObject.Tag)); err != nil {
		return err
	}

	if updatedObject.Aliases.Loaded() {
		if err := tagsAliasesTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.Aliases.List()); err != nil {
			return err
		}
	}

	if updatedObject.ParentIDs.Loaded() {
		if err := tagsParentTagsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.ParentIDs.List()); err != nil {
			return err
		}
	}

	if updatedObject.ChildIDs.Loaded() {
		if err := tagsChildTagsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.ChildIDs.List()); err != nil {
			return err
		}
	}

	if updatedObject.AppliesTo.Loaded() {
		if err := tagsObjectTypesTableMgr.replaceJoins(ctx, updatedObject.ID, objectTypeStrings(updatedObject.AppliesTo.List())); err != nil {
			return err
		}
	}

	if updatedObject.StashIDs.Loaded() {
		if err := tagsStashIDsTableMgr.replaceJoins(ctx, updatedObject.ID, updatedObject.StashIDs.List()); err != nil {
			return err
		}
	}

	if err := qb.SetCustomFields(ctx, updatedObject.ID, updatedObject.CustomFields); err != nil {
		return err
	}

	return nil
}

func (qb *TagStore) Destroy(ctx context.Context, id int) error {
	// must handle image checksums manually
	if err := qb.destroyImage(ctx, id); err != nil {
		return err
	}

	// cannot unset primary_tag_id in scene_markers because it is not nullable
	countQuery := "SELECT COUNT(*) as count FROM scene_markers where primary_tag_id = ?"
	args := []interface{}{id}
	primaryMarkers, err := tagRepository.runCountQuery(ctx, countQuery, args)
	if err != nil {
		return err
	}

	if primaryMarkers > 0 {
		return errors.New("cannot delete tag used as a primary tag in scene markers")
	}

	return tagRepository.destroyExisting(ctx, []int{id})
}

// returns nil, nil if not found
func (qb *TagStore) Find(ctx context.Context, id int) (*models.Tag, error) {
	ret, err := qb.find(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return ret, err
}

func (qb *TagStore) FindMany(ctx context.Context, ids []int) ([]*models.Tag, error) {
	ids, limitErr := visibleIDs(ctx, librarylimit.Tags, ids)
	if limitErr != nil {
		return nil, limitErr
	}

	ret := make([]*models.Tag, len(ids))
	positions := sliceutil.KeyPositions(ids)

	if len(ids) == 0 {
		return ret, nil
	}

	table := qb.table()
	if err := batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := qb.selectDataset().Prepared(true).Where(table.Col(idColumn).In(batch))
		unsorted, err := qb.getMany(ctx, q)
		if err != nil {
			return err
		}

		sliceutil.PlaceByKey(ret, positions, unsorted, func(s *models.Tag) int { return s.ID })

		return nil
	}); err != nil {
		return nil, err
	}

	for i := range ret {
		if ret[i] == nil {
			return nil, fmt.Errorf("tag with id %d not found", ids[i])
		}
	}

	return ret, nil
}

// returns nil, sql.ErrNoRows if not found
func (qb *TagStore) find(ctx context.Context, id int) (*models.Tag, error) {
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

func (qb *TagStore) findBySubquery(ctx context.Context, sq *goqu.SelectDataset) ([]*models.Tag, error) {
	table := qb.table()

	q := qb.selectDataset().Prepared(true).Where(
		table.Col(idColumn).Eq(
			sq,
		),
	)

	return qb.getMany(ctx, q)
}

// returns nil, sql.ErrNoRows if not found
func (qb *TagStore) get(ctx context.Context, q *goqu.SelectDataset) (*models.Tag, error) {
	ret, err := qb.getMany(ctx, q)
	if err != nil {
		return nil, err
	}

	if len(ret) == 0 {
		return nil, sql.ErrNoRows
	}

	return ret[0], nil
}

func (qb *TagStore) getMany(ctx context.Context, q *goqu.SelectDataset) ([]*models.Tag, error) {
	q = librarylimit.Apply(ctx, q, librarylimit.Tags)

	const single = false
	var ret []*models.Tag
	if err := queryFunc(ctx, q, single, func(r *sqlx.Rows) error {
		var f tagRow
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

func (qb *TagStore) FindBySceneID(ctx context.Context, sceneID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN scenes_tags as scenes_join on scenes_join.tag_id = tags.id
		WHERE scenes_join.scene_id = ?
		GROUP BY tags.id
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{sceneID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByAudioID(ctx context.Context, audioID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN audios_tags as audios_join on audios_join.tag_id = tags.id
		WHERE audios_join.audio_id = ?
		GROUP BY tags.id
	`
	sort, _ := qb.getDefaultTagSort()
	query += sort
	args := []interface{}{audioID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByPerformerID(ctx context.Context, performerID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN performers_tags as performers_join on performers_join.tag_id = tags.id
		WHERE performers_join.performer_id = ?
		GROUP BY tags.id
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{performerID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByImageID(ctx context.Context, imageID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN images_tags as images_join on images_join.tag_id = tags.id
		WHERE images_join.image_id = ?
		GROUP BY tags.id
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{imageID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByGalleryID(ctx context.Context, galleryID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN galleries_tags as galleries_join on galleries_join.tag_id = tags.id
		WHERE galleries_join.gallery_id = ?
		GROUP BY tags.id
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{galleryID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByGroupID(ctx context.Context, groupID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN groups_tags as groups_join on groups_join.tag_id = tags.id
		WHERE groups_join.group_id = ?
		GROUP BY tags.id
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{groupID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindBySceneMarkerID(ctx context.Context, sceneMarkerID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN scene_markers_tags as scene_markers_join on scene_markers_join.tag_id = tags.id
		WHERE scene_markers_join.scene_marker_id = ?
		GROUP BY tags.id
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{sceneMarkerID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByStudioID(ctx context.Context, studioID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		LEFT JOIN studios_tags as studios_join on studios_join.tag_id = tags.id
		WHERE studios_join.studio_id = ?
		GROUP BY tags.id
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{studioID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByName(ctx context.Context, name string, nocase bool) (*models.Tag, error) {
	// query := "SELECT * FROM tags WHERE name = ?"
	// if nocase {
	// 	query += " COLLATE \"nocase\""
	// }
	// query += " LIMIT 1"
	where := "name = ?"
	if nocase {
		where += " COLLATE \"nocase\""
	}
	sq := qb.selectDataset().Prepared(true).Where(goqu.L(where, name)).Limit(1)
	ret, err := qb.get(ctx, sq)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	return ret, nil
}

func (qb *TagStore) FindByNames(ctx context.Context, names []string, nocase bool) ([]*models.Tag, error) {
	// query := "SELECT * FROM tags WHERE name"
	// if nocase {
	// 	query += " COLLATE \"nocase\""
	// }
	// query += " IN " + getInBinding(len(names))
	where := "name"
	if nocase {
		where += " COLLATE \"nocase\""
	}
	where += " IN " + getInBinding(len(names))
	var args []interface{}
	for _, name := range names {
		args = append(args, name)
	}
	sq := qb.selectDataset().Prepared(true).Where(goqu.L(where, args...))
	ret, err := qb.getMany(ctx, sq)

	if err != nil {
		return nil, err
	}

	return ret, nil
}

func (qb *TagStore) FindByAlias(ctx context.Context, alias string, nocase bool) (*models.Tag, error) {
	where := fmt.Sprintf("%s = ?", tagAliasColumn)
	if nocase {
		where += " COLLATE \"nocase\""
	}
	sq := dialect.From(tagsAliasesJoinTable).Select(
		tagsAliasesJoinTable.Col(tagIDColumn),
	).Prepared(true).Where(goqu.L(where, alias)).Limit(1)
	ret, err := qb.findBySubquery(ctx, sq)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if len(ret) == 0 {
		return nil, nil
	}

	return ret[0], nil
}

func (qb *TagStore) FindByStashID(ctx context.Context, stashID models.StashID) ([]*models.Tag, error) {
	sq := dialect.From(tagsStashIDsJoinTable).Select(tagsStashIDsJoinTable.Col(tagIDColumn)).Where(
		tagsStashIDsJoinTable.Col("stash_id").Eq(stashID.StashID),
		tagsStashIDsJoinTable.Col("endpoint").Eq(stashID.Endpoint),
	)

	idsQuery := qb.selectDataset().Where(
		qb.table().Col(idColumn).In(sq),
	)

	ret, err := qb.getMany(ctx, idsQuery)
	if err != nil {
		return nil, fmt.Errorf("getting tags for stash ID %s: %w", stashID.StashID, err)
	}

	return ret, nil
}

func (qb *TagStore) FindByStashIDStatus(ctx context.Context, hasStashID bool, stashboxEndpoint string) ([]*models.Tag, error) {
	table := qb.table()
	sq := dialect.From(table).LeftJoin(
		tagsStashIDsJoinTable,
		goqu.On(table.Col(idColumn).Eq(tagsStashIDsJoinTable.Col(tagIDColumn))),
	).Select(table.Col(idColumn))

	if hasStashID {
		sq = sq.Where(
			tagsStashIDsJoinTable.Col("stash_id").IsNotNull(),
			tagsStashIDsJoinTable.Col("endpoint").Eq(stashboxEndpoint),
		)
	} else {
		sq = sq.Where(
			tagsStashIDsJoinTable.Col("stash_id").IsNull(),
		)
	}

	idsQuery := qb.selectDataset().Where(
		table.Col(idColumn).In(sq),
	)

	ret, err := qb.getMany(ctx, idsQuery)
	if err != nil {
		return nil, fmt.Errorf("getting tags for stash-box endpoint %s: %w", stashboxEndpoint, err)
	}

	return ret, nil
}

func (qb *TagStore) GetParentIDs(ctx context.Context, relatedID int) ([]int, error) {
	return tagsParentTagsTableMgr.get(ctx, relatedID)
}

func (qb *TagStore) GetChildIDs(ctx context.Context, relatedID int) ([]int, error) {
	return tagsChildTagsTableMgr.get(ctx, relatedID)
}

func (qb *TagStore) FindByParentTagID(ctx context.Context, parentID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		INNER JOIN tags_relations ON tags_relations.child_id = tags.id
		WHERE tags_relations.parent_id = ?
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{parentID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) FindByChildTagID(ctx context.Context, parentID int) ([]*models.Tag, error) {
	query := `
		SELECT tags.* FROM tags
		INNER JOIN tags_relations ON tags_relations.parent_id = tags.id
		WHERE tags_relations.child_id = ?
	`
	add, _ := qb.getDefaultTagSort()
	query += add
	args := []interface{}{parentID}
	return qb.queryTags(ctx, query, args)
}

func (qb *TagStore) CountByParentTagID(ctx context.Context, parentID int) (int, error) {
	q := dialect.Select(goqu.COUNT("*")).From(goqu.T("tags")).
		InnerJoin(goqu.T("tags_relations"), goqu.On(goqu.I("tags_relations.parent_id").Eq(goqu.I("tags.id")))).
		Where(goqu.I("tags_relations.child_id").Eq(goqu.V(parentID))) // Pass the parentID here
	return count(ctx, q)
}

func (qb *TagStore) CountByChildTagID(ctx context.Context, childID int) (int, error) {
	q := dialect.Select(goqu.COUNT("*")).From(goqu.T("tags")).
		InnerJoin(goqu.T("tags_relations"), goqu.On(goqu.I("tags_relations.child_id").Eq(goqu.I("tags.id")))).
		Where(goqu.I("tags_relations.parent_id").Eq(goqu.V(childID))) // Pass the childID here
	return count(ctx, q)
}

func (qb *TagStore) Count(ctx context.Context) (int, error) {
	q := dialect.Select(goqu.COUNT("*")).From(qb.table())
	return count(ctx, q)
}

func (qb *TagStore) All(ctx context.Context) ([]*models.Tag, error) {
	table := qb.table()

	return qb.getMany(ctx, qb.selectDataset().Order(
		goqu.L("COALESCE(tags.sort_name, tags.name) COLLATE \"natural_ci\"").Asc(),
		table.Col(idColumn).Asc(),
	))
}

func (qb *TagStore) QueryForAutoTag(ctx context.Context, words []string) ([]*models.Tag, error) {
	// TODO - Query needs to be changed to support queries of this type, and
	// this method should be removed
	query := selectAll(tagTable)
	query += " LEFT JOIN tag_aliases ON tag_aliases.tag_id = tags.id"

	var whereClauses []string
	var args []interface{}

	for _, w := range words {
		ww := escapeLikeValue(w) + "%"
		whereClauses = append(whereClauses, "tags.name ILIKE ? ESCAPE '\\'")
		args = append(args, ww)

		// include aliases
		whereClauses = append(whereClauses, "tag_aliases.alias ILIKE ? ESCAPE '\\'")
		args = append(args, ww)
	}

	whereOr := "(" + strings.Join(whereClauses, " OR ") + ")"
	where := strings.Join([]string{
		"tags.ignore_auto_tag = false",
		whereOr,
	}, " AND ")
	return qb.queryTags(ctx, query+" WHERE "+where, args)
}

func (qb *TagStore) Query(ctx context.Context, tagFilter *models.TagFilterType, findFilter *models.FindFilterType) ([]*models.Tag, int, error) {
	if tagFilter == nil {
		tagFilter = &models.TagFilterType{}
	}
	if findFilter == nil {
		findFilter = &models.FindFilterType{}
	}

	query := tagRepository.newQuery()
	if where, ok := librarylimit.Where(ctx, librarylimit.Tags); ok {
		query.addWhere(where)
	}
	distinctIDs(&query, tagTable)

	if q := findFilter.Q; q != nil && *q != "" {
		query.join(tagAliasesTable, "", "tag_aliases.tag_id = tags.id")
		searchColumns := []string{"tags.name", "tag_aliases.alias", "tags.sort_name"}
		query.parseQueryString(searchColumns, *q)
	}

	filter := filterBuilderFromHandler(ctx, &tagFilterHandler{
		tagFilter: tagFilter,
	})

	if err := query.addFilter(filter); err != nil {
		return nil, 0, err
	}

	var err error
	var group []string
	query.sort, group, err = qb.getTagSort(ctx, &query, findFilter)
	if err != nil {
		return nil, 0, err
	}
	query.pagination = getPagination(findFilter)
	query.addGroupBy(group...)
	idsResult, countResult, err := query.executeFind(ctx)
	if err != nil {
		return nil, 0, err
	}

	tags, err := qb.FindMany(ctx, idsResult)
	if err != nil {
		return nil, 0, err
	}

	return tags, countResult, nil
}

var tagSortOptions = sortOptions{
	"created_at",
	"favorite",
	"galleries_count",
	"groups_count",
	"id",
	"images_count",
	"movies_count",
	"rating",
	"studios_count",
	"name",
	"organized",
	"performers_count",
	"random",
	"scene_markers_count",
	"scenes_count",
	"scenes_count_all",
	"scenes_duration",
	"scenes_size",
	"audios_count",
	"audios_duration",
	"audios_size",
	"updated_at",
}

func (qb *TagStore) sortByScenesCountAll(direction string) string {
	return fmt.Sprintf(` ORDER BY (
		WITH RECURSIVE sub_tags AS (
			SELECT t.id FROM tags t WHERE t.id = tags.id
			UNION
			SELECT tr.child_id FROM tags_relations tr
			INNER JOIN sub_tags st ON tr.parent_id = st.id
		)
		SELECT COUNT(DISTINCT scene_id) FROM scenes_tags
		WHERE tag_id IN (SELECT id FROM sub_tags)
	) %s`, getSortDirection(direction))
}

func (qb *TagStore) sortByScenesDuration(direction string) string {
	return fmt.Sprintf(` ORDER BY (
		SELECT COALESCE(SUM(`+sceneFileDurationSQL+`), 0)
		FROM %s
		LEFT JOIN %s ON %s.id = %s.%s
		LEFT JOIN %s ON %s.%s = %s.id
		LEFT JOIN video_files ON video_files.file_id = %s.file_id
		WHERE %s.%s = %s.id
	) %s`, scenesTagsTable, sceneTable, sceneTable, scenesTagsTable, sceneIDColumn, scenesFilesTable, scenesFilesTable, sceneIDColumn, sceneTable, scenesFilesTable, scenesTagsTable, tagIDColumn, tagTable, getSortDirection(direction))
}

func (qb *TagStore) sortByScenesSize(direction string) string {
	return fmt.Sprintf(` ORDER BY (
		SELECT COALESCE(SUM(%s.size), 0)
		FROM %s
		LEFT JOIN %s ON %s.id = %s.%s
		LEFT JOIN %s ON %s.%s = %s.id
		LEFT JOIN %s ON %s.id = %s.file_id
		WHERE %s.%s = %s.id
	) %s`, fileTable, scenesTagsTable, sceneTable, sceneTable, scenesTagsTable, sceneIDColumn, scenesFilesTable, scenesFilesTable, sceneIDColumn, sceneTable, fileTable, fileTable, scenesFilesTable, scenesTagsTable, tagIDColumn, tagTable, getSortDirection(direction))
}

func (qb *TagStore) sortByAudiosDuration(direction string) string {
	return fmt.Sprintf(` ORDER BY (
		SELECT COALESCE(SUM(audio_files.duration), 0)
		FROM %s
		LEFT JOIN %s ON %s.id = %s.%s
		LEFT JOIN %s ON %s.%s = %s.id
		LEFT JOIN audio_files ON audio_files.file_id = %s.file_id
		WHERE %s.%s = %s.id
	) %s`, audiosTagsTable, audioTable, audioTable, audiosTagsTable, audioIDColumn, audiosFilesTable, audiosFilesTable, audioIDColumn, audioTable, audiosFilesTable, audiosTagsTable, tagIDColumn, tagTable, getSortDirection(direction))
}

func (qb *TagStore) sortByAudiosSize(direction string) string {
	return fmt.Sprintf(` ORDER BY (
		SELECT COALESCE(SUM(%s.size), 0)
		FROM %s
		LEFT JOIN %s ON %s.id = %s.%s
		LEFT JOIN %s ON %s.%s = %s.id
		LEFT JOIN %s ON %s.id = %s.file_id
		WHERE %s.%s = %s.id
	) %s`, fileTable, audiosTagsTable, audioTable, audioTable, audiosTagsTable, audioIDColumn, audiosFilesTable, audiosFilesTable, audioIDColumn, audioTable, fileTable, fileTable, audiosFilesTable, audiosTagsTable, tagIDColumn, tagTable, getSortDirection(direction))
}

func (qb *TagStore) getDefaultTagSort() (string, []string) {
	return getSort("name", "ASC", "tags")
}

func (qb *TagStore) getTagSort(ctx context.Context, query *queryBuilder, findFilter *models.FindFilterType) (string, []string, error) {
	sorts, err := findFilter.GetSortsOr("name")
	if err != nil {
		return "", nil, err
	}
	var group []string
	sortQuery, err := orderBy(sorts, tagSortOptions, func(sort, direction string) (string, error) {
		key, g := qb.tagSortKey(ctx, query, sort, direction)
		group = append(group, g...)
		return key, nil
	})
	if err != nil {
		return "", nil, err
	}

	// Whatever the sorting, always use sort_name/name/id as a final sort
	sortQuery += ", COALESCE(tags.sort_name, tags.name, CAST(tags.id as text)) COLLATE \"natural_ci\" ASC"
	group = append(group, "tags.sort_name", "tags.name", "tags.id")
	return sortQuery, group, nil
}

// tagSortKey returns the ORDER BY clause of one tag sort, and the
// columns it needs to group by.
// The sort must be one of tagSortOptions.
func (qb *TagStore) tagSortKey(ctx context.Context, query *queryBuilder, sort, direction string) (string, []string) {
	switch sort {
	case "name":
		return fmt.Sprintf(" ORDER BY COALESCE(tags.sort_name, tags.name) COLLATE \"natural_ci\" %s", getSortDirection(direction)), nil
	case "scenes_count":
		return getCountSort(tagTable, scenesTagsTable, tagIDColumn, direction), nil
	case "scenes_count_all":
		return qb.sortByScenesCountAll(direction), nil
	case "scenes_duration":
		return qb.sortByScenesDuration(direction), nil
	case "scenes_size":
		return qb.sortByScenesSize(direction), nil
	case "scene_markers_count":
		return fmt.Sprintf(" ORDER BY (SELECT COUNT(*) FROM scene_markers_tags WHERE tags.id = scene_markers_tags.tag_id)+(SELECT COUNT(*) FROM scene_markers WHERE tags.id = scene_markers.primary_tag_id) %s", getSortDirection(direction)), nil
	case "images_count":
		return getCountSort(tagTable, imagesTagsTable, tagIDColumn, direction), nil
	case "audios_count":
		return getCountSort(tagTable, audiosTagsTable, tagIDColumn, direction), nil
	case "audios_duration":
		return qb.sortByAudiosDuration(direction), nil
	case "audios_size":
		return qb.sortByAudiosSize(direction), nil
	case "galleries_count":
		return getCountSort(tagTable, galleriesTagsTable, tagIDColumn, direction), nil
	case "performers_count":
		return getCountSort(tagTable, performersTagsTable, tagIDColumn, direction), nil
	case "studios_count":
		return getCountSort(tagTable, studiosTagsTable, tagIDColumn, direction), nil
	case "movies_count", "groups_count":
		return getCountSort(tagTable, groupsTagsTable, tagIDColumn, direction), nil
	case "favorite":
		return tagUserData.orderBy(ctx, sort, direction), nil
	default:
		return getSort(sort, direction, "tags")
	}
}

func (qb *TagStore) queryTags(ctx context.Context, query string, args []interface{}) ([]*models.Tag, error) {
	query = librarylimit.WrapQuery(ctx, query, librarylimit.Tags)

	const single = false
	var ret []*models.Tag
	if err := tagRepository.queryFunc(ctx, query, args, single, func(r *sqlx.Rows) error {
		var f tagRow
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

func (qb *TagStore) queryTagPaths(ctx context.Context, query string, args []interface{}) ([]*models.TagPath, error) {
	const single = false
	var ret []*models.TagPath
	if err := tagRepository.queryFunc(ctx, query, args, single, func(r *sqlx.Rows) error {
		var f tagPathRow
		if err := r.StructScan(&f); err != nil {
			return err
		}

		t := f.resolve()

		ret = append(ret, t)
		return nil
	}); err != nil {
		return nil, err
	}

	tags := make([]*models.Tag, len(ret))
	for i, t := range ret {
		tags[i] = &t.Tag
	}
	if err := qb.loadUserData(ctx, tags); err != nil {
		return nil, err
	}

	return ret, nil
}

// loadUserData sets the current user's data on the provided tags.
func (qb *TagStore) loadUserData(ctx context.Context, tags []*models.Tag) error {
	if _, ok := models.UserIDFromContext(ctx); !ok || len(tags) == 0 {
		return nil
	}

	// the same tag may be present more than once, such as in tag paths
	byID := make(map[int][]*models.Tag, len(tags))
	var ids []int
	for _, t := range tags {
		if _, found := byID[t.ID]; !found {
			ids = append(ids, t.ID)
		}
		byID[t.ID] = append(byID[t.ID], t)
	}

	return batchExec(ids, defaultBatchSize, func(batch []int) error {
		q := tagUserData.selectForUser(ctx, batch)
		const single = false
		return queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
			var r tagUserDataRow
			if err := rows.StructScan(&r); err != nil {
				return err
			}

			for _, t := range byID[r.TagID] {
				r.apply(t)
			}
			return nil
		})
	})
}

func (qb *TagStore) GetImage(ctx context.Context, tagID int) ([]byte, error) {
	return qb.blobJoinQueryBuilder.GetImage(ctx, tagID, tagImageBlobColumn)
}

func (qb *TagStore) HasImage(ctx context.Context, tagID int) (bool, error) {
	return qb.blobJoinQueryBuilder.HasImage(ctx, tagID, tagImageBlobColumn)
}

func (qb *TagStore) UpdateImage(ctx context.Context, tagID int, image []byte) error {
	return qb.blobJoinQueryBuilder.UpdateImage(ctx, tagID, tagImageBlobColumn, image)
}

func (qb *TagStore) destroyImage(ctx context.Context, tagID int) error {
	return qb.blobJoinQueryBuilder.DestroyImage(ctx, tagID, tagImageBlobColumn)
}

func (qb *TagStore) GetAliases(ctx context.Context, tagID int) ([]string, error) {
	return tagRepository.aliases.get(ctx, tagID)
}

// GetAllAliases returns a map of tag id to its aliases. Lets callers that
// need aliases for many tags avoid N+1 per-id lookups.
func (qb *TagStore) GetAllAliases(ctx context.Context) (map[int][]string, error) {
	return tagRepository.aliases.getAll(ctx)
}

func (qb *TagStore) UpdateAliases(ctx context.Context, tagID int, aliases []string) error {
	return tagRepository.aliases.replace(ctx, tagID, aliases)
}

func (qb *TagStore) GetStashIDs(ctx context.Context, tagID int) ([]models.StashID, error) {
	return tagsStashIDsTableMgr.get(ctx, tagID)
}

func (qb *TagStore) UpdateStashIDs(ctx context.Context, tagID int, stashIDs []models.StashID) error {
	return tagsStashIDsTableMgr.replaceJoins(ctx, tagID, stashIDs)
}

func (qb *TagStore) Merge(ctx context.Context, source []int, destination int) error {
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

	tagTables := map[string]string{
		scenesTagsTable:      sceneIDColumn,
		"scene_markers_tags": "scene_marker_id",
		galleriesTagsTable:   galleryIDColumn,
		audiosTagsTable:      audioIDColumn,
		storiesTagsTable:     storyIDColumn,
		imagesTagsTable:      imageIDColumn,
		"performers_tags":    "performer_id",
		"studios_tags":       "studio_id",
		groupsTagsTable:      "group_id",
	}

	// for each table, update source tag ids to destination tag id, ignoring duplicates
	for table, idColumn := range tagTables {
		for _, to_migrate_id := range srcArgs {
			err := withSavepoint(ctx, func(ctx context.Context) error {
				_, err := dbWrapper.Exec(ctx, `UPDATE `+table+`
	SET tag_id = $1
	WHERE tag_id = $2
	AND NOT EXISTS(SELECT 1 FROM `+table+` o WHERE o.`+idColumn+` = `+table+`.`+idColumn+` AND o.tag_id = $1)`,
					destination, to_migrate_id,
				)
				return err
			})

			if err != nil && !qb.repository.isConstraintError(err) {
				return err
			}
		}

		// delete source tag ids from the table where they couldn't be set
		if _, err := dbWrapper.Exec(ctx, `DELETE FROM `+table+` WHERE tag_id IN `+inBinding, srcArgs...); err != nil {
			return err
		}
	}

	_, err := dbWrapper.Exec(ctx, "UPDATE "+sceneMarkerTable+" SET primary_tag_id = ? WHERE primary_tag_id IN "+inBinding, args...)
	if err != nil {
		return err
	}

	_, err = dbWrapper.Exec(ctx, "INSERT INTO "+tagAliasesTable+" (tag_id, alias) SELECT ?, name FROM "+tagTable+" WHERE id IN "+inBinding, args...)
	if err != nil {
		return err
	}

	_, err = dbWrapper.Exec(ctx, "UPDATE "+tagAliasesTable+" SET tag_id = ? WHERE tag_id IN "+inBinding, args...)
	if err != nil {
		return err
	}

	// Merge StashIDs - insert non-conflicting source StashIDs as new rows with destination tag_id
	_, err = dbWrapper.Exec(ctx, `INSERT INTO tag_stash_ids (tag_id, endpoint, stash_id, updated_at)
	SELECT ?, endpoint, stash_id, updated_at FROM tag_stash_ids WHERE tag_id IN `+inBinding+` ON CONFLICT DO NOTHING`, args...)
	if err != nil {
		return err
	}

	// Delete all source StashIDs (including those that conflicted and weren't inserted)
	if _, err := dbWrapper.Exec(ctx, `DELETE FROM tag_stash_ids WHERE tag_id IN `+inBinding, srcArgs...); err != nil {
		return err
	}

	// the first source with a color wins, if the destination has none
	for _, id := range source {
		if _, err := dbWrapper.Exec(ctx, "UPDATE "+tagTable+" SET color = (SELECT color FROM "+tagTable+" WHERE id = ?) WHERE id = ? AND color IS NULL", id, destination); err != nil {
			return err
		}
	}

	for _, id := range source {
		err = qb.Destroy(ctx, id)
		if err != nil {
			return err
		}
	}

	return nil
}

func (qb *TagStore) UpdateParentTags(ctx context.Context, tagID int, parentIDs []int) error {
	if _, err := dbWrapper.Exec(ctx, "DELETE FROM tags_relations WHERE child_id = ?", tagID); err != nil {
		return err
	}

	if len(parentIDs) > 0 {
		var args []interface{}
		var values []string
		for _, parentID := range parentIDs {
			values = append(values, "(? , ?)")
			args = append(args, parentID, tagID)
		}

		query := "INSERT INTO tags_relations (parent_id, child_id) VALUES " + strings.Join(values, ", ")
		if _, err := dbWrapper.Exec(ctx, query, args...); err != nil {
			return err
		}
	}

	return nil
}

func (qb *TagStore) UpdateChildTags(ctx context.Context, tagID int, childIDs []int) error {
	if _, err := dbWrapper.Exec(ctx, "DELETE FROM tags_relations WHERE parent_id = ?", tagID); err != nil {
		return err
	}

	if len(childIDs) > 0 {
		var args []interface{}
		var values []string
		for _, childID := range childIDs {
			values = append(values, "(? , ?)")
			args = append(args, tagID, childID)
		}

		query := "INSERT INTO tags_relations (parent_id, child_id) VALUES " + strings.Join(values, ", ")
		if _, err := dbWrapper.Exec(ctx, query, args...); err != nil {
			return err
		}
	}

	return nil
}

// FindAllAncestors returns a slice of TagPath objects, representing all
// ancestors of the tag with the provided id.
func (qb *TagStore) FindAllAncestors(ctx context.Context, tagID int, excludeIDs []int) ([]*models.TagPath, error) {
	inBinding := getInBinding(len(excludeIDs) + 1)

	// seen holds the ids on the path, so a loop of parents ends (#2208)
	query := `WITH RECURSIVE
parents AS (
	SELECT t.id AS parent_id, t.id AS child_id, t.name::text as path, ',' || t.id || ',' AS seen FROM tags t WHERE t.id = ?
	UNION
	SELECT tr.parent_id, tr.child_id, t.name || '->' || p.path as path, p.seen || tr.parent_id || ',' AS seen FROM tags_relations tr INNER JOIN parents p ON p.parent_id = tr.child_id JOIN tags t ON t.id = tr.parent_id WHERE tr.parent_id NOT IN` + inBinding + ` AND p.seen NOT LIKE ('%,' || tr.parent_id || ',%')
)
SELECT t.*, p.path FROM tags t INNER JOIN parents p ON t.id = p.parent_id
`

	args := []interface{}{tagID, tagID}
	for _, excludeID := range excludeIDs {
		args = append(args, excludeID)
	}

	return qb.queryTagPaths(ctx, query, args)
}

// FindAllDescendants returns a slice of TagPath objects, representing all
// descendants of the tag with the provided id.
func (qb *TagStore) FindAllDescendants(ctx context.Context, tagID int, excludeIDs []int) ([]*models.TagPath, error) {
	inBinding := getInBinding(len(excludeIDs) + 1)

	// seen holds the ids on the path, so a loop of parents ends (#2208)
	query := `WITH RECURSIVE
children AS (
	SELECT t.id AS parent_id, t.id AS child_id, t.name::text as path, ',' || t.id || ',' AS seen FROM tags t WHERE t.id = ?
	UNION
	SELECT tr.parent_id, tr.child_id, c.path || '->' || t.name as path, c.seen || tr.child_id || ',' AS seen FROM tags_relations tr INNER JOIN children c ON c.child_id = tr.parent_id JOIN tags t ON t.id = tr.child_id WHERE tr.child_id NOT IN` + inBinding + ` AND c.seen NOT LIKE ('%,' || tr.child_id || ',%')
)
SELECT t.*, c.path FROM tags t INNER JOIN children c ON t.id = c.child_id
`

	args := []interface{}{tagID, tagID}
	for _, excludeID := range excludeIDs {
		args = append(args, excludeID)
	}

	return qb.queryTagPaths(ctx, query, args)
}

type tagRelationshipStore struct {
	idRelationshipStore
}

func (s *tagRelationshipStore) CountByTagID(ctx context.Context, tagID int) (int, error) {
	joinTable := s.joinTable.table.table
	q := dialect.Select(goqu.COUNT("*")).From(joinTable).Where(joinTable.Col(tagIDColumn).Eq(tagID))
	return count(ctx, q)
}

func (s *tagRelationshipStore) GetTagIDs(ctx context.Context, id int) ([]int, error) {
	return s.joinTable.get(ctx, id)
}

// GetAppliesTo returns the object types that the tag is meant for. It's empty if
// the tag is for everything.
func (qb *TagStore) GetAppliesTo(ctx context.Context, tagID int) ([]models.TagObjectType, error) {
	v, err := tagsObjectTypesTableMgr.get(ctx, tagID)
	if err != nil {
		return nil, err
	}
	return sliceutil.Map(v, func(t string) models.TagObjectType { return models.TagObjectType(t) }), nil
}

func objectTypeStrings(v []models.TagObjectType) []string {
	return sliceutil.Map(v, models.TagObjectType.String)
}
