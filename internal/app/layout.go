package app

import (
	"cmp"

	"github.com/v420v/pixelrow/internal/config"
)

// area is a part of the sheet of the tabs: one that shows a tab under the bar of those it holds, or two areas with a line between them that the user drags.
// The areas of a space are a tree, whose leaves hold the tabs.
type area struct {
	// id tells an area of tabs from every other, of any space, and is 0 for one that is split.
	id int
	// first and second are the halves of an area that is split, and nil for one of tabs.
	first, second *area
	// down puts second below first, which is beside it otherwise.
	down bool
	// share is how much of the room first takes, from 0 to 1.
	share float32

	// front is the id of the tab the area shows.
	front int
	// bar is the tabs the bar of the area showed in the last frame, and chosen the index among them of the one in front, which the bar writes once that frame is built.
	// chosenWas is what chosen was as the frame was built, to tell a choice of the bar from a tab the app brought to the front.
	bar               []*tab
	chosen, chosenWas int
	// revealed is the id of the tab the bar last scrolled to.
	revealed int
}

// side is where a tab let go over an area lands: in the area, at the zero value, or in a new one on a side of it.
type side int

const (
	sideMiddle side = iota
	sideLeft
	sideRight
	sideUp
	sideDown
)

// areaMin is the least, in DIPs, that dragging the line between two areas leaves either of them: enough for a tab and the buttons of a query.
const areaMin = 160

// leaves returns the areas of tabs, from the left and from the top.
func (r *area) leaves() []*area {
	if r.first == nil {
		return []*area{r}
	}
	return append(r.first.leaves(), r.second.leaves()...)
}

// find returns nil for an id no area of tabs under r has.
func (r *area) find(id int) *area {
	for _, leaf := range r.leaves() {
		if leaf.id == id {
			return leaf
		}
	}
	return nil
}

// split gives half the room of the area of tabs at to fresh, on side s of it, and returns the root of the tree, which is the new split when at was the root.
// sideMiddle splits nothing.
func (r *area) split(at int, s side, fresh *area) *area {
	if r.first != nil {
		r.first, r.second = r.first.split(at, s, fresh), r.second.split(at, s, fresh)
		return r
	}
	if r.id != at || s == sideMiddle {
		return r
	}
	halves := &area{first: r, second: fresh, down: s == sideUp || s == sideDown, share: 0.5}
	if s == sideLeft || s == sideUp {
		halves.first, halves.second = halves.second, halves.first
	}
	return halves
}

// copy returns a tree of the same areas of tabs under splits of its own, to try on it what would change the tree and leave r as it is.
func (r *area) copy() *area {
	if r.first == nil {
		return r
	}
	return &area{first: r.first.copy(), second: r.second.copy(), down: r.down, share: r.share}
}

// under returns the area of tabs at x, y of a room w wide and h high that the tree fills, and the side of what it shows that the point is on.
// It returns nil over the bar of an area, and outside the room.
func (r *area) under(x, y, w, h float32) (*area, side) {
	leaves, _ := r.place(frame{w: 1, h: 1})
	for _, p := range leaves {
		left, top := p.x*w, p.y*h+barHeight+1
		wide, high := p.w*w, p.h*h-barHeight-1
		if x >= left && x < left+wide && y >= top && y < top+high {
			return p.area, sideAt(x-left, y-top, wide, high)
		}
	}
	return nil, sideMiddle
}

// without returns the tree once the area of tabs id is gone, whose room the area beside it takes, and nil when it was the only one.
func (r *area) without(id int) *area {
	if r.first == nil {
		if r.id == id {
			return nil
		}
		return r
	}
	first, second := r.first.without(id), r.second.without(id)
	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	}
	r.first, r.second = first, second
	return r
}

// beside returns the area of tabs that takes the room of id once it closes, for the focus to go to, or nil when id is alone or not under r.
func (r *area) beside(id int) *area {
	if r.first == nil {
		return nil
	}
	if r.first.find(id) != nil {
		if near := r.first.beside(id); near != nil {
			return near
		}
		return r.second.leaves()[0]
	}
	if r.second.find(id) != nil {
		if near := r.second.beside(id); near != nil {
			return near
		}
		leaves := r.first.leaves()
		return leaves[len(leaves)-1]
	}
	return nil
}

// drag moves the line between the halves of r by DIPs, of the room DIPs the halves share.
// It leaves each half areaMin, or half the room when that is less than two of those.
func (r *area) drag(by, room float32) {
	if room <= 0 {
		return
	}
	least := min(areaMin/room, 0.5)
	r.share = min(max(r.share+by/room, least), 1-least)
}

// frame is where an area lies in the sheet, in parts of its width and height, from 0 to 1.
type frame struct{ x, y, w, h float32 }

type placed struct {
	area *area
	frame
}

// place shares in among the areas under r, and returns those of tabs and those that are split, whose frame is that of both halves.
func (r *area) place(in frame) (leaves, splits []placed) {
	if r.first == nil {
		return []placed{{r, in}}, nil
	}
	first, second := in, in
	if r.down {
		first.h = in.h * r.share
		second.y, second.h = in.y+first.h, in.h-first.h
	} else {
		first.w = in.w * r.share
		second.x, second.w = in.x+first.w, in.w-first.w
	}
	leaves, splits = r.first.place(first)
	l, s := r.second.place(second)
	return append(leaves, l...), append(append(splits, placed{r, in}), s...)
}

// sideAt returns the side of an area w wide and h high that a tab let go at x, y of it lands on: the nearest edge within a quarter of the area, and the middle otherwise.
func sideAt(x, y, w, h float32) side {
	if w <= 0 || h <= 0 {
		return sideMiddle
	}
	x, y = x/w, y/h
	near, s := float32(0.25), sideMiddle
	for _, edge := range []struct {
		far  float32
		side side
	}{{x, sideLeft}, {1 - x, sideRight}, {y, sideUp}, {1 - y, sideDown}} {
		if edge.far < near {
			near, s = edge.far, edge.side
		}
	}
	return s
}

// kept leaves out the areas of tabs whose id held does not have, as those of a space that left the config file, and gives their room to the area beside them.
// It returns nil when no area is left.
func (r *area) kept(held map[int]bool) *config.Area {
	if r.first == nil {
		if !held[r.id] {
			return nil
		}
		return &config.Area{ID: r.id}
	}
	first, second := r.first.kept(held), r.second.kept(held)
	if first == nil || second == nil {
		return cmp.Or(first, second)
	}
	return &config.Area{First: first, Second: second, Down: r.down, Share: r.share}
}

// restoredArea returns the tree k was kept of, or nil for one the app could not have written, as a split with one half or two areas of one id.
// seen holds the ids met so far.
func restoredArea(k *config.Area, seen map[int]bool) *area {
	switch {
	case k == nil:
		return nil
	case k.First == nil && k.Second == nil:
		if k.ID <= 0 || seen[k.ID] {
			return nil
		}
		seen[k.ID] = true
		return &area{id: k.ID}
	}
	first, second := restoredArea(k.First, seen), restoredArea(k.Second, seen)
	if first == nil || second == nil || k.ID != 0 {
		return nil
	}
	r := &area{first: first, second: second, down: k.Down, share: k.Share}
	// A share written by hand may leave a half no room.
	if !(r.share > 0 && r.share < 1) {
		r.share = 0.5
	}
	return r
}
