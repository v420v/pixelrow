// Command chart draws the benchmarks of the README from what dev/bench/bench.sh printed.
//
//	go run ./dev/bench/chart <dev/bench/results.tsv
//
// It writes docs/benchmarks.svg and docs/benchmarks-dark.svg, the same picture for a light and a dark page,
// and copies of them to website/public.
package main

import (
	"bufio"
	"fmt"
	"html"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// measure is a column of the results that gets a panel of its own, as the units differ.
type measure struct {
	column, title, unit string
}

var measures = []measure{
	{column: "main_window_ms", title: "Time to window", unit: "ms"},
	{column: "start_cpu_s", title: "CPU time to start", unit: "s"},
	{column: "idle_memory_mb", title: "Memory when idle", unit: "MB"},
}

type colors struct {
	text, muted, grid string
	// apps colors the columns by the order of the apps in the results, so the fifth app needs a fifth color here.
	apps []string
}

// The pictures have no background, so each is drawn for the page GitHub shows it on.
var (
	light = colors{text: "#1f2328", muted: "#656d76", grid: "#d8dce2", apps: []string{"#257de0", "#f47230", "#00b894", "#f2a600"}}
	dark  = colors{text: "#e6edf3", muted: "#8d96a0", grid: "#3a3f47", apps: []string{"#338ced", "#e76624", "#00a888", "#d28e05"}}
)

// Sizes in pixels of the picture, which is drawn at the width the README shows it.
const (
	width  = 900
	height = 330
	panel  = 300
	// axis is the room left of a plot for the numbers of its scale.
	axis   = 52
	top    = 58
	bottom = 262
	column = 34
	// between is the gap that parts two columns.
	between = 14
)

func main() {
	apps, values, err := read(bufio.NewScanner(os.Stdin))
	if err != nil {
		log.Fatal(err)
	}
	// The website serves its own folder alone, so it has copies of the two.
	for _, dir := range []string{"docs", "website/public"} {
		for name, c := range map[string]colors{"benchmarks.svg": light, "benchmarks-dark.svg": dark} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(draw(apps, values, c)), 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}
}

// read gives the apps in the order of the table, and for each column its value per app.
func read(lines *bufio.Scanner) ([]string, map[string][]float64, error) {
	if !lines.Scan() {
		return nil, nil, fmt.Errorf("the results are empty: pass what dev/bench/bench.sh printed")
	}
	head := strings.Split(lines.Text(), "\t")
	var apps []string
	values := map[string][]float64{}
	for lines.Scan() {
		cells := strings.Split(lines.Text(), "\t")
		if len(cells) != len(head) {
			return nil, nil, fmt.Errorf("the row %q has %d cells and the header %d: pass what dev/bench/bench.sh printed", lines.Text(), len(cells), len(head))
		}
		apps = append(apps, cells[0])
		for i, column := range head {
			// The name and the version are not numbers, and no panel asks for them.
			if n, err := strconv.ParseFloat(cells[i], 64); err == nil {
				values[column] = append(values[column], n)
			}
		}
	}
	if len(apps) > len(light.apps) {
		return nil, nil, fmt.Errorf("the results have %d apps and the picture colors for %d: give colors a color more in each of its lists", len(apps), len(light.apps))
	}
	for _, m := range measures {
		if len(values[m.column]) != len(apps) || len(apps) == 0 {
			return nil, nil, fmt.Errorf("the results have no number for %q in every row: run dev/bench/bench.sh again", m.column)
		}
	}
	return apps, values, lines.Err()
}

func draw(apps []string, values map[string][]float64, c colors) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif" font-size="12">`+"\n", width, height, width, height)

	// A name is given the width of its letters at about 7 pixels each, as the picture cannot measure text.
	legend := 0
	for _, app := range apps {
		legend += 18 + len(app)*7 + 22
	}
	x := (width - legend + 22) / 2
	for i, app := range apps {
		fmt.Fprintf(&b, `<rect x="%d" y="10" width="12" height="12" rx="2" fill="%s"/>`+"\n", x, c.apps[i])
		fmt.Fprintf(&b, `<text x="%d" y="21" font-size="13" fill="%s">%s</text>`+"\n", x+18, c.text, html.EscapeString(app))
		x += 18 + len(app)*7 + 22
	}

	for i, m := range measures {
		left := i*panel + axis
		right := (i+1)*panel - 16
		most := 0.0
		for _, v := range values[m.column] {
			most = max(most, v)
		}
		step := tick(most)
		// The scale ends on the line above the largest value, so that no column runs past it.
		lines := max(int(math.Ceil(most/step-1e-9)), 1)
		scale := float64(bottom-top) / (float64(lines) * step)
		for n := range lines + 1 {
			y := float64(bottom) - float64(n)*step*scale
			fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="%s"/>`+"\n", left, y, right, y, c.grid)
			fmt.Fprintf(&b, `<text x="%d" y="%.1f" text-anchor="end" fill="%s">%s</text>`+"\n", left-8, y+4, c.muted, number(float64(n)*step))
		}
		start := (left+right)/2 - (len(apps)*column+(len(apps)-1)*between)/2
		for j := range apps {
			v := values[m.column][j]
			// A column of a value too small to see still shows whose it is.
			tall := max(v*scale, 2)
			at := start + j*(column+between)
			fmt.Fprintf(&b, `<rect x="%d" y="%.1f" width="%d" height="%.1f" rx="3" fill="%s"/>`+"\n", at, float64(bottom)-tall, column, tall, c.apps[j])
			fmt.Fprintf(&b, `<text x="%d" y="%.1f" text-anchor="middle" fill="%s">%s</text>`+"\n", at+column/2, float64(bottom)-tall-6, c.text, number(v))
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" font-size="13" font-weight="600" fill="%s">%s</text>`+"\n", (left+right)/2, bottom+28, c.text, m.title)
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" fill="%s">%s, lower is better</text>`+"\n", (left+right)/2, bottom+46, c.muted, m.unit)
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// tick is the distance between the lines of a scale that reaches most: 1, 2 or 5 times a power of ten, for about four lines.
func tick(most float64) float64 {
	// Nothing measured still gets a scale, of 0 to 1.
	if most <= 0 {
		return 1
	}
	rough := most / 4
	power := math.Pow(10, math.Floor(math.Log10(rough)))
	for _, n := range []float64{1, 2, 5} {
		if n*power >= rough {
			return n * power
		}
	}
	return 10 * power
}

// number writes v as the table of the README does: 3,210 and 0.18.
func number(v float64) string {
	// A line of the scale is a step counted several times, which leaves 0.30000000000000004 for 0.3.
	text := strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64)
	whole, part, _ := strings.Cut(text, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if part == "" {
		return whole
	}
	return whole + "." + part
}
