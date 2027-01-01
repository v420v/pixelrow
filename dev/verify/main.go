// Command verify drives the app as a user would, from a script of steps, and keeps what it saw as evidence.
//
//	docker compose up -d --wait
//	go run ./dev/verify -out build/evidence/my-change my-change.steps
//
// It opens no window: the app's own view is drawn in memory, against the databases of compose.yaml and the connections of dev/pixelrow/config.toml.
// It reads nothing of the user's own connections, tabs or keychain.
// The steps a script may hold are in the usage, which -h prints.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/app"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/mysql"
	"github.com/v420v/pixelrow/internal/driver/postgres"
	"github.com/v420v/pixelrow/internal/driver/redis"
	"github.com/v420v/pixelrow/internal/driver/sqlite"
)

const usage = `verify [flags] <script>

A script holds one step on a line. A line that starts with # is a comment, and is kept in the report.

  click <text>         click what shows that text, or has it as its label, as a button with an icon alone has its tooltip
  cmdclick <text>      click it with Cmd held, which adds a row or a cell to those chosen
  shiftclick <text>    click it with Shift held, which chooses from the last click to it
  rightclick <text>    open the menu of what shows that text
  clickat <x> <y>      click that point of the window, for what shares its text with something before it
  rightclickat <x> <y> open the menu of what is at that point
  where <text>         say in the report where the first thing that shows that text is
  scroll <dy> <text>   scroll what shows that text by dy points, down for more than 0
  menu <item> [> sub]  choose an item of the menu that is open
  items <name>         write the items of the menu that is open to <name>.txt: a picture does not show a menu
  closemenu            close the menu that is open
  type <text>          type the text, with \n for a line break and \t for a tab
  key <keys>           press a key, as cmd+enter, shift+tab, escape, cmd+c or cmd+shift+]
  wait <text>          wait until a text of the window is exactly that, for 20 seconds at most
  see <part>           wait until a text of the window contains that
  gone <part>          wait until no text of the window contains that
  refused <step>       pass only if the app refuses that click or menu step, as for an item that is disabled,
                       or a menu that a disabled button did not open: refused menu Export as CSV…
  shot <name> [what]   write the window to <name>.png; what follows the name says what to look at in it,
                       and is what a reader of the pull request sees above the picture
  clipboard <name>     write what was copied to <name>.txt, which is empty when nothing was
  forget               empty the clipboard, so that the next clipboard shows what one action copied
  texts <name>         write every text of the window to <name>.txt
  saveas <name>        make the next dialog that asks where to save answer with that file of the evidence;
                       the report says the name the app suggested
  choose <path>        make the next dialog that asks for a file to open answer with that file
  config <path>        replace the config file of the run with that file, for Reload to read
  home <name> <path>   copy that file into the home folder of the run under that name, readable by its owner alone:
                       home .pgpass build/evidence/run/pgpass. The run has a home folder of its own, which starts empty
  keep <file>          copy a file of the run into the evidence: notes.db, the SQLite database as the run left it,
                       connections.toml, the connections made in the run, with their passwords,
                       or groups.json, the groups of the sidebar the app kept folded as it last quit
  relaunch             quit the app and start it again on the files of the run, as the next launch does:
                       what it keeps from one run to the next is the folded groups of the sidebar, and no tab
  dark | light         draw the window dark or light from that step on
  size <w> <h>         give the window that size

A click names the whole of a text, and see a part of one. A click goes to the first thing that shows the text. Where that is not the one meant, as a schema named as its connection is, use a point:
a picture has two pixels for each point of the window.

A step that fails ends the run with status 1, and with a picture and the texts of the window as it was, in failed.png and failed.txt.
Each run starts from the config file and the SQLite database of dev/pixelrow, and changes its own copies of them.
A name is of a file of the evidence, without a folder, and each is written once in a run.
The files an earlier run wrote to the folder of -out are removed first, and no others.

Flags:
`

const (
	// patience is how long a step waits for the window before it fails.
	patience = 20 * time.Second
	// scale is how many pixels a picture has for each point of the window, as a Retina display has.
	scale = 2
)

