package migrate

import (
	"fmt"
	"strings"

	"github.com/v420v/pixelrow/internal/config"
)

var tablePlus = Source{
	ID: "tableplus", Name: "TablePlus", bundle: "TablePlus", read: readTablePlus,
	// The second is the app as Setapp installs it.
	files: []string{
		"Library/Application Support/com.tinyapp.TablePlus/Data/Connections.plist",
		"Library/Application Support/com.tinyapp.TablePlus-setapp/Data/Connections.plist",
	},
}

// tablePlusKinds maps the Driver of a connection of TablePlus, in lower case, to the kind of PixelRow.
var tablePlusKinds = map[string]string{
	"postgresql": "postgres",
	"cockroach":  "cockroach",
	"mysql":      "mysql",
	"mariadb":    "mariadb",
	"sqlite":     "sqlite",
	"redis":      "redis",
}

func readTablePlus(path, home string) ([]Entry, error) {
	root, err := readPlist(path)
	if err != nil {
		return nil, err
	}
	list, ok := root.([]any)
	if !ok {
		return nil, fmt.Errorf("%s is not the list of connections TablePlus writes", path)
	}
	var out []Entry
	for _, item := range list {
		c, ok := item.(map[string]any)
		if !ok {
			continue
		}
		e := Entry{Database: text(c, "Driver")}
		e.Conn = config.Connection{Name: text(c, "ConnectionName"), Kind: tablePlusKinds[strings.ToLower(e.Database)]}
		if e.Conn.Kind == "sqlite" {
			e.Conn.Path = expand(text(c, "DatabasePath"), home)
			out = append(out, e)
			continue
		}
		e.Conn.Host, e.Conn.Port = text(c, "DatabaseHost"), number(c, "DatabasePort")
		e.Conn.User, e.Conn.Database = text(c, "DatabaseUser"), text(c, "DatabaseName")
		if truth(c, "isOverSSH") {
			e.Conn.SSH = config.SSH{Host: text(c, "ServerAddress"), Port: number(c, "ServerPort"), User: text(c, "ServerUser")}
			e.NoTunnel = e.Conn.SSH.Host == ""
			// A key TablePlus imported is named without its folder, which is the app's own and not for another to read.
			if key := text(c, "ServerPrivateKeyName"); truth(c, "isUsePrivateKey") && (strings.HasPrefix(key, "/") || strings.HasPrefix(key, "~/")) {
				e.Conn.SSH.Key = expand(key, home)
			}
		}
		out = append(out, e)
	}
	return out, nil
}
