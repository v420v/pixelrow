package mysql

import "testing"

// TiDB has no session that refuses to write, so the app does not call a connection to it read-only.
func TestReadOnlyOnTiDB(t *testing.T) {
	tests := []struct {
		name    string
		version string
		// want is the error, or "" for a server that is asked to hold the session to reading.
		want string
	}{
		{
			name:    "refuses to open a read-only connection to TiDB, and says to connect as a user that may only read",
			version: "8.0.11-TiDB-v8.5.3",
			want:    "a TiDB connection cannot be read-only: take readonly off, and connect as a user that may only read",
		},
		{name: "opens a read-only connection to MySQL", version: "8.4.3"},
		{name: "opens a read-only connection to MariaDB", version: "11.8.2-MariaDB-ubu2404"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if err := readOnly(tt.version); err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

// After a statement that shows, TiDB counts 0 rows where MySQL counts -1, which would read as a statement of no rows after it.
func TestCountingRowsOnTiDB(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{name: "asks for no count after a SHOW", sql: "SHOW TABLES", want: true},
		{name: "asks for no count after a DESCRIBE", sql: "desc trips", want: true},
		{name: "asks for no count after an EXPLAIN", sql: "EXPLAIN SELECT 1", want: true},
		{name: "asks for no count after an ADMIN SHOW", sql: "ADMIN SHOW DDL JOBS", want: true},
		{name: "asks for no count when the last of several statements shows", sql: "UPDATE trips SET fare = 0; SHOW WARNINGS", want: true},
		{name: "asks for the count after a statement that writes", sql: "UPDATE trips SET fare = 0"},
		{name: "asks for the count when a statement that writes follows one that shows", sql: "SHOW TABLES; UPDATE trips SET fare = 0"},
		{name: "asks for the count after a SELECT, which TiDB counts as MySQL does", sql: "SELECT 1"},
		{name: "asks for the count of a query without a statement", sql: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := uncounted(tt.sql); got != tt.want {
				t.Errorf("got %v want %v", got, tt.want)
			}
		})
	}
}
