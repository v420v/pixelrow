package app

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

// erKey is a foreign key the text of a diagram writes, by the indexes of its tables and columns in the diagram.
type erKey struct {
	table, refTable int
	cols, refCols   []int
}

// keysOf returns the foreign keys of d that its text writes: those to a table of schema that d has, on columns that d has.
// A key to another schema has no line in the diagram, and none in its text.
// A key the database holds twice is written once, as DBML refuses two references between the same columns.
func keysOf(d *driver.SchemaDiagram, schema string) []erKey {
	var keys []erKey
	seen := map[string]bool{}
	for _, fk := range d.ForeignKeys {
		table, refTable := tableOf(d, fk.Table), tableOf(d, fk.RefTable)
		if fk.RefSchema != schema || table < 0 || refTable < 0 {
			continue
		}
		cols, refCols := columnsOf(d.Tables[table], fk.Columns), columnsOf(d.Tables[refTable], fk.RefColumns)
		if cols == nil || len(cols) != len(refCols) {
			continue
		}
		key := erKey{table: table, refTable: refTable, cols: cols, refCols: refCols}
		id := fmt.Sprint(table, refTable, cols, refCols)
		if seen[id] {
			continue
		}
		seen[id] = true
		keys = append(keys, key)
	}
	return keys
}

// tableOf finds the table a foreign key names: SQLite matches it without regard to case, and keeps the key as it was written.
func tableOf(d *driver.SchemaDiagram, name string) int {
	if i := slices.IndexFunc(d.Tables, func(t driver.DiagramTable) bool { return t.Name == name }); i >= 0 {
		return i
	}
	return slices.IndexFunc(d.Tables, func(t driver.DiagramTable) bool { return strings.EqualFold(t.Name, name) })
}

// columnsOf finds the columns of a key, which driver.ForeignKey lists with ", " between them, or returns nil when t lacks one.
// A column with ", " in its name is not found, so its key is left out.
func columnsOf(t driver.DiagramTable, list string) []int {
	var cols []int
	for _, name := range strings.Split(list, ", ") {
		i := slices.IndexFunc(t.Columns, func(c driver.ColumnInfo) bool { return c.Name == name })
		if i < 0 {
			i = slices.IndexFunc(t.Columns, func(c driver.ColumnInfo) bool { return strings.EqualFold(c.Name, name) })
		}
		if i < 0 {
			return nil
		}
		cols = append(cols, i)
	}
	return cols
}

// distinct returns name, or name with a number after it when taken has it already, and marks what it returns as taken.
// Two names that differ only by characters a format cannot write would otherwise be one.
func distinct(taken map[string]bool, name string) string {
	out := name
	for n := 2; taken[out]; n++ {
		out = name + "_" + strconv.Itoa(n)
	}
	taken[out] = true
	return out
}

// mermaidText writes the tables of d and the foreign keys between them as an erDiagram of Mermaid.
// The name of a table goes in quotes, where any character but a few may stand,
// while a column and its type are words of letters, digits and a few signs, so what else they hold becomes an underscore.
func mermaidText(d *driver.SchemaDiagram, schema string) string {
	keys := keysOf(d, schema)
	foreign := map[[2]int]bool{}
	for _, key := range keys {
		for _, col := range key.cols {
			foreign[[2]int{key.table, col}] = true
		}
	}
	var b strings.Builder
	b.WriteString("erDiagram\n")
	names, taken := make([]string, len(d.Tables)), map[string]bool{}
	for i, t := range d.Tables {
		names[i] = `"` + distinct(taken, mermaidQuoted.Replace(t.Name)) + `"`
		b.WriteString("    " + names[i])
		if len(t.Columns) == 0 {
			b.WriteString("\n")
			continue
		}
		b.WriteString(" {\n")
		words := map[string]bool{}
		for j, col := range t.Columns {
			b.WriteString("        " + mermaidWord(col.Type, "unknown") + " " + distinct(words, mermaidWord(col.Name, "_")))
			var marks []string
			if col.PrimaryKey {
				marks = append(marks, "PK")
			}
			if foreign[[2]int{i, j}] {
				marks = append(marks, "FK")
			}
			if len(marks) > 0 {
				b.WriteString(" " + strings.Join(marks, ", "))
			}
			b.WriteString("\n")
		}
		b.WriteString("    }\n")
	}
	for _, key := range keys {
		label := make([]string, len(key.cols))
		for i, col := range key.cols {
			label[i] = mermaidQuoted.Replace(d.Tables[key.table].Columns[col].Name)
		}
		// Many rows of the table that has the key point at one row of the other.
		b.WriteString("    " + names[key.table] + " }o--|| " + names[key.refTable] + ` : "` + strings.Join(label, ", ") + "\"\n")
	}
	return b.String()
}

