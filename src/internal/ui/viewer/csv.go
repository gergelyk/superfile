package viewer

import (
	"encoding/csv"
	"errors"
	"html"
	"io"
	"strconv"
	"strings"
)

// maxCSVRows is the number of rows rendered as a table, the source view shows everything
const maxCSVRows = 5000

// csvTable renders CSV or TSV data as an HTML table, the first row is the header
func csvTable(data string, tsv bool) string {
	r := csv.NewReader(strings.NewReader(data))
	if tsv {
		r.Comma = '\t'
	}
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var b strings.Builder
	b.WriteString(dbStyle + `<div class="dbwrap"><table id="dbtable">`)
	n := 0
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			b.WriteString(`</table><p class="err">` + html.EscapeString(err.Error()) + `</p>`)
			return b.String() + `</div>`
		}
		if n == maxCSVRows+1 {
			b.WriteString(`</tbody></table><p class="dbinfo">Only the first ` + strconv.Itoa(maxCSVRows) +
				` rows are shown, Tab shows the whole file.</p></div>`)
			return b.String()
		}
		cell, open, closeRow := "td", "", ""
		if n == 0 {
			cell, open, closeRow = "th", "<thead>", "</thead><tbody>"
		}
		b.WriteString(open + "<tr>")
		if n == 0 {
			b.WriteString("<th>#</th>")
		} else {
			b.WriteString(`<td class="n">` + strconv.Itoa(n) + "</td>")
		}
		for _, f := range rec {
			b.WriteString("<" + cell + ">" + html.EscapeString(f) + "</" + cell + ">")
		}
		b.WriteString("</tr>" + closeRow)
		n++
	}
	return b.String() + `</tbody></table></div>`
}
