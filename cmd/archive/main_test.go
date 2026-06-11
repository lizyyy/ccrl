//nolint:testpackage
package archive

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"html"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bangumi/server/dal/dao"
	"github.com/bangumi/server/dal/utiltype"
)

func TestBuildArchiveRecords_UnescapesHTMLStrings(t *testing.T) {
	t.Parallel()

	wikiValue := `[nickname|"First Hassan"] Tom & Jerry <tag> 'quote'`
	nameValue := `Tom & Jerry <The "Best">`
	nameCNValue := `6' 1"`

	subject := buildSubjectArchiveRecord(&dao.Subject{
		Name:    mustScanHTMLString(t, html.EscapeString(nameValue)),
		NameCN:  mustScanHTMLString(t, html.EscapeString(nameCNValue)),
		Infobox: mustScanHTMLString(t, html.EscapeString(wikiValue)),
	}, nil, nil, "", 0)
	person := buildPersonArchiveRecord(&dao.Person{
		Name:    mustScanHTMLString(t, html.EscapeString(nameValue)),
		Infobox: mustScanHTMLString(t, html.EscapeString(wikiValue)),
	})
	character := buildCharacterArchiveRecord(&dao.Character{
		Name:    mustScanHTMLString(t, html.EscapeString(nameValue)),
		Infobox: mustScanHTMLString(t, html.EscapeString(wikiValue)),
	})

	require.Equal(t, nameValue, subject.Name)
	require.Equal(t, nameCNValue, subject.NameCN)
	require.Equal(t, wikiValue, subject.Infobox)
	require.Equal(t, nameValue, person.Name)
	require.Equal(t, wikiValue, person.Infobox)
	require.Equal(t, nameValue, character.Name)
	require.Equal(t, wikiValue, character.Infobox)

	assertJSONRoundTrip(t, subject, func(decoded Subject) {
		require.Equal(t, nameValue, decoded.Name)
		require.Equal(t, nameCNValue, decoded.NameCN)
		require.Equal(t, wikiValue, decoded.Infobox)
	})
	assertJSONRoundTrip(t, person, func(decoded Person) {
		require.Equal(t, nameValue, decoded.Name)
		require.Equal(t, wikiValue, decoded.Infobox)
	})
	assertJSONRoundTrip(t, character, func(decoded Character) {
		require.Equal(t, nameValue, decoded.Name)
		require.Equal(t, wikiValue, decoded.Infobox)
	})
}

func TestManifest_FullMode(t *testing.T) {
	t.Parallel()

	m := Manifest{Mode: "full", ExportedAt: 1717200000}

	data, err := json.Marshal(m)
	require.NoError(t, err)

	var decoded Manifest
	require.NoError(t, json.Unmarshal(data, &decoded))

	require.Equal(t, "full", decoded.Mode)
	require.Equal(t, uint32(0), decoded.Since)
	require.Equal(t, uint32(1717200000), decoded.ExportedAt)

	// The "since" field should be omitted in full mode (omitempty).
	var raw map[string]any
	require.NoError(t, json.Unmarshal(data, &raw))
	_, hasSince := raw["since"]
	require.False(t, hasSince, "since field should be omitted in full mode")
}

func TestManifest_IncrementalMode(t *testing.T) {
	t.Parallel()

	m := Manifest{Mode: "incremental", Since: 1717100000, ExportedAt: 1717200000}

	data, err := json.Marshal(m)
	require.NoError(t, err)

	var decoded Manifest
	require.NoError(t, json.Unmarshal(data, &decoded))

	require.Equal(t, "incremental", decoded.Mode)
	require.Equal(t, uint32(1717100000), decoded.Since)
	require.Equal(t, uint32(1717200000), decoded.ExportedAt)
}

