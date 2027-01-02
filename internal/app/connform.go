package app

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

const (
	// testWait is how long Test waits for the database to answer, its tunnel included.
	testWait = 15 * time.Second
	// storeWait is how long a save or a deletion waits on the keychain, which may ask the user to unlock it.
	storeWait = time.Minute
)

// connEditor adds, edits and deletes the connections made in the app, which connections.toml and the keychain hold.
type connEditor struct {
	connections *connections
	update      func(fn func())
	// jobs shows, at the foot of the sidebar, secrets the keychain kept after what was written.
	jobs *jobs
	// chooseFile asks for a file to open, and returns "" when the user cancels.
	chooseFile func() (string, error)
	// saved is the queries saved by name, which follow a connection renamed and go with one deleted.
	saved *savedQueries

	// editing is set while the form shows, and form holds what it edits.
	editing bool
	form    *connForm
	// deleting is set while the user is asked to confirm deleting doomed, and deleteErr is why the deletion failed, or "".
	deleting  bool
	doomed    string
	deleteErr string
	// busy is set while a save or a deletion writes.
	busy bool
}

// connForm is what the form of a connection holds, as typed.
type connForm struct {
	drivers map[string]driver.Driver
	// dir is where a relative path starts: the folder of connections.toml.
	dir string
	// old is the name of the connection edited, or "" for a new one.
	old string
	// prev is the connection the secrets left untouched come from: the one edited, or the one a new one copies.
	// It is as its file holds it, so with its secrets only where no keychain keeps them.
	prev config.Connection

	name, kind, host, port, user, database, path, space, group string
	colored, readOnly                                          bool
	color                                                      ui.Color
	sshOpen                                                    bool
	sshHost, sshUser, sshPort, sshKey                          string
	// passwordFile is the file to look the password up in, or "" for the one of the kind.
	passwordFile string
	optionsOpen  bool
	options      []option
	// secrets holds the secrets as typed, in the fields secretsOf points at, where "" keeps what is saved.
	secrets config.Connection
	// saved tells by key whether a secret is saved, which an empty field keeps, and cleared whether the user asked to remove it.
	saved, cleared map[string]bool

	err string
	// testing is set while Test connects, tested is what it found, and failed whether that is an error.
	testing bool
	tested  string
	failed  bool
}

type option struct{ key, value string }

func (e *connEditor) add(space string) {
	e.open(&connForm{kind: config.DefaultKind, space: space})
}

func (e *connEditor) edit(name string) {
	s := e.connections
	i := slices.IndexFunc(s.mineList, func(c config.Connection) bool { return c.Name == name })
	if i < 0 {
		return
	}
	f := e.formOf(s.mineList[i])
	f.old = name
	e.open(f)
}

// duplicate opens the form of a new connection that copies name, secrets included, under a name not taken.
// A connection of config.toml can be copied too: the copy is the app's.
func (e *connEditor) duplicate(name string) {
	s := e.connections
	prev, ok := s.conf(name)
	if i := slices.IndexFunc(s.mineList, func(c config.Connection) bool { return c.Name == name }); i >= 0 {
		prev, ok = s.mineList[i], true
	}
	if !ok {
		return
	}
	f := e.formOf(prev)
	for n := 2; e.taken(f.name); n++ {
		f.name = fmt.Sprintf("%s (%d)", name, n)
	}
	e.open(f)
}

// formOf is the form filled with what prev holds, whose secrets an empty field keeps.
func (e *connEditor) formOf(prev config.Connection) *connForm {
	s := e.connections
	f := &connForm{
		prev: prev, name: prev.Name, kind: prev.Kind,
		host: prev.Host, port: portText(prev.Port), user: prev.User, database: prev.Database, path: prev.Path, space: prev.Space, group: prev.Group,
		readOnly: prev.ReadOnly, sshOpen: prev.SSH.Host != "",
		sshHost: prev.SSH.Host, sshUser: prev.SSH.User, sshPort: portText(prev.SSH.Port), sshKey: prev.SSH.Key,
		passwordFile: prev.PasswordFile,
		optionsOpen:  len(prev.Options) > 0, saved: map[string]bool{},
	}
	if prev.Color != "" {
		f.colored, f.color = true, ui.Hex(prev.Color)
	}
	for _, key := range slices.Sorted(maps.Keys(prev.Options)) {
		f.options = append(f.options, option{key, prev.Options[key]})
	}
	// The keychain is not asked what it holds before the user connects, so every secret of a connection it keeps is taken to be in it.
	for key, value := range secretsOf(&prev) {
		f.saved[key] = s.secrets != nil && s.mine[prev.Name] || *value != ""
	}
	return f
}

