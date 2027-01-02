package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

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
			{name: "wraps a plain name in double quotes", in: "users", want: `"users"`},
			{name: "keeps upper case and a space", in: "Order Items", want: `"Order Items"`},
			{name: "makes a keyword a name", in: "select", want: `"select"`},
			{name: "doubles a double quote", in: `a"b`, want: `"a""b"`},
			{name: "keeps what would end the name and go on inside the name", in: `x"; DROP TABLE t; --`, want: `"x""; DROP TABLE t; --"`},
			{name: "leaves a single quote as it is", in: "o'k", want: `"o'k"`},
			{name: "keeps a name of another script", in: "名前", want: `"名前"`},
			{name: "writes an empty name as two double quotes", in: "", want: `""`},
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
			{name: "leaves a backslash as it is, as the server reads strings by the standard", in: `a\b`, want: `'a\b'`},
			{name: "doubles the quote after a backslash", in: `a\'b`, want: `'a\''b'`},
			{name: "leaves a double quote as it is", in: `a"b`, want: `'a"b'`},
			{name: "keeps the lines of a string", in: "a\nb", want: "'a\nb'"},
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
		got  string
		want string
	}{
		{
			name: "the query of a table reads every row of it",
			got:  selectOf(d, driver.Query{Schema: "public", Table: "users"}),
			want: `SELECT * FROM "public"."users"`,
		},
		{
			name: "the query of a table quotes the names that need it",
			got:  selectOf(d, driver.Query{Schema: "My Schema", Table: `a"b`}),
			want: `SELECT * FROM "My Schema"."a""b"`,
		},
		{
			name: "the first parameter is a dollar and its number",
			got:  d.Placeholder(1),
			want: "$1",
		},
		{
			name: "the twelfth parameter is a dollar and its number",
			got:  d.Placeholder(12),
			want: "$12",
		},
		{
			name: "a row of defaults is inserted with DEFAULT VALUES",
			got:  d.InsertDefaults(`"public"."users"`),
			want: `INSERT INTO "public"."users" DEFAULT VALUES`,
		},
		{
			name: "the schema of a table named without one is public, whatever the database",
			got:  d.DefaultSchema("app"),
			want: "public",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %s, want %s", tt.got, tt.want)
			}
		})
	}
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
				name: "keeps the semicolons of a dollar quoted body in its statement",
				sql:  "DO $$ BEGIN a; b; END $$; SELECT 2",
				want: []string{"DO $$ BEGIN a; b; END $$", "SELECT 2"},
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

func TestTimingStatements(t *testing.T) {
	t.Run("says that the results of a run arrive together, so that none is timed alone", func(t *testing.T) {
		var res driver.Results = &results{}
		if b, ok := res.(driver.Batched); !ok || !b.Batched() {
			t.Error("the results do not say they are held back to the end of the run")
		}
	})
}

