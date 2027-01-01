package mysql

import (
	"context"
	"database/sql"
	"errors"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.Sizes = (*conn)(nil)

const (
	// fresh has MySQL read the figures of information_schema.tables from the engine, which it otherwise keeps for a day.
	// MariaDB and TiDB keep none, and do not know the variable.
	fresh = "SET SESSION information_schema_stats_expiry = 0"
	// A view has NULL in every figure, and is told by its type.
	tableSize = `
		SELECT table_type, table_rows, data_length, index_length
		FROM information_schema.tables
		WHERE table_schema = ? AND table_name = ?`
	// The row of PRIMARY is the rows of the table themselves, which are its data and not an index beside it.
	indexSizes = `
		SELECT index_name, stat_value * @@innodb_page_size
		FROM mysql.innodb_index_stats
		WHERE database_name = ? AND table_name = ? AND stat_name = 'size' AND index_name <> 'PRIMARY'`
)

// sizing returns what a session runs before it reads the figures of a table, and what it reads the sizes of its indexes with, each "" for nothing.
func (c *conn) sizing() (before, indexes string) {
	switch {
	// TiDB keeps no size of an index.
	case c.tidb:
		return "", ""
	case c.maria:
		return "", indexSizes
	}
	return fresh, indexSizes
}

func (c *conn) Size(ctx context.Context, schema, table string) (*driver.TableSize, error) {
	before, indexes := c.sizing()
	if before != "" {
		if _, err := c.sc.ExecContext(ctx, before); err != nil {
			return nil, wrapErr(ctx, err)
		}
	}
	var r sizeRow
	err := c.sc.QueryRowContext(ctx, tableSize, schema, table).Scan(&r.kind, &r.rows, &r.data, &r.indexes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	size := r.size()
	if size == nil || indexes == "" {
		return size, nil
	}
	size.Index, err = c.indexSizes(ctx, indexes, schema, table)
	if err != nil && !refused(err) {
		return nil, err
	}
	return size, nil
}

// refused reports whether err is the server's own answer, as to a user who may not read the table of the statistics.
// Such a user still has the figures of the table, where a query that was canceled or a connection that broke has nothing.
func refused(err error) bool {
	_, ok := errors.AsType[*driver.Error](err)
	return ok
}

func (c *conn) indexSizes(ctx context.Context, query, schema, table string) (map[string]int64, error) {
	rows, err := c.sc.QueryContext(ctx, query, schema, table)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	sizes := map[string]int64{}
	for rows.Next() {
		var name string
		var bytes int64
		if err := rows.Scan(&name, &bytes); err != nil {
			return nil, err
		}
		sizes[name] = bytes
	}
	return sizes, wrapErr(ctx, rows.Err())
}

// sizeRow is the row of tableSize.
type sizeRow struct {
	kind                string
	rows, data, indexes sql.NullInt64
}

// size is nil for what stores nothing: a view, and the tables the server makes up as they are read.
func (r sizeRow) size() *driver.TableSize {
	if r.kind != "BASE TABLE" && r.kind != "SYSTEM VERSIONED" {
		return nil
	}
	figure := func(n sql.NullInt64) driver.Figure { return driver.Figure{N: n.Int64, Known: n.Valid} }
	size := &driver.TableSize{Rows: figure(r.rows), Data: figure(r.data), Indexes: figure(r.indexes)}
	if size.Data.Known && size.Indexes.Known {
		size.Total = driver.Figure{N: size.Data.N + size.Indexes.N, Known: true}
	}
	return size
}
