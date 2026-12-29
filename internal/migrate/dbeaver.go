package migrate

import (
	"cmp"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/v420v/pixelrow/internal/config"
)

var dbeaver = Source{
	ID: "dbeaver", Name: "DBeaver", bundle: "DBeaver", read: readDBeaver,
	// Every project of the workspace has a file of its own.
	files: []string{
		"Library/DBeaverData/workspace6/*/.dbeaver/data-sources.json",
		".local/share/DBeaverData/workspace6/*/.dbeaver/data-sources.json",
		"AppData/Roaming/DBeaverData/workspace6/*/.dbeaver/data-sources.json",
	},
}

// dbeaverKey is what DBeaver encrypts credentials-config.json with, the same in every install: LOCAL_KEY_CACHE of its BaseProjectImpl.
var dbeaverKey = []byte{0xba, 0xbb, 0x4a, 0x9f, 0x77, 0x4a, 0xb8, 0x53, 0xc9, 0x6c, 0x2d, 0x65, 0x3d, 0xfe, 0x54, 0x4a}

func readDBeaver(path, home string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file map[string]any
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s is not the JSON DBeaver writes: %w", path, err)
	}
	secrets := dbeaverSecrets(filepath.Join(filepath.Dir(path), "credentials-config.json"))
	conns := object(file, "connections")
	var out []Entry
	// A JSON object has no order to keep, so the names give one that is the same on every read.
	ids := slices.SortedFunc(maps.Keys(conns), func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(text(object(conns, a), "name")), strings.ToLower(text(object(conns, b), "name"))), strings.Compare(a, b))
	})
	for _, id := range ids {
		out = append(out, dbeaverEntry(object(conns, id), object(secrets, id), home))
	}
	return out, nil
}

// dbeaverSecrets gives what the file of path holds, by the ID of a connection and then by the part of it: "#connection" or "network/ssh_tunnel".
// It gives nothing for a file that is not there or that the key does not open, as that of a project with a master password:
// its connections are then read without their passwords.
func dbeaverSecrets(path string) map[string]any {
	data, err := os.ReadFile(path)
	if err != nil || len(data) <= aes.BlockSize || len(data)%aes.BlockSize != 0 {
		return nil
	}
	block, err := aes.NewCipher(dbeaverKey)
	if err != nil {
		return nil
	}
	// The file starts with the initialization vector.
	plain := make([]byte, len(data)-aes.BlockSize)
	cipher.NewCBCDecrypter(block, data[:aes.BlockSize]).CryptBlocks(plain, data[aes.BlockSize:])
	pad := int(plain[len(plain)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(plain) {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(plain[:len(plain)-pad], &out) != nil {
		return nil
	}
	return out
}

func dbeaverEntry(conn, secrets map[string]any, home string) Entry {
	conf := object(conn, "configuration")
	own := object(secrets, "#connection")
	provider, drv := text(conn, "provider"), text(conn, "driver")
	e := Entry{Database: provider}
	if provider == "generic" || provider == "" {
		e.Database = drv
	}
	e.Conn = config.Connection{
		Name:     text(conn, "name"),
		Kind:     dbeaverKind(provider, drv),
		ReadOnly: truth(conn, "read-only"),
		// DBeaver wrote the user and the password into the configuration itself before it had a file for them.
		User:     cmp.Or(text(own, "user"), text(conf, "user")),
		Password: cmp.Or(secret(own, "password"), secret(conf, "password")),
	}
	if e.Conn.Kind == "sqlite" {
		e.Conn.User, e.Conn.Password = "", ""
		e.Conn.Path = expand(cmp.Or(text(conf, "database"), strings.TrimPrefix(text(conf, "url"), "jdbc:sqlite:")), home)
		return e
	}
	e.Conn.Host, e.Conn.Port, e.Conn.Database = text(conf, "host"), number(conf, "port"), text(conf, "database")
	// A connection set up by its URL alone has no host of its own.
	if u, err := url.Parse(strings.TrimPrefix(text(conf, "url"), "jdbc:")); e.Conn.Host == "" && err == nil {
		e.Conn.Host, e.Conn.Database = u.Hostname(), strings.TrimPrefix(u.Path, "/")
		e.Conn.Port = number(map[string]any{"port": u.Port()}, "port")
	}
	if ssh := object(object(conf, "handlers"), "ssh_tunnel"); truth(ssh, "enabled") {
		props, kept := object(ssh, "properties"), object(secrets, "network/ssh_tunnel")
		e.Conn.SSH = config.SSH{Host: text(props, "host"), Port: number(props, "port"), User: cmp.Or(text(kept, "user"), text(ssh, "user"))}
		e.NoTunnel = e.Conn.SSH.Host == ""
		secret := cmp.Or(secret(kept, "password"), secret(ssh, "password"))
		// One field holds the password of the server or the passphrase of the key, by how the tunnel signs in.
		switch text(props, "authType") {
		case "PUBLIC_KEY":
			e.Conn.SSH.Key, e.Conn.SSH.Passphrase = expand(text(props, "keyPath"), home), secret
		case "AGENT":
		default:
			e.Conn.SSH.Password = secret
		}
	}
	return e
}

// dbeaverKind is "" for a database PixelRow has no driver for.
// The databases that speak the protocol of another have a driver of their own under its provider, which their names tell.
func dbeaverKind(provider, drv string) string {
	drv = strings.ToLower(drv)
	switch {
	case strings.Contains(drv, "cockroach"):
		return "cockroach"
	case strings.Contains(drv, "tidb"):
		return "tidb"
	case strings.Contains(drv, "maria"):
		return "mariadb"
	case provider == "postgresql":
		return "postgres"
	case provider == "mysql":
		return "mysql"
	case provider == "sqlite" || strings.Contains(drv, "sqlite"):
		return "sqlite"
	}
	return ""
}
