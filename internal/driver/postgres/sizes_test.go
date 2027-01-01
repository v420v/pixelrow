package postgres

import (
	"reflect"
	"strings"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestSizes(t *testing.T) {
	t.Run("are given by the server", func(t *testing.T) {
		tests := []struct {
			name      string
			cockroach bool
			readOnly  bool
			want      bool
		}{
			{name: "PostgreSQL gives the sizes of a table", want: true},
			{name: "PostgreSQL gives them to a read-only session too", readOnly: true, want: true},
			{name: "CockroachDB gives none", cockroach: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, got := session(&conn{cockroach: tt.cockroach}, t.Name(), "1", tt.readOnly).(driver.Sizes)
				if got != tt.want {
					t.Errorf("got %v want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("are asked of the server", func(t *testing.T) {
		tests := []struct {
			name      string
			statement string
			// want are the parts of the statement that make the rule, each as it is written.
			want []string
		}{
			{
				name:      "asks for the data with its TOAST table, and for the indexes",
				statement: tableSize,
				want:      []string{"sum(pg_table_size(oid))", "sum(pg_indexes_size(oid))"},
			},
			{
				name:      "adds up the partitions of a partitioned table at every depth, and not the children of a table that is inherited from",
				statement: tableSize,
				want:      []string{"WITH RECURSIVE", "JOIN pg_inherits i ON i.inhparent = p.oid", "WHERE p.relkind = 'p'"},
			},
			{
				name:      "asks for a table and a materialized view, and for no view",
				statement: tableSize,
				want:      []string{"c.relkind IN ('r', 'p', 'm')", "HAVING count(*) > 0"},
			},
			{
				name:      "asks for no rows once a table was never analyzed",
				statement: tableSize,
				want:      []string{"CASE WHEN bool_or(reltuples < 0", "THEN NULL"},
			},
			{
				name:      "adds up the partitions of each index of a partitioned table",
				statement: indexSizes,
				want:      []string{"WITH RECURSIVE", "JOIN pg_inherits i ON i.inhparent = p.oid", "sum(pg_relation_size(p.oid))", "GROUP BY p.root"},
			},
			{
				name:      "writes nothing",
				statement: tableSize + indexSizes,
				want:      []string{"SELECT"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				for _, want := range tt.want {
					if !strings.Contains(tt.statement, want) {
						t.Errorf("the statement has no %q:\n%s", want, tt.statement)
					}
				}
				for _, word := range []string{"ANALYZE", "INSERT", "UPDATE", "DELETE", "CREATE"} {
					if strings.Contains(tt.statement, word) {
						t.Errorf("the statement has %q:\n%s", word, tt.statement)
					}
				}
			})
		}
	})

	t.Run("are read as the server gives them", func(t *testing.T) {
		row := func(cells ...string) [][]byte {
			out := make([][]byte, len(cells))
			for i, c := range cells {
				// "NULL" stands for a column without a value.
				if c != "NULL" {
					out[i] = []byte(c)
				}
			}
			return out
		}
		figure := func(n int64) driver.Figure { return driver.Figure{N: n, Known: true} }
		tests := []struct {
			name string
			row  [][]byte
			want driver.TableSize
		}{
			{
				name: "gives the total as the sum of the data and the indexes",
				row:  row("250000", "17113088", "7471104"),
				want: driver.TableSize{Rows: figure(250000), Data: figure(17113088), Indexes: figure(7471104), Total: figure(24584192)},
			},
			{
				name: "gives no rows for a table that was never analyzed, and its sizes still",
				row:  row("NULL", "16384", "16384"),
				want: driver.TableSize{Data: figure(16384), Indexes: figure(16384), Total: figure(32768)},
			},
			{
				name: "gives an empty table as one of no rows, and not as one it knows nothing of",
				row:  row("0", "0", "8192"),
				want: driver.TableSize{Rows: figure(0), Data: figure(0), Indexes: figure(8192), Total: figure(8192)},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := sizeOf(tt.row); !reflect.DeepEqual(*got, tt.want) {
					t.Errorf("got %+v want %+v", *got, tt.want)
				}
			})
		}
	})
}
