// Command screenshots draws the pictures of the README and of the website from the app as it is now.
//
//	docker compose up -d --wait
//	go run ./dev/screenshots
//
// It opens no window: the app's own view is drawn in memory, and clicked and typed into as a user would, against the databases of compose.yaml.
// The pictures change only where the app or the data of dev/db did, but for the time a query took.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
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
	"github.com/v420v/pixelrow/locales"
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

[spaces.Support]
colors = ["#4f8ff7", "#5cc8d6"]
`

// storefront colors the first space in every picture but those of spaceColors.
const storefront = `colors = ["#8b6cf7", "#d16ba5"]`

// spaceColors are what the space Storefront is given in turn, for the pictures of the documents.
// SpaceColors.astro of the website writes the same lines beside the pictures.
var spaceColors = []string{
	`color = "#2f9461"`,
	`color = "#e0663c"`,
	`colors = ["#4a6fe3", "#c026d3", "#f97316"]`,
}

func configFile(colors string) []byte {
	return []byte(connections + "\n[spaces.Storefront]\n" + colors + "\n")
}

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
	site := flag.String("site", "website/public/shots", "the folder the pictures of the website are written to")
	filmDir := flag.String("film", "website/public/film", "the folder the film of the website is written to")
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
	if err := os.WriteFile(config, configFile(storefront), 0o600); err != nil {
		log.Fatal(err)
	}

	s := open(config)
	defer s.close()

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
	s.shot(filepath.Join(*site, "diagram.png"))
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

	// The website opens with the same window, without the frame.
	s.shot(filepath.Join(*site, "query.png"))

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
	from, to := color.NRGBA{0x8b, 0x6c, 0xf7, 0xff}, color.NRGBA{0x4f, 0x8f, 0xf7, 0xff}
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

	// The website shows the slide to the other space alone, and plays it backward for the way home.
	// It starts from the rows of a table, as its first picture is the query already.
	s.click("customers")
	s.until("the rows of customers", s.ran)
	s.shot(filepath.Join(*site, "table.png"))
	first := s.picture()
	s.click("Support")
	var frames []*image.RGBA
	for range siteSlideFrames {
		s.tt.Advance(time.Second / 60)
		frames = append(frames, s.picture())
	}
	s.tt.Advance(time.Second)
	s.shot(filepath.Join(*site, "support.png"))
	writeSlide(*site, first, frames, s.picture())

	// The file is changed and read again as a user would, so that the pictures differ in the colors alone.
	s.space("Storefront")
	for i, colors := range spaceColors {
		s.must(os.WriteFile(config, configFile(colors), 0o600))
		// The corner of the window is the first color of the space.
		// A click that reached another button of that name would leave it as it was, and no picture is written of that.
		before := s.tt.Image().At(10, 10)
		s.click(locales.SidebarReload())
		s.until("the space to take its colors", func() bool { return s.tt.Image().At(10, 10) != before })
		s.shot(filepath.Join(*site, fmt.Sprintf("colors-%d.png", i+1)))
	}
	// The film starts from the same file as the pictures did.
	s.must(os.WriteFile(config, configFile(storefront), 0o600))

	shootFilm(config, *filmDir)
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
	// siteSlideFrames frames of the app are a little longer than its slide takes: the website shows every one of them.
	siteSlideFrames = 18
)

// session drives the app on one goroutine, which stands for the main thread: what the app hands to Update waits in updates until then.
type session struct {
	app     *app.App
	tt      *ui.Tester
	updates chan func()
}

// The app that open starts has a window of its own, drawn in memory, so that a film does not disturb the tabs of the pictures.
func open(config string) *session {
	s := &session{updates: make(chan func(), 256)}
	s.app = app.New(app.Options{
		Drivers:    map[string]driver.Driver{"postgres": postgres.Driver{}, "mysql": mysql.Driver{}, "mariadb": mysql.Driver{}, "redis": redis.Driver{}},
		ConfigPath: config,
		// A file that is never written, given so that the sidebar shows + as the app's does.
		DataPath: filepath.Join(filepath.Dir(config), "connections.toml"),
		Update:   func(fn func()) { s.updates <- fn },
		// Nothing is saved here: it is given so that the panes show the button that exports, as the app's do.
		SaveFile: func(string) (string, error) { return "", nil },
	})
	s.tt = ui.NewTesterWith(s.app.View, width, height+barHeight, ui.TesterOptions{})
	s.tt.SetScale(float32(pixels) / width)
	// The app draws its title bar itself, as in its own window, where the system tells it the room its buttons take: here the frame does.
	s.tt.SetTitleBar(ui.TitleBar{Height: barHeight, Left: (lightX + 2*lightSpacing + 2*lightRadius) * width / pixels, Bottom: (lightY + lightRadius) * width / pixels})
	return s
}

func (s *session) close() { s.app.Close() }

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

// drain runs what the app's goroutines have handed back so far, without waiting for more.
func (s *session) drain() {
	for {
		select {
		case fn := <-s.updates:
			fn()
			s.tt.Frame()
		default:
			return
		}
	}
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

// shot writes the window as it is now without a frame, which the website draws around it.
func (s *session) shot(path string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	write(path, s.picture())
}

// The tester draws every frame into the same picture, so picture returns one of its own.
func (s *session) picture() *image.RGBA {
	// The pointer rests where it last clicked, and would light up what is under it.
	s.tt.Move(-10, -10)
	s.tt.Frame()
	img := s.tt.Image()
	own := image.NewRGBA(img.Bounds())
	draw.Draw(own, own.Bounds(), img, img.Bounds().Min, draw.Src)
	return own
}

// writeSlide writes the frames of the slide from the space whose picture is first to the one whose picture is rest.
// A frame is written as the parts of the window around what it shares with one of the two pictures, which is the pane of the tab.
// The page lays the parts on that picture, so it can show the frames in either order: slide.json tells it which picture and where the parts go.
func writeSlide(dir string, first *image.RGBA, frames []*image.RGBA, rest *image.RGBA) {
	old, err := filepath.Glob(filepath.Join(dir, "slide-*.png"))
	if err != nil {
		log.Fatal(err)
	}
	for _, path := range old {
		if err := os.Remove(path); err != nil {
			log.Fatal(err)
		}
	}
	// The first frames are the space the slide leaves, drawn before the click took, and the last the other space at rest already.
	for len(frames) > 0 && changed(first, frames[0]).Empty() {
		frames = frames[1:]
	}
	for len(frames) > 0 && changed(rest, frames[len(frames)-1]).Empty() {
		frames = frames[:len(frames)-1]
	}

	type place struct {
		X      int `json:"x"`
		Y      int `json:"y"`
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	type slideFrame struct {
		// On is the picture the parts lie on: "first" or "rest".
		On    string  `json:"on"`
		Parts []place `json:"parts"`
	}
	var slide []slideFrame
	bounds := rest.Bounds()
	for i, img := range frames {
		// The pane shows the tab of the space the slide leaves at first, and that of the other space later.
		on, under := "rest", rest
		if far(img, first, bounds) < far(img, rest, bounds) {
			on, under = "first", first
		}
		pane := shared(img, under)
		frame := slideFrame{On: on}
		for _, part := range []image.Rectangle{
			image.Rect(bounds.Min.X, bounds.Min.Y, pane.Min.X, bounds.Max.Y),
			image.Rect(pane.Min.X, bounds.Min.Y, bounds.Max.X, pane.Min.Y),
			image.Rect(pane.Min.X, pane.Max.Y, bounds.Max.X, bounds.Max.Y),
			image.Rect(pane.Max.X, pane.Min.Y, bounds.Max.X, pane.Max.Y),
		} {
			if part.Empty() {
				continue
			}
			frame.Parts = append(frame.Parts, place{X: part.Min.X - bounds.Min.X, Y: part.Min.Y - bounds.Min.Y, Width: part.Dx(), Height: part.Dy()})
			write(filepath.Join(dir, fmt.Sprintf("slide-%02d-%d.png", i+1, len(frame.Parts))), img.SubImage(part))
		}
		slide = append(slide, frame)
	}
	data, err := json.Marshal(slide)
	if err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(dir, "slide.json")
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}

// The pane of a tab takes a little of the color of its space, which changes with the slide.
// A pixel this close to the one of the picture at rest counts as the same: the page shows the pane at rest through the slide, which is too short for the difference to be seen.
const closeColor = 16

func near(a, b *image.RGBA, x, y int) bool {
	at := a.PixOffset(x, y)
	for i := at; i < at+3; i++ {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d > closeColor || d < -closeColor {
			return false
		}
	}
	return true
}

// far counts the pixels of box that are not near in a and b.
func far(a, b *image.RGBA, box image.Rectangle) int {
	n := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if !near(a, b, x, y) {
				n++
			}
		}
	}
	return n
}

// shared returns a rectangle in which a and b are near everywhere, grown from the middle of the window by a line at a time on each side that allows it.
// It is empty when they differ there.
func shared(a, b *image.RGBA) image.Rectangle {
	bounds := a.Bounds()
	box := image.Rectangle{Min: bounds.Min.Add(bounds.Size().Div(2))}
	box.Max = box.Min
	if !near(a, b, box.Min.X, box.Min.Y) {
		return box
	}
	box.Max = box.Min.Add(image.Pt(1, 1))
	clean := func(line image.Rectangle) bool {
		return line.In(bounds) && far(a, b, line) == 0
	}
	for grew := true; grew; {
		grew = false
		for _, side := range []struct {
			line image.Rectangle
			grow func()
		}{
			{image.Rect(box.Min.X-1, box.Min.Y, box.Min.X, box.Max.Y), func() { box.Min.X-- }},
			{image.Rect(box.Max.X, box.Min.Y, box.Max.X+1, box.Max.Y), func() { box.Max.X++ }},
			{image.Rect(box.Min.X, box.Min.Y-1, box.Max.X, box.Min.Y), func() { box.Min.Y-- }},
			{image.Rect(box.Min.X, box.Max.Y, box.Max.X, box.Max.Y+1), func() { box.Max.Y++ }},
		} {
			if clean(side.line) {
				side.grow()
				grew = true
			}
		}
	}
	return box
}

func (s *session) save(path string, from, to color.NRGBA, icon image.Image) {
	// The pointer rests where it last clicked, and would light up what is under it.
	s.tt.Move(-10, -10)
	s.tt.Frame()
	write(path, frame(s.tt.Image(), from, to, icon))
}

func write(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}
