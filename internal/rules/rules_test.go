// Package rules tests the repository itself against the rules of AGENTS.md that can be checked automatically.
package rules

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	_ "image/png"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// root is relative to this directory, which is where go test runs the tests.
const root = "../.."

const module = "github.com/v420v/pixelrow/"

type source struct {
	// path is relative to root and uses forward slashes on every OS.
	path string
	file *ast.File
}

// sources parses every Go file of the repository, except tests and generated files.
func sources(t *testing.T) []source {
	t.Helper()
	var all []source
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || rel == "build") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		if !ast.IsGenerated(file) {
			all = append(all, source{path: rel, file: file})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatalf("no Go files under %s: the rules would pass without checking anything", root)
	}
	return all
}

// Each of dirs ends with a slash, so that "internal/app/" does not match "internal/application".
func within(path string, dirs ...string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool { return strings.HasPrefix(path, dir) })
}

func TestArchitecture(t *testing.T) {
	all := sources(t)

	t.Run("imports", func(t *testing.T) {
		tests := []struct {
			name string
			// An empty in means the whole repository.
			in     []string
			except []string
			// For a package of this repository, local is true and pkg has no module prefix: "internal/driver".
			allowed func(pkg string, local bool) bool
			// fix ends the failure message.
			// It says why the import is refused and what to write instead.
			fix string
		}{
			{
				name: "the screens know a database only through the interface of the drivers",
				in:   []string{"internal/app/"},
				allowed: func(pkg string, local bool) bool {
					return !local || !strings.HasPrefix(pkg, "internal/driver/")
				},
				fix: "internal/app knows a database as driver.Driver and driver.Conn: put what differs between databases behind that interface, and wire the driver in cmd/pixelrow/main.go",
			},
			{
				name: "a driver knows nothing of the screens, the config file or the tools",
				in:   []string{"internal/driver/"},
				allowed: func(pkg string, local bool) bool {
					return !local || pkg == "internal/driver" || strings.HasPrefix(pkg, "internal/driver/")
				},
				fix: "a driver is used through internal/driver alone: take what it needs as an argument of driver.Driver or driver.Conn",
			},
			{
				name:    "the config file is read without the rest of the app",
				in:      []string{"internal/config/"},
				allowed: func(pkg string, local bool) bool { return !local },
				fix:     "internal/config only reads and checks the file: move what uses the configuration to the package that needs it",
			},
			{
				name:    "the tools run without the rest of the app",
				in:      []string{"internal/tools/"},
				allowed: func(pkg string, local bool) bool { return !local },
				fix:     "internal/tools takes what it needs as arguments: pass the values in from internal/app",
			},
			{
				name: "the connections of other apps are read without the screens, the drivers or the tools",
				in:   []string{"internal/migrate/"},
				allowed: func(pkg string, local bool) bool {
					return !local || pkg == "internal/config"
				},
				fix: "internal/migrate only reads the files of other apps into config.Connection: move what shows or saves them to internal/app",
			},
			// This refuses the import of os/exec and nothing else, so os.StartProcess and syscall.ForkExec pass.
			{
				name:    "only the tools run a program",
				except:  []string{"internal/tools/"},
				allowed: func(pkg string, local bool) bool { return pkg != "os/exec" },
				fix:     "programs are run through internal/tools, which finds them beyond PATH: add a function there, and check ReadOnly before calling it",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				checked := 0
				for _, src := range all {
					if len(tt.in) > 0 && !within(src.path, tt.in...) || within(src.path, tt.except...) {
						continue
					}
					checked++
					for _, spec := range src.file.Imports {
						pkg, err := strconv.Unquote(spec.Path.Value)
						if err != nil {
							t.Fatal(err)
						}
						name, local := strings.CutPrefix(pkg, module)
						if !tt.allowed(name, local) {
							t.Errorf("%s imports %s: %s", src.path, pkg, tt.fix)
						}
					}
				}
				if checked == 0 {
					t.Errorf("no file in %v: the rule checks nothing, so name the directories as they are now", tt.in)
				}
			})
		}
	})

	t.Run("errors", func(t *testing.T) {
		tests := []struct {
			name   string
			except []string
			// name is written as calls returns it: "panic", "log.Fatal".
			refused func(name string) bool
			// fix ends the failure message.
			// It says why the call is refused and what to write instead.
			fix string
		}{
			{
				name:   "only main and the tools under dev end the program on an error",
				except: []string{"cmd/", "dev/"},
				refused: func(name string) bool {
					return strings.HasPrefix(name, "log.Fatal") || strings.HasPrefix(name, "log.Panic")
				},
				fix: "an error is returned to the caller, wrapped with %w when context is added, so that the screen can show it",
			},
			{
				name:    "nothing panics on an error",
				refused: func(name string) bool { return name == "panic" },
				fix:     "an error is returned, never panicked: return it, wrapped with %w when context is added",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				for _, src := range all {
					if within(src.path, tt.except...) {
						continue
					}
					for _, name := range calls(src.file) {
						if tt.refused(name) {
							t.Errorf("%s calls %s: %s", src.path, name, tt.fix)
						}
					}
				}
			})
		}
	})
}

