package config

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestTheFoldedGroupsFile(t *testing.T) {
	// Two spaces name a group alike, and one group is of the space without a name.
	folds := []Fold{{Space: "Storefront", Group: "Production"}, {Space: "Support", Group: "Production"}, {Group: "Old"}}
	t.Run("reads back the groups it saved, each by its space and its name", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "pixelrow", "groups.json")
		if err := SaveFolds(path, folds); err != nil {
			t.Fatal(err)
		}
		got, err := LoadFolds(path)
		if err != nil || !slices.Equal(got, folds) {
			t.Errorf("got %+v, %v want %+v", got, err, folds)
		}
	})
	t.Run("is readable by its owner alone, as the files beside it are", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no such modes")
		}
		path := filepath.Join(t.TempDir(), "groups.json")
		if err := SaveFolds(path, folds); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("got mode %v, %v want 0600", info.Mode().Perm(), err)
		}
	})
	t.Run("gives no group when the file is not there, as on the first run", func(t *testing.T) {
		got, err := LoadFolds(filepath.Join(t.TempDir(), "groups.json"))
		if err != nil || len(got) != 0 {
			t.Errorf("got %+v, %v want no group", got, err)
		}
	})
	t.Run("is removed when no group is folded any more", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "groups.json")
		if err := SaveFolds(path, folds); err != nil {
			t.Fatal(err)
		}
		if err := SaveFolds(path, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("the file is still there: %v", err)
		}
	})
	t.Run("is not written when no group was ever folded", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "pixelrow")
		if err := SaveFolds(filepath.Join(dir, "groups.json"), nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("a folder was made for a file of no group: %v", err)
		}
	})
	t.Run("refuses a file that is not what it writes", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "groups.json")
		if err := os.WriteFile(path, []byte("folded = 1"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadFolds(path); err == nil {
			t.Errorf("got %+v want an error", got)
		}
	})
	t.Run("is beside the file of the tabs", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", filepath.Join("data", "home"))
		got, err := FoldsPath()
		if want := filepath.Join("data", "home", "pixelrow", "groups.json"); err != nil || got != want {
			t.Errorf("got %q, %v want %q", got, err, want)
		}
	})
}
