package sqlite

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestPlans(t *testing.T) {
	tests := []struct {
		name    string
		columns []string
		rows    [][]string
		// want is nil for a result that stays the rows it came in.
		want *driver.Plan
	}{
		{
			name:    "puts a step under the step its row names as its parent",
			columns: []string{"id", "parent", "notused", "detail"},
			rows: [][]string{
				{"3", "0", "0", "USE TEMP B-TREE FOR ORDER BY"},
				{"9", "0", "0", "LIST SUBQUERY 1"},
				{"11", "9", "0", "CREATE BLOOM FILTER"},
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{
				{Operation: "USE TEMP B-TREE FOR ORDER BY"},
				{Operation: "LIST SUBQUERY 1", Children: []*driver.PlanNode{{Operation: "CREATE BLOOM FILTER"}}},
			}},
		},
		{
			name:    "tells the table a step scans or searches, and how, from what it does",
			columns: []string{"id", "parent", "notused", "detail"},
			rows: [][]string{
				{"2", "0", "0", "SCAN b"},
				{"4", "0", "0", "SEARCH a USING INTEGER PRIMARY KEY (rowid=?)"},
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{
				{Operation: "SCAN", Target: "b"},
				{Operation: "SEARCH", Target: "a USING INTEGER PRIMARY KEY (rowid=?)"},
			}},
		},
		{
			name:    "leaves the rows of a table that has an id, a parent and a detail as its rows",
			columns: []string{"id", "parent", "title", "detail"},
			rows:    [][]string{{"1", "0", "Milk", "2 l"}},
		},
		{
			name:    "leaves rows whose step is under itself as its rows",
			columns: []string{"id", "parent", "notused", "detail"},
			rows:    [][]string{{"2", "2", "0", "SCAN b"}},
		},
		{
			name:    "leaves rows whose step is under a step that does not come before it as its rows",
			columns: []string{"id", "parent", "notused", "detail"},
			rows:    [][]string{{"2", "5", "0", "SCAN b"}, {"5", "0", "0", "SCAN a"}},
		},
		{
			name:    "leaves rows that tell of one step twice as its rows",
			columns: []string{"id", "parent", "notused", "detail"},
			rows:    [][]string{{"2", "0", "0", "SCAN b"}, {"2", "0", "0", "SCAN a"}},
		},
		{
			name:    "leaves the instructions a plain EXPLAIN gives as its rows",
			columns: []string{"addr", "opcode", "p1", "p2", "p3", "p4", "p5", "comment"},
			rows:    [][]string{{"0", "Init", "0", "1", "0", "", "0", ""}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cols := make([]driver.Column, len(tt.columns))
			for i, name := range tt.columns {
				cols[i] = driver.Column{Name: name}
			}
			rows := make([][]driver.Value, len(tt.rows))
			for i, row := range tt.rows {
				for _, text := range row {
					rows[i] = append(rows[i], driver.Value{Text: text})
				}
			}
			if got := (Driver{}).Plan(cols, rows); !reflect.DeepEqual(got, tt.want) {
				gotText, _ := json.MarshalIndent(got, "", "  ")
				wantText, _ := json.MarshalIndent(tt.want, "", "  ")
				t.Errorf("got %s want %s", gotText, wantText)
			}
		})
	}
}
