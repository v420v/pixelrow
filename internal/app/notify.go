package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// notifyAfter is how long work runs for before its end is notified of, unless the config file names another time.
// Shorter work ends before the user has gone to another app.
const notifyAfter = 10 * time.Second

// Notification is what the app asks the system to show once long work ends.
type Notification struct {
	// ID is what App.Notified takes when the user clicks the notification.
	// The notifications of one tab share theirs, so that the system keeps the last of them alone.
	// "" is for a notification about no tab, which the system gives an ID of its own.
	ID    string
	Title string
	Body  string
}

// notifier tells the user that work ended which ran long enough for them to have gone to another app.
// Its methods are called on the UI thread, and a nil notifier tells nothing.
type notifier struct {
	// send is nil where the system shows no notifications.
	send func(n Notification)
	// front tells whether the app is the one in front, and nil stands for an app that never is.
	front func() bool
	now   func() time.Time
	// after points to the limit the connections hold, so that Reload changes it.
	after *time.Duration
}

type work struct {
	conn  string
	began time.Time
	// id is the ID of the notification, which is that of the tab of a query, and "" for work that has no tab.
	id string
	// done is what to say of work that ended well, and failed of work that ended with the error whose first line is reason.
	done   func(took time.Duration) string
	failed func(reason string) string
}

func (n *notifier) clock() time.Time {
	if n == nil {
		return time.Time{}
	}
	return n.now()
}

// Work the user canceled is notified of no more than work they watched end.
func (n *notifier) ended(w work, err error) {
	if n == nil || n.send == nil || *n.after <= 0 || errors.Is(err, context.Canceled) {
		return
	}
	took := n.now().Sub(w.began)
	if took < *n.after || n.front != nil && n.front() {
		return
	}
	body := ""
	if err == nil {
		body = w.done(took)
	} else {
		body = w.failed(reason(err))
	}
	n.send(Notification{ID: w.id, Title: w.conn, Body: body})
}

// It starts with when the app started, as the system keeps a notification after the app quit, and a click on one of an earlier run must select no tab of this one.
func (a *App) noteID(id int) string {
	return strconv.FormatInt(a.started.UnixNano(), 36) + "-" + strconv.Itoa(id)
}

// reason is the first line of err, as a program can print many, of which the first says what went wrong.
// Of what a database said it is the message alone: the detail and the hint can hold values of rows, which a notification shows to whoever sees the screen.
func reason(err error) string {
	text := err.Error()
	if de, ok := errors.AsType[*driver.Error](err); ok {
		text = de.Message
	}
	first, _, _ := strings.Cut(text, "\n")
	return first
}

// Notified brings to the front the tab of the query that the notification with this ID was about, in its space.
// It is called on the UI thread when the user clicks a notification, and does nothing for one that is about no tab still open.
func (a *App) Notified(id string) {
	for i, tb := range a.tabs {
		if a.noteID(tb.id) == id {
			a.show(i)
			return
		}
	}
}

func queryDone(took time.Duration) string { return locales.NotifyQueryDone(int(took / time.Second)) }
