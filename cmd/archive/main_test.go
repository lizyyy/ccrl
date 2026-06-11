//nolint:testpackage
package archive

import (
	"bytes"
	"encoding/json"
	"html"
	"testing"
	"time"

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

func TestBuildMeta_FullMode(t *testing.T) {
	t.Parallel()

	now := time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC)
	m := buildMeta(0, now)

	require.Equal(t, "full", m.Mode)
	require.Equal(t, int64(0), m.Since)
	require.Equal(t, "2024-06-15T10:30:00Z", m.GeneratedAt)
	require.Empty(t, m.Comment)
}

func TestBuildMeta_IncrementalMode(t *testing.T) {
	t.Parallel()

	now := time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC)
	sinceTm := int64(1700000000)
	m := buildMeta(sinceTm, now)

	require.Equal(t, "incremental", m.Mode)
	require.Equal(t, sinceTm, m.Since)
	require.Equal(t, "2024-06-15T10:30:00Z", m.GeneratedAt)
	require.NotEmpty(t, m.Comment)
}

func TestBuildMeta_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	now := time.Date(2024, 6, 15, 10, 30, 0, 0, time.UTC)

	for _, tc := range []struct {
		name  string
		since int64
		mode  string
	}{
		{"full", 0, "full"},
		{"incremental", 1700000000, "incremental"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := buildMeta(tc.since, now)
			var buf bytes.Buffer
			encode(&buf, m)

			var decoded Meta
			require.NoError(t, json.Unmarshal(buf.Bytes(), &decoded))
			require.Equal(t, tc.mode, decoded.Mode)
			require.Equal(t, tc.since, decoded.Since)
			require.Equal(t, m.GeneratedAt, decoded.GeneratedAt)
			require.Equal(t, m.Comment, decoded.Comment)
		})
	}
}
