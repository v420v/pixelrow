// Command screenshots draws the pictures of the README from the app as it is now.
//
//	docker compose up -d --wait
//	go run ./dev/screenshots
//
// It opens no window: the app's own view is drawn in memory, and clicked and typed into as a user would, against the databases of compose.yaml.
// The pictures change only where the app or the data of dev/db did, but for the time a query took.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/app"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/mysql"
	"github.com/v420v/pixelrow/internal/driver/postgres"
)

// connections are servers of compose.yaml under the names a reader expects to see, with the passwords compose.yaml gives them.
// They are one space of three, with colors of its own, so that the pictures show the sidebar with spaces: those of the other two are never opened.
const connections = `
[connections.local]
space = "Storefront"
kind = "postgres"
host = "127.0.0.1"
port = 55432
user = "postgres"
password = "postgres"
database = "shop"

[connections.staging]
space = "Storefront"
kind = "mysql"
host = "127.0.0.1"
port = 53306
user = "root"
password = "mysql"
database = "blog"
color = "#d9a441"

[connections.production]
space = "Storefront"
kind = "postgres"
host = "127.0.0.1"
port = 55433
user = "postgres"
password = "postgres"
database = "warehouse"
color = "#d64545"
readonly = true

[connections.events]
space = "Analytics"
kind = "postgres"
host = "127.0.0.1"

[connections.notes]
space = "Side Project"
kind = "sqlite"
path = "notes.db"

[spaces.Storefront]
colors = [` + queryColors + `]
`

// The space has other colors in each picture, as each picture has a background of its own.
const (
	queryColors   = `"#4a6fe3", "#c026d3"`
	diagramColors = `"#f97316", "#db2777"`
)

// query is what the query tab holds. Its first statement is the one that runs.
const query = `SELECT c.country,
       o.status,
       count(*) AS orders,
       sum(i.line_total) AS revenue
FROM orders o
JOIN customers c ON c.id = o.customer_id
JOIN order_items i ON i.order_id = o.id
WHERE o.status <> 'cancelled'
GROUP BY c.country, o.status
ORDER BY revenue DESC;

SELECT * FROM customers WHERE is_active;
`

const (
	// The window is as wide as the tree and four tabs need, and as tall as the tree of the shop.
	width, height = 1100, 720
	// barHeight is the title bar of frame.go in the sizes of the window, which the window is taller by.
	barHeight = titleBar * width / pixels
	// pixels is how wide the window is drawn, which is what the sizes of frame.go are measured against.
	pixels = 2600
	// patience is how long a database may take to answer before the run is given up.
	patience = 20 * time.Second
)