// mermaidQuoted are the characters Mermaid does not read inside a name in quotes.
var mermaidQuoted = strings.NewReplacer(`"`, "_", "%", "_", "\r", "_", "\n", "_", "\v", "_", "\b", "_", `\`, "_")

// mermaidMark matches a word Mermaid would read the start of as the mark of a key.
var mermaidMark = regexp.MustCompile(`(?i)^(pk|fk|uk)([^A-Za-z0-9_]|$)`)

// mermaidWord makes s a word Mermaid reads as the type or the name of a column, or empty where nothing of s is left.
func mermaidWord(s, empty string) string {
	word := []rune(s)
	for i, c := range word {
		letter := c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_'
		if !letter && (i == 0 || !(c >= '0' && c <= '9' || strings.ContainsRune("-[]()", c))) {
			word[i] = '_'
		}
	}
	out := string(word)
	switch {
	case out == "":
		return empty
	case mermaidMark.MatchString(out):
		return "_" + out
	}
	return out
}

// dbmlText writes the tables of d and the foreign keys between them as DBML.
// The tables are named without their schema, as the diagram is of one.
// A table without columns is left out, as DBML has no way to write one.
func dbmlText(d *driver.SchemaDiagram, schema string) string {
	var b strings.Builder
	names, taken := make([]string, len(d.Tables)), map[string]bool{}
	columns := make([][]string, len(d.Tables))
	for i, t := range d.Tables {
		if len(t.Columns) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		names[i] = dbmlName(taken, t.Name)
		var primary []string
		seen := map[string]bool{}
		for _, col := range t.Columns {
			name := dbmlName(seen, col.Name)
			columns[i] = append(columns[i], name)
			if col.PrimaryKey {
				primary = append(primary, name)
			}
		}
		b.WriteString("Table " + names[i] + " {\n")
		for j, col := range t.Columns {
			b.WriteString("  " + columns[i][j] + " " + dbmlType(col.Type))
			if col.PrimaryKey && len(primary) == 1 {
				b.WriteString(" [pk]")
			}
			b.WriteString("\n")
		}
		// A key of several columns is not a setting of any one of them.
		if len(primary) > 1 {
			b.WriteString("\n  indexes {\n    (" + strings.Join(primary, ", ") + ") [pk]\n  }\n")
		}
		b.WriteString("}\n")
	}
	for i, key := range keysOf(d, schema) {
		if i == 0 {
			b.WriteString("\n")
		}
		b.WriteString("Ref: " + names[key.table] + "." + dbmlColumns(columns[key.table], key.cols) + " > " + names[key.refTable] + "." + dbmlColumns(columns[key.refTable], key.refCols) + "\n")
	}
	return b.String()
}

// DBML has no way to write a quote inside a name in quotes.
func dbmlName(taken map[string]bool, s string) string {
	return `"` + distinct(taken, strings.ReplaceAll(s, `"`, "_")) + `"`
}

func dbmlColumns(names []string, cols []int) string {
	list := make([]string, len(cols))
	for i, col := range cols {
		list[i] = names[col]
	}
	if len(list) == 1 {
		return list[0]
	}
	return "(" + strings.Join(list, ", ") + ")"
}

// dbmlPlain is a type DBML reads as it is: a word, with a length or a precision. Any other goes in quotes.
var dbmlPlain = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\([0-9]+(,[0-9]+)*\))?$`)

func dbmlType(s string) string {
	switch {
	case dbmlPlain.MatchString(s):
		return s
	case s == "":
		return `"unknown"`
	}
	return `"` + strings.ReplaceAll(s, `"`, "_") + `"`
}
