package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestSizes(t *testing.T) {
	t.Run("are given by the server", func(t *testing.T) {
		tests := []struct {
			name     string
			conn     conn
			readOnly bool
		}{
			{name: "MySQL gives the sizes of a table", conn: conn{id: 1}},
			{name: "MySQL gives them to a read-only session too", conn: conn{id: 2}, readOnly: true},
			{name: "MariaDB gives the sizes of a table", conn: conn{id: 3, maria: true}},
			{name: "TiDB gives the sizes of a table", conn: conn{id: 4, tidb: true}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, ok := session(&tt.conn, t.Name(), tt.readOnly).(driver.Sizes); !ok {
					t.Error("the session gives no sizes")
				}
			})
		}
	})

	t.Run("are asked of the server", func(t *testing.T) {
		tests := []struct {
			name string
			conn conn
			// before is what the session runs first, and indexes what it reads the sizes of the indexes with, "" for nothing.
			before, indexes string
		}{
			{
				name:    "MySQL is told not to answer with figures it has kept, and asked for the size of each index",
				before:  "SET SESSION information_schema_stats_expiry = 0",
				indexes: indexSizes,
			},
			{name: "MariaDB, which keeps no figures, is asked for the size of each index alone", conn: conn{maria: true}, indexes: indexSizes},
			{name: "TiDB, which has the size of no index, is asked for the figures of the table alone", conn: conn{tidb: true}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				before, indexes := tt.conn.sizing()
				if before != tt.before || indexes != tt.indexes {
					t.Errorf("got %q and %q want %q and %q", before, indexes, tt.before, tt.indexes)
				}
			})
		}

		statements := []struct {
			name      string
			statement string
			want      []string
		}{
			{
				name:      "asks for the rows, the data and the indexes of the table as the server estimates them",
				statement: tableSize,
				want:      []string{"table_rows, data_length, index_length", "FROM information_schema.tables"},
			},
			{
				name:      "asks for the pages of each index in bytes, but for the primary key, whose pages are the data of the table",
				statement: indexSizes,
				want:      []string{"stat_value * @@innodb_page_size", "FROM mysql.innodb_index_stats", "stat_name = 'size'", "index_name <> 'PRIMARY'"},
			},
		}
		for _, tt := range statements {
			t.Run(tt.name, func(t *testing.T) {
				for _, want := range tt.want {
					if !strings.Contains(tt.statement, want) {
						t.Errorf("the statement has no %q:\n%s", want, tt.statement)
					}
				}
			})
		}
	})

	t.Run("of the indexes are left out when the server refuses them", func(t *testing.T) {
		tests := []struct {
			name string
			err  error
			want bool
		}{
			{
				name: "a user who may not read the statistics of the indexes still has the figures of the table",
				err:  &driver.Error{Code: "1142", Message: "SELECT command denied to user 'app'@'%' for table 'innodb_index_stats'"},
				want: true,
			},
			{
				name: "a server that has no such statistics still gives the figures of the table",
				err:  &driver.Error{Code: "1146", Message: "Table 'mysql.innodb_index_stats' doesn't exist"},
				want: true,
			},
			{name: "a query that was canceled gives nothing", err: fmt.Errorf("%w: interrupted", context.Canceled)},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := refused(tt.err); got != tt.want {
					t.Errorf("got %v want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("are read as the server gives them", func(t *testing.T) {
		number := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
		figure := func(n int64) driver.Figure { return driver.Figure{N: n, Known: true} }
		tests := []struct {
			name string
			row  sizeRow
			// want is nil for what has no sizes.
			want *driver.TableSize
		}{
			{
				name: "gives the total as the sum of the data and the indexes",
				row:  sizeRow{kind: "BASE TABLE", rows: number(195282), data: number(12075008), indexes: number(5783552)},
				want: &driver.TableSize{Rows: figure(195282), Data: figure(12075008), Indexes: figure(5783552), Total: figure(17858560)},
			},
			{
				name: "gives no sizes for a view, which stores nothing",
				row:  sizeRow{kind: "VIEW"},
			},
			{
				name: "gives no sizes for a table the server makes up as it is read",
				row:  sizeRow{kind: "SYSTEM VIEW", rows: number(0), data: number(0), indexes: number(0)},
			},
			{
				name: "gives no figure where the server has none, and no total without both of its parts",
				row:  sizeRow{kind: "BASE TABLE", data: number(16384)},
				want: &driver.TableSize{Data: figure(16384)},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := tt.row.size(); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got %+v want %+v", got, tt.want)
				}
			})
		}
	})
}
