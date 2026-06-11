package file

import (
	rclonefs "github.com/rclone/rclone/fs"

	"github.com/fastschema/fastschema/db"
	"github.com/fastschema/fastschema/fs"
	"github.com/fastschema/fastschema/pkg/errors"
	"github.com/fastschema/fastschema/pkg/utils"
)

func (m *FileService) Delete(c fs.Context, fileIDs []uint64) (any, error) {
	conditions := []*db.Predicate{
		db.In("id", utils.Map(fileIDs, func(id uint64) any {
			return id
		})),
	}
	files, err := db.Builder[*fs.File](m.DB()).Where(conditions...).Get(c)
	if err != nil {
		return nil, errors.InternalServerError("Failed to get files: %s", err)
	}

	// Delete the disk object before the DB record so a disk failure leaves the record
	// intact and the operation stays retryable. Files are processed one by one: a
	// failure on one file does not abort the rest, and only files whose disk object
	// was removed (or was already gone) have their DB record deleted.
	var failedPaths []string
	for _, file := range files {
		disk := m.Disk(file.Disk)

		// A missing object is treated as a successful delete so retries can finish
		// cleanup instead of being blocked forever by an orphaned record. NOTE: this
		// relies on the disk returning rclone's ErrorObjectNotFound; a non-rclone Disk
		// implementation would need its not-found error to satisfy errors.Is here.
		if err := disk.Delete(c, file.Path); err != nil && !errors.Is(err, rclonefs.ErrorObjectNotFound) {
			c.Logger().Errorf("Failed to delete file %q from disk %q: %s", file.Path, file.Disk, err)
			failedPaths = append(failedPaths, file.Path)
			continue
		}

		if _, err := db.Delete[*fs.File](c, m.DB(), []*db.Predicate{db.EQ("id", file.ID)}); err != nil {
			c.Logger().Errorf("Failed to delete file record %d: %s", file.ID, err)
			failedPaths = append(failedPaths, file.Path)
		}
	}

	if len(failedPaths) > 0 {
		return nil, errors.InternalServerError("Failed to delete %d file(s): %v", len(failedPaths), failedPaths)
	}

	return nil, nil
}
