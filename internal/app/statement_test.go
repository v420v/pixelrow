package app

import (
	"testing"

	"github.com/v420v/pixelrow/internal/driver/sqltext"
)

func TestStatements(t *testing.T) {
	t.Run("the one at the caret", func(t *testing.T) {
		const two = "SELECT 1;\nSELECT 2;"
		const apart = "SELECT 1;\n\n\nSELECT 2"
		const line = "SELECT 1; SELECT 2"
		tests := []struct {
			name string
			sql  string
			// caret is where the caret is in sql, and its start when not set.
			caret int
			want  string
			// none is set where the caret is in no statement.
			none bool
		}{
			{name: "is the first when the caret is at the start", sql: two, want: "SELECT 1"},
			{name: "is the first when the caret is inside it", sql: two, caret: 4, want: "SELECT 1"},
			{name: "is the first when the caret is before its semicolon", sql: two, caret: 8, want: "SELECT 1"},
			{name: "is the first when the caret is after its semicolon on its line", sql: two, caret: 9, want: "SELECT 1"},
			{name: "is the second when the caret is at the start of the next line", sql: two, caret: 10, want: "SELECT 2"},
			{name: "is the second when the caret is inside it", sql: two, caret: 14, want: "SELECT 2"},
			{name: "is the last when the caret is after the last semicolon", sql: two, caret: len(two), want: "SELECT 2"},
			{name: "is the one after when the caret is on an empty line between two", sql: apart, caret: 10, want: "SELECT 2"},
			{name: "is the one before when the caret is between two on one line", sql: line, caret: 9, want: "SELECT 1"},
			{name: "is the second when the caret is at its start on one line", sql: line, caret: 10, want: "SELECT 2"},
			{name: "is the only one when the caret is past it", sql: "SELECT 1  ", caret: 10, want: "SELECT 1"},
			{name: "is none in a query of only space", sql: "  ", caret: 1, none: true},
			{name: "is none in a query of only a comment", sql: "-- nothing", caret: 3, none: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				s, ok := statementAt(sqltext.Dialect{}.Statements(tt.sql), tt.sql, tt.caret)
				if ok == tt.none {
					t.Fatalf("statementAt(%q, %d) found a statement: %v, want %v", tt.sql, tt.caret, ok, !tt.none)
				}
				if got := tt.sql[s.Start:s.End]; got != tt.want {
					t.Errorf("statementAt(%q, %d) = %q, want %q", tt.sql, tt.caret, got, tt.want)
				}
			})
		}
	})

	t.Run("of a connection of a kind the app has no driver for", func(t *testing.T) {
		t.Run("are the whole text as one, so that running it says what is wrong", func(t *testing.T) {
			const sql = "SELECT 1; SELECT 2"
			got := (&QueryPane{}).statements(sql)
			if len(got) != 1 || sql[got[0].Start:got[0].End] != sql {
				t.Errorf("got %v want the whole of %q", got, sql)
			}
		})
	})
}
