package file_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/fastschema/fastschema/db"
	"github.com/fastschema/fastschema/fs"
	"github.com/fastschema/fastschema/pkg/utils"
	ms "github.com/fastschema/fastschema/services/file"
	"github.com/stretchr/testify/assert"
)

// putTestFile writes a file to the service's default disk and returns the
// stored path.  It is a small helper that keeps the test bodies readable.
func putTestFile(t *testing.T, service *ms.FileService, path, content string) string {
	t.Helper()
	f := &fs.File{
		Disk:   "local_test",
		Path:   path,
		Name:   path,
		Size:   uint64(len(content)),
		Type:   "text/plain",
		Reader: bytes.NewReader([]byte(content)),
	}
	result := utils.Must(service.Disk().Put(context.Background(), f))
	return result.Path
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestFileServiceDeleteIdempotent verifies that deleting a DB record whose
// corresponding disk file is already missing succeeds (HTTP 200) rather than
// returning an error.  This is the regression test for the "not found"
// tolerance added to the delete path.
func TestFileServiceDeleteIdempotent(t *testing.T) {
	ms, server := createFileService(t)
	userModel := utils.Must(ms.DB().Model("user"))
	_ = utils.Must(userModel.CreateFromJSON(context.Background(), `{
		"username": "test",
		"password": "test",
		"provider": "local"
	}`))

	fileModel := utils.Must(ms.DB().Model("file"))
	fileID := utils.Must(fileModel.CreateFromJSON(context.Background(), `{
		"disk": "local_test",
		"path": "some/path/test.txt",
		"name": "test.txt",
		"size": 1,
		"type": "text/plain",
		"user_id": 1
	}`))

	// The DB record exists but no physical file was placed on disk.
	// The delete should still succeed (idempotent).
	req := httptest.NewRequest("DELETE", "/file",
		bytes.NewReader([]byte(fmt.Sprintf(`[%d]`, fileID))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()
	assert.Equal(t, 200, resp.StatusCode)
}

// TestFileServiceDelete is the happy-path test: both the DB record and the
// physical file exist and are removed together.
func TestFileServiceDelete(t *testing.T) {
	ms, server := createFileService(t)
	userModel := utils.Must(ms.DB().Model("user"))
	_ = utils.Must(userModel.CreateFromJSON(context.Background(), `{
		"username": "test",
		"password": "test",
		"provider": "local"
	}`))
	fileModel := utils.Must(ms.DB().Model("file"))
	fileID := utils.Must(fileModel.CreateFromJSON(context.Background(), `{
		"disk": "local_test",
		"path": "some/path/test.txt",
		"name": "test.txt",
		"size": 1,
		"type": "text/plain",
		"user_id": 1
	}`))

	testFile := &fs.File{
		Disk:   "local_test",
		Path:   "some/path/test.txt",
		Name:   "test.txt",
		Size:   4,
		Type:   "text/plain",
		Reader: bytes.NewReader([]byte("test")),
	}

	result := utils.Must(ms.Disk().Put(context.Background(), testFile))
	assert.Equal(t, "http://localhost:3000/files/some/path/test.txt", result.URL)

	// Case 1: success
	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(fmt.Sprintf(`[%d]`, fileID))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()
	assert.Equal(t, 200, resp.StatusCode)
}

// TestFileServiceDeleteBatch verifies that a batch DELETE request removes all
// requested files from both disk and database.
func TestFileServiceDeleteBatch(t *testing.T) {
	service, server := createFileService(t)

	userModel := utils.Must(service.DB().Model("user"))
	_ = utils.Must(userModel.CreateFromJSON(context.Background(), `{
		"username": "test", "password": "test", "provider": "local"
	}`))

	// Create 3 files on disk and matching DB records.
	fileModel := utils.Must(service.DB().Model("file"))
	var ids []uint64
	for i := 1; i <= 3; i++ {
		path := fmt.Sprintf("some/path/test%d.txt", i)
		putTestFile(t, service, path, fmt.Sprintf("content%d", i))
		id := utils.Must(fileModel.CreateFromJSON(context.Background(), fmt.Sprintf(`{
			"disk": "local_test",
			"path": "%s",
			"name": "test%d.txt",
			"size": %d,
			"type": "text/plain",
			"user_id": 1
		}`, path, i, len(fmt.Sprintf("content%d", i)))))
		ids = append(ids, id)
	}

	// Verify all 3 DB records exist before delete.
	countBefore, err := db.Builder[*fs.File](service.DB()).Count(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 3, countBefore)

	// DELETE all 3 in a single request.
	body := fmt.Sprintf(`[%d, %d, %d]`, ids[0], ids[1], ids[2])
	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(body)))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()
	assert.Equal(t, 200, resp.StatusCode)

	// Verify all DB records are gone.
	countAfter, err := db.Builder[*fs.File](service.DB()).Count(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 0, countAfter)
}

// TestFileServiceDeleteDiskFailurePreservesDB is the key regression test for
// the consistency fix.  When the underlying disk Delete fails with a non-"not
// found" error, the DB records MUST be preserved so the user can retry.
func TestFileServiceDeleteDiskFailurePreservesDB(t *testing.T) {
	service, server := createFileService(t)

	userModel := utils.Must(service.DB().Model("user"))
	_ = utils.Must(userModel.CreateFromJSON(context.Background(), `{
		"username": "test", "password": "test", "provider": "local"
	}`))

	// Create a real file on disk first (using the unmodified service disk).
	putTestFile(t, service, "some/path/test.txt", "test content")

	fileModel := utils.Must(service.DB().Model("file"))
	fileID := utils.Must(fileModel.CreateFromJSON(context.Background(), `{
		"disk": "local_test",
		"path": "some/path/test.txt",
		"name": "test.txt",
		"size": 12,
		"type": "text/plain",
		"user_id": 1
	}`))

	// Inject a failingDisk AFTER the file has been created on the real disk.
	// FileService.Disk is a public function field, so we can swap it out.
	realDisk := service.Disk()
	service.Disk = func(names ...string) fs.Disk {
		return &failingDisk{Disk: realDisk, failDelete: true}
	}

	// Send DELETE — should fail with HTTP 500 because the disk returns an
	// I/O error (not a "not found" error).
	req := httptest.NewRequest("DELETE", "/file",
		bytes.NewReader([]byte(fmt.Sprintf(`[%d]`, fileID))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()
	assert.Equal(t, 500, resp.StatusCode)

	// CRITICAL: the DB record must still exist so the caller can retry.
	count, err := db.Builder[*fs.File](service.DB()).Count(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 1, count, "DB record must be preserved after disk failure")
}

// TestFileServiceDeleteBatchPartialNotFound verifies that a batch delete
// succeeds even when some of the disk files have already been removed.  This
// is the self-healing scenario: a previous attempt deleted files 1 and 2 from
// disk but failed before committing the DB transaction, so on retry those
// disk objects return "not found" — which must be tolerated.
func TestFileServiceDeleteBatchPartialNotFound(t *testing.T) {
	service, server := createFileService(t)

	userModel := utils.Must(service.DB().Model("user"))
	_ = utils.Must(userModel.CreateFromJSON(context.Background(), `{
		"username": "test", "password": "test", "provider": "local"
	}`))

	fileModel := utils.Must(service.DB().Model("file"))

	// File 1: exists on disk AND in DB.
	putTestFile(t, service, "some/path/test1.txt", "content1")
	id1 := utils.Must(fileModel.CreateFromJSON(context.Background(), `{
		"disk": "local_test",
		"path": "some/path/test1.txt",
		"name": "test1.txt",
		"size": 8,
		"type": "text/plain",
		"user_id": 1
	}`))

	// File 2: DB record only — disk file is missing (simulates a partial
	// failure from a prior attempt that already deleted this disk object).
	id2 := utils.Must(fileModel.CreateFromJSON(context.Background(), `{
		"disk": "local_test",
		"path": "some/path/test2.txt",
		"name": "test2.txt",
		"size": 8,
		"type": "text/plain",
		"user_id": 1
	}`))

	// File 3: also DB record only.
	id3 := utils.Must(fileModel.CreateFromJSON(context.Background(), `{
		"disk": "local_test",
		"path": "some/path/test3.txt",
		"name": "test3.txt",
		"size": 8,
		"type": "text/plain",
		"user_id": 1
	}`))

	// DELETE all 3 — the missing disk files should be tolerated.
	body := fmt.Sprintf(`[%d, %d, %d]`, id1, id2, id3)
	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(body)))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()
	assert.Equal(t, 200, resp.StatusCode)

	// All DB records must be gone.
	count, err := db.Builder[*fs.File](service.DB()).Count(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 0, count)
}
