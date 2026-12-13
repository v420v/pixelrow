package postgres

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

// planRows returns the result of an EXPLAIN that wrote lines, one to a row, in the column named column.
func planRows(column string, lines ...string) ([]driver.Column, [][]driver.Value) {
	rows := make([][]driver.Value, len(lines))
	for i, line := range lines {
		rows[i] = []driver.Value{{Text: line}}
	}
	return []driver.Column{{Name: column}}, rows
}

func TestPlans(t *testing.T) {
	tests := []struct {
		name string
		// column is the one the lines are in, and that of PostgreSQL's plans when not set.
		column string
		lines  []string
		// want is nil for a result that stays the rows it came in.
		want *driver.Plan
	}{
		{
			name: "puts a step under the step its arrow is indented under",
			lines: []string{
				"Hash Join",
				"  ->  Seq Scan on orders o",
				"  ->  Hash",
				"        ->  Seq Scan on customers c",
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Hash Join", Children: []*driver.PlanNode{
				{Operation: "Seq Scan", Target: "orders o"},
				{Operation: "Hash", Children: []*driver.PlanNode{{Operation: "Seq Scan", Target: "customers c"}}},
			}}}},
		},
		{
			name:  "reads the cost and the rows the database expects of a step, and keeps its width as a detail",
			lines: []string{"Seq Scan on orders  (cost=0.00..90.00 rows=5000 width=4)"},
			want:  &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Seq Scan", Target: "orders", Cost: "0.00..90.00", Rows: "5000", Details: []string{"width=4"}}}},
		},
		{
			name:  "reads the time, the rows and the loops of a step that ran",
			lines: []string{"Result  (cost=0.31..0.32 rows=1 width=8) (actual time=0.052..0.053 rows=3 loops=2)"},
			want: &driver.Plan{Roots: []*driver.PlanNode{{
				Operation: "Result", Cost: "0.31..0.32", Rows: "1", ActualTime: "0.052..0.053", ActualRows: "3", Loops: "2", Details: []string{"width=8"},
			}}},
		},
		{
			name:  "says of a step that did not run that it was never executed",
			lines: []string{"Seq Scan on orders  (cost=0.00..90.00 rows=5000 width=4) (never executed)"},
			want: &driver.Plan{Roots: []*driver.PlanNode{{
				Operation: "Seq Scan", Target: "orders", Cost: "0.00..90.00", Rows: "5000", Details: []string{"width=4", "never executed"},
			}}},
		},
		{
			name:  "reads the time, the rows and the loops of a step that ran when the plan was asked for without costs",
			lines: []string{"Seq Scan on orders o (actual time=0.010..0.011 rows=1 loops=1)"},
			want:  &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Seq Scan", Target: "orders o", ActualTime: "0.010..0.011", ActualRows: "1", Loops: "1"}}},
		},
		{
			name:  "says of a step that did not run that it was never executed when the plan was asked for without costs",
			lines: []string{"Seq Scan on orders o (never executed)"},
			want:  &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Seq Scan", Target: "orders o", Details: []string{"never executed"}}}},
		},
		{
			name: "keeps a condition that holds the end of a line whole, with the steps after it",
			lines: []string{
				"Append",
				"  ->  Seq Scan on posts",
				"        Filter: (body = 'a",
				"b'::text)",
				"  ->  Seq Scan on drafts",
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Append", Children: []*driver.PlanNode{
				{Operation: "Seq Scan", Target: "posts", Details: []string{"Filter: (body = 'a\nb'::text)"}},
				{Operation: "Seq Scan", Target: "drafts"},
			}}}},
		},
		{
			name:  "tells the index a step uses with the table it reads",
			lines: []string{"Index Only Scan Backward using orders_pkey on orders o"},
			want:  &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Index Only Scan Backward", Target: "using orders_pkey on orders o"}}},
		},
		{
			name: "keeps the lines under a step as its details",
			lines: []string{
				"Sort",
				"  Sort Key: c.id",
				"  Sort Method: top-N heapsort  Memory: 26kB",
				"  ->  Seq Scan on customers c",
				"        Filter: (id > 3)",
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{{
				Operation: "Sort", Details: []string{"Sort Key: c.id", "Sort Method: top-N heapsort  Memory: 26kB"},
				Children: []*driver.PlanNode{{Operation: "Seq Scan", Target: "customers c", Details: []string{"Filter: (id > 3)"}}},
			}}},
		},
		{
			name: "puts the steps of a CTE and of a subquery under the line that names them",
			lines: []string{
				"Limit",
				"  CTE big",
				"    ->  HashAggregate",
				"          ->  Seq Scan on orders",
				"  InitPlan 1",
				"    ->  Result",
				"  ->  CTE Scan on big b",
			},
			want: &driver.Plan{Roots: []*driver.PlanNode{{Operation: "Limit", Children: []*driver.PlanNode{
				{Operation: "CTE big", Children: []*driver.PlanNode{
					{Operation: "HashAggregate", Children: []*driver.PlanNode{{Operation: "Seq Scan", Target: "orders"}}},
				}},
				{Operation: "InitPlan 1", Children: []*driver.PlanNode{{Operation: "Result"}}},
				{Operation: "CTE Scan", Target: "big b"},
			}}}},
		},
		{
			name: "keeps what is said of the whole plan apart from its steps",
			lines: []string{
				"Aggregate",
				"  ->  Seq Scan on orders",
				"Planning:",
				"  Buffers: shared hit=89",
				"Planning Time: 0.175 ms",
				"Execution Time: 0.610 ms",
			},
			want: &driver.Plan{
				Roots: []*driver.PlanNode{{Operation: "Aggregate", Children: []*driver.PlanNode{{Operation: "Seq Scan", Target: "orders"}}}},
				Notes: []string{"Planning:", "Buffers: shared hit=89", "Planning Time: 0.175 ms", "Execution Time: 0.610 ms"},
			},
		},
		{
			name: "keeps the plan of a second query, which comes after an empty line, out of the tree of the first",
			lines: []string{
				"Insert on orders",
				"  ->  Result",
				"",
				"Insert on audit",
				"  ->  Result",
			},
			want: &driver.Plan{
				Roots: []*driver.PlanNode{{Operation: "Insert", Target: "orders", Children: []*driver.PlanNode{{Operation: "Result"}}}},
				Notes: []string{"Insert on audit", "->  Result"},
			},
		},
		{
			name:  "leaves a plan written as JSON as its rows",
			lines: []string{"[\n  {\n    \"Plan\": {\n      \"Node Type\": \"Seq Scan\"\n    }\n  }\n]"},
		},
		{
			name:  "leaves a plan written as YAML as its rows",
			lines: []string{"- Plan: \n    Node Type: \"Seq Scan\""},
		},
		{
			name:   "leaves a result that is no plan as its rows",
			column: "name",
			lines:  []string{"Ada", "Grace"},
		},
		{
			name:   "puts a step of CockroachDB under the step its bullet is drawn under",
			column: "info",
			lines: []string{
				"distribution: local",
				"",
				"• root",
				"│",
				"├── • render",
				"│   │",
				"│   └── • scan",
				"│         spans: FULL SCAN",
				"│",
				"└── • subquery",
				"    │ id: @S1",
				"    │",
				"    └── • group (scalar)",
			},
			want: &driver.Plan{
				Roots: []*driver.PlanNode{{Operation: "root", Children: []*driver.PlanNode{
					{Operation: "render", Children: []*driver.PlanNode{{Operation: "scan", Details: []string{"spans: FULL SCAN"}}}},
					{Operation: "subquery", Details: []string{"id: @S1"}, Children: []*driver.PlanNode{{Operation: "group (scalar)"}}},
				}}},
				Notes: []string{"distribution: local"},
			},
		},
		{
			name:   "reads the table and the rows of a step of CockroachDB, expected and counted, and how long it ran",
			column: "info",
			lines: []string{
				"planning time: 2ms",
				"distribution: local",
				"",
				"• scan",
				"  execution time: 3ms",
				"  actual row count: 3",
				"  estimated row count: 31,112 (100% of the table; stats collected 23 hours ago)",
				"  table: entries@entries_pkey",
			},
			want: &driver.Plan{
				Roots: []*driver.PlanNode{{
					Operation: "scan", Target: "entries@entries_pkey", Rows: "31,112", ActualRows: "3", ActualTime: "3ms",
					Details: []string{"100% of the table; stats collected 23 hours ago"},
				}},
				Notes: []string{"planning time: 2ms", "distribution: local"},
			},
		},
		{
			name:   "keeps what CockroachDB says of the whole plan, before its steps and after them, apart from the steps",
			column: "info",
			lines: []string{
				"distribution: local",
				"",
				"• scan",
				"  spans: FULL SCAN",
				"",
				"index recommendations: 1",
				"   SQL command: CREATE INDEX ON entries (account_id);",
			},
			want: &driver.Plan{
				Roots: []*driver.PlanNode{{Operation: "scan", Details: []string{"spans: FULL SCAN"}}},
				Notes: []string{"distribution: local", "index recommendations: 1", "SQL command: CREATE INDEX ON entries (account_id);"},
			},
		},
		{
			name:   "leaves the plan EXPLAIN (OPT) gives in CockroachDB as its rows",
			column: "info",
			lines:  []string{"project", " ├── scan t", " └── projections"},
		},
		{
			name:   "leaves the plan EXPLAIN (VEC) gives in CockroachDB as its rows",
			column: "info",
			lines:  []string{"│", "└ Node 1", "  └ *colfetcher.ColBatchScan"},
		},
		{
			name:   "leaves a column named info whose value starts with a space as its rows",
			column: "info",
			lines:  []string{" started", "stopped"},
		},
		{
			name:   "leaves a column named info that holds a bullet, and nothing of how a query is distributed, as its rows",
			column: "info",
			lines:  []string{"ok", "• buy milk"},
		},
		{
			name:   "leaves a column named info whose first bullet is not at the left edge as its rows",
			column: "info",
			lines:  []string{"distribution: local", "  • scan"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			column := tt.column
			if column == "" {
				column = "QUERY PLAN"
			}
			if got := (Driver{}).Plan(planRows(column, tt.lines...)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %s want %s", planText(got), planText(tt.want))
			}
		})
	}
}

// planText writes p for a failure to show, a field to a line.
func planText(p *driver.Plan) string {
	text, _ := json.MarshalIndent(p, "", "  ")
	return string(text)
}