func (e *connEditor) open(f *connForm) {
	f.drivers, f.dir, f.cleared = e.connections.drivers, filepath.Dir(e.connections.dataPath), map[string]bool{}
	// The picker keeps how see-through a color is, so one picked from the zero value, which is wholly so, would not show.
	if !f.colored {
		f.color = lightTheme.Accent
	}
	e.form, e.editing = f, true
}

func (e *connEditor) remove(name string) {
	if !e.connections.mine[name] {
		return
	}
	e.doomed, e.deleteErr, e.deleting = name, "", true
}

// portText is a port as the form shows it, where "" is the default of the kind.
func portText(port int) string {
	if port == 0 {
		return ""
	}
	return strconv.Itoa(port)
}

func parsePort(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("port %q is not a number: write one from 1 to 65535, or leave it empty for the default", text)
	}
	return port, nil
}

// file reports whether the kind chosen is a database that is a file: no port is its default.
func (f *connForm) file() bool {
	drv := f.drivers[f.kind]
	return drv != nil && drv.DefaultPort() == 0
}

func (f *connForm) passwordFiles() bool {
	_, ok := f.drivers[f.kind].(driver.PasswordFiler)
	return ok
}

// connection is the connection the form describes, without its secrets, checked as connections.toml is.
func (f *connForm) connection() (config.Connection, error) {
	conf := config.Connection{Name: strings.TrimSpace(f.name), Kind: f.kind, Space: f.space, Group: f.group, ReadOnly: f.readOnly}
	if f.colored {
		color := f.color.SRGB()
		conf.Color = fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
	}
	for _, o := range f.options {
		if key := strings.TrimSpace(o.key); key != "" {
			if conf.Options == nil {
				conf.Options = config.Options{}
			}
			conf.Options[key] = o.value
		}
	}
	if f.file() {
		conf.Path = strings.TrimSpace(f.path)
		return config.Check(conf, f.dir)
	}
	var err error
	conf.Host, conf.User, conf.Database = strings.TrimSpace(f.host), strings.TrimSpace(f.user), strings.TrimSpace(f.database)
	if f.passwordFiles() {
		conf.PasswordFile = strings.TrimSpace(f.passwordFile)
	}
	if conf.Port, err = parsePort(f.port); err != nil {
		return config.Connection{}, err
	}
	if host := strings.TrimSpace(f.sshHost); host != "" {
		conf.SSH = config.SSH{Host: host, User: strings.TrimSpace(f.sshUser), Key: strings.TrimSpace(f.sshKey)}
		if conf.SSH.Port, err = parsePort(f.sshPort); err != nil {
			return config.Connection{}, err
		}
	}
	return config.Check(conf, f.dir)
}

// secretsFor returns conf with the secrets of the form: those typed, none where cleared, and those of from for the rest.
// A secret of a field conf does not use is dropped, so that the kind chosen last alone is saved.
func secretsFor(conf, from, typed config.Connection, cleared map[string]bool) config.Connection {
	to, typedOf := secretsOf(&conf), secretsOf(&typed)
	for key, field := range secretsOf(&from) {
		switch {
		case *typedOf[key] != "":
			*to[key] = *typedOf[key]
		case !cleared[key]:
			*to[key] = *field
		}
	}
	if conf.Path != "" {
		conf.Password = ""
	}
	if conf.SSH.Host == "" {
		conf.SSH.Passphrase, conf.SSH.Password = "", ""
	}
	return conf
}

// A name of connections.toml is taken even when config.toml failed and it does not show.
func (e *connEditor) taken(name string) bool {
	s := e.connections
	_, shown := s.confs[name]
	return shown || slices.ContainsFunc(s.mineList, func(c config.Connection) bool { return c.Name == name })
}

