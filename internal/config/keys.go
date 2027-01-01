package config

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Key is one key of the keyboard and the modifiers held with it, as the [keys] table writes them.
type Key struct {
	Cmd, Shift, Alt, Ctrl bool
	// Name is the key as the table names it: "f", "enter", "[".
	Name string
}

// Action is something the app does on a key.
type Action struct {
	// Name is the key of the [keys] table that sets its keys.
	Name string
	// Keys are the keys it has while the table does not name it, each written as the table writes one.
	Keys []string
}

// namedKeys are the keys with a name of more than one character, but for f1 to f12.
var namedKeys = []string{"enter", "escape", "backspace", "tab", "space", "delete", "home", "end", "pageup", "pagedown", "left", "right", "up", "down"}

const signKeys = "[]-=,./;'\\`"

// KeyNames returns every name ParseKey takes for a key.
func KeyNames() []string {
	var names []string
	for c := 'a'; c <= 'z'; c++ {
		names = append(names, string(c))
	}
	for c := '0'; c <= '9'; c++ {
		names = append(names, string(c))
	}
	for n := 1; n <= 12; n++ {
		names = append(names, "f"+strconv.Itoa(n))
	}
	names = append(names, namedKeys...)
	for _, c := range signKeys {
		names = append(names, string(c))
	}
	return names
}

// ParseKey reads a key written as cmd+shift+f: modifiers, then one key, in either case.
// It takes a key without a modifier too, which CheckKeys refuses for an action.
func ParseKey(text string) (Key, error) {
	var k Key
	parts := strings.Split(strings.ToLower(strings.TrimSpace(text)), "+")
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "cmd":
			k.Cmd = true
		case "shift":
			k.Shift = true
		case "alt":
			k.Alt = true
		case "ctrl":
			k.Ctrl = true
		default:
			return Key{}, fmt.Errorf("no modifier is named %q in the key %q: write cmd, shift, alt or ctrl", part, text)
		}
	}
	k.Name = parts[len(parts)-1]
	if !slices.Contains(KeyNames(), k.Name) {
		return Key{}, fmt.Errorf("no key is named %q in the key %q: write a letter, a digit, f1 to f12, %s or one of %s", k.Name, text, strings.Join(namedKeys, ", "), strings.Join(strings.Split(signKeys, ""), " "))
	}
	return k, nil
}

// String writes k as ParseKey reads it.
func (k Key) String() string {
	var b strings.Builder
	for _, m := range []struct {
		held bool
		name string
	}{{k.Ctrl, "ctrl"}, {k.Cmd, "cmd"}, {k.Shift, "shift"}, {k.Alt, "alt"}} {
		if m.held {
			b.WriteString(m.name + "+")
		}
	}
	return b.String() + k.Name
}

// on returns k as the keyboard of the system gives it: off macOS, cmd is the Ctrl key.
func (k Key) on(mac bool) Key {
	if !mac && k.Cmd {
		k.Cmd, k.Ctrl = false, true
	}
	return k
}

// types reports whether k is a key a text field writes or moves with, which an action would take from it.
func (k Key) types() bool {
	function := len(k.Name) > 1 && k.Name[0] == 'f' && k.Name[1] >= '0' && k.Name[1] <= '9'
	return !k.Cmd && !k.Ctrl && !k.Alt && !function
}

// read is ParseKey for the keys this file writes itself, which it writes so that they can be read.
func read(text string) Key {
	k, _ := ParseKey(text)
	return k
}

// reserved are the keys no action can have, with the reason the error gives.
var reserved = []struct {
	keys []Key
	why  string
}{
	{keys: []Key{read("cmd+c"), read("cmd+x"), read("cmd+v"), read("cmd+a"), read("cmd+z"), read("cmd+shift+z")}, why: "which every text field uses"},
	{keys: []Key{read("cmd+k")}, why: "which starts the two-key commands of the editor"},
}

