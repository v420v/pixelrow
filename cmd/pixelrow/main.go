package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/app"
	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/mysql"
	"github.com/v420v/pixelrow/internal/driver/postgres"
	"github.com/v420v/pixelrow/internal/driver/redis"
	"github.com/v420v/pixelrow/internal/driver/sqlite"
	"github.com/v420v/pixelrow/internal/tools"
)

// notifyWait is how long a notification waits to be shown, which on macOS is until the user answers whether the app may notify.
// A minute is long enough to read that question, and past it the work the notification is about is no longer news.
const notifyWait = time.Minute

func main() {
	// ssh starts the app again to ask it for a passphrase, which must not open a window.
	if tools.Askpass() {
		return
	}
	executable, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		// Elsewhere the toolkit gives the app no menu bar, and every key reaches the window.
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(menu())
		}
		var win *mygo.Window
		// Results arrive from other goroutines: RunOnMain reads win on the thread that sets it.
		update := func(fn func()) {
			mygo.RunOnMain(func() {
				fn()
				win.Invalidate()
			})
		}
		path, err := config.Path()
		if err != nil {
			log.Fatal(err)
		}
		data, err := config.DataPath()
		if err != nil {
			log.Fatal(err)
		}
		tabs, err := config.TabsPath()
		if err != nil {
			log.Fatal(err)
		}
		folds, err := config.FoldsPath()
		if err != nil {
			log.Fatal(err)
		}
		queries, err := config.QueriesPath()
		if err != nil {
			log.Fatal(err)
		}
		service, err := config.SecretsService(data)
		if err != nil {
			log.Fatal(err)
		}
		// An interface holding a nil Store would not be nil: without a keychain, Secrets stays nil itself.
		var secrets app.Secrets
		if store := tools.OSStore(service); store != nil {
			secrets = store
		}
		drivers := map[string]driver.Driver{
			"postgres": postgres.Driver{},
			// CockroachDB speaks PostgreSQL's protocol, on a port of its own.
			"cockroach": postgres.Driver{Port: 26257, NullsFirst: true},
			"mysql":     mysql.Driver{},
			"mariadb":   mysql.Driver{},
			// TiDB speaks MySQL's protocol, on a port of its own.
			"tidb":   mysql.Driver{Port: 4000},
			"redis":  redis.Driver{},
			"sqlite": sqlite.Driver{},
		}
		// Without a home folder there is nowhere to look for the connections of other apps, and the app offers no import.
		home, _ := os.UserHomeDir()
		// Left nil where the system shows no notifications, as for an app that does not run from its bundle on macOS.
		var notify func(n app.Notification)
		if mygo.NotificationsSupported() {
			notify = func(n app.Notification) {
				note := mygo.NewNotification(mygo.NotificationOptions{ID: n.ID, Title: n.Title, Body: n.Body})
				// What it returns is dropped: a refusal is the user's to make without a word from the app.
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), notifyWait)
					defer cancel()
					note.ShowContext(ctx)
				}()
			}
		}
		a := app.New(app.Options{
			Drivers:     drivers,
			ConfigPath:  path,
			DataPath:    data,
			TabsPath:    tabs,
			FoldsPath:   folds,
			QueriesPath: queries,
			Secrets:     secrets,
			ImportHome:  home,
			ImportApps:  []string{"/Applications", filepath.Join(home, "Applications")},
			Update:      update,
			OpenFile:    mygo.Shell.OpenPath,
			Askpass:     executable,
			Notify:      notify,
			InFront:     mygo.App.IsActive,
			// The config file is where the language is chosen, so what the toolkit keeps from the last run is replaced at every start.
			SetLanguage: mygo.App.SetLocale,
			SetTheme:    func(theme string) { mygo.Theme.SetSource(mygo.ThemeSource(theme)) },
			SaveFile: func(name string) (string, error) {
				return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, DefaultPath: name})
			},
			ChooseFile: func() (string, error) {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win})
				if err != nil || len(paths) == 0 {
					return "", err
				}
				return paths[0], nil
			},
		})
		mygo.App.OnQuit(a.Close)
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: "PixelRow",
			// The app draws the title bar itself, under the window's buttons, so that it has the color of the space in view.
			TitleBarStyle: mygo.TitleBarHidden,
			// In line with the bar of the tabs, which starts after the window's buttons while the sidebar is hidden: 19 leaves buttons 14 high as much of the bar above them as below.
			TrafficLightPosition: &mygo.Point{X: 19, Y: 19},
			Width:                1280,
			Height:               800,
			Content:              ui.View(a.View),
		})
		mygo.App.OnNotificationClick(func(id string) {
			update(func() { a.Notified(id) })
			if win.IsMinimized() {
				win.Restore()
			}
			win.Show()
			mygo.App.Focus()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