// calls returns the names of the functions that file calls: "panic", "log.Fatal".
// A function of a package is always named by the package's real name, even when the file imports it under an alias.
// It reads names, not types, so it misses a function that is stored in a variable and called through it.
func calls(file *ast.File) []string {
	// packages maps the name a package has in this file to its real name.
	packages := map[string]string{}
	// dotted lists the packages imported with a dot, whose functions are called without a package name.
	var dotted []string
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		base := path[strings.LastIndex(path, "/")+1:]
		switch {
		case spec.Name == nil:
			packages[base] = base
		case spec.Name.Name == ".":
			dotted = append(dotted, base)
		default:
			packages[spec.Name.Name] = base
		}
	}
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			names = append(names, fn.Name)
			for _, pkg := range dotted {
				names = append(names, pkg+"."+fn.Name)
			}
		case *ast.SelectorExpr:
			if x, ok := fn.X.(*ast.Ident); ok && packages[x.Name] != "" {
				names = append(names, packages[x.Name]+"."+fn.Sel.Name)
			}
		}
		return true
	})
	return names
}

// linked matches a variable that a linker flag sets: "-X github.com/v420v/pixelrow/internal/tools.name=value".
var linked = regexp.MustCompile(`-X ([^\s=]+)\.(\w+)=`)

func TestFlake(t *testing.T) {
	t.Run("every variable the flake links a value into is a string of the code", func(t *testing.T) {
		text, err := os.ReadFile(filepath.Join(root, "flake.nix"))
		if err != nil {
			t.Fatal(err)
		}
		flags := linked.FindAllStringSubmatch(string(text), -1)
		if len(flags) == 0 {
			t.Fatal("flake.nix has no -X flag: the rule checks nothing, so link the folder of secret-tool in again, or delete the rule with the variable")
		}
		all := sources(t)
		for _, flag := range flags {
			dir, name := strings.TrimPrefix(flag[1], module), flag[2]
			if !slices.ContainsFunc(all, func(src source) bool { return path.Dir(src.path) == dir && linkable(src.file, name) }) {
				t.Errorf("flake.nix links a value into %s.%s, and %s has no \"var %s string\" without a value: Go ignores a flag for a variable that is not there, so name it in flake.nix as the code does, or declare it so", flag[1], name, dir, name)
			}
		}
	})
}

// The linker sets only a string variable, and one whose value is computed loses what was linked in.
// linkable refuses every variable with a value, also a constant one that the linker could set, as that is simpler to check.
func linkable(file *ast.File, name string) bool {
	for _, decl := range file.Decls {
		vars, ok := decl.(*ast.GenDecl)
		if !ok || vars.Tok != token.VAR {
			continue
		}
		for _, spec := range vars.Specs {
			v := spec.(*ast.ValueSpec)
			kind, ok := v.Type.(*ast.Ident)
			if ok && kind.Name == "string" && len(v.Values) == 0 && slices.ContainsFunc(v.Names, func(id *ast.Ident) bool { return id.Name == name }) {
				return true
			}
		}
	}
	return false
}