func main() {
	out := flag.String("out", "build/evidence/run", "the folder the evidence is written to")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usage)
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	steps, err := readSteps(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	if err := clear(*out); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	// What is in the folder before the run is not the run's, whatever its name.
	var before []string
	if entries, err := os.ReadDir(*out); err == nil {
		for _, entry := range entries {
			before = append(before, entry.Name())
		}
	}
	s, err := open(config, *out)
	if err != nil {
		log.Fatal(err)
	}
	failed := s.run(steps)
	s.app.Close()
	os.RemoveAll(s.dir)
	// The app may add to the name it was given, as .gz to a dump it compresses: such a file is the run's too.
	if entries, err := os.ReadDir(*out); err == nil {
		for _, entry := range entries {
			for _, saved := range s.saved {
				if strings.HasPrefix(entry.Name(), saved+".") && !slices.Contains(s.written, entry.Name()) && !slices.Contains(before, entry.Name()) {
					s.written = append(s.written, entry.Name())
				}
			}
		}
	}
	s.written = append(s.written, "report.md")
	if err := os.WriteFile(filepath.Join(*out, "report.md"), []byte(s.report.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*out, manifest), []byte(strings.Join(s.written, "\n")+"\n"), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", filepath.Join(*out, "report.md"))
	if failed {
		os.Exit(1)
	}
}

const (
	// config has the connections to the databases of compose.yaml, and names its SQLite file by a path from its own folder.
	config = "dev/pixelrow/config.toml"
	// manifest lists the files a run wrote to its folder, for the next run there to remove.
	manifest = ".verify"
)

// clear removes what an earlier run wrote to dir, and leaves what else is kept there, as the script and notes.
func clear(dir string) error {
	list, err := os.ReadFile(filepath.Join(dir, manifest))
	if err != nil {
		return nil
	}
	for _, name := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		if name == "" || name != filepath.Base(name) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

type step struct {
	line int
	// verb is "" for a comment, whose text is arg.
	verb, arg string
}

func readSteps(path string) ([]step, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var steps []step
	scanner := bufio.NewScanner(f)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case line == "":
		case strings.HasPrefix(line, "#"):
			steps = append(steps, step{line: n, arg: strings.TrimSpace(line[1:])})
		default:
			verb, arg, _ := strings.Cut(line, " ")
			steps = append(steps, step{line: n, verb: verb, arg: strings.TrimSpace(arg)})
		}
	}
	return steps, scanner.Err()
}

// session drives the app on one goroutine, which stands for the main thread: what the app hands to Update waits in updates until then.
type session struct {
	app     *app.App
	tt      *ui.Tester
	updates chan func()
	// dir holds the copy of the config file the app reads, and the files it would save beside it.
	dir, out string
	// saveAs is where the next dialog that asks for a file to save says to, or "" for a dialog that is canceled.
	saveAs string
	// chosen is the file the next dialog that asks for one to open says, or "" for a dialog that is canceled.
	chosen string
	// written are the files of the evidence so far, by name.
	written []string
	// saved are the names given to the dialogs that ask where to save.
	saved []string
	// w and h are the size of the window, in points.
	w, h float32
	// dark is kept so that a relaunch draws the next window as the last one.
	dark   bool
	report strings.Builder
}

func open(config, out string) (*session, error) {
	dir, err := os.MkdirTemp("", "pixelrow-verify")
	if err != nil {
		return nil, err
	}
	text, err := os.ReadFile(config)
	if err != nil {
		return nil, fmt.Errorf("%w. Run this from the root of the repository", err)
	}
	// The app reads a config file only with these permissions, which a file of the repository would not keep.
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, text, 0o600); err != nil {
		return nil, err
	}
	// The file names the SQLite database of compose.yaml by a path from its own folder.
	// It is copied, so that what a run writes to it is gone with the run, as compose does for the servers.
	if db, err := os.ReadFile(filepath.Join(filepath.Dir(config), "notes.db")); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "notes.db"), db, 0o600); err != nil {
			return nil, err
		}
	}
	// A connection without a password reads the password file of the home folder, which must never be the user's own.
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		return nil, err
	}
	if err := os.Setenv("HOME", home); err != nil {
		return nil, err
	}
	if err := os.Unsetenv("PGPASSFILE"); err != nil {
		return nil, err
	}
	s := &session{updates: make(chan func(), 256), dir: dir, out: out, w: 1280, h: 800}
	s.launch()
	return s, nil
}

