package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// format is how rows are written, to a file or to the clipboard.
type format int

const (
	// formatTSV is what a spreadsheet takes when pasted into: NULL and an empty text are both an empty field.
	formatTSV format = iota
	// formatCSV writes NULL as nothing and an empty text as "", as PostgreSQL's COPY does, so that reading it back tells them apart.
	formatCSV
	// formatJSON is an array with an object for each row.
	formatJSON
)

func (f format) extension() string {
	switch f {
	case formatCSV:
		return "csv"
	case formatJSON:
		return "json"
	}
	return "tsv"
}

// rowWriter writes a result in one format: begin once, row for every row, then end.
type rowWriter interface {
	begin(cols []driver.Column) error
	row(values []driver.Value) error
	end() error
}

func newRowWriter(w io.Writer, f format, headers bool) rowWriter {
	switch f {
	case formatCSV:
		return &delimited{w: w, sep: ',', headers: headers, quoteEmpty: true}
	case formatJSON:
		return &jsonRows{w: w}
	}
	return &delimited{w: w, sep: '\t', headers: headers}
}

type delimited struct {
	w          io.Writer
	sep        byte
	headers    bool
	quoteEmpty bool
	buf        []byte
}

func (d *delimited) begin(cols []driver.Column) error {
	if !d.headers {
		return nil
	}
	d.buf = d.buf[:0]
	for i, col := range cols {
		if i > 0 {
			d.buf = append(d.buf, d.sep)
		}
		d.buf = d.field(d.buf, col.Name)
	}
	d.buf = append(d.buf, '\n')
	_, err := d.w.Write(d.buf)
	return err
}

func (d *delimited) row(values []driver.Value) error {
	d.buf = d.buf[:0]
	for i, v := range values {
		if i > 0 {
			d.buf = append(d.buf, d.sep)
		}
		if !v.Null {
			d.buf = d.field(d.buf, v.Text)
		}
	}
	d.buf = append(d.buf, '\n')
	_, err := d.w.Write(d.buf)
	return err
}

func (d *delimited) end() error { return nil }

func (d *delimited) field(buf []byte, s string) []byte {
	plain := s != "" || !d.quoteEmpty
	// Readers trim the spaces around a field that is not quoted.
	if plain && s != "" && (s[0] == ' ' || s[len(s)-1] == ' ') {
		plain = false
	}
	if plain && strings.IndexByte(s, d.sep) < 0 && !strings.ContainsAny(s, "\"\r\n") {
		return append(buf, s...)
	}
	buf = append(buf, '"')
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			buf = append(buf, '"')
		}
		buf = append(buf, s[i])
	}
	return append(buf, '"')
}

type jsonRows struct {
	w io.Writer
	// keys are the names of the columns, each written as the start of a member: `"name": `.
	keys  [][]byte
	kinds []driver.ColumnKind
	rows  int
	buf   []byte
}

func (j *jsonRows) begin(cols []driver.Column) error {
	seen := map[string]int{}
	for _, col := range cols {
		name := col.Name
		// An object holds a name once, so a column named as one before it is numbered: "id", "id_2".
		for seen[name] > 0 {
			seen[col.Name]++
			name = col.Name + "_" + strconv.Itoa(seen[col.Name])
		}
		seen[name]++
		j.keys = append(j.keys, append(jsonText(nil, name), ": "...))
		j.kinds = append(j.kinds, col.Kind)
	}
	_, err := io.WriteString(j.w, "[")
	return err
}

func (j *jsonRows) row(values []driver.Value) error {
	j.buf = j.buf[:0]
	if j.rows > 0 {
		j.buf = append(j.buf, ',')
	}
	j.buf = append(j.buf, "\n  {"...)
	for i, v := range values {
		if i > 0 {
			j.buf = append(j.buf, ", "...)
		}
		j.buf = append(j.buf, j.keys[i]...)
		j.buf = jsonValue(j.buf, v, j.kinds[i])
	}
	j.buf = append(j.buf, '}')
	j.rows++
	_, err := j.w.Write(j.buf)
	return err
}

func (j *jsonRows) end() error {
	tail := "]\n"
	if j.rows > 0 {
		tail = "\n]\n"
	}
	_, err := io.WriteString(j.w, tail)
	return err
}

