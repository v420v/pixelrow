package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestTheSavedQueriesFile(t *testing.T) {
	queries := map[string][]Query{
		"shop": {{Name: "Late orders", Text: "SELECT *\n  FROM orders\n WHERE late;\n"}, {Name: "users", Text: "SELECT 1"}},
		"blog": {{Name: "Late orders", Text: "SELECT 2"}},
	}
	t.Run("reads back the queries it saved, each under its connection with its text as written", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "pixelrow", "queries.json")
		if err := SaveQueries(path, queries); err != nil {
			t.Fatal(err)
		}
		got, err := LoadQueries(path)
		if err != nil || !reflect.DeepEqual(got, queries) {
			t.Errorf("got %+v, %v want %+v", got, err, queries)
		}
	})
	t.Run("is readable by its owner alone, as a query can hold what is not for others", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no such modes")
		}
		path := filepath.Join(t.TempDir(), "queries.json")
		if err := SaveQueries(path, queries); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("got mode %v, %v want 0600", info.Mode().Perm(), err)
		}
	})
	t.Run("is whole after a change, with nothing else left in its folder", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "queries.json")
		if err := SaveQueries(path, queries); err != nil {
			t.Fatal(err)
		}
		fewer := map[string][]Query{"blog": queries["blog"]}
		if err := SaveQueries(path, fewer); err != nil {
			t.Fatal(err)
		}
		got, err := LoadQueries(path)
		if err != nil || !reflect.DeepEqual(got, fewer) {
			t.Errorf("got %+v, %v want %+v", got, err, fewer)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 {
			t.Errorf("the folder holds %v, %v want queries.json alone", files, err)
		}
	})
	t.Run("gives no query when the file is not there, as on the first run", func(t *testing.T) {
		got, err := LoadQueries(filepath.Join(t.TempDir(), "queries.json"))
		if err != nil || len(got) != 0 {
			t.Errorf("got %+v, %v want no query", got, err)
		}
	})
	t.Run("refuses a file that is not valid JSON with an error that names the file, and leaves it as it was", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "queries.json")
		const broken = `{"queries": {"shop": [`
		if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := LoadQueries(path)
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("got %+v, %v want an error that names %s", got, err, path)
		}
		if held, err := os.ReadFile(path); err != nil || string(held) != broken {
			t.Errorf("the file holds %q, %v want %q", held, err, broken)
		}
	})
	t.Run("is beside the file of the tabs", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", filepath.Join("data", "home"))
		got, err := QueriesPath()
		if want := filepath.Join("data", "home", "pixelrow", "queries.json"); err != nil || got != want {
			t.Errorf("got %q, %v want %q", got, err, want)
		}
	})
}
