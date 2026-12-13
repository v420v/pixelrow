package mysql

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

// planRows returns a result of columns named names, whose rows hold these texts, and NULL for "NULL".
func planRows(names []string, rows ...[]string) ([]driver.Column, [][]driver.Value) {
	cols := make([]driver.Column, len(names))
	for i, name := range names {
		cols[i] = driver.Column{Name: name}
	}
	out := make([][]driver.Value, len(rows))
	for i, row := range rows {
		for _, text := range row {
			out[i] = append(out[i], driver.Value{Text: text, Null: text == "NULL"})
		}
	}
	return cols, out
}

// planText writes p for a failure to show, a field to a line.
func planText(p *driver.Plan) string {
	text, _ := json.MarshalIndent(p, "", "  ")
	return string(text)
}

func TestPlans(t *testing.T) {
	tests := []struct {
		name string
		// lines are those of the one value MySQL writes a plan in, and columns and rows a result of another shape.
		lines   []string
		columns []string
		rows    [][]string
		// want is nil for a result that stays the rows it came in.
		want *driver.Plan
	}{
		{
			name: "puts a step under the step its arrow is indented under",
			lines: []string{
				"-> Nested loop inner join",
				"    -> Table scan on p",
				"    -> Index lookup on c using comments_post_idx (post_id=p.id)",
				"",
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Nested loop inner join", Children: []*driver.PlanNode{
				{Operation: "Table scan", Target: "p"},
				{Operation: "Index lookup", Target: "c using comments_post_idx (post_id=p.id)"},
			}}}},
		},
		{
			name:  "reads the cost and the rows the database expects of a step",
			lines: []string{"-> Table scan on posts  (cost=0.45 rows=2)"},
			want:  &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Table scan", Target: "posts", Cost: "0.45", Rows: "2"}}},
		},
		{
			name:  "reads the time, the rows and the loops of a step that ran",
			lines: []string{"-> Table scan on posts  (cost=0.45 rows=2) (actual time=0.0486..0.0563 rows=4 loops=3)"},
			want: &driver.Plan{Roots: []*driver.PlanNode{{
				Operation: "Table scan", Target: "posts", Cost: "0.45", Rows: "2", ActualTime: "0.0486..0.0563", ActualRows: "4", Loops: "3",
			}}},
		},
		{
			name:  "keeps what a step filters or sorts by as its detail",
			lines: []string{"-> Filter: (p.id > 3)  (cost=196 rows=976)"},
			want:  &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Filter", Cost: "196", Rows: "976", Details: []string{"(p.id > 3)"}}}},
		},
		{
			name:  "reads the numbers of a step that ran when the plan has no costs",
			lines: []string{"-> Table scan on posts (actual time=0.05..0.06 rows=4 loops=1)"},
			want:  &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Table scan", Target: "posts", ActualTime: "0.05..0.06", ActualRows: "4", Loops: "1"}}},
		},
		{
			name:    "leaves a column named EXPLAIN of several rows as its rows",
			columns: []string{"EXPLAIN"},
			rows:    [][]string{{"-> Table scan on posts"}, {"-> Table scan on comments"}},
		},
		{
			name:  "leaves a plan written as JSON as its rows",
			lines: []string{"{", `  "query_block": {}`, "}"},
		},
		{
			name:    "leaves the table MySQL and MariaDB explain a query in as its rows",
			columns: []string{"id", "select_type", "table", "type", "rows", "Extra"},
			rows:    [][]string{{"1", "SIMPLE", "posts", "const", "1", "NULL"}},
		},
		{
			name:    "puts a step of TiDB under the step its id is drawn under",
			columns: []string{"id", "estRows", "task", "access object", "operator info"},
			rows: [][]string{
				{"HashJoin_43", "5.00", "root", "", "inner join"},
				{"├─IndexReader_63(Build)", "6.00", "root", "", "index:IndexFullScan_62"},
				{"│ └─IndexFullScan_62", "6.00", "cop[tikv]", "table:p, index:cities_name_uq(name)", "keep order:false"},
				{"└─TableReader_53(Probe)", "13.33", "root", "", "data:TableRangeScan_52"},
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{{Operation: "HashJoin_43", Rows: "5.00", Details: []string{"root", "inner join"}, Children: []*driver.PlanNode{
				{Operation: "IndexReader_63(Build)", Rows: "6.00", Details: []string{"root", "index:IndexFullScan_62"}, Children: []*driver.PlanNode{
					{Operation: "IndexFullScan_62", Target: "table:p, index:cities_name_uq(name)", Rows: "6.00", Details: []string{"cop[tikv]", "keep order:false"}},
				}},
				{Operation: "TableReader_53(Probe)", Rows: "13.33", Details: []string{"root", "data:TableRangeScan_52"}},
			}}}},
		},
		{
			name:    "reads the rows, the time and the loops of a step TiDB ran, and names what else it tells of it",
			columns: []string{"id", "estRows", "actRows", "task", "access object", "execution info", "operator info", "memory", "disk"},
			rows:    [][]string{{"Sort_5", "2.00", "2", "root", "", "time:2.23ms, loops:2, RU:0.81", "rides.cities.name", "5.07 KB", "N/A"}},
			want: &driver.Plan{Roots: []*driver.PlanNode{{
				Operation: "Sort_5", Rows: "2.00", ActualRows: "2", ActualTime: "2.23ms", Loops: "2",
				Details: []string{"root", "RU:0.81", "rides.cities.name", "memory: 5.07 KB"},
			}}},
		},
		{
			name:    "keeps as a detail what TiDB tells of a step run inside its storage",
			columns: []string{"id", "estRows", "actRows", "task", "access object", "execution info", "operator info"},
			rows:    [][]string{{"TableRangeScan_8", "2.00", "2", "cop[tikv]", "table:cities", "tikv_task:{time:1.76ms, loops:0}", "range:[0,3)"}},
			want: &driver.Plan{Roots: []*driver.PlanNode{{
				Operation: "TableRangeScan_8", Target: "table:cities", Rows: "2.00", ActualRows: "2",
				Details: []string{"cop[tikv]", "tikv_task:{time:1.76ms, loops:0}", "range:[0,3)"},
			}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			columns, rows := tt.columns, tt.rows
			if tt.lines != nil {
				columns, rows = []string{"EXPLAIN"}, [][]string{{strings.Join(tt.lines, "\n")}}
			}
			if got := (Driver{}).Plan(planRows(columns, rows...)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %s want %s", planText(got), planText(tt.want))
			}
		})
	}
}