// launch starts the app on the files of dir, in a window as the last one was.
func (s *session) launch() {
	path := filepath.Join(s.dir, "config.toml")
	s.app = app.New(app.Options{
		Drivers: map[string]driver.Driver{
			"postgres":  postgres.Driver{},
			"cockroach": postgres.Driver{Port: 26257, NullsFirst: true},
			"mysql":     mysql.Driver{},
			"mariadb":   mysql.Driver{},
			"tidb":      mysql.Driver{Port: 4000},
			"redis":     redis.Driver{},
			"sqlite":    sqlite.Driver{},
		},
		ConfigPath: path,
		// With no keychain given, the connections made in a run keep their passwords in this file, which goes with the run.
		DataPath: filepath.Join(s.dir, "connections.toml"),
		// No file of tabs: a tab kept from one launch to the next would show in every step after a relaunch.
		FoldsPath: filepath.Join(s.dir, "groups.json"),
		Update:    func(fn func()) { s.updates <- fn },
		SaveFile: func(name string) (string, error) {
			path := s.saveAs
			s.saveAs = ""
			answer := "canceled"
			if path != "" {
				answer = "answered with `" + filepath.Base(path) + "`"
			}
			fmt.Fprintf(&s.report, "- the app asked where to save `%s`: %s\n", name, answer)
			return path, nil
		},
		ChooseFile: func() (string, error) {
			path := s.chosen
			s.chosen = ""
			return path, nil
		},
		// Nothing is opened in another program: the report says which file the app asked for.
		OpenFile: func(path string) error {
			fmt.Fprintf(&s.report, "- the app opened `%s` in its own program\n", filepath.Base(path))
			return nil
		},
		// No system shows them: the report says what the app sent. With no window, the app is never the one in front.
		Notify: func(n app.Notification) {
			fmt.Fprintf(&s.report, "- the app sent the notification `%s`: `%s`\n", n.Title, n.Body)
		},
	})
	s.tt = ui.NewTesterWith(s.app.View, int(s.w), int(s.h), ui.TesterOptions{})
	s.tt.SetScale(scale)
	s.tt.SetDark(s.dark)
	s.tt.Frame()
}

// run reports whether a step failed, which ends it.
func (s *session) run(steps []step) (failed bool) {
	fmt.Fprintf(&s.report, "# Verification\n\n")
	var at step
	// The app panicking is a finding, and what was seen up to it is still evidence.
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(&s.report, "- **PANIC** in `%s %s` (line %d): %v\n\n```\n%s```\n", at.verb, at.arg, at.line, r, debug.Stack())
			fmt.Fprintf(os.Stderr, "line %d: %s %s: panic: %v\n", at.line, at.verb, at.arg, r)
			failed = true
		}
	}()
	for _, st := range steps {
		at = st
		if st.verb == "" {
			fmt.Fprintf(&s.report, "\n%s\n\n", st.arg)
			continue
		}
		note, err := s.do(st)
		if err != nil {
			fmt.Fprintf(&s.report, "- **FAILED** `%s %s` (line %d): %v\n", st.verb, st.arg, st.line, err)
			s.shot("failed.png")
			s.texts("failed.txt")
			s.written = append(s.written, "failed.png", "failed.txt")
			fmt.Fprintf(&s.report, "\n![The window when the step failed](failed.png)\n")
			fmt.Fprintf(os.Stderr, "line %d: %s %s: %v\nWhat the window showed is in failed.png and failed.txt of %s\n", st.line, st.verb, st.arg, err, s.out)
			return true
		}
		fmt.Fprintf(&s.report, "- `%s %s`%s\n", st.verb, st.arg, note)
	}
	return false
}

