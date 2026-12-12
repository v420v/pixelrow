package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/BurntSushi/toml"
)

// DataPath is the file of the connections made in the app, which the app writes and the user need not.
func DataPath() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return filepath.Join(dir, "pixelrow", "connections.toml"), nil
	}
	return defaultDataPath()
}

func defaultDataPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "pixelrow", "connections.toml"), nil
}

// SecretsService is the service the credential store keeps the secrets of the connections of path under.
// Any path but the default one, such as that of a dev run, gets a service of its own, so that its secrets never replace the user's.
func SecretsService(path string) (string, error) {
	def, err := defaultDataPath()
	if err != nil {
		return "", err
	}
	if path == def {
		return "PixelRow", nil
	}
	return "PixelRow (" + path + ")", nil
}

// LoadConnections reads the connections of the file the app writes. A missing file gives none.
// Unlike config.toml, it must be 0600 whatever it holds, as the app writes secrets to it when it has no keychain.
func LoadConnections(path string) ([]Connection, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// The mode is taken from the open file, so that it is the mode of what gets read.
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	// Windows has no such modes: every file there reports the same one.
	if mode := info.Mode().Perm(); mode != fileMode && runtime.GOOS != "windows" {
		return nil, fmt.Errorf("its permissions are %04o but must be %04o, as the app keeps passwords in it: run chmod 600 %s", mode, fileMode, shellQuote(path))
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	var file struct {
		Connections map[string]Connection `toml:"connections"`
	}
	md, err := toml.Decode(string(data), &file)
	if err != nil {
		if pe, ok := errors.AsType[toml.ParseError](err); ok {
			return nil, fmt.Errorf("line %d: %s", pe.Position.Line, pe.Message)
		}
		return nil, err
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		return nil, fmt.Errorf("unknown key %q", unknown[0].String())
	}
	return checked(md, file.Connections, filepath.Dir(path))
}

// SaveConnections replaces the file with conns, in their order.
// It writes the secrets conns holds, so the caller leaves them out when a keychain keeps them.
func SaveConnections(path string, conns []Connection) error {
	var buf bytes.Buffer
	for i, c := range conns {
		if i > 0 {
			buf.WriteByte('\n')
		}
		// The encoder sorts the keys of a map, so each connection is encoded alone to keep the order.
		var one bytes.Buffer
		if err := toml.NewEncoder(&one).Encode(map[string]map[string]Connection{"connections": {c.Name: c}}); err != nil {
			return err
		}
		// Each encoding opens [connections], which a file may do once.
		buf.Write(bytes.Replace(one.Bytes(), []byte("[connections]\n"), nil, 1))
	}
	return replace(path, buf.Bytes())
}

// replace writes data as the file of path through a temporary file, so that a failure leaves the old one, and so that it is 0600 from the first byte.
func replace(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	// CreateTemp makes it 0600, and Chmod keeps that under any umask.
	err = tmp.Chmod(fileMode)
	if err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
