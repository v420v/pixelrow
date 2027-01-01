package mysql

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/v420v/pixelrow/internal/driver"
)

// selectOf returns the query d reads the rows q asks for with.
func selectOf(d Driver, q driver.Query) string {
	sql, _ := d.Select(q)
	return sql
}

func TestQuoting(t *testing.T) {
	t.Run("of a name", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "wraps a plain name in backquotes", in: "users", want: "`users`"},
			{name: "keeps upper case and a space", in: "Order Items", want: "`Order Items`"},
			{name: "makes a keyword a name", in: "select", want: "`select`"},
			{name: "doubles a backquote", in: "a`b", want: "`a``b`"},
			{name: "keeps what would end the name and go on inside the name", in: "x`; DROP TABLE t; --", want: "`x``; DROP TABLE t; --`"},
			{name: "leaves quotes of the other kinds as they are", in: `o'k "x"`, want: "`o'k \"x\"`"},
			{name: "keeps a name of another script", in: "名前", want: "`名前`"},
			{name: "writes an empty name as two backquotes", in: "", want: "``"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := (Driver{}).QuoteIdent(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})

	t.Run("of a string", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "wraps a plain string in single quotes", in: "JP", want: "'JP'"},
			{name: "doubles a quote", in: "O'Brien", want: "'O''Brien'"},
			{name: "keeps what would end the string and go on inside the string", in: "x' OR '1'='1", want: "'x'' OR ''1''=''1'"},
			{name: "doubles a backslash, which starts an escape", in: `a\b`, want: `'a\\b'`},
			{name: "doubles a backslash before a quote, which would keep the string open", in: `a\'; DROP TABLE t; --`, want: `'a\\''; DROP TABLE t; --'`},
			{name: "doubles a backslash at the end, which would take the closing quote", in: `a\`, want: `'a\\'`},
			{name: "leaves a double quote as it is", in: `a"b`, want: `'a"b'`},
			{name: "writes an empty string as two quotes", in: "", want: "''"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := (Driver{}).QuoteString(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})
}

func TestStatements(t *testing.T) {
	d := Driver{}
	tests := []struct {
		name string
		got  any
		want any
	}{
		{
			name: "the query of a table reads every row of it",
			got:  selectOf(d, driver.Query{Schema: "blog", Table: "posts"}),
			want: "SELECT * FROM `blog`.`posts`",
		},
		{
			name: "the query of a table quotes the names that need it",
			got:  selectOf(d, driver.Query{Schema: "my db", Table: "a`b"}),
			want: "SELECT * FROM `my db`.`a``b`",
		},
		{
			name: "the first parameter is a question mark",
			got:  d.Placeholder(1),
			want: "?",
		},
		{
			name: "a later parameter is a question mark too",
			got:  d.Placeholder(7),
			want: "?",
		},
		{
			name: "a row of defaults is inserted with no columns and no values",
			got:  d.InsertDefaults("`blog`.`posts`"),
			want: "INSERT INTO `blog`.`posts` () VALUES ()",
		},
		{
			name: "the schema of a table named without one is the database",
			got:  d.DefaultSchema("blog"),
			want: "blog",
		},
		{
			name: "a table named without a schema has none when the connection has no database",
			got:  d.DefaultSchema(""),
			want: "",
		},
		{
			name: "the port is 3306 when the connection sets none",
			got:  d.DefaultPort(),
			want: 3306,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestDollars(t *testing.T) {
	t.Run("quote nothing, so a semicolon between two of them ends a statement", func(t *testing.T) {
		const sql = "SELECT $$ a; b $$"
		var got []string
		for _, s := range (Driver{}).Statements(sql) {
			got = append(got, sql[s.Start:s.End])
		}
		if want := []string{"SELECT $$ a", "b $$"}; !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
}

func TestReadingAQuery(t *testing.T) {
	d := Driver{}
	t.Run("in statements", func(t *testing.T) {
		tests := []struct {
			name string
			sql  string
			want []string
		}{
			{
				name: "keeps a quote that a backslash escapes in its string",
				sql:  `SELECT 'it\'s; x'; SELECT 2`,
				want: []string{`SELECT 'it\'s; x'`, "SELECT 2"},
			},
			{
				name: "passes over a comment that starts with a hash",
				sql:  "SELECT 1 # a; b\n; SELECT 2",
				want: []string{"SELECT 1 # a; b", "SELECT 2"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var got []string
				for _, s := range d.Statements(tt.sql) {
					got = append(got, tt.sql[s.Start:s.End])
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("got %q want %q", got, tt.want)
				}
			})
		}
	})
}

func TestColumnKinds(t *testing.T) {
	tests := []struct {
		name string
		// typ is the name the server gives the type of the column.
		typ string
		// want is text when not set.
		want driver.ColumnKind
	}{
		{name: "INT is a number", typ: "INT", want: driver.KindNumber},
		{name: "TINYINT is a number", typ: "TINYINT", want: driver.KindNumber},
		{name: "BIGINT is a number", typ: "BIGINT", want: driver.KindNumber},
		{name: "UNSIGNED BIGINT is a number", typ: "UNSIGNED BIGINT", want: driver.KindNumber},
		{name: "UNSIGNED INT is a number", typ: "UNSIGNED INT", want: driver.KindNumber},
		{name: "DECIMAL is a number", typ: "DECIMAL", want: driver.KindNumber},
		{name: "FLOAT is a number", typ: "FLOAT", want: driver.KindNumber},
		{name: "DOUBLE is a number", typ: "DOUBLE", want: driver.KindNumber},
		{name: "YEAR is a number", typ: "YEAR", want: driver.KindNumber},
		{name: "DATE is a time", typ: "DATE", want: driver.KindTime},
		{name: "DATETIME is a time", typ: "DATETIME", want: driver.KindTime},
		{name: "TIMESTAMP is a time", typ: "TIMESTAMP", want: driver.KindTime},
		{name: "TIME is a time", typ: "TIME", want: driver.KindTime},
		{name: "BLOB is binary", typ: "BLOB", want: driver.KindBinary},
		{name: "LONGBLOB is binary", typ: "LONGBLOB", want: driver.KindBinary},
		{name: "BINARY is binary", typ: "BINARY", want: driver.KindBinary},
		{name: "VARBINARY is binary", typ: "VARBINARY", want: driver.KindBinary},
		{name: "BIT is binary", typ: "BIT", want: driver.KindBinary},
		{name: "GEOMETRY is binary", typ: "GEOMETRY", want: driver.KindBinary},
		{name: "JSON is a document", typ: "JSON", want: driver.KindJSON},
		{name: "a JSON column of MariaDB, which the server names TEXT as it keeps it as one, is text", typ: "TEXT"},
		{name: "VARCHAR is text", typ: "VARCHAR"},
		{name: "CHAR is text", typ: "CHAR"},
		{name: "TEXT is text", typ: "TEXT"},
		{name: "ENUM is text", typ: "ENUM"},
		{name: "SET is text", typ: "SET"},
		{name: "a type with no name is text", typ: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kindOf(tt.typ); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestColumnValues(t *testing.T) {
	tests := []struct {
		name string
		// typ is the type of the column as the server writes it.
		typ string
		// want is nil for a column that takes any value.
		want []string
	}{
		{name: "an enum takes its values in the order of its type", typ: `enum('small','medium','large')`, want: []string{"small", "medium", "large"}},
		{name: "an enum of one value takes that value", typ: `enum('only')`, want: []string{"only"}},
		{name: "a value keeps its comma", typ: `enum('a,b','c')`, want: []string{"a,b", "c"}},
		{name: "a value keeps the quote the server writes twice", typ: `enum('it''s','q''')`, want: []string{"it's", "q'"}},
		{name: "a value keeps the backslash MySQL writes twice", typ: `enum('back\\slash','c')`, want: []string{`back\slash`, "c"}},
		{name: "a value keeps the backslash TiDB writes once", typ: `enum('back\slash','c')`, want: []string{`back\slash`, "c"}},
		{name: "a value keeps the line feed the server writes as \\n", typ: `enum('a\nb','c')`, want: []string{"a\nb", "c"}},
		{name: "a value keeps the carriage return and the zero byte the server writes as \\r and \\0", typ: `enum('a\rb','c\0d')`, want: []string{"a\rb", "c\x00d"}},
		{name: "a value keeps a backslash before the letter n, which the server writes as two and the letter", typ: `enum('a\\nb')`, want: []string{`a\nb`}},
		{name: "a value keeps a parenthesis and a space", typ: `enum('a) b','(c')`, want: []string{"a) b", "(c"}},
		{name: "an enum takes its empty value", typ: `enum('','x')`, want: []string{"", "x"}},
		{name: "a value keeps what is not ASCII", typ: `enum('日本','🐬')`, want: []string{"日本", "🐬"}},
		{name: "a set takes any value, as one of its values is several of its members", typ: `set('read','write')`},
		{name: "tinyint(1) takes any value, as the server reads it as a number", typ: `tinyint(1)`},
		{name: "a text takes any value", typ: `varchar(40)`},
		{name: "a type cut short takes any value", typ: `enum('a','b`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := enumValues(tt.typ); !slices.Equal(got, tt.want) || (got == nil) != (tt.want == nil) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTimesOfDay(t *testing.T) {
	tests := []struct {
		name string
		// typ is the type of the column as the server writes it.
		typ  string
		want bool
	}{
		{name: "time holds no date", typ: "time", want: true},
		{name: "time with a precision holds no date", typ: "time(3)", want: true},
		{name: "date holds a date", typ: "date"},
		{name: "datetime holds a date", typ: "datetime(6)"},
		{name: "timestamp holds a date", typ: "timestamp"},
		{name: "year is no time of day", typ: "year"},
		{name: "text is no time", typ: "varchar(40)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := timeOnly(tt.typ); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	plain := errors.New("connection reset")
	server := &mysql.MySQLError{Number: 1146, Message: "Table 'blog.x' doesn't exist"}
	isCancel := func(err error) bool { return errors.Is(err, context.Canceled) }
	tests := []struct {
		name string
		// canceled is set when the query was canceled before the error came.
		canceled bool
		err      error
		// want is checked by what the caller can tell of the error.
		want func(err error) bool
	}{
		{
			name: "reports no error where there is none",
			want: func(err error) bool { return err == nil },
		},
		{
			name: "passes on an error of the connection as it is",
			err:  plain,
			want: func(err error) bool { return err == plain },
		},
		{
			name: "keeps the number of an error of the server and what it says",
			err:  server,
			want: func(err error) bool {
				de, ok := errors.AsType[*driver.Error](err)
				return ok && *de == driver.Error{Code: "1146", Message: "Table 'blog.x' doesn't exist"}
			},
		},
		{
			name:     "reports an error after a cancel as the cancel",
			canceled: true,
			err:      plain,
			want:     isCancel,
		},
		{
			name:     "reports an error of the server after a cancel as the cancel",
			canceled: true,
			err:      server,
			want:     isCancel,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.canceled {
				ctx = canceled
			}
			if got := wrapErr(ctx, tt.err); !tt.want(got) {
				t.Errorf("got %#v", got)
			}
		})
	}
}

func TestOrdering(t *testing.T) {
	tests := []struct {
		name       string
		descending bool
		// then, if not "", is a second column sorted by, descending.
		then string
		want string
	}{
		{
			name: "puts NULL after every value, which MySQL sorts before them",
			want: " ORDER BY `na``me` IS NULL, `na``me`",
		},
		{
			name:       "puts NULL before every value when descending",
			descending: true,
			want:       " ORDER BY `na``me` IS NOT NULL, `na``me` DESC",
		},
		{
			name: "sorts by a second column where the first is equal, each in its own direction",
			then: "age",
			want: " ORDER BY `na``me` IS NULL, `na``me`, `age` IS NOT NULL, `age` DESC",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := []driver.Order{{Column: "na`me", Descending: tt.descending}}
			if tt.then != "" {
				order = append(order, driver.Order{Column: tt.then, Descending: true})
			}
			got := selectOf(Driver{}, driver.Query{Schema: "s", Table: "t", Order: order})
			if want := "SELECT * FROM `s`.`t`" + tt.want; got != want {
				t.Errorf("got %q want %q", got, want)
			}
		})
	}
}

func TestPorts(t *testing.T) {
	tests := []struct {
		name string
		d    Driver
		want int
	}{
		{name: "connects to the port of MySQL when the connection names none", d: Driver{}, want: 3306},
		{name: "connects to the port of a database that has its own, as TiDB has", d: Driver{Port: 4000}, want: 4000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.d.DefaultPort(); got != tt.want {
				t.Errorf("got %d want %d", got, tt.want)
			}
		})
	}
}

// MariaDB writes into a grant how its user proves who it is, with the hash of the password.
func TestGrantsOfARole(t *testing.T) {
	tests := []struct {
		name  string
		grant string
		want  string
	}{
		{
			name:  "shows a grant that names no password as the server wrote it",
			grant: "GRANT SELECT ON `blog`.* TO `app`@`%`",
			want:  "GRANT SELECT ON `blog`.* TO `app`@`%`",
		},
		{
			name:  "leaves the hash of a password out of a grant",
			grant: "GRANT USAGE ON *.* TO `app`@`%` IDENTIFIED BY PASSWORD '*1570D8F7367A947612D38C4886AD58199B8EDF43'",
			want:  "GRANT USAGE ON *.* TO `app`@`%`",
		},
		{
			name:  "keeps the option to grant that follows the hash of a password",
			grant: "GRANT ALL PRIVILEGES ON *.* TO `root`@`%` IDENTIFIED BY PASSWORD '*54958E' WITH GRANT OPTION",
			want:  "GRANT ALL PRIVILEGES ON *.* TO `root`@`%` WITH GRANT OPTION",
		},
		{
			name:  "leaves out the hashes of a user that proves who it is in more than one way",
			grant: "GRANT USAGE ON *.* TO `app`@`%` IDENTIFIED VIA mysql_native_password USING '*54958E' OR unix_socket REQUIRE SSL",
			want:  "GRANT USAGE ON *.* TO `app`@`%` REQUIRE SSL",
		},
		{
			name:  "shows a grant on a database whose name holds the word that starts a password",
			grant: "GRANT SELECT ON `my IDENTIFIED db`.* TO `app`@`%`",
			want:  "GRANT SELECT ON `my IDENTIFIED db`.* TO `app`@`%`",
		},
		{
			name:  "leaves out the whole of a string that holds the word of an option",
			grant: "GRANT USAGE ON *.* TO `app`@`%` IDENTIFIED VIA pam USING 'svc WITH x' WITH GRANT OPTION",
			want:  "GRANT USAGE ON *.* TO `app`@`%` WITH GRANT OPTION",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := unsecret(tt.grant); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestTheUserOfTheSession(t *testing.T) {
	tests := []struct {
		name string
		user string
		want driver.Role
	}{
		{name: "tells the name of the user from where it connects from", user: "app@%", want: driver.Role{Name: "app", Host: "%"}},
		{name: "keeps an @ in the name of the user", user: "me@work@10.0.0.%", want: driver.Role{Name: "me@work", Host: "10.0.0.%"}},
		{name: "takes a user without a host by its name alone", user: "reader", want: driver.Role{Name: "reader"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := account(tt.user); got != tt.want {
				t.Errorf("got %+v want %+v", got, tt.want)
			}
		})
	}
}

func TestSequences(t *testing.T) {
	for _, c := range []struct {
		name        string
		created     string
		ident       string
		next, start int64
		want        string
	}{
		{
			name:    "writes where a sequence stands after how it is created, as the next value it gives",
			created: "CREATE SEQUENCE `ticket_numbers` start with 10001",
			ident:   "`helpdesk`.`ticket_numbers`",
			next:    16001,
			start:   10001,
			want:    "CREATE SEQUENCE `ticket_numbers` start with 10001;\nSELECT SETVAL(`helpdesk`.`ticket_numbers`, 16001, 0);",
		},
		{
			name:    "writes only how a sequence is created when it has given no value",
			created: "CREATE SEQUENCE `ticket_numbers` start with 10001",
			ident:   "`helpdesk`.`ticket_numbers`",
			next:    10001,
			start:   10001,
			want:    "CREATE SEQUENCE `ticket_numbers` start with 10001;",
		},
		{
			name:    "writes only how a sequence is created when the server does not tell where it stands, as TiDB does not",
			created: "CREATE SEQUENCE `trip_numbers` start with 700001",
			want:    "CREATE SEQUENCE `trip_numbers` start with 700001;",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := sequenceText(c.created, c.ident, c.next, c.start); got != c.want {
				t.Errorf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestTriggers(t *testing.T) {
	tests := []struct {
		name    string
		columns []string
		want    string
	}{
		{
			name:    "reads the statement of a function from the column named for it",
			columns: []string{"Function", "sql_mode", "Create Function", "character_set_client"},
			want:    "Create Function",
		},
		{
			name:    "reads the statement of a trigger from the column of what was written",
			columns: []string{"Trigger", "sql_mode", "SQL Original Statement", "character_set_client", "Created"},
			want:    "SQL Original Statement",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			at := slices.IndexFunc(tt.columns, statementColumn)
			if at < 0 || tt.columns[at] != tt.want {
				t.Errorf("got the column at %d of %q want %q", at, tt.columns, tt.want)
			}
		})
	}
}

func TestOtherDatabases(t *testing.T) {
	for _, tt := range []struct {
		name string
		tidb bool
	}{
		{name: "a session of MySQL or MariaDB lists none, as its schemas are the databases of the server"},
		{name: "a session of TiDB lists none", tidb: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := session(&conn{tidb: tt.tidb}, t.Name(), false).(driver.Reaching); ok {
				t.Error("the session lists other databases")
			}
		})
	}
}
