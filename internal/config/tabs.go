package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Tabs is the tabs of the window as the app keeps them from one run to the next.
type Tabs struct {
	Tabs []Tab `json:"tabs"`
	// Front is the place among Tabs of the one in front.
	Front int `json:"front"`
	// Queries is how many blank queries were opened, which the next one is numbered after.
	Queries int `json:"queries"`
	// Areas is how the tabs of a space are laid out, by the name of the space. A space without one shows its tabs in one area.
	Areas map[string]*Area `json:"areas,omitempty"`
}

// Area is a part of the window that shows one tab of those it holds, or two areas side by side when First and Second are set.
type Area struct {
	// ID is what the tabs of the area name it by, and 0 for one that is split.
	ID     int   `json:"id,omitempty"`
	First  *Area `json:"first,omitempty"`
	Second *Area `json:"second,omitempty"`
	// Down puts Second below First, which is beside it otherwise.
	Down bool `json:"down,omitempty"`
	// Share is how much of the room First takes, from 0 to 1.
	Share float32 `json:"share,omitempty"`
}

// Tab is a blank query, or the tab of a table when Table is set, or of the diagram of Schema when Diagram is.
type Tab struct {
	Connection string `json:"connection"`
	// Database is the database of the server that the tab is on, when it is not the connection's own, and "" for that one.
	Database string `json:"database,omitempty"`
	Title    string `json:"title"`
	Schema   string `json:"schema,omitempty"`
	Table    string `json:"table,omitempty"`
	Diagram  bool   `json:"diagram,omitempty"`
	// Text is what the editor holds: the query, or for a table its condition as the field shows it.
	Text string `json:"text,omitempty"`
	// View is the view of a table that shows: 0 for the rows, 1 for the structure and 2 for the relations.
	View int `json:"view,omitempty"`
	// Shown is set for the tab in front among those of its space.
	Shown bool `json:"shown,omitempty"`
	// Area is the ID of the area that holds the tab, and 0 when the file says nothing of it, as one written before the app had areas.
	Area int `json:"area,omitempty"`
	// Top is set for the tab its area shows.
	Top    bool `json:"top,omitempty"`
	Pinned bool `json:"pinned,omitempty"`
}

// TabsPath is the file of the tabs, beside that of the connections made in the app.
func TabsPath() (string, error) {
	data, err := DataPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(data), "tabs.json"), nil
}

// LoadTabs gives no tabs for a missing file, as on the first run.
func LoadTabs(path string) (Tabs, error) {
	var tabs Tabs
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return tabs, nil
	}
	if err != nil {
		return tabs, err
	}
	if err := json.Unmarshal(data, &tabs); err != nil {
		return Tabs{}, err
	}
	return tabs, nil
}

// A missing file is no error.
func DeleteTabs(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// SaveTabs writes the file as 0600, as a query can hold what is not for others to read.
func SaveTabs(path string, tabs Tabs) error {
	data, err := json.MarshalIndent(tabs, "", "  ")
	if err != nil {
		return err
	}
	return replace(path, data)
}
