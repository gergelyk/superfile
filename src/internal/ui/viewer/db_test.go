package viewer

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	_ "modernc.org/sqlite"
)

func TestRenderTable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "t.db")
	db, err := sql.Open("sqlite", file)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE owner(id INTEGER PRIMARY KEY, name TEXT);
		CREATE TABLE pet(id INTEGER PRIMARY KEY, owner_id INTEGER REFERENCES owner(id));
		INSERT INTO owner VALUES (1, 'ann');`)
	require.NoError(t, err)
	for i := range rowsPerPage + 5 {
		_, err = db.Exec("INSERT INTO pet VALUES (?, 1)", i)
		require.NoError(t, err)
	}
	require.NoError(t, db.Close())

	body, pageNo, err := renderTable(file, "pet", 2, "tok")
	require.NoError(t, err)
	require.Equal(t, 2, pageNo)
	require.Contains(t, body, "page 2 of 2")
	require.Equal(t, 5, strings.Count(body, `class="n"`))
	require.Contains(t, body, `data-t="owner"`)

	_, _, err = renderTable(file, "missing", 1, "tok")
	require.Error(t, err)
}

func TestCSVTable(t *testing.T) {
	out := csvTable("a,b\n1,<x>\n2,\"y,z\"\n", false)
	require.Contains(t, out, "<th>a</th>")
	require.Contains(t, out, "<td>&lt;x&gt;</td>")
	require.Contains(t, out, "<td>y,z</td>")
}