// jsonValue appends v as the JSON its kind stands for, where its text is that, and as a string otherwise: NaN is no number of JSON.
func jsonValue(buf []byte, v driver.Value, kind driver.ColumnKind) []byte {
	if v.Null {
		return append(buf, "null"...)
	}
	switch kind {
	case driver.KindNumber:
		if s := v.Text; s != "" && (s[0] == '-' || s[0] >= '0' && s[0] <= '9') && json.Valid([]byte(s)) {
			return append(buf, s...)
		}
	case driver.KindBool:
		switch strings.ToLower(v.Text) {
		case "t", "true", "1":
			return append(buf, "true"...)
		case "f", "false", "0":
			return append(buf, "false"...)
		}
	case driver.KindJSON:
		if json.Valid([]byte(v.Text)) {
			var compact bytes.Buffer
			if json.Compact(&compact, []byte(v.Text)) == nil {
				return append(buf, compact.Bytes()...)
			}
		}
	}
	return jsonText(buf, v.Text)
}

func jsonText(buf []byte, s string) []byte {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	// The file is not put into a web page, where < and & would need escaping.
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return append(buf, bytes.TrimSuffix(out.Bytes(), []byte("\n"))...)
}

// valueAt returns what the cell at, of the rows shown, shows: its edit where one is not yet committed.
// A cell of a new row that is left to its default is NULL.
func (r *result) valueAt(at cell) driver.Value {
	created := 0
	if e := r.edits; e != nil {
		created = len(e.inserted)
		if at.row < created {
			if v := e.inserted[at.row][at.col]; v != nil {
				return *v
			}
			return driver.Value{Null: true}
		}
		if v, ok := e.cells[cell{at.row - created, at.col}]; ok {
			return v
		}
	}
	return r.rows[at.row-created][at.col]
}

// chosenCells returns the rows and columns of the block of cells chosen, in the order shown.
// With clicked set, a cell outside the block is the block instead, as a menu opened on it means that cell.
func (r *result) chosenCells(at cell, clicked bool) (rows, cols []int) {
	// The table counts the numbers of the rows as its first column, so at is one further there.
	if clicked && !r.table.CellSelected(at.row, at.col+1) {
		return []int{at.row}, []int{at.col}
	}
	for _, row := range slices.Sorted(r.chosen.All()) {
		if row >= 0 && row < r.shown() {
			rows = append(rows, row)
		}
	}
	for _, id := range r.table.SelectedColumns() {
		if col, err := strconv.Atoi(id); err == nil && col >= 0 && col < len(r.cols) {
			cols = append(cols, col)
		}
	}
	return rows, cols
}

// clip returns the cells of rows and cols as text for the clipboard, or "" when there are none.
func (r *result) clip(rows, cols []int, f format, headers bool) string {
	if len(rows) == 0 || len(cols) == 0 {
		return ""
	}
	// One cell is copied as its value alone, to paste as it is.
	if f == formatTSV && !headers && len(rows) == 1 && len(cols) == 1 {
		return r.valueAt(cell{rows[0], cols[0]}).Text
	}
	var out strings.Builder
	w := newRowWriter(&out, f, headers)
	names := make([]driver.Column, len(cols))
	for i, col := range cols {
		names[i] = r.cols[col]
	}
	w.begin(names)
	values := make([]driver.Value, len(cols))
	for _, row := range rows {
		for i, col := range cols {
			values[i] = r.valueAt(cell{row, col})
		}
		w.row(values)
	}
	w.end()
	return strings.TrimSuffix(out.String(), "\n")
}

// copyItems adds the ways to copy the cells of rows and cols to its menu.
func (r *result) copyItems(c *ui.Context, m *ui.Menu, rows, cols []int) {
	for _, item := range []struct {
		label   string
		format  format
		headers bool
	}{
		{locales.CopyCopy(), formatTSV, false},
		{locales.CopyWithHeaders(), formatTSV, true},
		{locales.CopyAsCSV(), formatCSV, true},
		{locales.CopyAsJSON(), formatJSON, true},
	} {
		it := m.Item(item.label)
		// The plain copy is the one the keys do.
		if item.format == formatTSV && !item.headers {
			it.Shortcut(ui.Cmd, ui.KeyC)
		}
		if it.Chosen() {
			c.WriteClipboard(r.clip(rows, cols, item.format, item.headers))
		}
	}
}

