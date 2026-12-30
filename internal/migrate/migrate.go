// Package migrate reads the connections other database clients have saved, for PixelRow to take over.
// It reads their files and nothing else: it connects nowhere and asks no keychain.
package migrate

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/v420v/pixelrow/internal/config"
)

// Entry is one connection a source has saved.
type Entry struct {
	// Conn is the connection as PixelRow would save it, with the secrets the source's files give.
	// Its Kind is "" when the database is one PixelRow has no driver for.
	Conn config.Connection
	// Database is what the source calls the kind of database, which tells the user what an empty Kind stands for.
	Database string
	// NoTunnel is set for a connection the source reaches through an SSH tunnel whose server its file does not give.
	// Conn would connect straight to a host that is reached through that server alone.
	NoTunnel bool
}

// Source is an app whose saved connections PixelRow reads.
type Source struct {
	// ID names the source in the code, and Name is what its makers call it.
	ID, Name string
	// files are the files it keeps connections in, from the home folder and with slashes.
	// A folder written as "*" stands for every folder there is at its place.
	// A path for each system is listed, as a file of another system's place is not there to be found.
	files []string
	// read gives the connections of the file at path. home is the home folder, which "~/" in a path of the file stands for.
	read func(path, home string) ([]Entry, error)
	// bundle is the name of the app in a folder of applications of macOS, without ".app".
	bundle string
}

// Sources lists the apps in the order the screen shows them.
func Sources() []Source {
	return []Source{dbeaver, sequelAce, tablePlus}
}

// Read gives the connections s has saved under home, the user's home folder.
// found is false when s keeps no file there, which is no error.
// A file that cannot be read gives err and takes nothing from what the others hold.
func (s Source) Read(home string) (entries []Entry, found bool, err error) {
	for _, file := range s.files {
		paths, perr := placed(home, file)
		err = cmp.Or(err, perr)
		for _, path := range paths {
			more, rerr := s.read(path, home)
			err = cmp.Or(err, rerr)
			entries, found = append(entries, more...), true
		}
	}
	for i := range entries {
		conn := &entries[i].Conn
		conn.Name = strings.TrimSpace(conn.Name)
		if conn.Name == "" {
			conn.Name = cmp.Or(conn.Host, filepath.Base(conn.Path))
		}
	}
	return entries, found, err
}

// placed gives the files there are for file, a path of Source.files, under home.
// home is taken as it is written, whatever characters its name has.
func placed(home, file string) ([]string, error) {
	paths := []string{filepath.Join(home, filepath.FromSlash(file))}
	if before, after, ok := strings.Cut(file, "/*/"); ok {
		dir := filepath.Join(home, filepath.FromSlash(before))
		folders, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		paths = nil
		for _, folder := range folders {
			paths = append(paths, filepath.Join(dir, folder.Name(), filepath.FromSlash(after)))
		}
	}
	var out []string
	var failed error
	for _, path := range paths {
		switch _, err := os.Stat(path); {
		case err == nil:
			out = append(out, path)
		case !errors.Is(err, fs.ErrNotExist):
			failed = cmp.Or(failed, err)
		}
	}
	return out, failed
}

// secret reads the value of key as it is written: a password may begin or end with a space.
func secret(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// text reads the value of key as text, whether the file wrote it as a string or as a number.
func text(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// number is 0 for what is not a whole number, which is the default port of the kind.
func number(m map[string]any, key string) int {
	n, err := strconv.Atoi(text(m, key))
	if err != nil {
		return 0
	}
	return n
}

// truth takes the 1 that a property list may hold in place of true.
func truth(m map[string]any, key string) bool {
	switch v := m[key].(type) {
	case bool:
		return v
	case int64:
		return v != 0
	}
	return false
}

func object(m map[string]any, key string) map[string]any {
	o, _ := m[key].(map[string]any)
	return o
}

// expand resolves the "~/" another app wrote in a path, which ssh given the path as an argument would not.
func expand(path, home string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
}
