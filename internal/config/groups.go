package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Fold names a group that the sidebar shows folded, by the space it is in, which is "" for the one without a name.
type Fold struct {
	Space string `json:"space"`
	Group string `json:"group"`
}

// FoldsPath is the file of the folded groups, beside that of the tabs.
func FoldsPath() (string, error) {
	data, err := DataPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(data), "groups.json"), nil
}

// LoadFolds gives no group for a missing file, as on the first run.
func LoadFolds(path string) ([]Fold, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Folded []Fold `json:"folded"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	return file.Folded, nil
}

// SaveFolds writes the file as 0600, as the others beside it are, and removes it when folds is empty.
func SaveFolds(path string, folds []Fold) error {
	if len(folds) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(struct {
		Folded []Fold `json:"folded"`
	}{folds}, "", "  ")
	if err != nil {
		return err
	}
	return replace(path, data)
}
