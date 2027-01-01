package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestTheConnectionsFile(t *testing.T) {
	saved := func(t *testing.T, conns []Connection) (string, string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "pixelrow", "connections.toml")
		if err := SaveConnections(path, conns); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return path, string(data)
	}

	t.Run("reads back what it saved, in the same order", func(t *testing.T) {
		want := []Connection{
			{Name: "zeta", Kind: "postgres", Host: "db.internal", Port: 5432, User: "app", Database: "app",
				SSH:      SSH{Host: "bastion", User: "me", Port: 22, Key: "/keys/id"},
				Options:  Options{"sslmode": "verify-full"},
				Color:    "#dc2626",
				Space:    "Side Project",
				Group:    "Production",
				ReadOnly: true},
			{Name: "alpha", Kind: "sqlite", Path: "/data/notes.db"},
			{Name: "mid", Kind: "redis", Host: "127.0.0.1"},
		}
		path, _ := saved(t, want)
		got, err := LoadConnections(path)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v want %+v", got, want)
		}
	})

	t.Run("keeps a name with spaces, quotes and Japanese", func(t *testing.T) {
		want := []Connection{{Name: "本番 \"main\" / db", Kind: "postgres", Host: "h"}}
		path, _ := saved(t, want)
		got, err := LoadConnections(path)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v want %+v", got, want)
		}
	})

	t.Run("writes no key a connection leaves empty", func(t *testing.T) {
		_, text := saved(t, []Connection{{Name: "a", Kind: "postgres", Host: "h"}})
		for _, key := range []string{"port", "password", "ssh", "options", "space", "group"} {
			if strings.Contains(text, key) {
				t.Errorf("saved text has %q: %s", key, text)
			}
		}
	})

	t.Run("refuses a file readable by others", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no modes")
		}
		path, _ := saved(t, []Connection{{Name: "a", Host: "h"}})
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := LoadConnections(path)
		if err == nil || !strings.Contains(err.Error(), "chmod 600") {
			t.Fatalf("got %v want an error that says chmod 600", err)
		}
	})

	t.Run("refuses a key other than connections", func(t *testing.T) {
		path := write(t, "language = \"ja\"\n")
		_, err := LoadConnections(path)
		if err == nil || !strings.Contains(err.Error(), "unknown key") {
			t.Fatalf("got %v want unknown key", err)
		}
	})

	t.Run("checks a connection as the config file does", func(t *testing.T) {
		text := "[connections.a]\nhost = \"h\"\npath = \"/p\"\n"
		_, want := Load(write(t, text))
		_, got := LoadConnections(write(t, text))
		if want == nil || got == nil || got.Error() != want.Error() {
			t.Fatalf("got %v want %v", got, want)
		}
	})

	t.Run("refuses a group that is not a string, as the config file does", func(t *testing.T) {
		text := "[connections.a]\nhost = \"h\"\ngroup = true\n"
		_, want := Load(write(t, text))
		_, got := LoadConnections(write(t, text))
		if want == nil || got == nil || got.Error() != want.Error() || !strings.Contains(got.Error(), "write a name in quotes") {
			t.Fatalf("got %v want %v, which says to write a name in quotes", got, want)
		}
	})

	t.Run("gives nothing for a missing file", func(t *testing.T) {
		got, err := LoadConnections(filepath.Join(t.TempDir(), "none.toml"))
		if got != nil || err != nil {
			t.Fatalf("got %v, %v want nil, nil", got, err)
		}
	})

	t.Run("leaves the file as it was when the folder cannot be written", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("the folder stays writable")
		}
		path, before := saved(t, []Connection{{Name: "a", Kind: "postgres", Host: "h"}})
		dir := filepath.Dir(path)
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o700) })
		if err := SaveConnections(path, []Connection{{Name: "b", Kind: "postgres", Host: "x"}}); err == nil {
			t.Fatal("got no error want one")
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != before {
			t.Fatalf("got %q, %v want %q", after, err, before)
		}
	})

	t.Run("finds the file under XDG_DATA_HOME, else under ~/.local/share", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", "/xdg")
		if got, _ := DataPath(); got != filepath.Join("/xdg", "pixelrow", "connections.toml") {
			t.Errorf("got %q", got)
		}
		t.Setenv("XDG_DATA_HOME", "")
		t.Setenv("HOME", "/home/me")
		if got, _ := DataPath(); got != filepath.Join("/home/me", ".local", "share", "pixelrow", "connections.toml") {
			t.Errorf("got %q", got)
		}
	})

	t.Run("keeps the secrets of a data path other than the default one apart from the user's", func(t *testing.T) {
		t.Setenv("HOME", "/home/me")
		tests := []struct {
			name string
			path string
			want string
		}{
			{name: "names the service PixelRow for the default file", path: filepath.Join("/home/me", ".local", "share", "pixelrow", "connections.toml"), want: "PixelRow"},
			{name: "names the service for any other file after its path", path: filepath.Join("/repo", "dev", "pixelrow", "connections.toml"), want: "PixelRow (" + filepath.Join("/repo", "dev", "pixelrow", "connections.toml") + ")"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := SecretsService(tt.path)
				if err != nil || got != tt.want {
					t.Errorf("got %q, %v want %q", got, err, tt.want)
				}
			})
		}
	})
}
