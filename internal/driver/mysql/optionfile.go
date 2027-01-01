package mysql

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.PasswordFiler = Driver{}

// FilePassword reads file, or ~/.my.cnf, and gives the password under [client] alone.
// The file has one password and not one per server, so a [client] that names a user or a host gives it only to a connection of that user and that host.
// The option files of the system, those a file includes and any on Windows are not read.
func (d Driver) FilePassword(cfg driver.Config, file string) (password, path string, err error) {
	path = file
	if path == "" {
		if runtime.GOOS == "windows" {
			return "", "", nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", err
		}
		path = filepath.Join(home, ".my.cnf")
	}
	data, refused, err := driver.ReadPasswordFile(path, file != "")
	if err != nil {
		return "", "", err
	}
	client := clientOptions(string(data))
	if client["password"] == "" {
		return "", "", nil
	}
	if user := client["user"]; user != "" && user != cfg.User {
		return "", "", nil
	}
	if host := client["host"]; host != "" && host != cfg.Host {
		return "", "", nil
	}
	if refused != nil {
		return "", "", refused
	}
	return client["password"], path, nil
}

var optionEscapes = strings.NewReplacer(`\\`, `\`, `\s`, " ", `\t`, "\t", `\n`, "\n", `\r`, "\r", `\b`, "\b", `\"`, `"`, `\'`, "'")

// An option written twice has the value of the last.
func clientOptions(text string) map[string]string {
	options := map[string]string{}
	group := ""
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.ContainsRune("#;!", rune(line[0])) {
			continue
		}
		if line[0] == '[' {
			// The name ends at the first ], and what follows it on the line is not read.
			name, _, _ := strings.Cut(line[1:], "]")
			group = strings.ToLower(strings.TrimSpace(name))
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if group != "client" || !found {
			continue
		}
		value = strings.TrimSpace(value)
		if quoted, ok := optionValue(value); ok {
			value = quoted
		} else if before, _, ok := strings.Cut(value, "#"); ok {
			// Only a value without quotes ends at a #.
			value = strings.TrimSpace(before)
		}
		options[strings.TrimSpace(key)] = optionEscapes.Replace(value)
	}
	return options
}

// optionValue returns what is between the quotes value starts with, and false for a value that starts with none or never closes them.
func optionValue(value string) (string, bool) {
	if value == "" || (value[0] != '"' && value[0] != '\'') {
		return "", false
	}
	for i := 1; i < len(value); i++ {
		switch value[i] {
		case '\\':
			i++
		case value[0]:
			return value[1:i], true
		}
	}
	return "", false
}
