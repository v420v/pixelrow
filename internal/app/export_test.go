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

// openStream stands for a result whose rows are not all read.
type openStream struct{ driver.Results }

func TestExporting(t *testing.T) {
	// field is a case of one value written to a file of fields.
	type field struct {
		name string
		in   string
		want string
	}
	fields := []struct {
		name   string
		format format
		tests  []field
	}{
		{name: "in CSV", format: formatCSV, tests: []field{
			{name: "writes a plain text as it is", in: "abc", want: "abc"},
			{name: "quotes a text with a comma", in: "a,b", want: `"a,b"`},
			{name: "quotes a text with a quote, and doubles the quote", in: `say "hi"`, want: `"say ""hi"""`},
			{name: "quotes a text with a line feed", in: "a\nb", want: "\"a\nb\""},
			{name: "quotes a text with a carriage return", in: "a\rb", want: "\"a\rb\""},
			{name: "writes a text with a tab as it is", in: "a\tb", want: "a\tb"},
			{name: "quotes a text with a space before", in: " a", want: `" a"`},
			{name: "quotes a text with a space after", in: "a ", want: `"a "`},
			{name: "writes a text with a space inside as it is", in: "a b", want: "a b"},
			{name: "writes an empty text as two quotes", want: `""`},
			{name: "writes other scripts as they are", in: "日本語 é", want: "日本語 é"},
		}},
		{name: "in TSV", format: formatTSV, tests: []field{
			{name: "writes a plain text as it is", in: "abc", want: "abc"},
			{name: "quotes a text with a tab", in: "a\tb", want: "\"a\tb\""},
			{name: "writes a text with a comma as it is", in: "a,b", want: "a,b"},
			{name: "quotes a text with a quote, and doubles the quote", in: `a"b`, want: `"a""b"`},
			{name: "quotes a text with a line feed", in: "a\nb", want: "\"a\nb\""},
			{name: "writes an empty text as nothing"},
		}},
	}
	for _, group := range fields {
		t.Run(group.name, func(t *testing.T) {
			for _, tt := range group.tests {
				t.Run(tt.name, func(t *testing.T) {
					got := written(group.format, false, columns("a"), [][]driver.Value{{text(tt.in)}})
					if got != tt.want+"\n" {
						t.Errorf("got %q, want %q", got, tt.want+"\n")
					}
				})
			}
		})
	}

	t.Run("in JSON", func(t *testing.T) {
		tests := []struct {
			name string
			v    driver.Value
			// kind is that of the column, and text when not set.
			kind driver.ColumnKind
			want string
		}{
			{name: "writes NULL as null", v: null, want: "null"},
			{name: "writes NULL of a number as null", v: null, kind: driver.KindNumber, want: "null"},
			{name: "writes a text in quotes", v: text("abc"), want: `"abc"`},
			{name: "keeps a text of digits a text", v: text("42"), want: `"42"`},
			{name: "escapes in a text what JSON escapes", v: text("a\"b\\c\nd\te"), want: `"a\"b\\c\nd\te"`},
			{name: "writes as it is what only a web page escapes", v: text("<a> & </a>"), want: `"<a> & </a>"`},
			{name: "writes a text of other scripts as it is", v: text("日本語 é"), want: `"日本語 é"`},
			{name: "writes an integer as a number", v: text("42"), kind: driver.KindNumber, want: "42"},
			{name: "writes a negative fraction as it was read", v: text("-2.50"), kind: driver.KindNumber, want: "-2.50"},
			{name: "writes an exponent as it was read", v: text("1e3"), kind: driver.KindNumber, want: "1e3"},
			{name: "writes every digit of a number past what a float holds", v: text("123456789012345678901234567890"), kind: driver.KindNumber, want: "123456789012345678901234567890"},
			{name: "quotes a number with a leading zero", v: text("007"), kind: driver.KindNumber, want: `"007"`},
			{name: "quotes NaN", v: text("NaN"), kind: driver.KindNumber, want: `"NaN"`},
			{name: "quotes Infinity", v: text("-Infinity"), kind: driver.KindNumber, want: `"-Infinity"`},
			{name: "quotes a number with a currency sign", v: text("$1.00"), kind: driver.KindNumber, want: `"$1.00"`},
			{name: "quotes a word of JSON in a column of numbers", v: text("true"), kind: driver.KindNumber, want: `"true"`},
			{name: "writes an empty number as an empty text", v: text(""), kind: driver.KindNumber, want: `""`},
			{name: "writes the boolean t as true", v: text("t"), kind: driver.KindBool, want: "true"},
			{name: "writes the boolean f as false", v: text("f"), kind: driver.KindBool, want: "false"},
			{name: "writes the boolean true as true", v: text("true"), kind: driver.KindBool, want: "true"},
			{name: "writes the boolean FALSE in upper case as false", v: text("FALSE"), kind: driver.KindBool, want: "false"},
			{name: "writes the boolean 1 as true", v: text("1"), kind: driver.KindBool, want: "true"},
			{name: "writes the boolean 0 as false", v: text("0"), kind: driver.KindBool, want: "false"},
			{name: "quotes a boolean that is neither true nor false", v: text("maybe"), kind: driver.KindBool, want: `"maybe"`},
			{name: "writes an object of a JSON column as an object, without its spaces", v: text(`{"a": [1, 2]}`), kind: driver.KindJSON, want: `{"a":[1,2]}`},
			{name: "writes an array over lines of a JSON column on one line", v: text("[\n  1,\n  2\n]"), kind: driver.KindJSON, want: "[1,2]"},
			{name: "writes a string of a JSON column as it is", v: text(`"x"`), kind: driver.KindJSON, want: `"x"`},
			{name: "quotes what is not JSON in a JSON column", v: text("{a: 1}"), kind: driver.KindJSON, want: `"{a: 1}"`},
			{name: "keeps an object in a column of text a text", v: text(`{"a": 1}`), want: `"{\"a\": 1}"`},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := string(jsonValue(nil, tt.v, tt.kind)); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})

	t.Run("of a result", func(t *testing.T) {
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
			// cols are the columns of the result, and cols when not set.
			cols []driver.Column
			rows [][]driver.Value
			want string
		}{
			{
				name:    "writes CSV under a line of headers, with NULL as an empty field",
				format:  formatCSV,
				headers: true,
				rows:    rows,
				want:    "id,note,ok\n1,\"a, b\",t\n2,\"\",f\n,,\n",
			},
			{
				name:   "writes CSV without headers when they are not asked for",
				format: formatCSV,
				rows:   rows,
				want:   "1,\"a, b\",t\n2,\"\",f\n,,\n",
			},
			{
				name:    "writes the headers alone for CSV of no rows",
				format:  formatCSV,
				headers: true,
				want:    "id,note,ok\n",
			},
			{
				name:    "quotes a CSV header that needs quotes",
				format:  formatCSV,
				headers: true,
				cols:    columns("a,b", ""),
				want:    "\"a,b\",\"\"\n",
			},
			{
				name:    "writes TSV under a line of headers, with NULL and an empty text both as an empty field",
				format:  formatTSV,
				headers: true,
				rows:    rows,
				want:    "id\tnote\tok\n1\ta, b\tt\n2\t\tf\n\t\t\n",
			},
			{
				name:   "writes TSV without headers when they are not asked for",
				format: formatTSV,
				rows:   rows[:1],
				want:   "1\ta, b\tt\n",
			},
			{
				name:    "writes JSON as an array with an object for each row",
				format:  formatJSON,
				headers: true,
				rows:    rows,
				want: "[\n" +
					`  {"id": 1, "note": "a, b", "ok": true},` + "\n" +
					`  {"id": 2, "note": "", "ok": false},` + "\n" +
					`  {"id": null, "note": null, "ok": null}` + "\n]\n",
			},
			{
				name:    "writes JSON of one row without a comma after it",
				format:  formatJSON,
				headers: true,
				rows:    rows[:1],
				want:    "[\n" + `  {"id": 1, "note": "a, b", "ok": true}` + "\n]\n",
			},
			{
				name:    "writes JSON of no rows as an empty array",
				format:  formatJSON,
				headers: true,
				want:    "[]\n",
			},
			{
				name:    "numbers the JSON keys of columns of one name",
				format:  formatJSON,
				headers: true,
				cols:    columns("id", "id", "x", "id"),
				rows:    [][]driver.Value{{text("a"), text("b"), text("c"), text("d")}},
				want:    "[\n" + `  {"id": "a", "id_2": "b", "x": "c", "id_3": "d"}` + "\n]\n",
			},
			{
				name:    "passes over a numbered JSON key that a column before has taken",
				format:  formatJSON,
				headers: true,
				cols:    columns("id", "id_2", "id"),
				rows:    [][]driver.Value{{text("a"), text("b"), text("c")}},
				want:    "[\n" + `  {"id": "a", "id_2": "b", "id_3": "c"}` + "\n]\n",
			},
			{
				name:    "escapes a JSON key that needs escaping",
				format:  formatJSON,
				headers: true,
				cols:    columns(`a"b`),
				rows:    [][]driver.Value{{text("x")}},
				want:    "[\n" + `  {"a\"b": "x"}` + "\n]\n",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				c := tt.cols
				if c == nil {
					c = cols
				}
				if got := written(tt.format, tt.headers, c, tt.rows); got != tt.want {
					t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
				}
			})
		}
	})

	t.Run("of the rows of a query", func(t *testing.T) {
		rows := [][]driver.Value{{text("1")}, {text("2")}}
		tests := []struct {
			name string
			// sql is the query of the result, and SELECT 1 when not set.
			sql string
			// open is set for a result with rows left on the server.
			open    bool
			stopped bool
			// total is how many rows the query had, where it counted them.
			total int
			// again is set where the rows are read by running the query again, which this test does not do.
			again     bool
			wantKept  int
			wantTotal int
		}{
			{
				name:     "writes the rows read when every row is read",
				wantKept: 2,
			},
			{
				name:  "runs the query again when rows remain on the server",
				open:  true,
				again: true,
			},
			{
				name:    "runs the query again when reading was stopped",
				stopped: true,
				again:   true,
			},
			{
				name:      "writes the rows kept of a query that may write, and tells how many it had",
				sql:       "DELETE FROM t RETURNING *",
				total:     5000,
				wantKept:  2,
				wantTotal: 5000,
			},
			{
				name:      "writes the rows kept of several statements, and tells how many they had",
				sql:       "SELECT 1; SELECT 2",
				total:     5000,
				wantKept:  2,
				wantTotal: 5000,
			},
			{
				name:      "writes the rows of a query that may write when it kept them all",
				sql:       "DELETE FROM t RETURNING *",
				total:     2,
				wantKept:  2,
				wantTotal: 2,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				r := &result{sql: tt.sql, cols: columns("id"), rows: rows, stopped: tt.stopped, total: tt.total}
				if r.sql == "" {
					r.sql = "SELECT 1"
				}
				if tt.open {
					r.stream = openStream{}
				}
				p := &QueryPane{drv: testDriver{}}
				read, kept, total := p.exportRows(r)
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

		t.Run("stops when it is canceled", func(t *testing.T) {
			p := &QueryPane{drv: testDriver{}}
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
		})
	})

	t.Run("to a file", func(t *testing.T) {
		failed := errors.New("no more rows")
		// writes returns what writes text, and then fails with err when it is not nil.
		writes := func(text string, err error) func(w io.Writer) error {
			return func(w io.Writer) error {
				if _, werr := io.WriteString(w, text); werr != nil && err == nil {
					return werr
				}
				return err
			}
		}
		tests := []struct {
			name string
			// before is what the file holds already, when it is not "".
			before  string
			write   func(w io.Writer) error
			wantErr error
			// want is what the file holds after, and "" for no file.
			want string
		}{
			{
				name:  "writes a new file",
				write: writes("a,b\n", nil),
				want:  "a,b\n",
			},
			{
				name:   "writes over the file that was there",
				before: "old",
				write:  writes("new", nil),
				want:   "new",
			},
			{
				name:  "writes more than the buffer holds",
				write: writes(strings.Repeat("x", 200_000), nil),
				want:  strings.Repeat("x", 200_000),
			},
			{
				name:    "leaves no file after a failure",
				write:   writes("half", failed),
				wantErr: failed,
			},
			{
				name:    "leaves the file that was there after a failure",
				before:  "old",
				write:   writes("half", failed),
				wantErr: failed,
				want:    "old",
			},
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

		extensions := []struct {
			name   string
			format format
			want   string
		}{
			{name: "names a file of TSV with the extension tsv", format: formatTSV, want: "tsv"},
			{name: "names a file of CSV with the extension csv", format: formatCSV, want: "csv"},
			{name: "names a file of JSON with the extension json", format: formatJSON, want: "json"},
		}
		for _, tt := range extensions {
			t.Run(tt.name, func(t *testing.T) {
				if got := tt.format.extension(); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})
}

func TestCopying(t *testing.T) {
	t.Run("of the value a cell shows", func(t *testing.T) {
		set := func(v driver.Value) *driver.Value { return &v }
		rows := [][]driver.Value{{text("1"), text("Ann")}, {text("2"), null}}
		withEdits := &edits{
			cells:    map[cell]driver.Value{{0, 1}: text("Anna"), {1, 1}: text("Bob")},
			inserted: [][]*driver.Value{{nil, set(text("Di"))}},
		}
		tests := []struct {
			name string
			// edits are those of the result, and nil for one that is not edited.
			edits *edits
			at    cell
			want  driver.Value
		}{
			{name: "takes the value read from a result that is not edited", at: cell{0, 1}, want: text("Ann")},
			{name: "takes NULL as NULL", at: cell{1, 1}, want: null},
			{name: "takes the value given to a new row", edits: withEdits, at: cell{0, 1}, want: text("Di")},
			{name: "takes NULL from a cell of a new row left to its default", edits: withEdits, at: cell{0, 0}, want: null},
			{name: "takes the edit of a row below the new row", edits: withEdits, at: cell{1, 1}, want: text("Anna")},
			{name: "takes the value read from a cell not edited below the new row", edits: withEdits, at: cell{1, 0}, want: text("1")},
			{name: "takes the edit made over NULL", edits: withEdits, at: cell{2, 1}, want: text("Bob")},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				r := &result{rows: rows, edits: tt.edits}
				if got := r.valueAt(tt.at); got != tt.want {
					t.Errorf("got %+v, want %+v", got, tt.want)
				}
			})
		}
	})

	t.Run("to the clipboard", func(t *testing.T) {
		r := &result{
			cols: []driver.Column{{Name: "id", Kind: driver.KindNumber}, {Name: "name"}, {Name: "note"}},
			rows: [][]driver.Value{
				{text("1"), text("Ann"), text("a\tb")},
				{text("2"), text("Bob"), null},
				{text("3"), text("Cy"), text("")},
			},
		}
		tests := []struct {
			name string
			rows []int
			cols []int
			// format is TSV when not set.
			format  format
			headers bool
			want    string
		}{
			{name: "copies one cell as its value alone", rows: []int{0}, cols: []int{1}, want: "Ann"},
			{name: "copies one cell without the quotes a block would give it", rows: []int{0}, cols: []int{2}, want: "a\tb"},
			{name: "copies one cell that is NULL as nothing", rows: []int{1}, cols: []int{2}},
			{name: "copies one cell under its header when headers are asked for", rows: []int{0}, cols: []int{1}, headers: true, want: "name\nAnn"},
			{name: "copies a block as a line for each row, without a line feed at the end", rows: []int{0, 1}, cols: []int{0, 1}, want: "1\tAnn\n2\tBob"},
			{name: "copies a block under its headers when headers are asked for", rows: []int{0, 1}, cols: []int{0, 1}, headers: true, want: "id\tname\n1\tAnn\n2\tBob"},
			{name: "copies rows and columns that are not side by side as one block", rows: []int{0, 2}, cols: []int{0, 2}, want: "1\t\"a\tb\"\n3\t"},
			{name: "copies the columns in the order given", rows: []int{0}, cols: []int{1, 0}, want: "Ann\t1"},
			{name: "copies a column as a line for each row", rows: []int{0, 1, 2}, cols: []int{1}, want: "Ann\nBob\nCy"},
			{name: "copies as CSV when asked for it", rows: []int{1, 2}, cols: []int{0, 2}, format: formatCSV, headers: true, want: "id,note\n2,\n3,\"\""},
			{name: "copies as JSON when asked for it", rows: []int{1}, cols: []int{0, 2}, format: formatJSON, headers: true, want: "[\n  {\"id\": 2, \"note\": null}\n]"},
			{name: "copies nothing when no rows are chosen", cols: []int{0}},
			{name: "copies nothing when no columns are chosen", rows: []int{0}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := r.clip(tt.rows, tt.cols, tt.format, tt.headers); got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			})
		}
	})
}
