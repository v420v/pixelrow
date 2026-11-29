package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

// written returns what a rowWriter of f makes of cols and rows.
func written(f format, headers bool, cols []driver.Column, rows [][]driver.Value) string {
	var out strings.Builder
	w := newRowWriter(&out, f, headers)
	w.begin(cols)
	for _, row := range rows {
		w.row(row)
	}
	w.end()
	return out.String()
}

func TestDelimitedField(t *testing.T) {
	tests := []struct {
		name   string
		format format
		in     string
		want   string
	}{
		{"csv, plain", formatCSV, "abc", "abc"},
		{"csv, a comma", formatCSV, "a,b", `"a,b"`},
		{"csv, a quote", formatCSV, `say "hi"`, `"say ""hi"""`},
		{"csv, a line feed", formatCSV, "a\nb", "\"a\nb\""},
		{"csv, a carriage return", formatCSV, "a\rb", "\"a\rb\""},
		{"csv, a tab", formatCSV, "a\tb", "a\tb"},
		{"csv, a space before", formatCSV, " a", `" a"`},
		{"csv, a space after", formatCSV, "a ", `"a "`},
		{"csv, a space inside", formatCSV, "a b", "a b"},
		{"csv, empty", formatCSV, "", `""`},
		{"csv, other scripts", formatCSV, "日本語 é", "日本語 é"},
		{"tsv, plain", formatTSV, "abc", "abc"},
		{"tsv, a tab", formatTSV, "a\tb", "\"a\tb\""},
		{"tsv, a comma", formatTSV, "a,b", "a,b"},
		{"tsv, a quote", formatTSV, `a"b`, `"a""b"`},
		{"tsv, a line feed", formatTSV, "a\nb", "\"a\nb\""},
		{"tsv, empty", formatTSV, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := written(tt.format, false, columns("a"), [][]driver.Value{{text(tt.in)}})
			if got != tt.want+"\n" {
				t.Errorf("got %q, want %q", got, tt.want+"\n")
			}
		})
	}
}

