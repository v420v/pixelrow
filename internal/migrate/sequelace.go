package migrate

import (
	"fmt"

	"github.com/v420v/pixelrow/internal/config"
)

var sequelAce = Source{
	ID: "sequel-ace", Name: "Sequel Ace", bundle: "Sequel Ace", read: readSequelAce,
	files: []string{"Library/Containers/com.sequel-ace.sequel-ace/Data/Library/Application Support/Sequel Ace/Data/Favorites.plist"},
}

// sequelAceSSH is the type of a favorite that goes through an SSH tunnel: SPSSHTunnelConnection.
const sequelAceSSH = 2

func readSequelAce(path, home string) ([]Entry, error) {
	root, err := readPlist(path)
	if err != nil {
		return nil, err
	}
	top, ok := root.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not the list of favorites Sequel Ace writes", path)
	}
	var out []Entry
	// A favorite and a group of them lie in the same list, and the group is the one with a list of its own.
	var walk func(nodes []any)
	walk = func(nodes []any) {
		for _, node := range nodes {
			fav, _ := node.(map[string]any)
			if children, ok := fav["Children"].([]any); ok {
				walk(children)
				continue
			}
			if fav == nil {
				continue
			}
			// Sequel Ace connects to MySQL and to what speaks its protocol, and does not say which.
			conn := config.Connection{
				Name: text(fav, "name"), Kind: "mysql",
				Host: text(fav, "host"), Port: number(fav, "port"), User: text(fav, "user"), Database: text(fav, "database"),
			}
			if number(fav, "type") == sequelAceSSH {
				conn.SSH = config.SSH{Host: text(fav, "sshHost"), Port: number(fav, "sshPort"), User: text(fav, "sshUser")}
				if truth(fav, "sshKeyLocationEnabled") {
					conn.SSH.Key = expand(text(fav, "sshKeyLocation"), home)
				}
			}
			out = append(out, Entry{Conn: conn, Database: "MySQL", NoTunnel: number(fav, "type") == sequelAceSSH && conn.SSH.Host == ""})
		}
	}
	children, _ := object(top, "Favorites Root")["Children"].([]any)
	walk(children)
	return out, nil
}
