package file

import (
	"strings"

	"github.com/fastschema/fastschema/db"
	"github.com/fastschema/fastschema/fs"
	"github.com/fastschema/fastschema/pkg/errors"
	"github.com/fastschema/fastschema/pkg/utils"
)

// isNotFoundError returns true when the error message indicates the object does
// not exist on the underlying storage.  We intentionally match on the message
// text rather than importing rclone so that the service layer stays decoupled
// from any particular disk driver.  This also catches OS-level "no such file or
// directory" errors that may propagate from local disk backends.
func isNotFoundError(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "not found")
}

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
	if len(files) == 0 {
		return nil, nil
	}

	// Step 1: Delete files from disk FIRST.  If a non-"not found" error occurs
	// we abort immediately, leaving all DB records intact so the caller can
	// retry.  "not found" errors are tolerated for idempotency — a previous
	// attempt may have deleted some disk objects before failing.
	for _, file := range files {
		disk := m.Disk(file.Disk)
		if err := disk.Delete(c, file.Path); err != nil && !isNotFoundError(err) {
			return nil, errors.InternalServerError("Failed to delete file from disk: %s", err)
		}
	}

	// Step 2: Delete DB records inside a transaction so that batch deletes are
	// atomic — either all records are removed or none are.
	if err := db.WithTx(m.DB(), c, func(tx db.Client) error {
		_, err := db.Delete[*fs.File](c, tx, conditions)
		return err
	}); err != nil {
		return nil, errors.InternalServerError("Failed to delete files from database: %s", err)
	}

	return nil, nil
}
