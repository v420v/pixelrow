package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

// The film of the website is the app being used: a query written and run, a table and its structure opened, a diagram drawn.
// It is not a video. A video of a screen blurs its text, and is large.
// It is the first picture of the window, then for every change only the part of the window that changed, with where the pointer and the eye of the camera are at each moment.
// The page puts the parts on one another as their time comes, and moves a pointer and its view of the window between the places written here.

// film is what the page reads, in the pixels of the pictures and in milliseconds from the start.
type film struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Length int    `json:"length"`
	Parts  []part `json:"parts"`
	Moves  []move `json:"moves"`
	Views  []view `json:"views"`
	Clicks []int  `json:"clicks"`
}

// part is a piece of the window that changed at a moment, and the file that holds how it looks from then on.
type part struct {
	At  int    `json:"at"`
	X   int    `json:"x"`
	Y   int    `json:"y"`
	Src string `json:"src"`
}

// move takes the pointer to a place, arriving there For milliseconds after At.
type move struct {
	At  int `json:"at"`
	For int `json:"for"`
	X   int `json:"x"`
	Y   int `json:"y"`
}

// view takes the camera to look at a place Zoom times closer than the whole window, which is 1.
// The place is the one the camera keeps in the middle, as far as the edges of the window let it.
type view struct {
	At   int     `json:"at"`
	For  int     `json:"for"`
	X    int     `json:"x"`
	Y    int     `json:"y"`
	Zoom float64 `json:"zoom"`
}

// recorder writes a film of a session as it is driven.
// Its clock is the film's own: it moves only by what the calls say, so that the film is as fast as it was written to be and not as the databases were.
type recorder struct {
	s    *session
	dir  string
	film film
	// last is the window as the film shows it so far, which the next part is what differs from.
	last *image.RGBA
	now  int
	// clock is now as the app counts it, whose frames do not fall on whole milliseconds.
	clock time.Duration
	// scale is how many pixels of the pictures one of the app's own units is.
	scale float32
}

func record(s *session, dir string) *recorder {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Fatal(err)
	}
	// The parts of the film before this one go, as this one may have fewer. Nothing else of the folder does, whatever folder was named.
	old, err := filepath.Glob(filepath.Join(dir, "[0-9][0-9][0-9].png"))
	if err != nil {
		log.Fatal(err)
	}
	for _, path := range old {
		if err := os.Remove(path); err != nil {
			log.Fatal(err)
		}
	}
	r := &recorder{s: s, dir: dir, scale: float32(pixels) / width}
	s.tt.Move(-10, -10)
	r.shoot()
	b := r.last.Bounds()
	r.film.Width, r.film.Height = b.Dx(), b.Dy()
	return r
}

// shoot adds what the window shows now that the film does not yet, if anything.
func (r *recorder) shoot() {
	r.s.tt.Frame()
	img := r.s.tt.Image()
	box := img.Bounds()
	if r.last != nil {
		box = changed(r.last, img)
		if box.Empty() {
			return
		}
	}
	name := fmt.Sprintf("%03d.png", len(r.film.Parts))
	write(filepath.Join(r.dir, name), img.SubImage(box))
	r.film.Parts = append(r.film.Parts, part{At: r.now, X: box.Min.X - img.Bounds().Min.X, Y: box.Min.Y - img.Bounds().Min.Y, Src: name})
	// The tester draws every frame into the same picture, so the film keeps one of its own.
	if r.last == nil {
		r.last = image.NewRGBA(img.Bounds())
	}
	draw.Draw(r.last, r.last.Bounds(), img, img.Bounds().Min, draw.Src)
}