func TestRowWriters(t *testing.T) {
	cols := []driver.Column{{Name: "id", Kind: driver.KindNumber}, {Name: "note"}, {Name: "ok", Kind: driver.KindBool}}
	rows := [][]driver.Value{
		{text("1"), text("a, b"), text("t")},
		{text("2"), text(""), text("f")},
		{null, null, null},
	}
	tests := []struct {
		name    string
		format  format
		headers bool
		cols    []driver.Column
		rows    [][]driver.Value
		want    string
	}{
		{"csv", formatCSV, true, cols, rows, "id,note,ok\n1,\"a, b\",t\n2,\"\",f\n,,\n"},
		{"csv without headers", formatCSV, false, cols, rows, "1,\"a, b\",t\n2,\"\",f\n,,\n"},
		{"csv of no rows", formatCSV, true, cols, nil, "id,note,ok\n"},
		{"csv, a header that needs quotes", formatCSV, true, columns("a,b", ""), nil, "\"a,b\",\"\"\n"},
		{"tsv", formatTSV, true, cols, rows, "id\tnote\tok\n1\ta, b\tt\n2\t\tf\n\t\t\n"},
		{"tsv without headers", formatTSV, false, cols, rows[:1], "1\ta, b\tt\n"},
		{"json", formatJSON, true, cols, rows, "[\n" +
			`  {"id": 1, "note": "a, b", "ok": true},` + "\n" +
			`  {"id": 2, "note": "", "ok": false},` + "\n" +
			`  {"id": null, "note": null, "ok": null}` + "\n]\n"},
		{"json of one row", formatJSON, true, cols, rows[:1], "[\n" + `  {"id": 1, "note": "a, b", "ok": true}` + "\n]\n"},
		{"json of no rows", formatJSON, true, cols, nil, "[]\n"},
		{"json, columns of one name", formatJSON, true, columns("id", "id", "x", "id"), [][]driver.Value{{text("a"), text("b"), text("c"), text("d")}}, "[\n" + `  {"id": "a", "id_2": "b", "x": "c", "id_3": "d"}` + "\n]\n"},
		{"json, a name taken by a number given before", formatJSON, true, columns("id", "id_2", "id"), [][]driver.Value{{text("a"), text("b"), text("c")}}, "[\n" + `  {"id": "a", "id_2": "b", "id_3": "c"}` + "\n]\n"},
		{"json, a name that needs escaping", formatJSON, true, columns(`a"b`), [][]driver.Value{{text("x")}}, "[\n" + `  {"a\"b": "x"}` + "\n]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := written(tt.format, tt.headers, tt.cols, tt.rows); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestJSONValue(t *testing.T) {
	tests := []struct {
		name string
		v    driver.Value
		kind driver.ColumnKind
		want string
	}{
		{"NULL", null, driver.KindText, "null"},
		{"NULL of a number", null, driver.KindNumber, "null"},
		{"a text", text("abc"), driver.KindText, `"abc"`},
		{"a text of digits stays a text", text("42"), driver.KindText, `"42"`},
		{"a text with what JSON escapes", text("a\"b\\c\nd\te"), driver.KindText, `"a\"b\\c\nd\te"`},
		{"a text with what only a web page escapes", text("<a> & </a>"), driver.KindText, `"<a> & </a>"`},
		{"a text of other scripts", text("日本語 é"), driver.KindText, `"日本語 é"`},
		{"an integer", text("42"), driver.KindNumber, "42"},
		{"a negative fraction", text("-2.50"), driver.KindNumber, "-2.50"},
		{"an exponent", text("1e3"), driver.KindNumber, "1e3"},
		{"a number past what a float holds", text("123456789012345678901234567890"), driver.KindNumber, "123456789012345678901234567890"},
		{"a number with a leading zero", text("007"), driver.KindNumber, `"007"`},
		{"NaN", text("NaN"), driver.KindNumber, `"NaN"`},
		{"Infinity", text("-Infinity"), driver.KindNumber, `"-Infinity"`},
		{"a number with a currency sign", text("$1.00"), driver.KindNumber, `"$1.00"`},
		{"a word that is JSON in a number column", text("true"), driver.KindNumber, `"true"`},
		{"an empty number", text(""), driver.KindNumber, `""`},
		{"true as t", text("t"), driver.KindBool, "true"},
		{"false as f", text("f"), driver.KindBool, "false"},
		{"true as a word", text("true"), driver.KindBool, "true"},
		{"false in upper case", text("FALSE"), driver.KindBool, "false"},
		{"true as 1", text("1"), driver.KindBool, "true"},
		{"false as 0", text("0"), driver.KindBool, "false"},
		{"a boolean that is neither", text("maybe"), driver.KindBool, `"maybe"`},
		{"an object", text(`{"a": [1, 2]}`), driver.KindJSON, `{"a":[1,2]}`},
		{"an array over lines", text("[\n  1,\n  2\n]"), driver.KindJSON, "[1,2]"},
		{"a string of JSON", text(`"x"`), driver.KindJSON, `"x"`},
		{"what is not JSON in a JSON column", text("{a: 1}"), driver.KindJSON, `"{a: 1}"`},
		{"an object in a column of text stays a text", text(`{"a": 1}`), driver.KindText, `"{\"a\": 1}"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(jsonValue(nil, tt.v, tt.kind)); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestValueAt(t *testing.T) {
	set := func(v driver.Value) *driver.Value { return &v }
	rows := [][]driver.Value{{text("1"), text("Ann")}, {text("2"), null}}
	withEdits := &edits{
		cells:    map[cell]driver.Value{{0, 1}: text("Anna"), {1, 1}: text("Bob")},
		inserted: [][]*driver.Value{{nil, set(text("Di"))}},
	}
	tests := []struct {
		name  string
		edits *edits
		at    cell
		want  driver.Value
	}{
		{"a result that is not edited", nil, cell{0, 1}, text("Ann")},
		{"NULL", nil, cell{1, 1}, null},
		{"a value of a new row", withEdits, cell{0, 1}, text("Di")},
		{"a cell of a new row left to its default", withEdits, cell{0, 0}, null},
		{"an edit, below the new row", withEdits, cell{1, 1}, text("Anna")},
		{"a cell not edited, below the new row", withEdits, cell{1, 0}, text("1")},
		{"an edit over NULL", withEdits, cell{2, 1}, text("Bob")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &result{rows: rows, edits: tt.edits}
			if got := r.valueAt(tt.at); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClip(t *testing.T) {
	r := &result{
		cols: []driver.Column{{Name: "id", Kind: driver.KindNumber}, {Name: "name"}, {Name: "note"}},
		rows: [][]driver.Value{
			{text("1"), text("Ann"), text("a\tb")},
			{text("2"), text("Bob"), null},
			{text("3"), text("Cy"), text("")},
		},
	}
	tests := []struct {
		name    string
		rows    []int
		cols    []int
		format  format
		headers bool
		want    string
	}{
		{"one cell is its value alone", []int{0}, []int{1}, formatTSV, false, "Ann"},
		{"one cell with what a block would quote", []int{0}, []int{2}, formatTSV, false, "a\tb"},
		{"one cell that is NULL", []int{1}, []int{2}, formatTSV, false, ""},
		{"one cell with its header", []int{0}, []int{1}, formatTSV, true, "name\nAnn"},
		{"a block", []int{0, 1}, []int{0, 1}, formatTSV, false, "1\tAnn\n2\tBob"},
		{"a block with headers", []int{0, 1}, []int{0, 1}, formatTSV, true, "id\tname\n1\tAnn\n2\tBob"},
		{"rows and columns that are not side by side", []int{0, 2}, []int{0, 2}, formatTSV, false, "1\t\"a\tb\"\n3\t"},
		{"columns in the order given", []int{0}, []int{1, 0}, formatTSV, false, "Ann\t1"},
		{"a column", []int{0, 1, 2}, []int{1}, formatTSV, false, "Ann\nBob\nCy"},
		{"csv", []int{1, 2}, []int{0, 2}, formatCSV, true, "id,note\n2,\n3,\"\""},
		{"json", []int{1}, []int{0, 2}, formatJSON, true, "[\n  {\"id\": 2, \"note\": null}\n]"},
		{"no rows", nil, []int{0}, formatTSV, false, ""},
		{"no columns", []int{0}, nil, formatTSV, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.clip(tt.rows, tt.cols, tt.format, tt.headers); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// openStream stands for a result whose rows are not all read.
type openStream struct{ driver.Results }

func TestExportRows(t *testing.T) {
	rows := [][]driver.Value{{text("1")}, {text("2")}}
	tests := []struct {
		name   string
		result *result
		// again is set where the rows are read by running the query again, which this test does not do.
		again     bool
		wantKept  int
		wantTotal int
	}{
		{"every row is read", &result{sql: "SELECT 1", rows: rows}, false, 2, 0},
		{"rows remain on the server", &result{sql: "SELECT 1", rows: rows, stream: openStream{}}, true, 0, 0},
		{"reading was stopped", &result{sql: "SELECT 1", rows: rows, stopped: true}, true, 0, 0},
		{"a query that may write, with rows past those kept", &result{sql: "DELETE FROM t RETURNING *", rows: rows, total: 5000}, false, 2, 5000},
		{"several statements, with rows past those kept", &result{sql: "SELECT 1; SELECT 2", rows: rows, total: 5000}, false, 2, 5000},
		{"a query that may write, read whole", &result{sql: "DELETE FROM t RETURNING *", rows: rows, total: 2}, false, 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.result.cols = columns("id")
			p := &QueryPane{}
			read, kept, total := p.exportRows(tt.result)
			if kept != tt.wantKept || total != tt.wantTotal {
				t.Errorf("kept %d of %d, want %d of %d", kept, total, tt.wantKept, tt.wantTotal)
			}
			if tt.again {
				return
			}
			var out strings.Builder
			var n atomic.Int64
			if err := read(context.Background(), newRowWriter(&out, formatCSV, true), &n); err != nil {
				t.Fatal(err)
			}
			if out.String() != "id\n1\n2\n" || n.Load() != 2 {
				t.Errorf("wrote %q and counted %d rows", out.String(), n.Load())
			}
		})
	}
}

func TestExportRowsStopsWhenCanceled(t *testing.T) {
	p := &QueryPane{}
	read, _, _ := p.exportRows(&result{sql: "SELECT 1", cols: columns("id"), rows: [][]driver.Value{{text("1")}}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var n atomic.Int64
	if err := read(ctx, newRowWriter(io.Discard, formatCSV, true), &n); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if n.Load() != 0 {
		t.Errorf("counted %d rows", n.Load())
	}
}

func TestWriteFile(t *testing.T) {
	failed := errors.New("no more rows")
	tests := []struct {
		name string
		// before is what the file holds already, when it is not "".
		before  string
		write   func(w io.Writer) error
		wantErr error
		// want is what the file holds after, and "" for no file.
		want string
	}{
		{"a new file", "", func(w io.Writer) error { _, err := io.WriteString(w, "a,b\n"); return err }, nil, "a,b\n"},
		{"over a file", "old", func(w io.Writer) error { _, err := io.WriteString(w, "new"); return err }, nil, "new"},
		{"more than the buffer holds", "", func(w io.Writer) error { _, err := io.WriteString(w, strings.Repeat("x", 200_000)); return err }, nil, strings.Repeat("x", 200_000)},
		{"a failure leaves no file", "", func(w io.Writer) error { io.WriteString(w, "half"); return failed }, failed, ""},
		{"a failure leaves the file that was there", "old", func(w io.Writer) error { io.WriteString(w, "half"); return failed }, failed, "old"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "out.csv")
			if tt.before != "" {
				if err := os.WriteFile(path, []byte(tt.before), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := writeFile(path, tt.write); !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			got, err := os.ReadFile(path)
			if tt.want == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("the file is there: %q, %v", got, err)
				}
			} else if string(got) != tt.want {
				t.Errorf("the file holds %d bytes, want %d", len(got), len(tt.want))
			}
			if entries, _ := os.ReadDir(dir); len(entries) > 1 || len(entries) == 1 && entries[0].Name() != "out.csv" {
				t.Errorf("the folder holds %v", entries)
			}
		})
	}
}

func TestFormatExtension(t *testing.T) {
	tests := []struct {
		format format
		want   string
	}{{formatTSV, "tsv"}, {formatCSV, "csv"}, {formatJSON, "json"}}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.format.extension(); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
