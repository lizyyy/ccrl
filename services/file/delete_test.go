package file_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/fastschema/fastschema/db"
	"github.com/fastschema/fastschema/fs"
	"github.com/fastschema/fastschema/pkg/utils"
	"github.com/stretchr/testify/assert"
)

// stubDisk is a fake fs.Disk that lets a test deterministically control the
// outcome of disk deletes (keyed by path). Only Delete carries behavior; the
// remaining methods return zero values because the delete flow never uses them.
type stubDisk struct {
	deleteErr map[string]error
}

func (d *stubDisk) Name() string               { return "stub" }
func (d *stubDisk) Root() string               { return "" }
func (d *stubDisk) URL(filepath string) string { return "http://stub/" + filepath }
func (d *stubDisk) LocalPublicPath() string    { return "" }

func (d *stubDisk) Delete(_ context.Context, filepath string) error {
	return d.deleteErr[filepath]
}

func (d *stubDisk) Put(_ context.Context, file *fs.File) (*fs.File, error) {
	return file, nil
}

func (d *stubDisk) PutReader(_ context.Context, _ io.Reader, _ uint64, _, _ string) (*fs.File, error) {
	return nil, nil
}

func (d *stubDisk) PutMultipart(_ context.Context, _ *multipart.FileHeader, _ ...string) (*fs.File, error) {
	return nil, nil
}

func seedUser(t *testing.T, client db.Client) {
	t.Helper()
	userModel := utils.Must(client.Model("user"))
	utils.Must(userModel.CreateFromJSON(context.Background(), `{
		"username": "test",
		"password": "test",
		"provider": "local"
	}`))
}

func seedFile(t *testing.T, client db.Client, path string) uint64 {
	t.Helper()
	fileModel := utils.Must(client.Model("file"))
	return utils.Must(fileModel.CreateFromJSON(context.Background(), fmt.Sprintf(`{
		"disk": "local_test",
		"path": %q,
		"name": "test.txt",
		"size": 1,
		"type": "text/plain",
		"user_id": 1
	}`, path)))
}

func fileRecordExists(t *testing.T, client db.Client, id uint64) bool {
	t.Helper()
	files := utils.Must(db.Builder[*fs.File](client).Where(db.EQ("id", id)).Get(context.Background()))
	return len(files) > 0
}

// When the disk object is already gone, delete is idempotent: it still removes
// the DB record and succeeds, so a retry after a partial failure can complete
// instead of being blocked forever by an orphaned record.
func TestFileServiceDeleteIdempotentWhenObjectMissing(t *testing.T) {
	ms, server := createFileService(t)
	seedUser(t, ms.DB())
	fileID := seedFile(t, ms.DB(), "some/path/missing.txt")

	// Nothing is written to disk, so the underlying disk delete reports the
	// object as not found.
	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(fmt.Sprintf(`[%d]`, fileID))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()

	assert.Equal(t, 200, resp.StatusCode)
	assert.False(t, fileRecordExists(t, ms.DB(), fileID))
}

func TestFileServiceDelete(t *testing.T) {
	ms, server := createFileService(t)
	seedUser(t, ms.DB())
	fileID := seedFile(t, ms.DB(), "some/path/test.txt")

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

	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(fmt.Sprintf(`[%d]`, fileID))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()

	assert.Equal(t, 200, resp.StatusCode)
	assert.False(t, fileRecordExists(t, ms.DB(), fileID))
}

// A disk delete failure must leave the DB record intact so the user can retry.
func TestFileServiceDeleteDiskErrorKeepsRecord(t *testing.T) {
	stub := &stubDisk{deleteErr: map[string]error{
		"fail/a.txt": errors.New("disk failure"),
	}}
	ms, server := createFileService(t, stub)
	seedUser(t, ms.DB())
	fileID := seedFile(t, ms.DB(), "fail/a.txt")

	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(fmt.Sprintf(`[%d]`, fileID))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()

	assert.Equal(t, 500, resp.StatusCode)
	assert.True(t, fileRecordExists(t, ms.DB(), fileID), "record must survive a disk failure so it can be retried")
}

// In a batch, files whose disk object was removed are cleaned up while files
// whose disk delete failed keep their record (files are processed one by one).
func TestFileServiceDeleteBatchPartialFailure(t *testing.T) {
	stub := &stubDisk{deleteErr: map[string]error{
		"fail/b.txt": errors.New("disk failure"),
	}}
	ms, server := createFileService(t, stub)
	seedUser(t, ms.DB())
	okID := seedFile(t, ms.DB(), "ok/a.txt")
	failID := seedFile(t, ms.DB(), "fail/b.txt")

	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(fmt.Sprintf(`[%d,%d]`, okID, failID))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()

	assert.Equal(t, 500, resp.StatusCode)
	assert.False(t, fileRecordExists(t, ms.DB(), okID), "successfully deleted file should be removed")
	assert.True(t, fileRecordExists(t, ms.DB(), failID), "failed file should be kept for retry")
}

func TestFileServiceDeleteBatchSuccess(t *testing.T) {
	stub := &stubDisk{}
	ms, server := createFileService(t, stub)
	seedUser(t, ms.DB())
	id1 := seedFile(t, ms.DB(), "a.txt")
	id2 := seedFile(t, ms.DB(), "b.txt")
	id3 := seedFile(t, ms.DB(), "c.txt")

	req := httptest.NewRequest("DELETE", "/file", bytes.NewReader([]byte(fmt.Sprintf(`[%d,%d,%d]`, id1, id2, id3))))
	resp := utils.Must(server.Test(req))
	defer func() { assert.NoError(t, resp.Body.Close()) }()

	assert.Equal(t, 200, resp.StatusCode)
	assert.False(t, fileRecordExists(t, ms.DB(), id1))
	assert.False(t, fileRecordExists(t, ms.DB(), id2))
	assert.False(t, fileRecordExists(t, ms.DB(), id3))
}
