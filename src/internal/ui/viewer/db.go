package viewer

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yorukot/superfile/src/internal/archive"
)

// rowsPerPage is the number of rows of a table shown on one page
const rowsPerPage = 100

func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

type column struct {
	name string
	pk   bool
	// refTable is the table that the column references, empty if it is not a foreign key
	refTable string
}

func tableColumns(db *sql.DB, table string, known map[string]string) ([]column, error) {
	rows, err := db.QueryContext(context.Background(), "PRAGMA table_info("+quoteIdent(table)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []column
	for rows.Next() {
		var (
			cid, notNull, pk int
			name, typ        string
			dflt             sql.NullString
		)
		if err = rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, column{name: name, pk: pk > 0})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	fks, err := db.QueryContext(context.Background(), "PRAGMA foreign_key_list("+quoteIdent(table)+")")
	if err != nil {
		return nil, err
	}
	defer fks.Close()
	realName := map[string]bool{}
	for _, r := range known {
		realName[r] = true
	}
	for fks.Next() {
		var (
			id, seq                      int
			ref, from, onUpd, onDel, mtc string
			to                           sql.NullString
		)
		if err = fks.Scan(&id, &seq, &ref, &from, &to, &onUpd, &onDel, &mtc); err != nil {
			return nil, err
		}
		for i := range cols {
			if cols[i].name == from && realName[ref] {
				cols[i].refTable = ref
			}
		}
	}
	return cols, fks.Err()
}

func cellHTML(v any, col column) string {
	switch x := v.(type) {
	case nil:
		return `<i class="null">NULL</i>`
	case []byte:
		return `<i class="null">BLOB, ` + strconv.Itoa(len(x)) + ` bytes</i>`
	default:
		text := html.EscapeString(fmt.Sprint(x))
		if col.refTable != "" {
			return `<a class="fk" href="#" data-t="` + html.EscapeString(col.refTable) + `">` + text + `</a>`
		}
		return text
	}
}

// renderTable builds the body of the page of one page of the rows of a table or view
func renderTable(dbFile, shown string, pageNo int, token string) (string, int, error) {
	names, _, err := archive.SQLiteTables(dbFile)
	if err != nil {
		return "", 0, err
	}
	table, ok := names[shown]
	if !ok {
		return "", 0, fmt.Errorf("no table %s in %s", shown, dbFile)
	}
	db, err := archive.OpenSQLite(dbFile)
	if err != nil {
		return "", 0, err
	}
	defer db.Close()
	var total int
	if err = db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+quoteIdent(table)).
		Scan(&total); err != nil {
		return "", 0, err
	}
	pages := max(1, (total+rowsPerPage-1)/rowsPerPage)
	pageNo = min(max(pageNo, 1), pages)
	cols, err := tableColumns(db, table, names)
	if err != nil {
		return "", 0, err
	}
	rows, err := db.QueryContext(context.Background(),
		"SELECT * FROM "+quoteIdent(table)+" LIMIT ? OFFSET ?", //nolint:gosec // quoted identifier
		rowsPerPage, (pageNo-1)*rowsPerPage)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString(dbStyle)
	fmt.Fprintf(&b, `<div class="dbinfo"><strong>%s</strong> - %d rows, page %d of %d `+
		`(PageUp / PageDown scroll, and change the page at the edge)</div><div class="dbwrap flow"><table id="dbtable"><thead><tr><th>#</th>`,
		html.EscapeString(table), total, pageNo, pages)
	for _, c := range cols {
		label := html.EscapeString(c.name)
		if c.pk {
			label += ` <small>PK</small>`
		}
		if c.refTable != "" {
			label += ` <small>&rarr; ` + html.EscapeString(c.refTable) + `</small>`
		}
		b.WriteString("<th>" + label + "</th>")
	}
	b.WriteString("</tr></thead><tbody>")
	n := (pageNo - 1) * rowsPerPage
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err = rows.Scan(ptrs...); err != nil {
			return "", 0, err
		}
		n++
		b.WriteString("<tr><td class=\"n\">" + strconv.Itoa(n) + "</td>")
		for i, c := range cols {
			b.WriteString("<td>" + cellHTML(vals[i], c) + "</td>")
		}
		b.WriteString("</tr>")
	}
	if err = rows.Err(); err != nil {
		return "", 0, err
	}
	b.WriteString("</tbody></table></div>" + dbScript(token, pageNo, pages))
	return b.String(), pageNo, nil
}