// catalog skips the keys that start with "@", which hold descriptions for translators and not messages.
func catalog(t *testing.T, path string) map[string]string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(text, &entries); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	messages := map[string]string{}
	for key, raw := range entries {
		if strings.HasPrefix(key, "@") {
			continue
		}
		var message string
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatalf("%s: message %q: %v", path, key, err)
		}
		messages[key] = message
	}
	return messages
}

func TestCatalogs(t *testing.T) {
	dir := filepath.Join(root, "locales")
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "en.json")
	english := catalog(t, source)
	translations := slices.DeleteFunc(paths, func(path string) bool { return path == source })
	if len(translations) == 0 {
		t.Fatalf("no catalog but %s in %s: the rules would pass without checking anything", source, dir)
	}

	tests := []struct {
		name string
		// broken returns one failure message for each key of a translated catalog that breaks the rule.
		broken func(translated map[string]string) []string
	}{
		{
			name: "every language says every message of the English catalog",
			broken: func(translated map[string]string) []string {
				var lines []string
				for key := range english {
					if translated[key] == "" {
						lines = append(lines, fmt.Sprintf("has no %q: add its translation, then run go tool mygo generate", key))
					}
				}
				return lines
			},
		},
		{
			name: "no language keeps a message the English catalog dropped",
			broken: func(translated map[string]string) []string {
				var lines []string
				for key := range translated {
					if _, ok := english[key]; !ok {
						lines = append(lines, fmt.Sprintf("has %q, which en.json does not: delete it, or add the message to en.json with a description", key))
					}
				}
				return lines
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, path := range translations {
				lines := tt.broken(catalog(t, path))
				slices.Sort(lines)
				for _, line := range lines {
					t.Errorf("%s %s", filepath.Base(path), line)
				}
			}
		})
	}
}

var heading = regexp.MustCompile(`^(#{1,6}) `)

// outline returns the level of each heading of a Markdown file, in order.
// It skips lines inside code blocks, where a # starts a shell comment.
func outline(t *testing.T, path string) []int {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var levels []int
	code := false
	for line := range strings.Lines(string(text)) {
		if strings.HasPrefix(line, "```") {
			code = !code
			continue
		}
		if m := heading.FindStringSubmatch(line); m != nil && !code {
			levels = append(levels, len(m[1]))
		}
	}
	return levels
}

func TestReadme(t *testing.T) {
	tests := []struct {
		name string
		// of is the original README and in is its translation.
		// Both are relative to root.
		of, in string
	}{
		{name: "the README in Japanese has a heading for each one of the README in English", of: "README.md", in: "README.ja.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, want := outline(t, filepath.Join(root, tt.in)), outline(t, filepath.Join(root, tt.of))
			if !slices.Equal(got, want) {
				t.Errorf("the levels of the headings of %s: got %v want %v, those of %s: make the same change to both, section for section", tt.in, got, want, tt.of)
			}
		})
	}
}

func TestIcons(t *testing.T) {
	tests := []struct {
		name string
		// path is relative to root.
		path string
	}{
		{name: "the icon of the app is a square of 1024 pixels", path: "resources/icon.png"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := os.Open(filepath.Join(root, tt.path))
			if err != nil {
				t.Fatalf("%v: render it from its SVG", err)
			}
			defer file.Close()
			got, _, err := image.DecodeConfig(file)
			if err != nil {
				t.Fatalf("%s: %v: write it as a PNG", tt.path, err)
			}
			if got.Width != 1024 || got.Height != 1024 {
				t.Errorf("the size of %s: got %dx%d want 1024x1024: render it at that size, which is what the icons of every platform are made from", tt.path, got.Width, got.Height)
			}
		})
	}
}
