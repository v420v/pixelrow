package postgres

import (
	"context"
	"strconv"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.Sizes = (*watcher)(nil)

// A partitioned table holds nothing itself, so the figures are summed over its partitions, at every depth.
// pg_inherits also lists the children of a table that is inherited from, which are tables of their own: only a partitioned table is gone below.
// The rows are NULL once one of the tables has never been analyzed: reltuples is then -1, or 0 beside no page on a server older than 14, where the file of the table tells the two apart.
// A view and a foreign table store nothing, and give no row here.
const tableSize = `
	WITH RECURSIVE part AS (
		SELECT c.oid, c.relkind, c.reltuples, c.relpages
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind IN ('r', 'p', 'm')
		UNION ALL
		SELECT c.oid, c.relkind, c.reltuples, c.relpages
		FROM part p JOIN pg_inherits i ON i.inhparent = p.oid JOIN pg_class c ON c.oid = i.inhrelid
		WHERE p.relkind = 'p'
	)
	SELECT
		CASE WHEN bool_or(reltuples < 0 OR reltuples = 0 AND relpages = 0 AND pg_relation_size(oid) > 0) THEN NULL
			ELSE sum(reltuples)::bigint END,
		sum(pg_table_size(oid))::bigint,
		sum(pg_indexes_size(oid))::bigint
	FROM part WHERE relkind <> 'p'
	HAVING count(*) > 0`

// An index of a partitioned table holds nothing itself either: its size is the sum of the indexes of the partitions that are attached to it.
const indexSizes = `
	WITH RECURSIVE part AS (
		SELECT i.indexrelid AS root, i.indexrelid AS oid
		FROM pg_index i JOIN pg_class c ON c.oid = i.indrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2
		UNION ALL
		SELECT p.root, i.inhrelid FROM part p JOIN pg_inherits i ON i.inhparent = p.oid
	)
	SELECT c.relname, sum(pg_relation_size(p.oid))::bigint
	FROM part p JOIN pg_class c ON c.oid = p.root
	GROUP BY p.root, c.relname`

// CockroachDB answers NULL to every function of a size, so Size is of a session of PostgreSQL itself.
func (w *watcher) Size(ctx context.Context, schema, table string) (*driver.TableSize, error) {
	rows, err := w.read(ctx, tableSize, schema, table)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	size := sizeOf(rows[0])
	rows, err = w.read(ctx, indexSizes, schema, table)
	if err != nil {
		return nil, err
	}
	size.Index = make(map[string]int64, len(rows))
	for _, r := range rows {
		size.Index[string(r[0])], _ = strconv.ParseInt(string(r[1]), 10, 64)
	}
	return size, nil
}

// sizeOf reads the row of tableSize.
func sizeOf(row [][]byte) *driver.TableSize {
	figure := func(cell []byte) driver.Figure {
		if cell == nil {
			return driver.Figure{}
		}
		n, _ := strconv.ParseInt(string(cell), 10, 64)
		return driver.Figure{N: n, Known: true}
	}
	size := &driver.TableSize{Rows: figure(row[0]), Data: figure(row[1]), Indexes: figure(row[2])}
	if size.Data.Known && size.Indexes.Known {
		size.Total = driver.Figure{N: size.Data.N + size.Indexes.N, Known: true}
	}
	return size
}
