package tools

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDumpFiles(t *testing.T) {
	// Text that repeats, as a dump does, so that compressing it makes it smaller.
	dump := strings.Repeat("INSERT INTO users VALUES (1, 'Ada');\n", 200)
	fill := func(out io.Writer) error {
		_, err := io.WriteString(out, dump)
		return err
	}

	tests := []struct {
		name string
		file string
		// gzip is set where the file is to be a gzip file that holds the dump, and not the dump itself.
		gzip bool
	}{
		{name: "writes a dump as it is under a name ending in .sql", file: "shop.sql"},
		{name: "compresses a dump under a name ending in .gz", file: "shop.sql.gz", gzip: true},
		{name: "compresses whatever the case of the ending", file: "shop.SQL.GZ", gzip: true},
		{name: "writes a dump as it is where .gz is not the ending", file: "shop.gz.sql"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.file)
			var written atomic.Int64
			n, err := save(path, &written, fill)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if n != int64(len(data)) || written.Load() != n {
				t.Errorf("got a size of %d and a count of %d, want the %d bytes of the file", n, written.Load(), len(data))
			}
			got := data
			if tt.gzip {
				if len(data) >= len(dump) {
					t.Errorf("the file has %d bytes, want fewer than the %d of the dump", len(data), len(dump))
				}
				gz, err := gzip.NewReader(bytes.NewReader(data))
				if err != nil {
					t.Fatalf("the file is not a gzip file: %v", err)
				}
				if got, err = io.ReadAll(gz); err != nil {
					t.Fatal(err)
				}
			}
			if string(got) != dump {
				t.Errorf("got %d bytes that differ from the %d of the dump", len(got), len(dump))
			}
		})
	}

	for _, file := range []string{"shop.sql", "shop.sql.gz"} {
		t.Run("leaves no file when the dump to "+file+" fails", func(t *testing.T) {
			dir := t.TempDir()
			failed := errors.New("pg_dump: connection refused")
			_, err := save(filepath.Join(dir, file), nil, func(out io.Writer) error {
				fill(out)
				return failed
			})
			if !errors.Is(err, failed) {
				t.Errorf("got error %v, want %v", err, failed)
			}
			left, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != 0 {
				t.Errorf("got %d files left, want none", len(left))
			}
		})
	}
}