// save writes the connection of the form off the UI thread: its secrets to the keychain, then connections.toml.
// It never connects.
func (e *connEditor) save() {
	f, s := e.form, e.connections
	conf, err := f.connection()
	f.err = ""
	switch {
	case s.mineErr != nil:
		f.err = locales.ConnFormFileBroken(s.dataPath, s.mineErr.Error())
	case strings.TrimSpace(f.name) == "":
		f.err = locales.ConnFormNeedsName()
	case conf.Name != f.old && e.taken(conf.Name):
		f.err = locales.ConnFormNameTaken(conf.Name)
	case err != nil:
		f.err = err.Error()
	}
	if f.err != "" {
		return
	}
	list := slices.Clone(s.mineList)
	at := slices.IndexFunc(list, func(c config.Connection) bool { return f.old != "" && c.Name == f.old })
	if at < 0 {
		at, list = len(list), append(list, conf)
	}
	store, path, old, prev, typed, cleared := s.secrets, s.dataPath, f.old, f.prev, f.secrets, maps.Clone(f.cleared)
	changed := len(cleared) > 0
	for _, value := range secretsOf(&typed) {
		changed = changed || *value != ""
	}
	e.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), storeWait)
		defer cancel()
		var left error
		err := func() error {
			from, err := s.reveal(ctx, prev)
			if err != nil {
				return err
			}
			list[at] = secretsFor(conf, from, typed, cleared)
			if store != nil {
				// Set with "" removes what the keychain held for the key.
				for key, value := range secretsOf(&list[at]) {
					if err := store.Set(ctx, conf.Name, key, *value); err != nil {
						return err
					}
				}
				list[at] = conf
			}
			if err := config.SaveConnections(path, list); err != nil {
				return err
			}
			if store != nil && old != "" && old != conf.Name {
				left = store.Delete(ctx, old)
			}
			return nil
		}()
		e.written(err, old, left, func(err error) {
			if err != nil {
				f.err = err.Error()
				return
			}
			if e.form == f {
				e.editing = false
			}
			if old != "" && old != conf.Name {
				e.moved(conf.Name, e.saved.carry(old, conf.Name))
			}
			// A secret that was typed or removed leaves the conf as it was, which apply would keep connected.
			for _, n := range s.nodes {
				if changed && old != "" && n.conf.Name == old {
					s.disconnect(n)
				}
			}
		})
	}()
}

func (e *connEditor) confirmDelete() {
	s := e.connections
	if s.mineErr != nil {
		e.deleteErr = locales.ConnFormFileBroken(s.dataPath, s.mineErr.Error())
		return
	}
	name, store, path := e.doomed, s.secrets, s.dataPath
	list := slices.DeleteFunc(slices.Clone(s.mineList), func(c config.Connection) bool { return c.Name == name })
	e.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), storeWait)
		defer cancel()
		var left error
		err := config.SaveConnections(path, list)
		if err == nil && store != nil {
			left = store.Delete(ctx, name)
		}
		e.written(err, name, left, func(err error) {
			if err != nil {
				e.deleteErr = err.Error()
				return
			}
			e.deleting = false
			e.moved(name, e.saved.drop(name))
		})
	}()
}

// moved tells, at the foot of the sidebar, why the saved queries of the connection name did not follow what was done to it, if err says so.
func (e *connEditor) moved(name string, err error) {
	if err != nil {
		e.jobs.last = &jobOutcome{text: locales.SavedNotWritten(name, err.Error()), detail: err.Error(), failed: true}
	}
}

// written reads the files again after a save or a deletion that ended with err, off the UI thread.
// On the UI thread, done runs with err, and then what was read shows: apply disconnects what changed or went.
// left is why the keychain kept the secrets of name once connections.toml was written, which is told but fails nothing.
func (e *connEditor) written(err error, name string, left error, done func(err error)) {
	var (
		file          config.File
		mine          []config.Connection
		mineErr, rErr error
	)
	if err == nil {
		file, mine, mineErr, rErr = e.connections.read()
	}
	e.update(func() {
		e.busy = false
		done(err)
		if err == nil {
			e.connections.apply(file, mine, mineErr, rErr)
		}
		// A dump running at the time takes the footer, and its outcome replaces this one.
		if left != nil {
			e.jobs.last = &jobOutcome{text: locales.ConnSecretsLeft(name, left.Error()), detail: left.Error(), failed: true}
		}
	})
}

// test connects with what the form holds, off the UI thread, and closes all it opened.
// An empty secret field is filled from what is saved, unless the user removed it.
func (e *connEditor) test() {
	f, s := e.form, e.connections
	conf, err := f.connection()
	if err != nil {
		f.tested, f.failed = locales.ConnFormTestFailed(err.Error()), true
		return
	}
	prev, typed, cleared := f.prev, f.secrets, maps.Clone(f.cleared)
	f.testing, f.tested, f.failed = true, locales.ConnFormTesting(), false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), testWait)
		defer cancel()
		err := func() error {
			from, err := s.reveal(ctx, prev)
			if err != nil {
				return err
			}
			conf, file, err := s.filePassword(secretsFor(conf, from, typed, cleared), conf.Database)
			if err != nil {
				return err
			}
			drv := s.drivers[conf.Kind]
			if drv == nil {
				return fmt.Errorf("unknown kind %q of connection %q", conf.Kind, conf.Name)
			}
			host, port := conf.Host, conf.Port
			if conf.SSH.Host != "" {
				tunnel, err := s.openTunnel(ctx, conf)
				if err != nil {
					return err
				}
				defer tunnel.Close()
				host, port = "127.0.0.1", tunnel.Port
			}
			session, err := drv.Open(ctx, driverConfig(conf, host, port))
			if err != nil {
				return fromFile(err, file)
			}
			defer session.Close()
			return session.Ping(ctx)
		}()
		e.update(func() {
			f.testing, f.tested, f.failed = false, locales.ConnFormTestOK(), err != nil
			if err != nil {
				f.tested = locales.ConnFormTestFailed(errorText(err))
			}
		})
	}()
}

