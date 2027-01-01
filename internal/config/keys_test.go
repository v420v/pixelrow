package config

import (
	"reflect"
	"strings"
	"testing"
)

// someActions are actions as the app has them, with one key, with two, and with keys next to each other's.
var someActions = []Action{
	{Name: "close_tab", Keys: []string{"cmd+w"}},
	{Name: "next_tab", Keys: []string{"cmd+shift+]", "ctrl+tab"}},
	{Name: "run", Keys: []string{"cmd+enter"}},
	{Name: "run_all", Keys: []string{"cmd+shift+enter"}},
	{Name: "history", Keys: []string{"cmd+shift+y"}},
}

func TestKeysOfTheConfigFile(t *testing.T) {
	t.Run("as the file writes them", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// want is nil for a file without the table.
			want map[string][]string
			// wantErr is a part of the error, or "" for a file that reads.
			wantErr string
		}{
			{
				name: "has no keys for a file without the table",
				text: "[connections.local]\nhost = \"h\"\n",
			},
			{
				name: "takes a string as the one key of an action",
				text: "[keys]\nrun = \"cmd+r\"\n",
				want: map[string][]string{"run": {"cmd+r"}},
			},
			{
				name: "takes an array as the several keys of an action",
				text: "[keys]\nnext_tab = [\"cmd+shift+]\", \"ctrl+tab\"]\n",
				want: map[string][]string{"next_tab": {"cmd+shift+]", "ctrl+tab"}},
			},
			{
				name: "tells an action with an empty array from one the table does not name",
				text: "[keys]\nhistory = []\n",
				want: map[string][]string{"history": {}},
			},
			{
				name:    "refuses a value that is not a key in quotes, and says how to write one",
				text:    "[keys]\nrun = 5\n",
				wantErr: `keys.run must be a key in quotes or an array of them: write it as "cmd+r" or ["cmd+r", "f5"]`,
			},
			{
				name:    "refuses an array that holds something other than keys in quotes",
				text:    "[keys]\nrun = [\"cmd+r\", 5]\n",
				wantErr: `keys.run must be a key in quotes or an array of them`,
			},
			{
				name:    "refuses keys that is not a table",
				text:    "keys = \"cmd+r\"\n",
				wantErr: `keys must be a table: write [keys], and a line such as run = "cmd+r" under it`,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				file, err := Load(write(t, tt.text))
				if tt.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
						t.Fatalf("got the error %v, want one with %q", err, tt.wantErr)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(file.Keys, tt.want) {
					t.Errorf("got %#v, want %#v", file.Keys, tt.want)
				}
			})
		}
	})

	t.Run("given to the actions", func(t *testing.T) {
		defaults := map[string][]string{
			"close_tab": {"cmd+w"}, "next_tab": {"cmd+shift+]", "ctrl+tab"}, "run": {"cmd+enter"}, "run_all": {"cmd+shift+enter"}, "history": {"cmd+shift+y"},
		}
		// with returns the keys the actions have by themselves, but for those of changed.
		with := func(changed map[string][]string) map[string][]string {
			out := map[string][]string{}
			for name, keys := range defaults {
				out[name] = keys
			}
			for name, keys := range changed {
				out[name] = keys
			}
			return out
		}
		tests := []struct {
			name  string
			table map[string][]string
			// pc checks the table as Windows and Linux do, and macOS otherwise.
			pc   bool
			want map[string][]string
		}{
			{
				name: "leaves every action its own keys without a table",
				want: defaults,
			},
			{
				name:  "gives an action the key the table writes, and leaves the others their own",
				table: map[string][]string{"run": {"cmd+r"}},
				want:  with(map[string][]string{"run": {"cmd+r"}}),
			},
			{
				name:  "replaces the keys an action had, and does not add to them",
				table: map[string][]string{"next_tab": {"cmd+]"}},
				want:  with(map[string][]string{"next_tab": {"cmd+]"}}),
			},
			{
				name:  "gives an action every key of an array",
				table: map[string][]string{"run": {"cmd+r", "f5"}},
				want:  with(map[string][]string{"run": {"cmd+r", "f5"}}),
			},
			{
				name:  "leaves an action with an empty array without a key",
				table: map[string][]string{"history": {}},
				want:  with(map[string][]string{"history": {}}),
			},
			{
				name:  "moves a key from one action to another when the table sets both",
				table: map[string][]string{"run": {"cmd+shift+y"}, "history": {"cmd+enter"}},
				want:  with(map[string][]string{"run": {"cmd+shift+y"}, "history": {"cmd+enter"}}),
			},
			{
				name:  "gives the key of an action that has none left to another",
				table: map[string][]string{"run": {"cmd+shift+y"}, "history": {}},
				want:  with(map[string][]string{"run": {"cmd+shift+y"}, "history": {}}),
			},
			{
				name:  "takes f1 to f12 without a modifier, and with shift alone",
				table: map[string][]string{"run": {"f5", "shift+f5"}},
				want:  with(map[string][]string{"run": {"f5", "shift+f5"}}),
			},
			{
				name:  "takes a key written in upper case, and the modifiers in any order",
				table: map[string][]string{"run": {"Shift+Cmd+R"}},
				want:  with(map[string][]string{"run": {"cmd+shift+r"}}),
			},
			{
				name:  "takes a key written twice for one action as one key",
				table: map[string][]string{"run": {"cmd+r", "cmd+r"}},
				want:  with(map[string][]string{"run": {"cmd+r"}}),
			},
			{
				name:  "takes every key that is a sign",
				table: map[string][]string{"run": {"alt+[", "alt+]", "alt+-", "alt+=", "alt+,", "alt+.", "alt+/", "alt+;", "alt+'", "alt+\\", "alt+`"}},
				want:  with(map[string][]string{"run": {"alt+[", "alt+]", "alt+-", "alt+=", "alt+,", "alt+.", "alt+/", "alt+;", "alt+'", "alt+\\", "alt+`"}}),
			},
			{
				name:  "takes cmd+tab and ctrl+tab as two keys on macOS",
				table: map[string][]string{"run": {"cmd+tab"}},
				want:  with(map[string][]string{"run": {"cmd+tab"}}),
			},
			{
				name:  "takes a key of the menu bar of macOS on Windows and Linux, which have no menu bar",
				table: map[string][]string{"run": {"cmd+m"}},
				pc:    true,
				want:  with(map[string][]string{"run": {"cmd+m"}}),
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				keys, err := CheckKeys(tt.table, someActions, !tt.pc)
				if err != nil {
					t.Fatal(err)
				}
				got := map[string][]string{}
				for name, list := range keys {
					got[name] = []string{}
					for _, k := range list {
						got[name] = append(got[name], k.String())
					}
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("that cannot be given", func(t *testing.T) {
		tests := []struct {
			name  string
			table map[string][]string
			// pc checks the table as Windows and Linux do, and macOS otherwise.
			pc   bool
			want string
		}{
			{
				name:  "refuses an action the table does not have, and lists the ones it has",
				table: map[string][]string{"runn": {"cmd+r"}},
				want:  `unknown action "runn": [keys] takes close_tab, next_tab, run, run_all, history`,
			},
			{
				name:  "refuses a key that cannot be read, and lists the keys that can be written",
				table: map[string][]string{"run": {"cmd+return"}},
				want:  `action "run": no key is named "return" in the key "cmd+return": write a letter, a digit, f1 to f12, enter, escape, backspace, tab, space, delete, home, end, pageup, pagedown, left, right, up, down or one of [ ] - = , . / ; ' \ ` + "`",
			},
			{
				name:  "refuses a modifier that cannot be read, and lists the modifiers",
				table: map[string][]string{"run": {"super+r"}},
				want:  `action "run": no modifier is named "super" in the key "super+r": write cmd, shift, alt or ctrl`,
			},
			{
				name:  "refuses a key of two presses",
				table: map[string][]string{"run": {"cmd+k cmd+s"}},
				want:  `action "run": no modifier is named "k cmd" in the key "cmd+k cmd+s": write cmd, shift, alt or ctrl`,
			},
			{
				name:  "refuses an empty text for a key, which is written as an empty array",
				table: map[string][]string{"run": {""}},
				want:  `action "run": no key is named "" in the key ""`,
			},
			{
				name:  "refuses a key without a modifier, which would type",
				table: map[string][]string{"run": {"r"}},
				want:  `action "run" has the key "r", which types or moves in a text field: add cmd, ctrl or alt to it`,
			},
			{
				name:  "refuses a key with shift alone, which would type",
				table: map[string][]string{"run": {"shift+enter"}},
				want:  `action "run" has the key "shift+enter", which types or moves in a text field: add cmd, ctrl or alt to it`,
			},
			{
				name:  "refuses one key for two actions, and names both",
				table: map[string][]string{"run": {"cmd+r"}, "history": {"cmd+r"}},
				want:  `the key "cmd+r" is given to both "run" and "history": give each a key of its own`,
			},
			{
				name:  "refuses for an action the default key of another that the table does not name",
				table: map[string][]string{"run": {"cmd+shift+y"}},
				want:  `the key "cmd+shift+y" of "run" is the default key of "history": give "history" another key too, or [] for none`,
			},
			{
				name:  "refuses for an action the default key of one listed before it",
				table: map[string][]string{"history": {"cmd+w"}},
				want:  `the key "cmd+w" of "history" is the default key of "close_tab": give "close_tab" another key too, or [] for none`,
			},
			{
				name:  "takes cmd+tab and ctrl+tab as one key on Windows and Linux",
				table: map[string][]string{"run": {"cmd+tab"}},
				pc:    true,
				want:  `the key "cmd+tab" of "run" is the default key of "next_tab"`,
			},
			{
				name:  "refuses the key that copies, which every text field uses",
				table: map[string][]string{"run": {"cmd+c"}},
				want:  `action "run" cannot have the key "cmd+c", which every text field uses: write another key`,
			},
			{
				name:  "refuses the key that redoes, which every text field uses",
				table: map[string][]string{"run": {"cmd+shift+z"}},
				want:  `action "run" cannot have the key "cmd+shift+z", which every text field uses: write another key`,
			},
			{
				name:  "refuses ctrl with the key that pastes on Windows and Linux, where it is the key that pastes",
				table: map[string][]string{"run": {"ctrl+v"}},
				pc:    true,
				want:  `action "run" cannot have the key "ctrl+v", which every text field uses: write another key`,
			},
			{
				name:  "refuses the key that starts the two-key commands of the editor",
				table: map[string][]string{"run": {"cmd+k"}},
				want:  `action "run" cannot have the key "cmd+k", which starts the two-key commands of the editor: write another key`,
			},
			{
				name:  "refuses a key of the menu bar on macOS, which never reaches the window",
				table: map[string][]string{"run": {"cmd+q"}},
				want:  `action "run" cannot have the key "cmd+q", which the menu bar of macOS takes: write another key`,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := CheckKeys(tt.table, someActions, !tt.pc)
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("got the error %v, want one with %q", err, tt.want)
				}
			})
		}
		t.Run("refuses every key of the menu bar on macOS", func(t *testing.T) {
			for _, key := range []string{"cmd+q", "cmd+h", "cmd+alt+h", "cmd+m", "cmd+shift+w", "cmd+0", "cmd+=", "cmd+-", "ctrl+cmd+f", "cmd+alt+i", "cmd+shift+alt+v"} {
				_, err := CheckKeys(map[string][]string{"run": {key}}, someActions, true)
				if err == nil || !strings.Contains(err.Error(), "which the menu bar of macOS takes") {
					t.Errorf("the key %q gave the error %v, want it refused as a key of the menu bar", key, err)
				}
			}
		})
		t.Run("refuses every key that text fields use", func(t *testing.T) {
			for _, key := range []string{"cmd+c", "cmd+x", "cmd+v", "cmd+a", "cmd+z", "cmd+shift+z"} {
				for _, mac := range []bool{true, false} {
					_, err := CheckKeys(map[string][]string{"run": {key}}, someActions, mac)
					if err == nil || !strings.Contains(err.Error(), "which every text field uses") {
						t.Errorf("the key %q gave the error %v on macOS %v, want it refused", key, err, mac)
					}
				}
			}
		})
	})

	t.Run("written back", func(t *testing.T) {
		t.Run("reads every key it names as it writes it", func(t *testing.T) {
			for _, name := range KeyNames() {
				k, err := ParseKey("ctrl+cmd+shift+alt+" + name)
				if err != nil {
					t.Fatal(err)
				}
				if got, want := k.String(), "ctrl+cmd+shift+alt+"+name; got != want {
					t.Errorf("got %q, want %q", got, want)
				}
			}
		})
	})
}
