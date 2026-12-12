package mysql

import (
	"errors"
	"strings"
)

// readOnly returns why a server of version takes no read-only connection, or nil when it does.
// TiDB reads SET TRANSACTION READ ONLY as a word without effect, or not at all, so nothing holds a session of it to reading, and a promise the server does not keep is not made.
func readOnly(version string) error {
	if isTiDB(version) {
		return errors.New("a TiDB connection cannot be read-only: take readonly off, and connect as a user that may only read")
	}
	return nil
}

// isTiDB reports whether version, as VERSION() gives it, is that of TiDB, such as "8.0.11-TiDB-v8.5.3".
func isTiDB(version string) bool { return strings.Contains(version, "TiDB") }

// uncounted reports whether the last statement of sql is one that returns rows and that TiDB counts 0 rows for afterwards, where MySQL counts -1.
// The count of such a statement would be taken for that of a statement after it that returned none.
func uncounted(sql string) bool {
	spans := dialect.Statements(sql)
	if len(spans) == 0 {
		return false
	}
	last := spans[len(spans)-1]
	words := dialect.Words(sql[last.Start:last.End])
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "SHOW", "DESC", "DESCRIBE", "EXPLAIN", "TRACE":
		return true
	case "ADMIN":
		return len(words) > 1 && words[1] == "SHOW"
	}
	return false
}