func (e *connEditor) dialog(c *ui.Context) {
	e.deleteDialog(c)
	f := e.form
	if f == nil {
		return
	}
	t := c.Theme()
	dialog(c, &e.editing, 480, func() {
		title := locales.ConnFormNewTitle()
		if f.old != "" {
			title = locales.ConnFormEditTitle(f.old)
		}
		ui.Text(c, title).FontSize(16).Bold()
		// The fields give way to a low window, so that the buttons under them stay in it.
		ui.Scroll(c).FillWidth().MaxHeight(480).Shrink(1).MinHeight(0).Children(func() {
			// The room at the end is the scrollbar's, which a field without a border would run under.
			ui.Column(c).Gap(t.Space(2)).PaddingEnd(t.Space(3)).Children(func() { e.fields(c) })
		})
		if f.err != "" {
			ui.Text(c, f.err).TextColor(t.Danger).Selectable()
		}
		if f.tested != "" {
			color := t.Success
			switch {
			case f.testing:
				color = t.TextMuted
			case f.failed:
				color = t.Danger
			}
			ui.Text(c, f.tested).TextColor(color).Selectable()
		}
		ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
			button(c, locales.ConnFormTest()).Disabled(f.testing).OnClick(e.test)
			ui.Spacer(c)
			button(c, locales.CommonCancel()).OnClick(func() { e.editing = false })
			primaryButton(c, locales.ConnFormSave()).Disabled(e.busy).OnClick(e.save)
		})
	})
}

func (e *connEditor) fields(c *ui.Context) {
	f := e.form
	t := c.Theme()
	labeled(c, locales.ConnFormName(), func() ui.Element { return input(c, &f.name) })
	labeled(c, locales.ConnFormKind(), func() ui.Element {
		return choice(c, &f.kind, slices.Sorted(maps.Keys(f.drivers)), logo)
	})
	if f.file() {
		labeled(c, locales.ConnFormPath(), func() ui.Element { return e.fileInput(c, &f.path) })
	} else {
		placeholder := ""
		if drv := f.drivers[f.kind]; drv != nil {
			placeholder = portText(drv.DefaultPort())
		}
		e.hostPort(c, &f.host, &f.port, placeholder)
		labeled(c, locales.ConnFormUser(), func() ui.Element { return input(c, &f.user) })
		f.secretField(c, locales.ConnFormPassword(), "password", &f.secrets.Password)
		if f.passwordFiles() {
			labeled(c, locales.ConnFormPasswordFile(), func() ui.Element {
				return e.fileInput(c, &f.passwordFile).Placeholder(locales.ConnFormPasswordFileDefault())
			})
		}
		labeled(c, locales.ConnFormDatabase(), func() ui.Element { return input(c, &f.database) })
	}
	spaces := []string{}
	for _, sp := range e.connections.spaces {
		if sp.name != "" {
			spaces = append(spaces, sp.name)
		}
	}
	ui.Row(c).Gap(t.Space(2)).Children(func() {
		labeled(c, locales.ConnFormSpace(), func() ui.Element {
			return field(c, ui.Autocomplete(c, &f.space, spaces))
		}).Grow(1).Basis(0)
		// A group is of its space, so those of the space the form names are the ones to suggest.
		groups := e.connections.groupsIn(strings.TrimSpace(f.space))
		labeled(c, locales.ConnFormGroup(), func() ui.Element {
			return field(c, ui.Autocomplete(c, &f.group, groups))
		}).Grow(1).Basis(0)
	})
	ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
		// Unchecked, the connection has no color, which the picker alone could not say.
		check(c, &f.colored, locales.ConnFormColor())
		if f.colored {
			pressable(c, ui.ColorWell(c, &f.color).Label(locales.ConnFormColor()))
		}
	})
	check(c, &f.readOnly, locales.ConnFormReadOnly())
	if !f.file() {
		section(c, locales.ConnFormSSH(), &f.sshOpen, func() {
			ui.Column(c).Gap(t.Space(2)).Children(func() {
				e.hostPort(c, &f.sshHost, &f.sshPort, "22")
				labeled(c, locales.ConnFormUser(), func() ui.Element { return input(c, &f.sshUser) })
				labeled(c, locales.ConnFormSSHKey(), func() ui.Element { return e.fileInput(c, &f.sshKey) })
				f.secretField(c, locales.ConnFormSSHPassphrase(), "ssh-passphrase", &f.secrets.SSH.Passphrase)
				f.secretField(c, locales.ConnFormPassword(), "ssh-password", &f.secrets.SSH.Password)
			})
		})
	}
	section(c, locales.ConnFormOptions(), &f.optionsOpen, func() {
		ui.Column(c).Gap(t.Space(1)).Children(func() {
			for i := range f.options {
				c.Key(i)
				ui.Row(c).Gap(t.Space(1)).AlignItems(ui.Center).Children(func() {
					input(c, &f.options[i].key).Label(locales.ConnFormOptionKey()).Placeholder(locales.ConnFormOptionKey()).Grow(1)
					input(c, &f.options[i].value).Label(locales.ConnFormOptionValue()).Placeholder(locales.ConnFormOptionValue()).Grow(1)
					iconButton(c, iconMinus, locales.ConnFormRemoveOption()).OnClick(func() { f.options = slices.Delete(f.options, i, i+1) })
				})
			}
			iconButton(c, iconPlus, locales.ConnFormAddOption()).OnClick(func() { f.options = append(f.options, option{}) })
		})
	})
}