func main() {
	out := flag.String("out", "docs", "the folder the pictures are written to")
	iconPath := flag.String("icon", "resources/icon.png", "the icon of the app, which the first picture shows")
	flag.Parse()
	icon, err := readImage(*iconPath)
	if err != nil {
		log.Fatalf("%v. Run this from the root of the repository, or name the icon with -icon.", err)
	}

	dir, err := os.MkdirTemp("", "pixelrow-screenshots")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	// The app reads a config file only with these permissions, which a file of the repository would not keep.
	config := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(config, []byte(connections), 0o600); err != nil {
		log.Fatal(err)
	}

	s := &session{updates: make(chan func(), 256)}
	a := app.New(app.Options{
		Drivers:    map[string]driver.Driver{"postgres": postgres.Driver{}, "mysql": mysql.Driver{}},
		ConfigPath: config,
		Update:     func(fn func()) { s.updates <- fn },
		// Nothing is saved here: it is given so that the panes show the button that exports, as the app's do.
		SaveFile: func(string) (string, error) { return "", nil },
	})
	defer a.Close()
	s.tt = ui.NewTesterWith(a.View, width, height+barHeight, ui.TesterOptions{Dark: true})
	s.tt.SetScale(float32(pixels) / width)
	// The app draws its title bar itself, as in its own window, where the system tells it the room its buttons take: here the frame does.
	s.tt.SetTitleBar(ui.TitleBar{Height: barHeight, Left: (lightX + 2*lightSpacing + 2*lightRadius) * width / pixels, Bottom: (lightY + lightRadius) * width / pixels})

	// A table, a diagram and a table of a read-only connection, one of each kind of database, to fill the tab bar.
	s.click("local")
	s.until("local to connect", s.text("local: Connected"))
	// The first schema opens by itself, and is not the one to show.
	s.click("audit")
	s.click("public")
	s.until("the tables of public", s.text("customers"))
	s.click("customers")
	s.until("the rows of customers", s.ran)

	// The tree of local is closed meanwhile, so that those below it are in the window to click.
	s.click("public")
	// The schema public has more tables than a diagram shows with their columns in a window this size.
	s.click("staging")
	s.until("staging to connect", s.text("staging: Connected"))
	s.must(s.tt.RightClick("blog"))
	s.must(s.tt.ChooseMenuItem("ER Diagram"))
	s.until("the diagram of blog", s.contains("relations"))
	s.click("staging")

	s.click("production")
	s.until("production to connect", s.text("production: Connected"))
	s.click("dim")
	s.click("fact")
	s.until("the tables of fact", s.text("sales"))
	s.click("sales")
	s.until("the rows of sales", s.ran)
	s.click("fact")
	s.click("production")
	s.click("public")

	s.must(s.tt.RightClick("local"))
	s.must(s.tt.ChooseMenuItem("New Query"))
	s.tt.Type(query)
	// The completions of what was typed come once the tables of the connection are read, and would cover the query.
	s.settle()
	s.tt.Key(0, ui.KeyEscape)
	// The caret goes to the first statement, a little way in, where Cmd+Enter runs it alone.
	s.tt.Key(ui.Cmd, ui.KeyUp)
	for range len("SELECT c.") {
		s.tt.Key(0, ui.KeyRight)
	}
	s.tt.Key(ui.Cmd, ui.KeyEnter)
	s.until("the query to run", s.ran)
	// The first picture of the README is the one that introduces the app, so it is the one with the Dock and the app's icon in it.
	s.save(filepath.Join(*out, "query.png"), color.NRGBA{0x6d, 0x5e, 0xfc, 0xff}, color.NRGBA{0x22, 0xc1, 0xc3, 0xff}, icon)

	// The tab of the diagram has the name of its schema, as the tree has: its close button is the one thing only it has.
	closeTab, ok := s.tt.Find("Close staging blog")
	if !ok {
		log.Fatal("the tab of the diagram is gone")
	}
	s.tt.ClickAt(closeTab.X-20, closeTab.Y+closeTab.H/2)
	// The config file is read again with the colors of this picture, which leaves the tabs and what is connected as they are.
	if err := os.WriteFile(config, []byte(strings.Replace(connections, queryColors, diagramColors, 1)), 0o600); err != nil {
		log.Fatal(err)
	}
	s.click("Reload")
	s.settle()
	s.until("the diagram to show", s.contains("relations"))
	s.save(filepath.Join(*out, "diagram.png"), color.NRGBA{0xf9, 0x73, 0x16, 0xff}, color.NRGBA{0xdb, 0x27, 0x77, 0xff}, nil)
}

// session drives the app on one goroutine, which stands for the main thread: what the app hands to Update waits in updates until then.
type session struct {
	tt      *ui.Tester
	updates chan func()
}

func (s *session) must(err error) {
	if err != nil {
		log.Fatalf("%v\nThe window shows: %q", err, s.tt.Texts())
	}
}

func (s *session) click(text string) { s.must(s.tt.Click(text)) }

// until runs what the app's goroutines hand back until cond holds.
func (s *session) until(what string, cond func() bool) {
	deadline := time.After(patience)
	for !cond() {
		select {
		case fn := <-s.updates:
			fn()
			s.tt.Frame()
		case <-deadline:
			log.Fatalf("Waited %s for %s. Are the databases up? Run: docker compose up -d --wait\nThe window shows: %q", patience, what, s.tt.Texts())
		}
	}
	s.settle()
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

func (s *session) text(text string) func() bool {
	return func() bool { return s.tt.HasText(text) }
}

func (s *session) contains(part string) func() bool {
	return func() bool {
		for _, text := range s.tt.Texts() {
			if strings.Contains(text, part) {
				return true
			}
		}
		return false
	}
}

// ran reports whether the pane in front shows how many rows its query gave, which it does once they are there.
func (s *session) ran() bool { return s.contains("rows · ")() }

func readImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}

func (s *session) save(path string, from, to color.NRGBA, icon image.Image) {
	// The pointer rests where it last clicked, and would light up what is under it.
	s.tt.Move(-10, -10)
	s.tt.Frame()
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(f, frame(image.Image(s.tt.Image()), from, to, icon)); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}
