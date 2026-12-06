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
	"github.com/v420v/pixelrow/internal/driver/redis"
)

// connections are servers of compose.yaml under the names a reader expects to see, with the passwords compose.yaml gives them.
// They are two spaces of three, each with colors of its own, so that the pictures show the sidebar with spaces: those of the third are never opened.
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

[connections.helpdesk]
space = "Support"
kind = "mariadb"
host = "127.0.0.1"
port = 53307
user = "root"
password = "mariadb"
database = "helpdesk"

[connections.cache]
space = "Support"
kind = "redis"
host = "127.0.0.1"
port = 56379
password = "redis"
database = "0"

[connections.notes]
space = "Side Project"
kind = "sqlite"
path = "notes.db"

[spaces.Storefront]
colors = ["#4a6fe3", "#c026d3"]

[spaces.Support]
colors = ["#0d9488", "#65a30d"]
`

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
		Drivers:    map[string]driver.Driver{"postgres": postgres.Driver{}, "mysql": mysql.Driver{}, "mariadb": mysql.Driver{}, "redis": redis.Driver{}},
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

	// The other space gets tabs of its own, for the picture that goes from one space to the other.
	s.space("Support")
	s.click("helpdesk")
	s.until("helpdesk to connect", s.text("helpdesk: Connected"))
	s.until("the tables of helpdesk", s.text("tickets"))
	s.click("tickets")
	s.until("the rows of tickets", s.ran)
	s.click("helpdesk")
	s.click("cache")
	s.until("cache to connect", s.text("cache: Connected"))
	// The users are the keys that do not expire, so the picture does not count their seconds down from one run to the next.
	s.until("the keys of cache", s.text("user:*"))
	s.click("user:*")
	s.until("the keys of the users", s.ran)
	// The server gives its keys in an order of its own, which another start of it changes.
	s.click("key")
	s.settle()

	s.space("Storefront")
	from, to := color.NRGBA{0x4a, 0x6f, 0xe3, 0xff}, color.NRGBA{0x0d, 0x94, 0x88, 0xff}
	s.tt.Move(-10, -10)
	s.tt.Frame()
	stills := []still{{img: s.still(from, to), stay: spaceStay}}
	for _, name := range []string{"Support", "Storefront"} {
		s.click(name)
		s.tt.Move(-10, -10)
		for range slideSteps {
			s.tt.Advance(slideStep)
			stills = append(stills, still{img: s.still(from, to), stay: slideStay})
		}
		// The last still of a slide is the space at rest, which the pager takes a little longer to come to.
		s.tt.Advance(time.Second)
		stills[len(stills)-1] = still{img: s.still(from, to), stay: spaceStay}
	}
	// The last still is the first again, which the first shows for as long already.
	stills = stills[:len(stills)-1]
	path := filepath.Join(*out, "spaces.png")
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := writeAPNG(f, stills); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}

const (
	// spaceStay is how long the picture of the spaces rests on a space before it slides to the other: long enough to read the tabs.
	spaceStay = 2200 * time.Millisecond
	// slideStep is the time of the app between two stills of a slide.
	// It is two of the frames the app draws, as a still can only be of one of them.
	slideStep = time.Second / 30
	// slideSteps of slideStep are a little longer than the slide of the app takes.
	slideSteps = 8
	// slideStay is how long a still of a slide stays: the slide plays at half its speed, to be seen.
	slideStay = 2 * slideStep
)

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

// space goes to the space of that name by its dot, and waits for the sidebar to get there.
func (s *session) space(name string) {
	s.click(name)
	s.tt.Advance(time.Second)
	s.settle()
}

// still returns the window as it is now, framed, at half the size of the other pictures: a picture that moves holds many.
func (s *session) still(from, to color.NRGBA) image.Image {
	return halve(frame(s.tt.Image(), from, to, nil))
}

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
	if err := encoder.Encode(f, frame(s.tt.Image(), from, to, icon)); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}
