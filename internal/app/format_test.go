package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

func TestGroup(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "0"}, {7, "7"}, {999, "999"}, {1000, "1,000"}, {12345, "12,345"}, {123456, "123,456"}, {1234567, "1,234,567"}, {1000000000, "1,000,000,000"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := group(tt.n); got != tt.want {
				t.Errorf("group(%d) = %s, want %s", tt.n, got, tt.want)
			}
		})
	}
}

// The catalogs count in the words of each language, with the thousands set apart.
func TestCounts(t *testing.T) {
	tests := []struct {
		got  string
		want string
	}{
		{locales.ResultRows(0), "0 rows"},
		{locales.ResultRows(1), "1 row"},
		{locales.ResultRows(2), "2 rows"},
		{locales.ResultRows(1500), "1,500 rows"},
		{locales.RelationsMoreColumns(1), "1 more column"},
		{locales.RelationsMoreColumns(3), "3 more columns"},
		{locales.In("ja").ResultRows(1), "1 行"},
		{locales.In("ja").ResultRows(1500), "1,500 行"},
		{locales.In("ja").RelationsMoreColumns(3), "他 3 カラム"},
		{locales.ResultShowingFirst(1000, 25000), "Showing first 1,000 of 25,000 rows"},
		{locales.In("ja").ResultShowingFirst(1000, 25000), "25,000 行のうち最初の 1,000 行を表示"},
		{locales.ExportDone(1, "a.csv"), "Exported 1 row to a.csv"},
		{locales.In("ja").ExportDone(1200, "a.csv"), "1,200 行を a.csv にエクスポートしました"},
		{locales.RelationsReferTo(1), "1 table refers to it"},
		{locales.RelationsReferTo(2), "2 tables refer to it"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestFormatElapsed(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "0 ms"}, {500 * time.Microsecond, "0 ms"}, {42 * time.Millisecond, "42 ms"}, {999 * time.Millisecond, "999 ms"},
		{time.Second, "1.00 s"}, {1500 * time.Millisecond, "1.50 s"}, {90 * time.Second, "90.00 s"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := formatElapsed(tt.d); got != tt.want {
				t.Errorf("formatElapsed(%v) = %s, want %s", tt.d, got, tt.want)
			}
		})
	}
}

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{0, "0 B"}, {1023, "1023 B"}, {1024, "1.0 KB"}, {1536, "1.5 KB"}, {1<<20 - 1, "1024.0 KB"}, {1 << 20, "1.0 MB"}, {5 << 20, "5.0 MB"}, {1 << 30, "1.00 GB"}, {3 << 29, "1.50 GB"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := formatBytes(tt.n); got != tt.want {
				t.Errorf("formatBytes(%d) = %s, want %s", tt.n, got, tt.want)
			}
		})
	}
}

func TestFileName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"what a name can hold", "local-public.users_2", "local-public.users_2"},
		{"a space", "my db", "my_db"},
		{"slashes", "a/b\\c", "a_b_c"},
		{"what a shell reads", "a;b$c", "a_b_c"},
		{"other scripts, a rune at a time", "日本", "__"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileName(tt.in); got != tt.want {
				t.Errorf("fileName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestErrorText(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"canceled", context.Canceled, "Canceled"},
		{"canceled, wrapped", fmt.Errorf("query: %w", context.Canceled), "Canceled"},
		{"of the app", errors.New("connection refused"), "connection refused"},
		{"of the database", &driver.Error{Message: "relation \"x\" does not exist"}, `ERROR: relation "x" does not exist`},
		{"with a detail", &driver.Error{Message: "duplicate key", Detail: "Key (id)=(1) already exists."}, "ERROR: duplicate key · Key (id)=(1) already exists."},
		{"with a hint", &driver.Error{Message: "column \"nmae\" does not exist", Hint: "Perhaps you meant \"name\"."}, `ERROR: column "nmae" does not exist · Hint: Perhaps you meant "name".`},
		{"with a detail and a hint", &driver.Error{Message: "m", Detail: "d", Hint: "h"}, "ERROR: m · d · Hint: h"},
		{"of the database, wrapped", fmt.Errorf("commit: %w", &driver.Error{Message: "m"}), "ERROR: m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errorText(tt.err); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHasText(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		query string
		want  bool
	}{
		{"the start", "customers", "cust", true},
		{"the middle", "customers", "tome", true},
		{"upper case in the name", "Customers", "cust", true},
		{"an empty query", "customers", "", true},
		{"not there", "customers", "order", false},
		{"longer than the name", "ab", "abc", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasText(tt.in, tt.query); got != tt.want {
				t.Errorf("hasText(%q, %q) = %v, want %v", tt.in, tt.query, got, tt.want)
			}
		})
	}
}

func TestResultSummary(t *testing.T) {
	rows := func(n int) [][]driver.Value { return make([][]driver.Value, n) }
	one := []ui.TableColumn{{Title: "id"}}
	tests := []struct {
		name   string
		result *result
		want   string
	}{
		{"a statement with a command tag", &result{command: "UPDATE 3"}, "UPDATE 3 · 5 ms"},
		{"a statement without one", &result{}, "Done · 5 ms"},
		{"no rows", &result{columns: one}, "0 rows · 5 ms"},
		{"one row", &result{columns: one, rows: rows(1), total: 1}, "1 row · 5 ms"},
		{"rows", &result{columns: one, rows: rows(1500)}, "1,500 rows · 5 ms"},
		{"more rows than are kept", &result{columns: one, rows: rows(1000), total: 25000}, "Showing first 1,000 of 25,000 rows · 5 ms"},
		{"rows remain on the server", &result{columns: one, rows: rows(500), stream: openStream{}}, "500+ rows · 5 ms"},
		{"reading was stopped", &result{columns: one, rows: rows(500), stopped: true}, "First 500 rows, reading stopped · 5 ms"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.result.elapsed = 5 * time.Millisecond
			if got := tt.result.summary(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