// The pictures are opaque, so how much a pixel covers is not compared.
func changed(a, b *image.RGBA) image.Rectangle {
	bounds := b.Bounds()
	box := image.Rectangle{}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		rowA := a.Pix[a.PixOffset(bounds.Min.X, y) : a.PixOffset(bounds.Max.X-1, y)+4]
		rowB := b.Pix[b.PixOffset(bounds.Min.X, y) : b.PixOffset(bounds.Max.X-1, y)+4]
		for i := 0; i < len(rowB); i += 4 {
			if rowA[i] != rowB[i] || rowA[i+1] != rowB[i+1] || rowA[i+2] != rowB[i+2] {
				x := bounds.Min.X + i/4
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// wait lets the film stand for a while, and the app with it, whose carets blink and whose panels slide in that time.
// It films the app every tick of that time, so that what moves in it moves in the film too.
func (r *recorder) wait(ms int) {
	// The app draws a frame every tick, and the film has a part for every frame that differs.
	const tick = time.Second / 60
	end := r.clock + time.Duration(ms)*time.Millisecond
	for r.clock < end {
		step := min(end-r.clock, tick)
		r.s.tt.Advance(step)
		r.clock += step
		r.now = int(r.clock / time.Millisecond)
		r.s.drain()
		r.shoot()
	}
}

func (r *recorder) px(dip float32) int { return int(dip * r.scale) }

// point moves the pointer to a place of the window, given as the app counts it, in the time given.
func (r *recorder) point(x, y float32, ms int) {
	r.film.Moves = append(r.film.Moves, move{At: r.now, For: ms, X: r.px(x), Y: r.px(y)})
	r.s.tt.Move(x, y)
	r.wait(ms)
}

// at returns the middle of what shows the text given, a little to the right of its start for a long one, as a hand would point at it.
func (r *recorder) at(text string) (x, y float32) {
	box, ok := r.s.tt.Find(text)
	if !ok {
		log.Fatalf("The film has nothing that shows %q to point at.\nThe window shows: %q", text, r.s.tt.Texts())
	}
	return box.X + min(box.W/2, 40), box.Y + box.H/2
}

func (r *recorder) click(text string, ms int) {
	x, y := r.at(text)
	r.point(x, y, ms)
	r.wait(90)
	r.film.Clicks = append(r.film.Clicks, r.now)
	r.s.tt.ClickAt(x, y)
	r.shoot()
}

// look turns the camera to a place of the window, given as the app counts it.
// It does not wait: the camera moves while what comes next happens.
func (r *recorder) look(x, y float32, zoom float64, ms int) {
	r.film.Views = append(r.film.Views, view{At: r.now, For: ms, X: r.px(x), Y: r.px(y), Zoom: zoom})
}

// typeText types as a quick hand does, a key every few moments.
func (r *recorder) typeText(text string) {
	for _, key := range text {
		r.s.tt.Type(string(key))
		r.s.settle()
		r.wait(55)
	}
}

func (r *recorder) key(mods ui.Modifiers, key ui.Key) {
	r.s.tt.Key(mods, key)
	r.s.settle()
	r.shoot()
}

// until waits for the app, off the film's clock, and then films what came.
func (r *recorder) until(what string, cond func() bool) {
	r.s.until(what, cond)
	r.shoot()
}

// done writes the film where the page reads it, as a script that sets a variable, so that the page needs to fetch nothing.
func (r *recorder) done() {
	r.film.Length = r.now
	data, err := json.Marshal(r.film)
	if err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(r.dir, "film.js")
	if err := os.WriteFile(path, append(append([]byte("// Written by dev/screenshots. Do not edit.\nconst film = "), data...), ";\n"...), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}

// shootFilm uses the app as someone who has just installed it would, quickly and without a pause, and records it.
func shootFilm(config, dir string) {
	s := open(config)
	defer s.close()

	// The film starts with a connection open and an empty query, which is where its viewer would start writing.
	s.click("local")
	s.until("local to connect", s.text("local: Connected"))
	s.click("audit")
	s.click("public")
	s.until("the tables of public", s.text("customers"))
	s.must(s.tt.RightClick("local"))
	s.must(s.tt.ChooseMenuItem("New Query"))
	s.settle()

	r := record(s, dir)
	caret, _ := s.tt.TextCaret()
	r.look(caret.X+200, caret.Y+60, 1, 0)
	// The pointer starts and ends at the same place, so that the film has no jump where it starts again.
	const restX, restY = width * 0.62, height * 0.7
	r.point(restX, restY, 0)
	r.wait(500)

	// Writing: the camera comes close to the editor, where the names complete themselves.
	r.look(caret.X+180, caret.Y+70, 2, 700)
	r.point(caret.X+120, caret.Y+10, 500)
	r.typeText("SELECT * FROM cu")
	r.wait(350)
	r.key(0, ui.KeyEnter)
	// A few letters more than the first, as the words of SQL that start as the column does come before it.
	r.typeText(" WHERE countr")
	r.wait(350)
	r.key(0, ui.KeyEnter)
	r.typeText(" = 'JP';")
	r.wait(250)

	// Running: the camera steps back to take in the rows.
	r.click("Run", 450)
	r.until("the query to run", s.ran)
	// The pointer leaves the button, whose tooltip would cover the tab.
	r.point(width*0.55, height*0.62, 400)
	r.look(width*0.6, height*0.5, 1.25, 600)
	r.wait(1300)

	// A table, and then what it is made of.
	r.look(width*0.5, height*0.5, 1, 500)
	r.click("orders", 500)
	r.until("the rows of orders", s.ran)
	r.wait(900)
	r.click("Structure", 450)
	r.until("the structure of orders", s.text("Nullable"))
	r.look(width*0.55, height*0.4, 1.5, 600)
	r.wait(1500)

	// A diagram, of a schema small enough to show every column, on another kind of database.
	r.look(width*0.5, height*0.5, 1, 500)
	r.click("public", 500)
	r.wait(200)
	r.click("staging", 450)
	r.until("staging to connect", s.text("staging: Connected"))
	r.wait(250)
	x, y := r.at("blog")
	r.point(x, y, 350)
	r.wait(90)
	r.film.Clicks = append(r.film.Clicks, r.now)
	s.must(s.tt.RightClick("blog"))
	s.must(s.tt.ChooseMenuItem("ER Diagram"))
	r.until("the diagram of blog", s.contains("relations"))
	r.wait(500)
	r.look(width*0.66, height*0.5, 1.3, 1400)
	r.wait(2200)

	// The whole window again, to end where the film began.
	r.look(width*0.5, height*0.5, 1, 600)
	r.point(restX, restY, 600)
	r.wait(300)

	r.done()
}