func TestPort(t *testing.T) {
	tests := []struct {
		name string
		// driver is that of PostgreSQL when not set.
		driver Driver
		want   int
	}{
		{name: "is 5432 when the connection sets none", want: 5432},
		{name: "is its own for a database that speaks the protocol on another port", driver: Driver{Port: 26257}, want: 26257},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.driver.DefaultPort(); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSerialColumns(t *testing.T) {
	tests := []struct {
		name string
		typ  string
		want string
	}{
		{name: "a smallint that counts by itself is written as smallserial", typ: "smallint", want: "smallserial"},
		{name: "an integer that counts by itself is written as serial", typ: "integer", want: "serial"},
		{name: "a bigint that counts by itself is written as bigserial", typ: "bigint", want: "bigserial"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := serialType(tt.typ); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestColumnKinds(t *testing.T) {
	tests := []struct {
		name string
		oid  uint32
		// want is text when not set.
		want driver.ColumnKind
	}{
		{name: "int2 is a number", oid: pgtype.Int2OID, want: driver.KindNumber},
		{name: "int4 is a number", oid: pgtype.Int4OID, want: driver.KindNumber},
		{name: "int8 is a number", oid: pgtype.Int8OID, want: driver.KindNumber},
		{name: "float4 is a number", oid: pgtype.Float4OID, want: driver.KindNumber},
		{name: "float8 is a number", oid: pgtype.Float8OID, want: driver.KindNumber},
		{name: "numeric is a number", oid: pgtype.NumericOID, want: driver.KindNumber},
		{name: "oid is a number", oid: pgtype.OIDOID, want: driver.KindNumber},
		{name: "bool is a boolean", oid: pgtype.BoolOID, want: driver.KindBool},
		{name: "date is a time", oid: pgtype.DateOID, want: driver.KindTime},
		{name: "time is a time", oid: pgtype.TimeOID, want: driver.KindTime},
		{name: "timetz is a time", oid: pgtype.TimetzOID, want: driver.KindTime},
		{name: "timestamp is a time", oid: pgtype.TimestampOID, want: driver.KindTime},
		{name: "timestamptz is a time", oid: pgtype.TimestamptzOID, want: driver.KindTime},
		{name: "bytea is binary", oid: pgtype.ByteaOID, want: driver.KindBinary},
		{name: "json is a document", oid: pgtype.JSONOID, want: driver.KindJSON},
		{name: "jsonb is a document", oid: pgtype.JSONBOID, want: driver.KindJSON},
		{name: "text is text", oid: pgtype.TextOID},
		{name: "varchar is text", oid: pgtype.VarcharOID},
		{name: "uuid is text", oid: pgtype.UUIDOID},
		{name: "an array of numbers is text", oid: pgtype.Int4ArrayOID},
		{name: "a type of the database's own is text", oid: 99999},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kindOf(tt.oid); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestColumnValues(t *testing.T) {
	tests := []struct {
		name string
		oid  uint32
		// labels are those of the column's type, as the server writes them in one array, and "" for a type that is no enum.
		labels string
		// want is nil for a column that takes any value.
		want []string
	}{
		{name: "a boolean takes t and f, as the server writes true and false", oid: pgtype.BoolOID, want: []string{"t", "f"}},
		{name: "an enum takes its labels in the order of its type", oid: 99999, labels: `["sad", "ok", "happy"]`, want: []string{"sad", "ok", "happy"}},
		{name: "a label keeps its quote, its comma and its space", oid: 99999, labels: `["say \"hi\"", "a, b", " c "]`, want: []string{`say "hi"`, "a, b", " c "}},
		{name: "a text takes any value", oid: pgtype.TextOID},
		{name: "a number takes any value", oid: pgtype.Int4OID},
		{name: "a type of the database's own that is no enum takes any value", oid: 99999},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var labels []byte
			if tt.labels != "" {
				labels = []byte(tt.labels)
			}
			if got := valuesOf(tt.oid, labels); !slices.Equal(got, tt.want) || (got == nil) != (tt.want == nil) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTimesOfDay(t *testing.T) {
	tests := []struct {
		name string
		oid  uint32
		want bool
	}{
		{name: "time holds no date", oid: pgtype.TimeOID, want: true},
		{name: "timetz holds no date", oid: pgtype.TimetzOID, want: true},
		{name: "date holds a date", oid: pgtype.DateOID},
		{name: "timestamp holds a date", oid: pgtype.TimestampOID},
		{name: "timestamptz holds a date", oid: pgtype.TimestamptzOID},
		{name: "text is no time", oid: pgtype.TextOID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := timeOnly(tt.oid); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTypeNames(t *testing.T) {
	tests := []struct {
		name string
		oid  uint32
		want string
	}{
		{name: "names int4 as the server does", oid: pgtype.Int4OID, want: "int4"},
		{name: "names text as the server does", oid: pgtype.TextOID, want: "text"},
		{name: "names timestamptz as the server does", oid: pgtype.TimestamptzOID, want: "timestamptz"},
		{name: "names jsonb as the server does", oid: pgtype.JSONBOID, want: "jsonb"},
		{name: "names a type it does not know by its number", oid: 99999, want: "oid 99999"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := typeName(tt.oid); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestHiddenColumns(t *testing.T) {
	tests := []struct {
		name      string
		cockroach bool
		// want is the condition a column is listed on.
		want string
	}{
		{
			name: "PostgreSQL hides no column",
			want: "true",
		},
		{
			name:      "CockroachDB hides those it makes for itself, but for a key",
			cockroach: true,
			want:      "(NOT a.attishidden OR i.indisprimary)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &conn{cockroach: tt.cockroach}
			if got := c.shown("a", "i.indisprimary"); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	plain := errors.New("connection reset")
	server := &pgconn.PgError{Code: "42P01", Message: `relation "x" does not exist`, Detail: "d", Hint: "h", Position: 15}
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
			name: "keeps what an error of the server says",
			err:  server,
			want: func(err error) bool {
				de, ok := errors.AsType[*driver.Error](err)
				return ok && *de == driver.Error{Code: "42P01", Message: `relation "x" does not exist`, Detail: "d", Hint: "h", Position: 15}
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
		name string
		// nullsFirst is set for a database that sorts NULL before every value, as CockroachDB does.
		nullsFirst bool
		descending bool
		// then, if not "", is a second column sorted by, descending.
		then string
		want string
	}{
		{
			name: "leaves NULL where PostgreSQL sorts it, after every value",
			want: ` ORDER BY "na""me"`,
		},
		{
			name:       "leaves NULL where PostgreSQL sorts it when descending, before every value",
			descending: true,
			want:       ` ORDER BY "na""me" DESC`,
		},
		{
			name:       "puts NULL after every value on a database that sorts it before them",
			nullsFirst: true,
			want:       ` ORDER BY "na""me" NULLS LAST`,
		},
		{
			name:       "puts NULL before every value when descending on such a database",
			nullsFirst: true,
			descending: true,
			want:       ` ORDER BY "na""me" DESC NULLS FIRST`,
		},
		{
			name: "sorts by a second column where the first is equal, each in its own direction",
			then: "age",
			want: ` ORDER BY "na""me", "age" DESC`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := []driver.Order{{Column: `na"me`, Descending: tt.descending}}
			if tt.then != "" {
				order = append(order, driver.Order{Column: tt.then, Descending: true})
			}
			got := selectOf(Driver{NullsFirst: tt.nullsFirst}, driver.Query{Schema: "s", Table: "t", Order: order})
			if want := `SELECT * FROM "s"."t"` + tt.want; got != want {
				t.Errorf("got %q want %q", got, want)
			}
		})
	}
}

// PostgreSQL has no statement that writes a role, so the app writes one from the attributes of the role.
func TestWritingARole(t *testing.T) {
	// attrs are rolcanlogin, rolsuper, rolcreatedb, rolcreaterole, rolreplication, rolbypassrls and rolinherit, as the server writes a boolean.
	row := func(attrs string, limit, until []byte) [][]byte {
		var row [][]byte
		for _, attr := range attrs {
			row = append(row, []byte{byte(attr)})
		}
		return append(row, limit, until)
	}
	tests := []struct {
		name string
		row  [][]byte
		want string
	}{
		{
			name: "writes a role that cannot log in as NOLOGIN",
			row:  row("fffffft", []byte("-1"), nil),
			want: "CREATE ROLE \"reader\" WITH NOLOGIN;\n",
		},
		{
			name: "writes a user as a role with LOGIN",
			row:  row("tffffft", []byte("-1"), nil),
			want: "CREATE ROLE \"reader\" WITH LOGIN;\n",
		},
		{
			name: "writes each attribute that a new role does not have by itself",
			row:  row("ttttttf", []byte("-1"), nil),
			want: "CREATE ROLE \"reader\" WITH LOGIN SUPERUSER CREATEDB CREATEROLE REPLICATION BYPASSRLS NOINHERIT;\n",
		},
		{
			name: "writes the limit of connections and the day the password ends",
			row:  row("tffffft", []byte("5"), []byte("2030-01-01 00:00:00+00")),
			want: "CREATE ROLE \"reader\" WITH LOGIN CONNECTION LIMIT 5 VALID UNTIL '2030-01-01 00:00:00+00';\n",
		},
		{
			name: "writes no limit of connections for a server that tells none",
			row:  row("fffffft", nil, nil),
			want: "CREATE ROLE \"reader\" WITH NOLOGIN;\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := createRole(`"reader"`, tt.row); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestTheDDLOfCockroachDB(t *testing.T) {
	tests := []struct {
		name string
		// statement is what CockroachDB gives for SHOW CREATE.
		statement string
		want      string
	}{
		{
			name:      "ends a statement that comes without a semicolon with one",
			statement: "CREATE TABLE public.t (id INT8 NOT NULL)",
			want:      "CREATE TABLE public.t (id INT8 NOT NULL);",
		},
		{
			name:      "keeps the one semicolon the statement of a table comes with",
			statement: "CREATE TABLE public.t (id INT8 NOT NULL) WITH (schema_locked = true);",
			want:      "CREATE TABLE public.t (id INT8 NOT NULL) WITH (schema_locked = true);",
		},
		{
			name:      "keeps the one semicolon the statement of a view comes with",
			statement: "CREATE VIEW public.v (id) AS SELECT id FROM public.t;",
			want:      "CREATE VIEW public.v (id) AS SELECT id FROM public.t;",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ended(tt.statement); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestSequences(t *testing.T) {
	for _, c := range []struct {
		name                           string
		create, set, dependency, owner string
		want                           string
	}{
		{
			name:   "writes the statement that creates a sequence, ended",
			create: "CREATE SEQUENCE public.numbers AS bigint START WITH 1",
			want:   "CREATE SEQUENCE public.numbers AS bigint START WITH 1;",
		},
		{
			name:   "writes where a sequence stands after how it is created, for one that has given a value",
			create: "CREATE SEQUENCE public.numbers",
			set:    "SELECT setval('public.numbers', 42, true);",
			want:   "CREATE SEQUENCE public.numbers;\nSELECT setval('public.numbers', 42, true);",
		},
		{
			name:       "names the column that owns a sequence, as that of a serial column does",
			create:     "CREATE SEQUENCE public.orders_id_seq",
			dependency: "a",
			owner:      "public.orders.id",
			want:       "CREATE SEQUENCE public.orders_id_seq OWNED BY public.orders.id;",
		},
		{
			name:       "says of the sequence of an identity column that the column creates it",
			create:     "CREATE SEQUENCE public.orders_id_seq",
			dependency: "i",
			owner:      "public.orders.id",
			want:       "-- The sequence of the identity column public.orders.id, which is created with the column.\nCREATE SEQUENCE public.orders_id_seq;",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := sequenceText(c.create, c.set, c.dependency, c.owner); got != c.want {
				t.Errorf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestErrorPlaces(t *testing.T) {
	// source is the detail CockroachDB writes for a syntax error: the statement up to the line of the error, and a caret under it.
	source := func(lines ...string) string {
		text := "source SQL:"
		for _, line := range lines {
			text += "\n" + line
		}
		return text
	}
	tests := []struct {
		name string
		sql  string
		err  error
		// bytes is set for a server that counts the position in bytes.
		bytes bool
		// want is the position of the error, counted in characters of sql from 1, and 0 for none.
		want int
	}{
		{
			name:  "counts characters where a server of the encoding SQL_ASCII counted bytes",
			sql:   "SELECT '日本語' FORM t",
			err:   &driver.Error{Position: 25},
			bytes: true,
			want:  19,
		},
		{
			name: "places the error in the statement that failed, not in one before it that starts the same",
			sql:  "SELECT * FROM t;\nSELECT * FROM",
			err:  &driver.Error{Detail: source("SELECT * FROM", "             ^")},
			want: 31,
		},
		{
			name: "finds the statement after the comments above it",
			sql:  "-- SELECT * FORM customers\n/* and again */ SELECT * FORM customers",
			err:  &driver.Error{Detail: source("SELECT * FORM customers", "         ^")},
			want: 53,
		},
		{
			name: "finds the second statement of one line",
			sql:  "SELECT 1; SELECT * FORM t",
			err:  &driver.Error{Detail: source("SELECT * FORM t", "         ^")},
			want: 20,
		},
		{
			name: "keeps the position PostgreSQL sends",
			sql:  "SELECT * FORM t",
			err:  &driver.Error{Position: 10},
			want: 10,
		},
		{
			name: "reads the place of a syntax error of CockroachDB from the caret under its statement",
			sql:  "SELECT * FORM customers",
			err:  &driver.Error{Detail: source("SELECT * FORM customers", "         ^")},
			want: 10,
		},
		{
			name: "counts from the start of the text sent, not of the statement that failed",
			sql:  "SELECT 1;\nSELECT * FORM customers;\nSELECT 3",
			err:  &driver.Error{Detail: source("SELECT * FORM customers", "         ^")},
			want: 20,
		},
		{
			name: "places the caret in the last line of a statement of several",
			sql:  "SELECT 1;\nSELECT a,\n  b FORM t;\nSELECT 3",
			err:  &driver.Error{Detail: source("SELECT a,", "  b FORM t", "         ^")},
			want: 30,
		},
		{
			name: "counts characters, where the caret counts bytes",
			sql:  "SELECT '日本語' FORM t",
			err:  &driver.Error{Detail: source("SELECT '日本語' FORM t", "                        ^")},
			want: 19,
		},
		{
			name: "places an error at the end of the text one past its last character",
			sql:  "SELECT * FROM",
			err:  &driver.Error{Detail: source("SELECT * FROM", "             ^")},
			want: 14,
		},
		{
			name: "leaves an error without a place when its detail is of another kind",
			sql:  "SELECT 1/0",
			err:  &driver.Error{Detail: "the divisor is 0"},
		},
		{
			name: "leaves an error without a place when its statement is not in the text sent",
			sql:  "SELECT 1",
			err:  &driver.Error{Detail: source("SELECT * FORM customers", "         ^")},
		},
		{
			name: "leaves an error without a place when no caret is under its statement",
			sql:  "SELECT * FORM customers",
			err:  &driver.Error{Detail: source("SELECT * FORM customers", "see the manual")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, ok := errors.AsType[*driver.Error](placed(tt.err, tt.sql, tt.bytes))
			if !ok || e.Position != tt.want {
				t.Errorf("got position %d want %d", e.Position, tt.want)
			}
		})
	}
	t.Run("leaves an error that no database sent as it is", func(t *testing.T) {
		err := errors.New("connection refused")
		if got := placed(err, "SELECT 1", false); got != err {
			t.Errorf("got %v", got)
		}
	})
}

func TestOtherDatabases(t *testing.T) {
	t.Run("lists the other databases of a server", func(t *testing.T) {
		for _, tt := range []struct {
			name      string
			cockroach bool
		}{
			{name: "a session of PostgreSQL lists them"},
			{name: "a session of CockroachDB lists them", cockroach: true},
		} {
			t.Run(tt.name, func(t *testing.T) {
				if _, ok := session(&conn{cockroach: tt.cockroach}, t.Name(), "1", false).(driver.Reaching); !ok {
					t.Error("the session lists none")
				}
			})
		}
	})
	tests := []struct {
		name      string
		cockroach bool
		names     []string
		want      []string
	}{
		{
			name:  "lists a database of PostgreSQL named system, which is the user's",
			names: []string{"postgres", "system"},
			want:  []string{"postgres", "system"},
		},
		{
			name:      "leaves out the database CockroachDB keeps for itself",
			cockroach: true,
			names:     []string{"defaultdb", "postgres", "system"},
			want:      []string{"defaultdb", "postgres"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reachable(tt.names, tt.cockroach); !slices.Equal(got, tt.want) {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}
