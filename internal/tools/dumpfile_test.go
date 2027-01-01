package tools

import (
	"bytes"
	"compress/gzip"
	"context"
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
		{name: "writes an archive as it is, which pg_dump compressed itself", file: "shop.dump"},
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

	ends := []struct {
		name string
		file string
		err  error
	}{
		{name: "leaves no file when a dump as SQL fails", file: "shop.sql", err: errors.New("pg_dump: connection refused")},
		{name: "leaves no file when a dump to compress fails", file: "shop.sql.gz", err: errors.New("pg_dump: connection refused")},
		{name: "leaves no file when a dump in the custom format fails", file: "shop.dump", err: errors.New("pg_dump: connection refused")},
		{name: "leaves no file when a dump as SQL is canceled", file: "shop.sql", err: context.Canceled},
		{name: "leaves no file when a dump in the custom format is canceled", file: "shop.dump", err: context.Canceled},
	}
	for _, tt := range ends {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			_, err := save(filepath.Join(dir, tt.file), nil, func(out io.Writer) error {
				fill(out)
				return tt.err
			})
			if !errors.Is(err, tt.err) {
				t.Errorf("got error %v, want %v", err, tt.err)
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