const dbStyle = `<style>
.dbinfo{flex:none!important;margin-bottom:8px;font-size:13px;color:#8b949e}
.dbwrap{flex:none!important;overflow:visible}
#dbtable{border-collapse:collapse;font:13px monospace}
#dbtable{align-self:flex-start}
#dbtable th{position:sticky;top:34px;background:#161b22;text-align:left}
#dbtable th,#dbtable td{border:1px solid #30363d;padding:3px 8px;white-space:pre;max-width:480px;overflow:hidden;text-overflow:ellipsis}
#dbtable td.n{color:#6e7681}
#dbtable small{color:#8b949e}
#dbtable .null{color:#6e7681}
#dbtable a.fk{color:#58a6ff;text-decoration:underline;cursor:pointer}
</style>`

func dbScript(token string, pageNo, pages int) string {
	return `<script>
(() => {
  const cur = ` + strconv.Itoa(pageNo) + `, pages = ` + strconv.Itoa(pages) + `;
  if (location.hash === '#end') scrollTo(0, document.documentElement.scrollHeight);
  addEventListener('keydown', e => {
    if (e.target instanceof HTMLInputElement || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    if (e.key === 'e' || e.key === 'E' || e.key === 'F4') {
      e.preventDefault();
      e.stopImmediatePropagation();
    } else if (e.key === 'PageUp' || e.key === 'PageDown') {
      e.preventDefault();
      e.stopImmediatePropagation();
      const down = e.key === 'PageDown';
      const el = document.documentElement;
      const atEdge = down ? scrollY + innerHeight >= el.scrollHeight - 1 : scrollY <= 0;
      const p = cur + (down ? 1 : -1);
      if (!atEdge) scrollBy(0, (down ? 1 : -1) * 0.9 * innerHeight);
      else if (p >= 1 && p <= pages) location.href = '?p=' + p + (down ? '' : '#end');
    }
  }, true);
  document.getElementById('dbtable').addEventListener('click', e => {
    const a = e.target.closest('a.fk');
    if (!a) return;
    e.preventDefault();
    fetch('/dbgoto/` + token + `?t=' + encodeURIComponent(a.dataset.t), {method: 'POST'})
      .then(r => r.ok ? r.text() : r.text().then(t => { throw new Error(t); }))
      .then(u => { if (u) location.replace(u); })
      .catch(err => alert(err.message));
  });
})();
</script>`
}

func handleDBGoto(w http.ResponseWriter, r *http.Request) {
	e, _, ok := lookup(r, "/dbgoto/")
	mu.Lock()
	fn := gotoHandler
	mu.Unlock()
	if !ok || e.table == "" || r.Method != http.MethodPost || fn == nil {
		http.NotFound(w, r)
		return
	}
	names, _, err := archive.SQLiteTables(e.path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	target := r.URL.Query().Get("t")
	for shown, realName := range names {
		if realName != target {
			continue
		}
		url, gotoErr := fn(e.path + "/" + shown)
		if gotoErr != nil || url == "" {
			http.Error(w, "table not found in the file panel", http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(url))
		return
	}
	http.NotFound(w, r)
}

// renderDBIndex lists the tables and views of a database, each opens its rows
func renderDBIndex(e entry, token string) (string, error) {
	names, order, err := archive.SQLiteTables(e.path)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(dbStyle + `<div class="dbinfo"><strong>` + html.EscapeString(filepath.Base(e.path)) +
		`</strong> - ` + strconv.Itoa(len(order)) + ` tables and views</div><table id="dbtable"><tbody>`)
	for _, shown := range order {
		b.WriteString(`<tr><td><a class="fk" href="/dbopen/` + token + `?t=` + url.QueryEscape(shown) + `">` +
			html.EscapeString(names[shown]) + `</a></td></tr>`)
	}
	b.WriteString("</tbody></table>")
	return page(filepath.Base(e.path), b.String()+editorUI(token, e.editors)), nil
}

// handleDBOpen redirects to the page of a table of the database
func handleDBOpen(w http.ResponseWriter, r *http.Request) {
	e, _, ok := lookup(r, "/dbopen/")
	if !ok || !e.database {
		http.NotFound(w, r)
		return
	}
	names, _, err := archive.SQLiteTables(e.path)
	shown := r.URL.Query().Get("t")
	if _, found := names[shown]; err != nil || !found {
		http.NotFound(w, r)
		return
	}
	target, err := register(entry{path: e.path, table: shown, editors: e.editors})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}
