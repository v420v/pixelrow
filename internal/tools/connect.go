package tools

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
)

// Target is the database a tool connects to.
type Target struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	// Path is the file of a database that is one, as SQLite's is, in place of Host.
	Path string
	// Options are the options of the connection, by the names the app's own drivers give them.
	Options map[string]string
	// ServerName is the host the server's certificate is checked against when Host is the local end of a tunnel, or "".
	ServerName string
}

// checkFile says that the file of t is not there in the words of the app, which are clearer than those of the program about to open it.
func (t Target) checkFile() error {
	if t.Path == "" {
		return nil
	}
	if _, err := os.Stat(t.Path); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("there is no file at %s", t.Path)
	}
	return nil
}

// libpqParams are the options psql, pg_dump and pg_restore take as connection parameters.
// The others are settings of the session, which is what the app's own driver makes of them.
var libpqParams = []string{
	"application_name", "channel_binding", "client_encoding", "connect_timeout", "krbsrvname",
	"max_protocol_version", "min_protocol_version", "passfile", "require_auth", "service",
	"sslcert", "sslcertmode", "sslkey", "sslmode", "sslnegotiation", "sslrootcert", "sslsni", "target_session_attrs",
}

// noPassfile is a path no file can have, as it lies under what is no folder.
// The app has looked in the password file by then, by the connection's own host and port, and found nothing.
// Without it, a program given no password looks one up itself, by the port of a tunnel or in another file than the connection names, and a dump disagrees with the tab.
var noPassfile = os.DevNull + "/none"

// pgConnect returns the argument and the environment that make psql, pg_dump and pg_restore connect to t.
func pgConnect(t Target) (arg string, env []string) {
	var b strings.Builder
	param := func(key, value string) {
		value = strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value)
		fmt.Fprintf(&b, "%s='%s' ", key, value)
	}
	if t.ServerName != "" && net.ParseIP(t.Host) != nil {
		// The certificate is checked against host while the connection goes to hostaddr.
		param("host", t.ServerName)
		param("hostaddr", t.Host)
	} else {
		param("host", t.Host)
	}
	if t.Port != 0 {
		param("port", fmt.Sprint(t.Port))
	}
	param("user", t.User)
	if t.Database != "" {
		param("dbname", t.Database)
	}
	env = []string{"PGPASSWORD=" + t.Password}
	settings := t.Options["options"]
	for _, key := range slices.Sorted(maps.Keys(t.Options)) {
		value := t.Options[key]
		switch {
		case key == "passfile" && t.Password == "":
		case slices.Contains(libpqParams, key):
			param(key, value)
		case key == "servicefile":
			env = append(env, "PGSERVICEFILE="+value)
		// sslpassword would show in the arguments, which other users of the machine can list, and krbspn is the driver's alone.
		case key == "options" || key == "sslpassword" || key == "krbspn":
		default:
			settings += " -c " + key + "=" + strings.NewReplacer(`\`, `\\`, ` `, `\ `).Replace(value)
		}
	}
	if settings != "" {
		param("options", strings.TrimSpace(settings))
	}
	if t.Password == "" {
		param("passfile", noPassfile)
	}
	return "--dbname=" + strings.TrimSpace(b.String()), env
}

// noDefaults keeps mysql, mysqldump, mariadb and mariadb-dump from reading an option file, and is only taken as their first argument.
// A password of ~/.my.cnf would otherwise outrank the one the app hands them, and a key they do not know there stops them.
const noDefaults = "--no-defaults"

// mariadbTLS is mysqlTLS for mariadb and mariadb-dump, which have no --ssl-mode and check the certificate unless told not to.
func mariadbTLS(t Target) []string {
	var args []string
	for _, key := range []string{"ssl-ca", "ssl-cert", "ssl-key"} {
		if t.Options[key] != "" {
			args = append(args, "--"+key+"="+t.Options[key])
		}
	}
	mode := strings.ToLower(t.Options["tls"])
	if mode == "" && len(args) > 0 {
		mode = "true"
	}
	switch mode {
	case "true", "1":
		return append(args, "--ssl", "--ssl-verify-server-cert")
	case "skip-verify":
		return append(args, "--ssl", "--skip-ssl-verify-server-cert")
	case "preferred":
		// Encrypting when the server can is what these programs do by themselves, but only if they need not check it.
		return append(args, "--skip-ssl-verify-server-cert")
	case "false", "0":
		return append(args, "--skip-ssl")
	}
	return args
}

// mysqlTLS returns the arguments that make mysql and mysqldump encrypt as the options of t ask the driver to.
// The other options are the driver's own, and mean nothing to these programs.
func mysqlTLS(t Target) []string {
	var args []string
	for _, key := range []string{"ssl-ca", "ssl-cert", "ssl-key"} {
		if t.Options[key] != "" {
			args = append(args, "--"+key+"="+t.Options[key])
		}
	}
	mode := strings.ToLower(t.Options["tls"])
	if mode == "" && len(args) > 0 {
		mode = "true"
	}
	switch mode {
	case "true", "1":
		// These programs have no way to check a name other than the host they connect to, so through a tunnel only the chain is checked.
		if t.ServerName != "" {
			return append(args, "--ssl-mode=VERIFY_CA")
		}
		return append(args, "--ssl-mode=VERIFY_IDENTITY")
	case "skip-verify":
		return append(args, "--ssl-mode=REQUIRED")
	case "preferred":
		return append(args, "--ssl-mode=PREFERRED")
	case "false", "0":
		return append(args, "--ssl-mode=DISABLED")
	}
	return args
}
