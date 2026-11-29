package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestQuoteIdent(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "users", `"users"`},
		{"upper case and a space", "Order Items", `"Order Items"`},
		{"a keyword", "select", `"select"`},
		{"a quote", `a"b`, `"a""b"`},
		{"what would end the name and go on", `x"; DROP TABLE t; --`, `"x""; DROP TABLE t; --"`},
		{"a single quote is as it is", "o'k", `"o'k"`},
		{"of another script", "名前", `"名前"`},
		{"empty", "", `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).QuoteIdent(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestQuoteString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "JP", "'JP'"},
		{"a quote", "O'Brien", "'O''Brien'"},
		{"what would end the string and go on", "x' OR '1'='1", "'x'' OR ''1''=''1'"},
		{"a backslash is as it is, as the server reads strings by the standard", `a\b`, `'a\b'`},
		{"a backslash before a quote", `a\'b`, `'a\''b'`},
		{"a double quote is as it is", `a"b`, `'a"b'`},
		{"several lines", "a\nb", "'a\nb'"},
		{"empty", "", "''"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).QuoteString(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSelectAll(t *testing.T) {
	tests := []struct {
		name          string
		schema, table string
		want          string
	}{
		{"plain", "public", "users", `SELECT * FROM "public"."users"`},
		{"names that need quotes", "My Schema", `a"b`, `SELECT * FROM "My Schema"."a""b"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).SelectAll(tt.schema, tt.table); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestStatementParts(t *testing.T) {
	d := Driver{}
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"the first parameter", d.Placeholder(1), "$1"},
		{"the twelfth parameter", d.Placeholder(12), "$12"},
		{"a row of defaults", d.InsertDefaults(`"public"."users"`), `INSERT INTO "public"."users" DEFAULT VALUES`},
		{"the schema of a table named without one", d.DefaultSchema("app"), "public"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %s, want %s", tt.got, tt.want)
			}
		})
	}
}

func TestDefaultPort(t *testing.T) {
	tests := []struct {
		name   string
		driver Driver
		want   int
	}{
		{"PostgreSQL", Driver{}, 5432},
		{"a database that speaks its protocol on a port of its own", Driver{Port: 26257}, 26257},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.driver.DefaultPort(); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSerialType(t *testing.T) {
	tests := []struct {
		typ  string
		want string
	}{
		{"smallint", "smallserial"}, {"integer", "serial"}, {"bigint", "bigserial"},
	}
	for _, tt := range tests {
		t.Run(tt.typ, func(t *testing.T) {
			if got := serialType(tt.typ); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestKindOf(t *testing.T) {
	tests := []struct {
		name string
		oid  uint32
		want driver.ColumnKind
	}{
		{"int2", pgtype.Int2OID, driver.KindNumber},
		{"int4", pgtype.Int4OID, driver.KindNumber},
		{"int8", pgtype.Int8OID, driver.KindNumber},
		{"float4", pgtype.Float4OID, driver.KindNumber},
		{"float8", pgtype.Float8OID, driver.KindNumber},
		{"numeric", pgtype.NumericOID, driver.KindNumber},
		{"oid", pgtype.OIDOID, driver.KindNumber},
		{"bool", pgtype.BoolOID, driver.KindBool},
		{"date", pgtype.DateOID, driver.KindTime},
		{"time", pgtype.TimeOID, driver.KindTime},
		{"timetz", pgtype.TimetzOID, driver.KindTime},
		{"timestamp", pgtype.TimestampOID, driver.KindTime},
		{"timestamptz", pgtype.TimestamptzOID, driver.KindTime},
		{"bytea", pgtype.ByteaOID, driver.KindBinary},
		{"json", pgtype.JSONOID, driver.KindJSON},
		{"jsonb", pgtype.JSONBOID, driver.KindJSON},
		{"text", pgtype.TextOID, driver.KindText},
		{"varchar", pgtype.VarcharOID, driver.KindText},
		{"uuid", pgtype.UUIDOID, driver.KindText},
		{"an array of numbers", pgtype.Int4ArrayOID, driver.KindText},
		{"a type of the database's own", 99999, driver.KindText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kindOf(tt.oid); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTypeName(t *testing.T) {
	tests := []struct {
		oid  uint32
		want string
	}{
		{pgtype.Int4OID, "int4"}, {pgtype.TextOID, "text"}, {pgtype.TimestamptzOID, "timestamptz"}, {pgtype.JSONBOID, "jsonb"}, {99999, "oid 99999"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := typeName(tt.oid); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestShown(t *testing.T) {
	tests := []struct {
		name      string
		cockroach bool
		want      string
	}{
		{"PostgreSQL hides no column", false, "true"},
		{"CockroachDB hides those it makes for itself, but for a key", true, "(NOT a.attishidden OR i.indisprimary)"},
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

func TestWrapErr(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	plain := errors.New("connection reset")
	server := &pgconn.PgError{Code: "42P01", Message: `relation "x" does not exist`, Detail: "d", Hint: "h", Position: 15}
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		// want is checked by what the caller can tell of the error.
		want func(err error) bool
	}{
		{"no error", context.Background(), nil, func(err error) bool { return err == nil }},
		{"an error of the connection is as it is", context.Background(), plain, func(err error) bool { return err == plain }},
		{"an error of the server keeps what it says", context.Background(), server, func(err error) bool {
			de, ok := errors.AsType[*driver.Error](err)
			return ok && *de == driver.Error{Code: "42P01", Message: `relation "x" does not exist`, Detail: "d", Hint: "h", Position: 15}
		}},
		{"an error after a cancel is the cancel", canceled, plain, func(err error) bool { return errors.Is(err, context.Canceled) }},
		{"an error of the server after a cancel is the cancel", canceled, server, func(err error) bool { return errors.Is(err, context.Canceled) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrapErr(tt.ctx, tt.err); !tt.want(got) {
				t.Errorf("got %#v", got)
			}
		})
	}
}
