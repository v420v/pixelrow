package app

import (
	"fmt"
	"slices"
	"strconv"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/config"
)

// action is something the app does on a key, which the [keys] table of the config file can give another key.
type action struct {
	// name is its key of the table, and keys are the keys it has while the table does not name it, written as the table writes them.
	name string
	keys []string
	// window does it in the window, and is nil for an action of a tab.
	window func(a *App)
	// pane returns what does it in the tab of p, or nil in a tab that does not have it. It is nil for an action of the window.
	pane func(p *QueryPane) func()
}

// actions is the one list of the keys of the app: the window and the tabs take their keys from it, and the config file is checked against it.
// The documents list the same actions in website/src/content/docs/docs/config-file.md.
// It is filled in init, as what the actions call reads this list again, which the value of a variable may not.
var actions []action

func init() {
	actions = []action{
		{name: "new_query", keys: []string{"cmd+t"}, window: func(a *App) {
			if a.connections.selected != "" {
				a.newQuery(a.connections.selected)
			}
		}},
		{name: "reopen_tab", keys: []string{"cmd+shift+t"}, window: func(a *App) { a.reopen() }},
		{name: "close_tab", keys: []string{"cmd+w"}, window: func(a *App) { a.closeShown() }},
		{name: "next_tab", keys: []string{"cmd+shift+]", "ctrl+tab"}, window: func(a *App) { a.stepTab(1) }},
		{name: "previous_tab", keys: []string{"cmd+shift+[", "ctrl+shift+tab"}, window: func(a *App) { a.stepTab(-1) }},
		{name: "next_space", keys: []string{"cmd+alt+right"}, window: func(a *App) { a.connections.step(1) }},
		{name: "previous_space", keys: []string{"cmd+alt+left"}, window: func(a *App) { a.connections.step(-1) }},
		{name: "search", keys: []string{"cmd+shift+f"}, window: func(a *App) { a.connections.focusSearch() }},
		{name: "reload", keys: []string{"cmd+shift+r"}, window: func(a *App) { a.connections.reloadAsked() }},
		{name: "run", keys: []string{"cmd+enter"}, pane: func(p *QueryPane) func() {
			if p.table != nil {
				return p.enter
			}
			return p.run
		}},
		{name: "run_all", keys: []string{"cmd+shift+enter"}, pane: func(p *QueryPane) func() {
			if p.table != nil {
				return nil
			}
			return p.runAll
		}},
		{name: "commit", keys: []string{"cmd+s"}, pane: func(p *QueryPane) func() { return p.commit }},
		{name: "history", keys: []string{"cmd+shift+y"}, pane: func(p *QueryPane) func() {
			if p.table != nil {
				return nil
			}
			return p.toggleHistory
		}},
	}
}

// shortcut is a key as the toolkit takes it.
type shortcut struct {
	mods ui.Modifiers
	key  ui.Key
}

// keymap is the keys of every action. Its zero value, as a nil one, is the keys the actions have by themselves.
type keymap struct {
	of map[string][]shortcut
	// editor takes the keys of the actions from an editor.
	// A key the window or the tab in front has a shortcut on never reaches the editor, so these matter for an action that tab does not have, as history in the tab of a table: the editor would run its own command on the key.
	// field takes those and the keys of noBars.
	editor, field []editor.Binding
}

// table is the [keys] table of a config file, and nil gives the keys the actions have by themselves.
func newKeymap(table map[string][]string) (keymap, error) {
	known := make([]config.Action, len(actions))
	for i, act := range actions {
		known[i] = config.Action{Name: act.name, Keys: act.keys}
	}
	// Where the toolkit has Cmd as Ctrl, the two are one key, and there is no menu bar to take keys.
	keys, err := config.CheckKeys(table, known, ui.Cmd == ui.Super)
	if err != nil {
		return keymap{}, err
	}
	m := keymap{of: map[string][]shortcut{}}
	for _, act := range actions {
		for _, k := range keys[act.name] {
			s, err := shortcutOf(k)
			if err != nil {
				return keymap{}, err
			}
			m.of[act.name] = append(m.of[act.name], s)
			m.editor = append(m.editor, editor.Binding{Mods: s.mods, Key: s.key, Command: editor.NoCommand})
		}
	}
	m.field = slices.Concat(m.editor, noBars)
	return m, nil
}

// The keys of actions are held to be keys the table takes by a test, so the error is not looked at.
var defaultKeymap = sync.OnceValue(func() *keymap {
	m, _ := newKeymap(nil)
	return &m
})

func (m *keymap) orDefault() *keymap {
	if m == nil || m.of == nil {
		return defaultKeymap()
	}
	return m
}

// first returns the key a menu shows beside an item that does the action named name, and false for an action without a key.
func (m *keymap) first(name string) (shortcut, bool) {
	keys := m.orDefault().of[name]
	if len(keys) == 0 {
		return shortcut{}, false
	}
	return keys[0], true
}

func (m *keymap) has(name string, mods ui.Modifiers, key ui.Key) bool {
	return slices.Contains(m.orDefault().of[name], shortcut{mods: mods, key: key})
}

// namedKeys are the keys the config file names with a word or a sign.
var namedKeys = map[string]ui.Key{
	"enter": ui.KeyEnter, "escape": ui.KeyEscape, "backspace": ui.KeyBackspace, "tab": ui.KeyTab, "space": ui.KeySpace, "delete": ui.KeyDelete,
	"home": ui.KeyHome, "end": ui.KeyEnd, "pageup": ui.KeyPageUp, "pagedown": ui.KeyPageDown,
	"left": ui.KeyLeft, "right": ui.KeyRight, "up": ui.KeyUp, "down": ui.KeyDown,
	"[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, "-": ui.KeyMinus, "=": ui.KeyEqual, ",": ui.KeyComma, ".": ui.KeyPeriod,
	"/": ui.KeySlash, ";": ui.KeySemicolon, "'": ui.KeyQuote, "\\": ui.KeyBackslash, "`": ui.KeyBackquote,
}

func shortcutOf(k config.Key) (shortcut, error) {
	var s shortcut
	for _, m := range []struct {
		held bool
		mod  ui.Modifiers
	}{{k.Cmd, ui.Cmd}, {k.Shift, ui.Shift}, {k.Alt, ui.Alt}, {k.Ctrl, ui.Ctrl}} {
		if m.held {
			s.mods |= m.mod
		}
	}
	name := k.Name
	if key, ok := namedKeys[name]; ok {
		s.key = key
		return s, nil
	}
	if len(name) == 1 && name[0] >= 'a' && name[0] <= 'z' {
		s.key = ui.KeyA + ui.Key(name[0]-'a')
		return s, nil
	}
	if len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
		s.key = ui.Key0 + ui.Key(name[0]-'0')
		return s, nil
	}
	if n, err := strconv.Atoi(name[min(1, len(name)):]); err == nil && name[0] == 'f' && n >= 1 && n <= 12 {
		s.key = ui.KeyF1 + ui.Key(n-1)
		return s, nil
	}
	return shortcut{}, fmt.Errorf("the key %q is not one the app knows: write another key", k)
}

// ParseKey reads a key written as the [keys] table of the config file writes one, as cmd+shift+f, for the tools that press keys.
// It takes a key without a modifier too, as enter.
func ParseKey(text string) (ui.Modifiers, ui.Key, error) {
	k, err := config.ParseKey(text)
	if err != nil {
		return 0, 0, err
	}
	s, err := shortcutOf(k)
	return s.mods, s.key, err
}
