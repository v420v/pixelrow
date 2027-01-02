package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Query is a query the user saved under Name, with its text as written.
type Query struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// QueriesPath is the file of the saved queries, beside that of the tabs.
func QueriesPath() (string, error) {
	data, err := DataPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(data), "queries.json"), nil
}

// LoadQueries gives the saved queries by the name of their connection, and none for a missing file, as on the first run.
// Its error names the file, for the screens to show as it is.
func LoadQueries(path string) (map[string][]Query, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Queries map[string][]Query `json:"queries"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s is not the JSON the app writes: fix the file, or move it away to start without saved queries: %w", path, err)
	}
	return file.Queries, nil
}

// SaveQueries writes the file as 0600, as a query can hold what is not for others to read.
func SaveQueries(path string, queries map[string][]Query) error {
	data, err := json.MarshalIndent(struct {
		Queries map[string][]Query `json:"queries"`
	}{queries}, "", "  ")
	if err != nil {
		return err
	}
	return replace(path, data)
}