func TestBatchIDs(t *testing.T) {
	t.Parallel()

	t.Run("empty input returns nil", func(t *testing.T) {
		t.Parallel()
		require.Nil(t, batchIDs[uint32](nil))
		require.Nil(t, batchIDs([]uint32{}))
	})

	t.Run("fewer than one batch", func(t *testing.T) {
		t.Parallel()
		ids := []uint32{1, 2, 3}
		batches := batchIDs(ids)
		require.Len(t, batches, 1)
		require.Equal(t, ids, batches[0])
	})

	t.Run("exactly one batch", func(t *testing.T) {
		t.Parallel()
		ids := make([]uint32, batchIDSize)
		for i := range ids {
			ids[i] = uint32(i + 1)
		}

		batches := batchIDs(ids)
		require.Len(t, batches, 1)
		require.Equal(t, ids, batches[0])
	})

	t.Run("two batches", func(t *testing.T) {
		t.Parallel()
		ids := make([]uint32, batchIDSize+1)
		for i := range ids {
			ids[i] = uint32(i + 1)
		}

		batches := batchIDs(ids)
		require.Len(t, batches, 2)
		require.Len(t, batches[0], batchIDSize)
		require.Len(t, batches[1], 1)
		require.Equal(t, ids[batchIDSize], batches[1][0])
	})

	t.Run("three full batches", func(t *testing.T) {
		t.Parallel()
		ids := make([]uint32, batchIDSize*3)
		for i := range ids {
			ids[i] = uint32(i + 1)
		}

		batches := batchIDs(ids)
		require.Len(t, batches, 3)

		for _, b := range batches {
			require.Len(t, b, batchIDSize)
		}
	})
}

func TestToSet(t *testing.T) {
	t.Parallel()

	t.Run("empty slice", func(t *testing.T) {
		t.Parallel()
		s := toSet[uint32](nil)
		require.Empty(t, s)
	})

	t.Run("deduplicates", func(t *testing.T) {
		t.Parallel()
		s := toSet([]uint32{1, 2, 2, 3, 3, 3})
		require.Len(t, s, 3)
		require.Contains(t, s, uint32(1))
		require.Contains(t, s, uint32(2))
		require.Contains(t, s, uint32(3))
	})
}

func TestWriteManifest(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	mw, err := zw.Create("manifest.json")
	require.NoError(t, err)

	writeManifest(mw, "incremental", 1717100000, 1717200000)
	require.NoError(t, zw.Close())

	// Read back the zip and verify the manifest entry.
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)

	require.Len(t, zr.File, 1)
	require.Equal(t, "manifest.json", zr.File[0].Name)

	rc, err := zr.File[0].Open()
	require.NoError(t, err)
	defer rc.Close()

	var manifest Manifest
	require.NoError(t, json.NewDecoder(rc).Decode(&manifest))

	require.Equal(t, "incremental", manifest.Mode)
	require.Equal(t, uint32(1717100000), manifest.Since)
	require.Equal(t, uint32(1717200000), manifest.ExportedAt)
}

func TestWriteManifest_FullMode(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	mw, err := zw.Create("manifest.json")
	require.NoError(t, err)

	writeManifest(mw, "full", 0, 1717200000)
	require.NoError(t, zw.Close())

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)

	rc, err := zr.File[0].Open()
	require.NoError(t, err)
	defer rc.Close()

	var manifest Manifest
	require.NoError(t, json.NewDecoder(rc).Decode(&manifest))

	require.Equal(t, "full", manifest.Mode)
	require.Equal(t, uint32(0), manifest.Since)
	require.Equal(t, uint32(1717200000), manifest.ExportedAt)
}

func assertJSONRoundTrip[T any](t *testing.T, value T, assertFn func(decoded T)) {
	t.Helper()

	var buf bytes.Buffer
	encode(&buf, value)

	var decoded T
	require.NoError(t, json.Unmarshal(buf.Bytes(), &decoded))
	assertFn(decoded)
}

func mustScanHTMLString(t *testing.T, value string) utiltype.HTMLEscapedString {
	t.Helper()

	var result utiltype.HTMLEscapedString
	require.NoError(t, (&result).Scan(value))

	return result
}
