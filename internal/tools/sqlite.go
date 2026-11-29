package tools

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

// sqliteBusy is how long sqlite3 waits for a database another program has locked, as the app's own sessions do.
const sqliteBusy = ".timeout 5000"

var (
	sqlitePragmaName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	sqlitePragmaValue = regexp.MustCompile(`^(-?[0-9]+|[A-Za-z_]+)$`)
)

// sqliteArgs starts the arguments of every run of sqlite3.
func sqliteArgs() []string {
	return []string{
		// Safe mode refuses what reaches beyond the database, such as .shell, .open and ATTACH.
		"-safe",
		// The user's own ~/.sqliterc could change what is printed, and a dump is what is printed.
		"-init", os.DevNull,
		"-cmd", sqliteBusy,
	}
}

// sqliteFile names the database of path so that sqlite3 does not make one where there is none, which it does of a plain path.
func sqliteFile(path, mode string) string {
	return "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path) + "?mode=" + mode
}

func sqliteClient(o RunOptions) (args, env []string) {
	args = sqliteArgs()
	// sqlite3 carries on after an error unless told to stop, when it also undoes the transaction the file left open.
	if !o.KeepGoing {
		args = append(args, "-bail")
	}
	// The file runs under the settings of the app's own sessions, which check foreign keys.
	// A dump turns them off for itself.
	args = append(args, "-cmd", "PRAGMA foreign_keys = ON")
	for _, key := range slices.Sorted(maps.Keys(o.Options)) {
		// The driver refuses to open a connection with such a name, and says why.
		if !sqlitePragmaName.MatchString(key) {
			continue
		}
		value := o.Options[key]
		if !sqlitePragmaValue.MatchString(value) {
			value = sqlString(value)
		}
		args = append(args, "-cmd", "PRAGMA "+key+" = "+value)
	}
	return append(args, sqliteFile(o.Path, "rw")), nil
}

// sqliteDump writes the dump with .dump and .schema, and prints around them what they leave out.
// Schema is not asked for: the file is the schema main, and what a session attached is not in it.
func sqliteDump(o DumpOptions) (args, env []string) {
	args = append(sqliteArgs(), sqliteFile(o.Path, "ro"))

	// .dump and .schema take LIKE patterns in place of names.
	var patterns, names []string
	for _, table := range o.Tables {
		like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(table)
		patterns = append(patterns, dotArg(like))
		names = append(names, sqlString(table))
	}
	chosen := `name NOT LIKE 'sqlite\_%' ESCAPE '\'`
	if len(names) > 0 {
		chosen = "name IN (" + strings.Join(names, ", ") + ")"
	}

	if o.Drop && o.Content != DataOnly {
		// Dropping a table deletes its rows, which foreign keys would refuse.
		// A virtual table goes before the tables it keeps its data in, which go with it.
		args = append(args, `SELECT 'PRAGMA foreign_keys=OFF;';
			SELECT 'DROP ' || upper(type) || ' IF EXISTS "' || replace(name, '"', '""') || '";' FROM sqlite_schema
			WHERE type IN ('table', 'view') AND `+chosen+`
			ORDER BY type <> 'view', sql NOT LIKE 'CREATE VIRTUAL%', rowid`)
	}
	switch o.Content {
	case StructureOnly:
		if len(patterns) == 0 {
			args = append(args, ".schema --nosys")
		}
		for _, pattern := range patterns {
			args = append(args, ".schema --nosys "+pattern)
		}
	case DataOnly:
		// .dump --data-only prints the rows alone, in no transaction and in no order a foreign key would take.
		args = append(args,
			"SELECT 'PRAGMA foreign_keys=OFF;'; SELECT 'BEGIN TRANSACTION;'",
			strings.Join(append([]string{".dump --data-only"}, patterns...), " "),
			"SELECT 'COMMIT;'")
	default:
		args = append(args, strings.Join(append([]string{".dump"}, patterns...), " "))
		if len(names) > 0 {
			// .dump matches indexes and triggers by their own names, so those of a table named do not come with it.
			args = append(args, `SELECT sql || ';' FROM sqlite_schema
				WHERE type IN ('index', 'trigger') AND sql IS NOT NULL AND tbl_name IN (`+strings.Join(names, ", ")+`)
				ORDER BY rowid`)
		}
	}
	return args, nil
}

// dotArg quotes s as one argument of a dot-command, which is split at spaces.
func dotArg(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func sqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