// do returns what the report says after the step, which is a picture or a file it wrote.
func (s *session) do(st step) (note string, err error) {
	var file string
	// A picture may say after its name what to look at in it.
	named, caption := st.arg, st.arg
	if st.verb == "shot" {
		if first, rest, ok := strings.Cut(st.arg, " "); ok {
			named, caption = first, strings.TrimSpace(rest)
		}
	}
	if ext, ok := extensions[st.verb]; ok {
		if file, err = s.name(named, ext); err != nil {
			return "", err
		}
	}
	switch st.verb {
	case "click":
		err = s.tt.Click(st.arg)
	case "rightclick":
		err = s.tt.RightClick(st.arg)
	case "cmdclick":
		err = s.tt.ClickWith(ui.Cmd, st.arg)
	case "shiftclick":
		err = s.tt.ClickWith(ui.Shift, st.arg)
	case "scroll":
		amount, text, _ := strings.Cut(st.arg, " ")
		var dy float64
		if dy, err = strconv.ParseFloat(amount, 32); err != nil {
			err = fmt.Errorf("%q is no number of points to scroll by: write scroll 300 <text>", amount)
			break
		}
		r, ok := s.tt.Find(strings.TrimSpace(text))
		if !ok {
			err = fmt.Errorf("nothing shows %q", strings.TrimSpace(text))
			break
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		if x < 0 || y < 0 || x >= s.w || y >= s.h {
			err = fmt.Errorf("%q is at (%.0f, %.0f), outside the window, so nothing there would scroll", strings.TrimSpace(text), x, y)
			break
		}
		s.tt.Scroll(x, y, 0, float32(dy))
	case "clickat", "rightclickat":
		var x, y float32
		if _, err = fmt.Sscan(st.arg, &x, &y); err != nil {
			break
		}
		if st.verb == "clickat" {
			s.tt.ClickAt(x, y)
		} else {
			s.tt.RightClickAt(x, y)
		}
	case "where":
		r, ok := s.tt.Find(st.arg)
		if !ok {
			err = fmt.Errorf("nothing shows %q", st.arg)
			break
		}
		note = fmt.Sprintf(" → at %.0f, %.0f, %.0f wide and %.0f high", r.X, r.Y, r.W, r.H)
	case "menu":
		path := strings.Split(st.arg, ">")
		for i := range path {
			path[i] = strings.TrimSpace(path[i])
		}
		if err = s.tt.ChooseMenuItem(path...); err != nil {
			err = fmt.Errorf("%w. The menu has: %q", err, s.tt.Menu())
		}
	case "items":
		items := s.tt.Menu()
		if len(items) == 0 {
			err = fmt.Errorf("no menu is open")
			break
		}
		if err = os.WriteFile(filepath.Join(s.out, file), []byte(strings.Join(items, "\n")+"\n"), 0o644); err == nil {
			note = fmt.Sprintf(" → %s", strings.Join(items, ", "))
		}
	case "refused":
		verb, arg, _ := strings.Cut(st.arg, " ")
		if !slices.Contains([]string{"click", "rightclick", "menu"}, verb) {
			return "", fmt.Errorf("%q cannot be refused: name a click, a rightclick or a menu", verb)
		}
		_, inner := s.do(step{line: st.line, verb: verb, arg: strings.TrimSpace(arg)})
		switch {
		case inner == nil:
			return "", fmt.Errorf("the step went through, and was to be refused")
		case !refusal(inner):
			return "", fmt.Errorf("the step failed, but not because the app refused it: %w", inner)
		}
		note = fmt.Sprintf(" → refused: %v", inner)
	case "forget":
		s.tt.SetClipboard("")
	case "closemenu":
		s.tt.CloseMenu()
	case "type":
		s.tt.Type(strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(st.arg))
	case "key":
		var mods ui.Modifiers
		var key ui.Key
		if mods, key, err = parseKey(st.arg); err == nil {
			s.tt.Key(mods, key)
		}
	case "wait":
		err = s.until(func() bool { return slices.Contains(s.tt.Texts(), st.arg) })
	case "see":
		err = s.until(func() bool { return s.contains(st.arg) })
	case "gone":
		err = s.until(func() bool { return !s.contains(st.arg) })
	case "shot":
		s.settle()
		if err = s.shot(file); err == nil {
			note = fmt.Sprintf("\n\n  ![%s](%s)\n", strings.NewReplacer("[", "(", "]", ")").Replace(caption), file)
		}
	case "clipboard":
		if err = os.WriteFile(filepath.Join(s.out, file), []byte(s.tt.Clipboard()), 0o644); err == nil {
			note = fmt.Sprintf(" → [%s](%s), %d bytes", file, file, len(s.tt.Clipboard()))
		}
	case "texts":
		s.settle()
		if err = s.texts(file); err == nil {
			note = fmt.Sprintf(" → [%s](%s)", file, file)
		}
	case "saveas":
		s.saved = append(s.saved, file)
		if s.saveAs, err = filepath.Abs(filepath.Join(s.out, file)); err == nil {
			note = fmt.Sprintf(" → [%s](%s)", file, file)
		}
	case "config":
		var text []byte
		if text, err = os.ReadFile(st.arg); err == nil {
			err = os.WriteFile(filepath.Join(s.dir, "config.toml"), text, 0o600)
		}
	case "home":
		name, from, ok := strings.Cut(st.arg, " ")
		if !ok || !filepath.IsLocal(name) || filepath.Base(name) != name {
			return "", fmt.Errorf("%q is not a name in the home folder and a file to copy there: write home .pgpass <path>", st.arg)
		}
		var text []byte
		if text, err = os.ReadFile(strings.TrimSpace(from)); err == nil {
			err = os.WriteFile(filepath.Join(s.dir, "home", name), text, 0o600)
		}
	case "keep":
		if !slices.Contains([]string{"notes.db", "connections.toml", "groups.json"}, st.arg) {
			return "", fmt.Errorf("%q is no file of the run to keep: write notes.db, connections.toml or groups.json", st.arg)
		}
		var data []byte
		if data, err = os.ReadFile(filepath.Join(s.dir, st.arg)); err == nil {
			// connections.toml holds the passwords typed in the run, as a run has no keychain.
			if err = os.WriteFile(filepath.Join(s.out, file), data, 0o600); err == nil {
				note = fmt.Sprintf(" → [%s](%s)", file, file)
			}
		}
	case "choose":
		if _, err = os.Stat(st.arg); err == nil {
			s.chosen, err = filepath.Abs(st.arg)
		}
	case "relaunch":
		s.app.Close()
		s.launch()
	case "dark", "light":
		s.dark = st.verb == "dark"
		s.tt.SetDark(s.dark)
	case "size":
		var w, h int
		if _, err = fmt.Sscan(st.arg, &w, &h); err == nil {
			s.tt.SetSize(w, h)
			s.w, s.h = float32(w), float32(h)
		}
	default:
		return "", fmt.Errorf("no step is named %q: run with -h for those there are", st.verb)
	}
	if err != nil {
		return "", err
	}
	// An animation the step began, as the slide to another space, is over before the next one looks at the window.
	s.tt.Advance(time.Second)
	s.settle()
	return note, nil
}

// extensions are what the steps that write a file of the evidence put after its name.
var extensions = map[string]string{"shot": ".png", "clipboard": ".txt", "texts": ".txt", "items": ".txt", "saveas": "", "keep": ""}

// name returns the file of the evidence a step writes, and refuses one outside the folder or written before in the run,
// so that no step replaces the evidence of another, the report, or a file of the repository.
func (s *session) name(arg, ext string) (string, error) {
	file := arg + ext
	switch {
	case arg == "" || file != filepath.Base(file) || strings.HasPrefix(file, "."):
		return "", fmt.Errorf("%q is no name of a file of the evidence: write one without a folder", arg)
	case slices.Contains(s.written, file) || slices.Contains([]string{"report.md", "failed.png", "failed.txt"}, file) || strings.HasSuffix(file, ".steps"):
		return "", fmt.Errorf("%s is written already: give this one another name", file)
	}
	s.written = append(s.written, file)
	return file, nil
}

// refusal reports whether err is the toolkit saying that the app did not take the action.
// The toolkit gives these as texts alone, so they are told apart by their words: an item that is disabled,
// no menu where a disabled button opened none, and a text that is there but takes no click.
func refusal(err error) bool {
	for _, words := range []string{"is disabled", "no context menu is shown", "is not the input target"} {
		if strings.Contains(err.Error(), words) {
			return true
		}
	}
	return false
}

// until runs what the app's goroutines hand back until cond holds.
func (s *session) until(cond func() bool) error {
	deadline := time.After(patience)
	// The clock of the window stands still but for Advance, so what a timer of the app shows or hides comes with these.
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for !cond() {
		select {
		case fn := <-s.updates:
			fn()
			s.tt.Frame()
		case <-tick.C:
			s.tt.Advance(50 * time.Millisecond)
		case <-deadline:
			return fmt.Errorf("waited %s for it, and the window never showed it", patience)
		}
	}
	return nil
}

// settle runs what the app's goroutines hand back for a moment longer, as a result is often followed by another.
func (s *session) settle() {
	settled := time.After(300 * time.Millisecond)
	for {
		select {
		case fn := <-s.updates:
			fn()
			s.tt.Frame()
		case <-settled:
			return
		}
	}
}

func (s *session) contains(part string) bool {
	for _, text := range s.tt.Texts() {
		if strings.Contains(text, part) {
			return true
		}
	}
	return false
}

func (s *session) shot(file string) error {
	// The pointer rests where it last clicked, and would light up what is under it.
	s.tt.Move(-10, -10)
	s.tt.Frame()
	f, err := os.Create(filepath.Join(s.out, file))
	if err != nil {
		return err
	}
	if err := png.Encode(f, s.tt.Image()); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (s *session) texts(file string) error {
	return os.WriteFile(filepath.Join(s.out, file), []byte(strings.Join(s.tt.Texts(), "\n")+"\n"), 0o644)
}

var keys = map[string]ui.Key{
	"enter": ui.KeyEnter, "escape": ui.KeyEscape, "backspace": ui.KeyBackspace, "tab": ui.KeyTab, "space": ui.KeySpace, "delete": ui.KeyDelete,
	"home": ui.KeyHome, "end": ui.KeyEnd, "pageup": ui.KeyPageUp, "pagedown": ui.KeyPageDown,
	"left": ui.KeyLeft, "right": ui.KeyRight, "up": ui.KeyUp, "down": ui.KeyDown,
	"[": ui.KeyBracketLeft, "]": ui.KeyBracketRight,
}

// parseKey reads keys written as cmd+shift+f: modifiers, then one key, which is a name of keys, a letter or a digit.
func parseKey(text string) (ui.Modifiers, ui.Key, error) {
	var mods ui.Modifiers
	parts := strings.Split(strings.ToLower(text), "+")
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "cmd":
			mods |= ui.Cmd
		case "shift":
			mods |= ui.Shift
		case "alt":
			mods |= ui.Alt
		case "ctrl":
			mods |= ui.Ctrl
		default:
			return 0, 0, fmt.Errorf("no modifier is named %q: write cmd, shift, alt or ctrl", part)
		}
	}
	name := parts[len(parts)-1]
	if key, ok := keys[name]; ok {
		return mods, key, nil
	}
	if len(name) == 1 {
		switch c := name[0]; {
		case c >= 'a' && c <= 'z':
			return mods, ui.KeyA + ui.Key(c-'a'), nil
		case c >= '0' && c <= '9':
			return mods, ui.Key0 + ui.Key(c-'0'), nil
		}
	}
	return 0, 0, fmt.Errorf("no key is named %q: write a letter, a digit or one of %s", name, strconv.Quote(strings.Join(keyNames(), " ")))
}

func keyNames() []string {
	names := make([]string, 0, len(keys))
	for name := range keys {
		names = append(names, name)
	}
	return names
}