// exportButton builds the button that writes every row of the result to a file.
func (p *QueryPane) exportButton(c *ui.Context) {
	b := iconButton(c, iconExport, locales.ExportExport())
	if p.jobs.running != nil {
		b.Disabled(true).Tooltip(locales.ExportBusyTip())
		return
	}
	b.Menu(func(m *ui.Menu) {
		for _, item := range []struct {
			label  string
			format format
		}{{locales.ExportAsCSV(), formatCSV}, {locales.ExportAsJSON(), formatJSON}} {
			if m.Item(item.label).Chosen() {
				// The dialog that asks for the file holds the UI thread, so it opens after this frame is built.
				p.update(func() { p.export(item.format) })
			}
		}
	})
}

// export asks for a file and writes every row of the result shown to it, as a task of the app.
func (p *QueryPane) export(f format) {
	r := p.result
	if r == nil || len(r.cols) == 0 || p.jobs.running != nil {
		return
	}
	name := p.Connection + "-query"
	if p.table != nil {
		name = p.Connection + "-" + p.table.table
	}
	path, err := p.saveFile(fileName(name) + "." + f.extension())
	if err != nil {
		p.jobs.last = &jobOutcome{text: locales.ExportFailed(err.Error()), failed: true}
		return
	}
	if path == "" {
		return
	}
	read, kept, total := p.exportRows(r)
	file := filepath.Base(path)
	var written atomic.Int64
	p.jobs.start(locales.ExportRunning(file),
		func() (string, float64) { return locales.ResultRows(int(written.Load())), -1 },
		locales.ExportCanceled(file),
		func(ctx context.Context) (string, string, error) {
			err := writeFile(path, func(w io.Writer) error {
				return read(ctx, newRowWriter(w, f, true), &written)
			})
			text := locales.ExportDone(int(written.Load()), file)
			if total > kept {
				text = locales.ExportDoneFirst(kept, total, file)
			}
			return text, path, err
		}, nil)
}

// exportRows returns what writes every row of r's query to a rowWriter, counting them in written as it goes.
// The rows of a table that were not all read are read by a query the app writes, on a session of its own, which leaves the rows shown as they are.
// The result of a query gives the rows kept: total is then how many it had, where that is more than kept.
func (p *QueryPane) exportRows(r *result) (read func(ctx context.Context, out rowWriter, written *atomic.Int64) error, kept, total int) {
	cols, rows := r.cols, r.rows
	fromMemory := func(ctx context.Context, out rowWriter, written *atomic.Int64) error {
		if err := out.begin(cols); err != nil {
			return err
		}
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := out.row(row); err != nil {
				return err
			}
			written.Add(1)
		}
		return out.end()
	}
	// What a query written by hand gave is written as kept: the app runs nothing of the user's a second time.
	q := r.query
	if q == nil || !r.more && !r.stopped {
		return fromMemory, len(rows), r.total
	}
	// The rows of a table are asked for as they were, without the page that ends them.
	all := *q
	all.Limit, all.Offset = 0, 0
	sql, _ := p.drv.Select(all)
	open := p.open
	return func(ctx context.Context, out rowWriter, written *atomic.Int64) error {
		conn, err := open(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		res, err := conn.Query(ctx, sql)
		if err != nil {
			return err
		}
		if !res.NextResultSet() {
			return errors.Join(res.Close(), errors.New("the query gave no rows this time: run it again"))
		}
		err = out.begin(res.Columns())
		for err == nil && res.Next() {
			err = out.row(res.Row())
			written.Add(1)
		}
		if closeErr := res.Close(); closeErr != nil {
			// What stopped the query says more than what writing made of it.
			return closeErr
		}
		if err != nil {
			return err
		}
		return out.end()
	}, 0, 0
}

// writeFile writes to path what write gives it.
// The file takes its name only once it is whole, so one that failed or was canceled is never mistaken for one that worked.
func writeFile(path string, write func(w io.Writer) error) error {
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	buf := bufio.NewWriterSize(f, 1<<16)
	err = write(buf)
	if err == nil {
		err = buf.Flush()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		os.Remove(part)
	}
	return err
}
