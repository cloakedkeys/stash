package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/stashapp/stash/pkg/hash/md5"
	"github.com/stashapp/stash/pkg/models"
)

// objectImages are the other pictures of one type of object, besides the main
// picture in the object's image_blob column, in display order. Each may have a
// kind. The pictures are in the blob store, which keeps a blob while any of
// these tables uses it.
type objectImages struct {
	// the table of the other pictures, such as performer_images
	table string
	// its column of the object's id, such as performer_id
	idColumn string
	// the table of the objects, such as performers
	objectTable string
	blobStore   *BlobStore
}

// get loads only references, never blob data.
func (t objectImages) get(ctx context.Context, id int) ([]models.PerformerImage, error) {
	ret := []models.PerformerImage{}
	err := dbWrapper.Select(ctx, &ret, fmt.Sprintf("SELECT image_blob, position, kind FROM %s WHERE %s = ? ORDER BY position, image_blob", t.table, t.idColumn), id)
	return ret, err
}

// getBulk returns ordered references aligned to the requested IDs, without blobs.
func (t objectImages) getBulk(ctx context.Context, ids []int) ([][]models.PerformerImage, error) {
	ret := make([][]models.PerformerImage, len(ids))
	if len(ids) == 0 {
		return ret, nil
	}
	query, args, err := sqlx.In(fmt.Sprintf("SELECT %[2]s AS object_id, image_blob, position, kind FROM %[1]s WHERE %[2]s IN (?) ORDER BY %[2]s, position, image_blob", t.table, t.idColumn), ids)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ObjectID int `db:"object_id"`
		models.PerformerImage
	}
	if err := dbWrapper.Select(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	byID := make(map[int][]models.PerformerImage)
	for _, row := range rows {
		byID[row.ObjectID] = append(byID[row.ObjectID], row.PerformerImage)
	}
	for n, id := range ids {
		ret[n] = byID[id]
	}
	return ret, nil
}

// getImage returns sql.ErrNoRows if the checksum isn't one of the object's
// other pictures.
func (t objectImages) getImage(ctx context.Context, id int, checksum string) ([]byte, error) {
	var found string
	if err := dbWrapper.Get(ctx, &found, fmt.Sprintf("SELECT image_blob FROM %s WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), id, checksum); err != nil {
		return nil, err
	}
	return t.blobStore.Read(ctx, found)
}

// getImageByKind returns the first other picture of a kind, by position. It
// returns nil if there's none, as for a kind that can't be stored.
func (t objectImages) getImageByKind(ctx context.Context, id int, kind string) ([]byte, error) {
	normalized, err := models.NormalizeImageKind(&kind)
	if err != nil || normalized == nil {
		return nil, nil //nolint:nilerr // no picture can have that kind
	}
	var found []string
	if err := dbWrapper.Select(ctx, &found, fmt.Sprintf("SELECT image_blob FROM %s WHERE %s = ? AND kind = ? ORDER BY position, image_blob LIMIT 1", t.table, t.idColumn), id, *normalized); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return t.blobStore.Read(ctx, found[0])
}

// kinds returns every kind in use, sorted.
func (t objectImages) kinds(ctx context.Context) ([]string, error) {
	ret := []string{}
	err := dbWrapper.Select(ctx, &ret, fmt.Sprintf("SELECT DISTINCT kind FROM %s WHERE kind IS NOT NULL ORDER BY kind", t.table))
	return ret, err
}

// lock serializes reference changes for one object, including appending
// positions, and returns its main picture.
func (t objectImages) lock(ctx context.Context, id int) (*string, error) {
	var primary sql.NullString
	if err := dbWrapper.Get(ctx, &primary, fmt.Sprintf("SELECT image_blob FROM %s WHERE id = ? FOR UPDATE", t.objectTable), id); err != nil {
		return nil, err
	}
	if !primary.Valid {
		return nil, nil
	}
	return &primary.String, nil
}

// add returns false when the bytes already belong to the main or another
// picture.
func (t objectImages) add(ctx context.Context, id int, image []byte) (bool, error) {
	primary, err := t.lock(ctx, id)
	if err != nil {
		return false, err
	}
	checksum := md5.FromBytes(image)
	if primary != nil && *primary == checksum {
		return false, nil
	}
	var count int
	if err := dbWrapper.Get(ctx, &count, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), id, checksum); err != nil {
		return false, err
	}
	if count != 0 {
		return false, nil
	}
	checksum, err = t.blobStore.Write(ctx, image)
	if err != nil {
		return false, err
	}
	return t.append(ctx, id, checksum, nil)
}