// menuKeys are the keys of the menu bar of macOS, which never reach the window: those of the roles that menu of cmd/pixelrow gives it.
var menuKeys = []Key{
	read("cmd+q"), read("cmd+h"), read("cmd+alt+h"), read("cmd+m"), read("cmd+shift+w"), read("cmd+0"), read("cmd+="), read("cmd+-"),
	read("ctrl+cmd+f"), read("cmd+alt+i"), read("cmd+shift+alt+v"),
}

// CheckKeys returns the keys of each of actions, by its name: those table gives it, or its own where table does not name it.
// table is the [keys] table as File.Keys has it.
// mac tells whether cmd and ctrl are two keys and the menu bar takes keys, as on macOS.
func CheckKeys(table map[string][]string, actions []Action, mac bool) (map[string][]Key, error) {
	known := make([]string, len(actions))
	for i, act := range actions {
		known[i] = act.Name
	}
	for _, name := range slices.Sorted(maps.Keys(table)) {
		if !slices.Contains(known, name) {
			return nil, fmt.Errorf("unknown action %q: [keys] takes %s", name, strings.Join(known, ", "))
		}
	}

	type owner struct {
		action string
		// own is set for a key the action has because the table does not name it.
		own bool
	}
	out := map[string][]Key{}
	owners := map[Key]owner{}
	for _, act := range actions {
		texts, named := table[act.Name]
		if !named {
			texts = act.Keys
		}
		keys := []Key{}
		for _, text := range texts {
			k, err := ParseKey(text)
			if err != nil {
				return nil, fmt.Errorf("action %q: %w", act.Name, err)
			}
			if k.types() {
				return nil, fmt.Errorf("action %q has the key %q, which types or moves in a text field: add cmd, ctrl or alt to it", act.Name, text)
			}
			at := k.on(mac)
			for _, r := range reserved {
				if slices.ContainsFunc(r.keys, func(held Key) bool { return held.on(mac) == at }) {
					return nil, fmt.Errorf("action %q cannot have the key %q, %s: write another key", act.Name, text, r.why)
				}
			}
			if mac && slices.Contains(menuKeys, at) {
				return nil, fmt.Errorf("action %q cannot have the key %q, which the menu bar of macOS takes: write another key", act.Name, text)
			}
			switch other, taken := owners[at]; {
			case !taken:
			case other.action == act.Name:
				continue
			case other.own:
				return nil, fmt.Errorf("the key %q of %q is the default key of %q: give %q another key too, or [] for none", text, act.Name, other.action, other.action)
			case !named:
				return nil, fmt.Errorf("the key %q of %q is the default key of %q: give %q another key too, or [] for none", text, other.action, act.Name, act.Name)
			default:
				return nil, fmt.Errorf("the key %q is given to both %q and %q: give each a key of its own", text, other.action, act.Name)
			}
			owners[at] = owner{action: act.Name, own: !named}
			keys = append(keys, k)
		}
		out[act.Name] = keys
	}
	return out, nil
}

// keyTable is the [keys] table: a string or an array of strings for each action.
type keyTable map[string][]string

func (t *keyTable) UnmarshalTOML(v any) error {
	table, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("keys must be a table: write [keys], and a line such as run = \"cmd+r\" under it")
	}
	*t = keyTable{}
	for _, name := range slices.Sorted(maps.Keys(table)) {
		wrong := fmt.Errorf("keys.%s must be a key in quotes or an array of them: write it as \"cmd+r\" or [\"cmd+r\", \"f5\"]", name)
		switch value := table[name].(type) {
		case string:
			(*t)[name] = []string{value}
		case []any:
			// Not nil, so that an empty array is told from an action the table does not name.
			keys := []string{}
			for _, item := range value {
				text, ok := item.(string)
				if !ok {
					return wrong
				}
				keys = append(keys, text)
			}
			(*t)[name] = keys
		default:
			return wrong
		}
	}
	return nil
}