// The port shows placeholder, its default, while it is empty.
func (e *connEditor) hostPort(c *ui.Context, host, port *string, placeholder string) {
	ui.Row(c).Gap(c.Theme().Space(2)).Children(func() {
		labeled(c, locales.ConnFormHost(), func() ui.Element { return input(c, host) }).Grow(1)
		labeled(c, locales.ConnFormPort(), func() ui.Element { return input(c, port).Placeholder(placeholder) }).Width(96)
	})
}

func (e *connEditor) fileInput(c *ui.Context, path *string) (in ui.Element) {
	ui.Row(c).Gap(c.Theme().Space(1)).AlignItems(ui.Center).Children(func() {
		in = input(c, path).Grow(1)
		iconButton(c, iconFolder, locales.ConnFormChooseFile()).OnClick(func() {
			chosen, err := e.chooseFile()
			if err != nil {
				e.form.err = err.Error()
				return
			}
			if chosen != "" {
				*path = chosen
			}
		})
	})
	return in
}

// secretField builds the field of the secret of key, typed into value: what is saved never shows in it.
func (f *connForm) secretField(c *ui.Context, label, key string, value *string) {
	labeled(c, label, func() (in ui.Element) {
		ui.Row(c).Gap(c.Theme().Space(1)).AlignItems(ui.Center).Children(func() {
			in = input(c, value).Password().Grow(1)
			if !f.saved[key] {
				return
			}
			in.Placeholder(locales.ConnFormKeepSecret())
			if f.cleared[key] {
				in.Placeholder(locales.ConnFormSecretRemoved())
			}
			toggleButton(c, iconTrash, locales.ConnFormClearSecret(), f.cleared[key]).OnClick(func() {
				if f.cleared[key] {
					// Deleted rather than set to false: save takes any key of cleared as a change.
					delete(f.cleared, key)
					return
				}
				f.cleared[key], *value = true, ""
			})
		})
		return in
	})
}

func (e *connEditor) deleteDialog(c *ui.Context) {
	if e.doomed == "" {
		return
	}
	t := c.Theme()
	dialog(c, &e.deleting, 400, func() {
		ui.Text(c, locales.ConnDeleteTitle(e.doomed)).FontSize(16).Bold()
		// Without a keychain the password is in connections.toml, and goes with the connection.
		if e.connections.secrets != nil {
			ui.Text(c, locales.ConnDeleteBody()).TextColor(t.TextMuted)
		}
		if n := len(e.saved.byConn[e.doomed]); n > 0 {
			ui.Text(c, locales.ConnDeleteQueries(n)).TextColor(t.TextMuted)
		}
		if e.deleteErr != "" {
			ui.Text(c, e.deleteErr).TextColor(t.Danger).Selectable()
		}
		ui.Row(c).Gap(t.Space(2)).Justify(ui.End).Children(func() {
			button(c, locales.CommonCancel()).OnClick(func() { e.deleting = false })
			primaryButton(c, locales.ConnDeleteConfirm()).Disabled(e.busy).OnClick(e.confirmDelete)
		})
	})
}