// append attaches an existing blob at the end. The caller holds the lock.
func (t objectImages) append(ctx context.Context, id int, checksum string, kind *string) (bool, error) {
	result, err := dbWrapper.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s (%[2]s, image_blob, position, kind)
SELECT ?, ?, COALESCE(MAX(position), -1) + 1, ? FROM %[1]s WHERE %[2]s = ?
ON CONFLICT (%[2]s, image_blob) DO NOTHING`, t.table, t.idColumn), id, checksum, kind, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n != 0, err
}

// setKind returns sql.ErrNoRows when the checksum isn't one of the object's
// other pictures.
func (t objectImages) setKind(ctx context.Context, id int, checksum string, kind *string) error {
	kind, err := models.NormalizeImageKind(kind)
	if err != nil {
		return err
	}
	if _, err := t.lock(ctx, id); err != nil {
		return err
	}
	result, err := dbWrapper.Exec(ctx, fmt.Sprintf("UPDATE %s SET kind = ? WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), kind, id, checksum)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// remove returns sql.ErrNoRows when the checksum isn't one of the object's
// other pictures.
func (t objectImages) remove(ctx context.Context, id int, checksum string) error {
	if _, err := t.lock(ctx, id); err != nil {
		return err
	}
	result, err := dbWrapper.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), id, checksum)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return t.blobStore.Delete(ctx, checksum)
}

// setPrimary swaps the main picture with another one. The old main picture
// takes the other one's place, with no kind: the main picture has none.
func (t objectImages) setPrimary(ctx context.Context, id int, checksum string) error {
	primary, err := t.lock(ctx, id)
	if err != nil {
		return err
	}
	var position int
	if err := dbWrapper.Get(ctx, &position, fmt.Sprintf("SELECT position FROM %s WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), id, checksum); err != nil {
		return err
	}
	if _, err := dbWrapper.Exec(ctx, fmt.Sprintf("UPDATE %s SET image_blob = ? WHERE id = ?", t.objectTable), checksum, id); err != nil {
		return err
	}
	if _, err := dbWrapper.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), id, checksum); err != nil {
		return err
	}
	if primary != nil && *primary != checksum {
		_, err = dbWrapper.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s (%[2]s, image_blob, position) VALUES (?, ?, ?)
ON CONFLICT (%[2]s, image_blob) DO NOTHING`, t.table, t.idColumn), id, *primary, position)
	}
	return err
}

// reorder requires every other picture's checksum exactly once.
func (t objectImages) reorder(ctx context.Context, id int, checksums []string) error {
	if _, err := t.lock(ctx, id); err != nil {
		return err
	}
	images, err := t.get(ctx, id)
	if err != nil {
		return err
	}
	remaining := make(map[string]bool, len(images))
	for _, image := range images {
		remaining[image.Checksum] = true
	}
	if len(images) != len(checksums) {
		return fmt.Errorf("reorder must include every alternate image exactly once")
	}
	for _, checksum := range checksums {
		if !remaining[checksum] {
			return fmt.Errorf("reorder contains a duplicate or unknown alternate image %q", checksum)
		}
		delete(remaining, checksum)
	}
	for position, checksum := range checksums {
		if _, err := dbWrapper.Exec(ctx, fmt.Sprintf("UPDATE %s SET position = ? WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), position, id, checksum); err != nil {
			return err
		}
	}
	return nil
}

// merge adds the pictures of the source objects to the destination's other
// pictures, after its own. A source's main picture becomes the destination's
// if it has none.
func (t objectImages) merge(ctx context.Context, source []int, destination int) error {
	primary, err := t.lock(ctx, destination)
	if err != nil {
		return err
	}
	for _, id := range source {
		sourcePrimary, err := t.lock(ctx, id)
		if err != nil {
			return err
		}
		images, err := t.get(ctx, id)
		if err != nil {
			return err
		}
		if sourcePrimary != nil {
			if primary == nil {
				if _, err := dbWrapper.Exec(ctx, fmt.Sprintf("UPDATE %s SET image_blob = ? WHERE id = ?", t.objectTable), *sourcePrimary, destination); err != nil {
					return err
				}
				if _, err := dbWrapper.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s = ? AND image_blob = ?", t.table, t.idColumn), destination, *sourcePrimary); err != nil {
					return err
				}
				primary = sourcePrimary
			} else {
				images = append([]models.PerformerImage{{Checksum: *sourcePrimary}}, images...)
			}
		}
		for _, image := range images {
			if primary != nil && *primary == image.Checksum {
				continue
			}
			if _, err := t.append(ctx, destination, image.Checksum, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
