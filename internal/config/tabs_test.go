package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestTheTabsFile(t *testing.T) {
	kept := Tabs{
		Tabs: []Tab{
			{Connection: "shop", Title: "Query 1", Text: "SELECT 1;\nSELECT 'é';"},
			{Connection: "shop", Title: "users", Schema: "public", Table: "users", Text: "WHERE id > 3", View: 1, Shown: true},
			{Connection: "blog", Title: "public", Schema: "public", Diagram: true},
		},
		Front:   1,
		Queries: 4,
	}
	t.Run("reads back the tabs it saved, in the same order", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "pixelrow", "tabs.json")
		if err := SaveTabs(path, kept); err != nil {
			t.Fatal(err)
		}
		got, err := LoadTabs(path)
		if err != nil || !reflect.DeepEqual(got, kept) {
			t.Errorf("got %+v, %v want %+v", got, err, kept)
		}
	})
	t.Run("is readable by its owner alone, as a query can hold what is not for others", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no such modes")
		}
		path := filepath.Join(t.TempDir(), "tabs.json")
		if err := SaveTabs(path, kept); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("got mode %v, %v want 0600", info.Mode().Perm(), err)
		}
	})
	t.Run("gives no tabs when the file is not there, as on the first run", func(t *testing.T) {
		got, err := LoadTabs(filepath.Join(t.TempDir(), "tabs.json"))
		if err != nil || len(got.Tabs) != 0 {
			t.Errorf("got %+v, %v want no tabs", got, err)
		}
	})
	t.Run("refuses a file that is not what it writes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "tabs.json")
		if err := os.WriteFile(path, []byte("tabs = 1"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadTabs(path); err == nil {
			t.Errorf("got %+v want an error", got)
		}
	})
	t.Run("is beside the file of the connections made in the app", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", filepath.Join("data", "home"))
		got, err := TabsPath()
		if want := filepath.Join("data", "home", "pixelrow", "tabs.json"); err != nil || got != want {
			t.Errorf("got %q, %v want %q", got, err, want)
		}
	})
}
