package archive

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// ErrSQLiteTable is returned for the operations that are not available on the tables of a database
var ErrSQLiteTable = errors.New("not available for SQLite tables")

const sqliteMagic = "SQLite format 3\x00"

// Tables and views are regular read-only files. Marker bits tell them apart, so that the file panel
// can show different icons.
const (
	tableMode fs.FileMode = 0o444 | fs.ModeExclusive
	viewMode  fs.FileMode = 0o444 | fs.ModeTemporary
)

// IsSQLiteName tells whether the file name looks like an SQLite database
func IsSQLiteName(name string) bool {
	return KindOf(name) == KindSQLite
}

// OpenSQLite opens the database read-only
func OpenSQLite(file string) (*sql.DB, error) {
	u := url.URL{Path: file}
	return sql.Open("sqlite", "file:"+u.EscapedPath()+"?mode=ro")
}

func checkSQLiteHeader(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, len(sqliteMagic))
	if _, err = io.ReadFull(f, head); err != nil || string(head) != sqliteMagic {
		return fmt.Errorf("%s is not an SQLite database", file)
	}
	return nil
}

// shownName is the name of a table in the file panel, it cannot contain a path separator
func shownName(table string) string {
	return strings.ReplaceAll(table, "/", "_")
}

// SQLiteTables lists tables and views of the database. It maps the shown names to the real ones.
func SQLiteTables(file string) (map[string]string, []string, error) {
	names, order, _, err := listSQLite(file)
	return names, order, err
}

// listSQLite also returns the shown names of the views
func listSQLite(file string) (map[string]string, []string, map[string]bool, error) {
	if err := checkSQLiteHeader(file); err != nil {
		return nil, nil, nil, err
	}
	db, err := OpenSQLite(file)
	if err != nil {
		return nil, nil, nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(
		context.Background(),
		`SELECT name, type FROM sqlite_master WHERE type IN ('table','view') `+
			`AND name NOT LIKE 'sqlite_%' ORDER BY name`,
	)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	names := map[string]string{}
	views := map[string]bool{}
	var order []string
	for rows.Next() {
		var name, typ string
		if err = rows.Scan(&name, &typ); err != nil {
			return nil, nil, nil, err
		}
		names[shownName(name)] = name
		order = append(order, shownName(name))
		views[shownName(name)] = typ == "view"
	}
	return names, order, views, rows.Err()
}

func iterateSQLite(file string, fn func(e entry, open func() (io.Reader, error)) error) error {
	st, err := os.Stat(file)
	if err != nil {
		return err
	}
	_, order, views, err := listSQLite(file)
	if err != nil {
		return err
	}
	for _, name := range order {
		mode := tableMode
		if views[name] {
			mode = viewMode
		}
		if err = fn(entry{name: name, mode: mode, mod: st.ModTime()}, nil); err != nil {
			return err
		}
	}
	return nil
}

// SQLiteTable splits a path inside a database into the database file and the shown table name
func SQLiteTable(p string) (string, string, bool) {
	file, inner, ok := Split(p)
	if !ok || inner == "" || !IsSQLiteName(file) {
		return "", "", false
	}
	return file, inner, true
}
