package main

import "github.com/egoist/mygo"

// menu is the menu bar of macOS: the toolkit's own, without the keys the window takes, as a key of the menu bar never reaches the window.
// ⌘W closes a tab, so the window closes on ⇧⌘W, as in other apps with tabs.
// The items that reload a web page, which the window does not show, are left out: the second would keep ⇧⌘R from reloading the config file.
func menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Role: mygo.RoleFileMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleClose, Accelerator: "Shift+Cmd+W"},
		}},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleToggleDevTools},
			mygo.Separator(),
			{Role: mygo.RoleResetZoom},
			{Role: mygo.RoleZoomIn},
			{Role: mygo.RoleZoomOut},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}
