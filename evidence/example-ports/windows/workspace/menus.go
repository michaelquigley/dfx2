//go:build windows && amd64

package main

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Stage 7.5's menus case follows the menus run of
// evidence/example-ports/linux/workspace_drive.py with the same check names,
// and one Windows addition: activating another window closes an open menu. The
// open lists are found by their borders, the bar's list first.

const (
	vkF10 = 0x79
	// The heights of the bar and a separator's row, and a menu's outer columns.
	barHeight, rule, menuMark, menuArrow = 24, 9, 24, 20
	// The headings, and the Workspace menu's rows that follow the view.
	fileMenu, workMenu, helpMenu = 0, 1, 2
	ownRow, resetRow             = 4, 5
)

type box struct{ x0, y0, x1, y1 int }

// menuLists finds the open menu lists from their borders' bottom edges. A
// combo's list is outlined alike, but its left edge is the fields', where no
// menu opens; look's list, at that edge, is a combo's.
func menuLists(l *look) (found []box) {
	border := func(x, y int) bool { return l.img.RGBAAt(x, y) == borderColor }
	up := func(x, y int) int {
		for y > 0 && border(x, y-1) {
			y--
		}
		return y
	}
	for y := barHeight + row; y < l.ch; y++ {
		for _, s := range runsOf(l.cw, 40, func(x int) bool { return border(x, y) }) {
			if s.a == left {
				continue
			}
			// Lists side by side share an edge, which can run on past one of them.
			if top := max(up(s.a, y), up(s.b-1, y)); y-top >= row {
				found = append(found, box{s.a, top, s.b, y + 1})
			}
		}
	}
	slices.SortFunc(found, func(a, b box) int {
		if (a.y0 == barHeight) != (b.y0 == barHeight) {
			if a.y0 == barHeight {
				return -1
			}
			return 1
		}
		return a.x0 - b.x0
	})
	return found
}

// menuHeadings finds the headings' centers from the gaps between their labels.
func menuHeadings(l *look) (centers []int) {
	inked := func(x int) bool {
		for y := 4; y < barHeight-4; y++ {
			if l.img.RGBAAt(x, y) != l.img.RGBAAt(x, 1) {
				return true
			}
		}
		return false
	}
	begin, last := -1, -1
	for x := 0; x < l.cw; x++ {
		if !inked(x) {
			continue
		}
		if begin >= 0 && x-last > 12 {
			centers = append(centers, (begin+last)/2)
			begin = -1
		}
		if begin < 0 {
			begin = x
		}
		last = x
	}
	if begin >= 0 {
		centers = append(centers, (begin+last)/2)
	}
	return centers
}

// cell is a menu row's top and bottom. Only the Workspace menu has a separator,
// its fourth row.
func (b box) cell(i int) (top, bottom int) {
	separated := b.y1-b.y0 == 5*row+rule+2
	top = b.y0 + 1 + i*row
	if separated && i > 3 {
		top -= row - rule
	}
	if separated && i == 3 {
		return top, top + rule
	}
	return top, top + row
}

// item is the middle of a menu row.
func (b box) item(i int) (x, y int) {
	top, bottom := b.cell(i)
	return (b.x0 + b.x1) / 2, (top + bottom) / 2
}

// menuRows is what a list's rows show: which are checked, lit as the target or
// open a submenu, and each one's label as pixels.
type menuRows struct {
	checked, target, arrow []int
	label                  []string
}

func readMenu(l *look, b box) (m menuRows) {
	for i := 0; ; i++ {
		top, bottom := b.cell(i)
		if bottom > b.y1-1 {
			return m
		}
		inked := func(x0, x1 int) bool {
			for y := top + 3; y < bottom-3; y++ {
				for x := x0; x < x1; x++ {
					if c := l.img.RGBAAt(x, y); int(c.R)+int(c.G)+int(c.B) > 500 {
						return bottom-top == row
					}
				}
			}
			return false
		}
		if inked(b.x0+2, b.x0+menuMark) {
			m.checked = append(m.checked, i)
		}
		if l.img.RGBAAt(b.x0+2, top+2) == highlightColor {
			m.target = append(m.target, i)
		}
		if inked(b.x1-menuArrow, b.x1-3) {
			m.arrow = append(m.arrow, i)
		}
		var label []byte
		for y := top; y < bottom; y++ {
			for x := b.x0 + menuMark; x < b.x0+130; x++ {
				c, ink := l.img.RGBAAt(x, y), byte('.')
				if int(c.R)+int(c.G)+int(c.B) > 3*140 {
					ink = '#'
				}
				label = append(label, ink)
			}
		}
		m.label = append(m.label, string(label))
	}
}

func (r *run) caseMenus() {
	e, v, s := "editor", "viewer", "settings"
	switched := func(from, to string) string { return fmt.Sprintf("switched from '%s' to '%s'", from, to) }
	l := r.look("")
	bar := menuHeadings(l)
	if !r.check("the bar has three headings", len(bar) == 3, fmt.Sprint(bar)) {
		r.finish("closing the window", true)
		return
	}
	heading := func(i int) { r.click(bar[i], barHeight/2) }
	menus := func(shot string) (*look, []box) {
		l := r.look(shot)
		return l, menuLists(l)
	}
	opened := func(i int, shot string) (*look, box) {
		heading(i)
		l, found := menus(shot)
		if len(found) != 1 || found[0].y0 != barHeight {
			fail(fmt.Errorf("heading %d opened %v", i, found))
		}
		return l, found[0]
	}
	choose := func(menu, i int) {
		_, b := opened(menu, "")
		r.click(b.item(i))
	}
	// shows checks the Workspace menu's checked and submenu rows, backs out and
	// returns its own row's label.
	shows := func(name, shot string, checked, arrow []int) string {
		l, b := opened(workMenu, shot)
		m := readMenu(l, b)
		r.check(name, slices.Equal(m.checked, checked) && slices.Equal(m.arrow, arrow) && m.target == nil,
			fmt.Sprintf("checked %v arrow %v target %v, want %v %v []", m.checked, m.arrow, m.target, checked, arrow))
		r.tap(vkEscape)
		r.tap(vkEscape)
		if len(m.label) <= ownRow {
			fail(fmt.Errorf("the Workspace menu has %d rows", len(m.label)))
		}
		return m.label[ownRow]
	}
	// zoom opens Workspace, points at Zoom and chooses a row, or none if negative.
	zoom := func(i int, shot string) (*look, box) {
		_, b := opened(workMenu, "")
		r.at(b.item(ownRow))
		l, found := menus(shot)
		if len(found) != 2 {
			fail(fmt.Errorf("Zoom opened %v", found))
		}
		if i >= 0 {
			r.click(found[1].item(i))
		}
		return l, found[1]
	}
	zoomed := func(name string, zoom float64, side int, chosen bool) *look {
		l := r.look("")
		got := -1.0
		if len(l.thumbs) > 2 && l.thumbs[2] >= 0 {
			got = 0.5 + 2.5*l.thumbs[2]
		}
		r.check(name, math.Abs(got-zoom) <= 0.015 && l.side == side && presetShown(l) == chosen && l.drawing() == "",
			fmt.Sprintf("zoom %.3f side %d preset %v drawing %q, want %.3f %d %v", got, l.side, presetShown(l), l.drawing(), zoom, side, chosen))
		return l
	}
	targets := func(l *look, found []box, i, want int) bool {
		return i < len(found) && slices.Equal(readMenu(l, found[i]).target, []int{want})
	}

	r.step("the three routes agree: menu, shortcut and selector")
	editors := shows("Editor's menu checks Editor and Show statistics", "menu-editor", []int{0, ownRow}, nil)
	r.drain(300 * time.Millisecond)
	choose(workMenu, 1)
	l = r.look("menu-viewer")
	r.check("Workspace, Viewer shows Viewer", l.drawn(50) && l.list == nil, l.String())
	r.said("with one switch", switched(e, v))
	byMenu := string(fieldBytes(l, 0))
	viewers := shows("Viewer's menu checks Viewer, and Zoom opens", "menu-viewer-open", []int{1}, []int{ownRow})
	r.chord(ctrl, vk1)
	again := shows("and its checkmarks", "", []int{0, ownRow}, nil)
	r.check("Ctrl+1 brings back Editor's own item", again == editors, "compared as pixels")
	r.chord(ctrl, vk2)
	r.check("the selector shows Viewer alike by menu and by shortcut", string(fieldBytes(r.look(""), 0)) == byMenu, "compared as pixels")
	r.selectView(2)
	settings := shows("the selector's Settings has Dark mode checked", "menu-settings", []int{2, ownRow}, nil)
	r.check("each view has an item of its own", editors != viewers && viewers != settings && settings != editors, "compared as pixels")
	choose(workMenu, ownRow)
	l = r.look("")
	r.check("Dark mode's item clears the checkbox", !l.checked, l.String())
	shows("and its own checkmark", "", []int{2}, nil)
	r.said("three switches in all", switched(v, e), switched(e, v), switched(v, s))
	r.chord(ctrl, vk2)
	r.drain(300 * time.Millisecond)

	r.step("Zoom, the preset, the slider and the squares are one factor")
	zoom(4, "menu-zoom")
	zoomed("Zoom, 150% gives 1.5x, 150% and 75-unit squares", 1.5, 75, true)
	l, b := zoom(-1, "menu-zoom-150")
	m := readMenu(l, b)
	r.check("the submenu is beside its row and checks 150% alone", slices.Equal(m.checked, []int{4}), fmt.Sprint(m.checked))
	heading(workMenu)
	_, found := menus("")
	r.check("pressing the open heading closes both", len(found) == 0, fmt.Sprint(found))
	r.click(thumbMiddle(r.look(""), 2))
	r.burst(k(vkRight))
	zoomed("one Right from there is between presets", 1.525, 76, false)
	l, b = zoom(-1, "")
	m = readMenu(l, b)
	r.check("and checks none", m.checked == nil, fmt.Sprint(m.checked))
	r.click(b.item(10))

	r.step("Reset is the current view's, by ID")
	r.resizeClient(480, 560)
	l = r.look("")
	if l.squares[0] == nil {
		fail(fmt.Errorf("no red square: %s", l))
	}
	r.at(left+100, l.squares[0].y0+20)
	r.notchWith(false, vkShift)
	l = r.look("menu-scrolled")
	red := l.squares[0]
	r.check("at 300% in a narrow window the drawing scrolls", l.side == 150 && red != nil && red.x1-red.x0 < 150, l.squaresString())
	choose(workMenu, resetRow)
	l = r.look("menu-reset")
	red = l.squares[0]
	r.check("Reset restores Viewer's zoom and scroll position", red != nil && red.x0 == left && l.side == 50 && l.drawing() == "", l.squaresString())
	r.resizeClient(800, 600)
	r.said("and switches nothing")

	r.step("text under a menu, and one command however long the key is held")
	r.chord(ctrl, vk1)
	r.burst(append(tabs(3), k(vkControl, vkA))...)
	r.burst(typed("kept")...)
	r.burst(k(vkHome))
	choose(workMenu, resetRow)
	r.holds("Editor's Reset keeps its text and the field its focus", "kept")
	statistics := func() {
		heading(workMenu)
		for range 4 {
			r.burst(k(vkDown))
		}
	}
	statistics()
	l, found = menus("menu-over-editor")
	r.check("Down reaches Show statistics past the separator", targets(l, found, 0, ownRow), fmt.Sprint(found))
	r.hold(vkSpace, 1200*time.Millisecond)
	l = r.look("")
	r.check("a held Space turns statistics off, once", !l.checked, l.String())
	r.holds("and types nothing", "kept")
	r.burst(k(vkEnd), k(vkSpace), k(vkX))
	r.holds("the next Space types", "kept x")
	statistics()
	r.hold(vkReturn, 1200*time.Millisecond)
	l = r.look("")
	r.check("a held Enter turns them on, once", l.checked, l.String())
	r.holds("and breaks no line", "kept x")
	r.burst(k(vkEscape))
	r.drain(300 * time.Millisecond)

	r.step("a drag from the heading, and a press outside")
	r.at(bar[workMenu], barHeight/2)
	r.down()
	time.Sleep(300 * time.Millisecond)
	_, found = menus("")
	if len(found) != 1 {
		r.release()
		fail(fmt.Errorf("a held press on Workspace opened %v", found))
	}
	for i := range 3 {
		r.at(found[0].item(i))
	}
	l, found = menus("menu-drag")
	r.check("a drag from the heading lights the row it is on", targets(l, found, 0, 2), fmt.Sprint(found))
	r.release()
	r.said("and releases on Settings", switched(e, s))
	before := r.look("")
	heading(workMenu)
	r.click(left+11, before.fields[0].b+50)
	l, found = menus("menu-outside")
	r.check("a press on Dark mode only closes the menu", l.checked == before.checked && l.list == nil, l.String())
	r.check("which is closed", len(found) == 0, fmt.Sprint(found))

	r.step("Preset's list keeps F10; then the keyboard's way in and out")
	r.chord(ctrl, vk2)
	r.drain(300 * time.Millisecond)
	r.field(1)
	r.tap(vkF10)
	l, found = menus("")
	r.check("F10 leaves Preset's list open", l.list != nil && len(found) == 0, l.String())
	r.tap(vkEscape)
	r.tap(vkF10)
	l, found = menus("menu-f10")
	file, work := l.img.RGBAAt(bar[fileMenu], 1), l.img.RGBAAt(bar[workMenu], 1)
	r.check("a fresh F10 enters at File", file == highlightColor && work != highlightColor && len(found) == 0,
		fmt.Sprintf("File %v, Workspace %v, lists %v", file, work, found))
	r.burst(k(vkRight))
	r.burst(k(vkReturn))
	l, found = menus("")
	r.check("Right and Enter open Workspace at its first row", len(found) == 1 && targets(l, found, 0, 0), fmt.Sprint(found))
	r.burst(k(vkUp))
	r.burst(k(vkUp))
	r.burst(k(vkRight))
	l, found = menus("menu-keys")
	r.check("Up wraps past Reset to Zoom, and Right opens it at 50%", len(found) == 2 && targets(l, found, 1, 0), fmt.Sprint(found))
	r.chord(ctrl, vk1)
	for _, open := range []int{1, 0} {
		r.tap(vkEscape)
		_, found = menus("")
		r.check(fmt.Sprintf("Escape leaves %d open", open), len(found) == open, fmt.Sprint(found))
	}
	r.tap(vkEscape)
	r.chord(ctrl, vk1)
	r.said("Ctrl+1 waited for the third Escape", switched(v, e))
	r.chord(ctrl, vk2)
	r.drain(300 * time.Millisecond)

	r.step("Zoom in a short window: near the bottom, scrolled by its bar")
	r.resizeClient(480, 210)
	l, b = zoom(-1, "menu-short")
	r.check("in a short window Zoom has the whole height under the bar", b.y0 == barHeight && b.y1 == l.ch, fmt.Sprintf("%v in %d", b, l.ch))
	r.at(b.x1-7, b.y0+10)
	r.down()
	for y := b.y0 + 30; y < l.ch+60; y += 20 {
		r.at(b.x1-7, y)
	}
	time.Sleep(300 * time.Millisecond)
	r.release()
	_, found = menus("menu-short-end")
	r.check("dragging its scrollbar chooses nothing", len(found) == 2, fmt.Sprint(found))
	r.click((b.x0+b.x1)/2, b.y1-12)
	r.resizeClient(800, 600)
	zoomed("and its last row is 300%", 3, 150, true)
	r.said("none of that switches views")

	r.step("Windows: activating another window closes the menu without a command")
	_, b = opened(workMenu, "")
	r.at(b.item(0))
	other := r.second()
	l, found = menus("menu-another-window")
	r.check("activating another window closes the menu", len(found) == 0 && l.side == 150, fmt.Sprintf("%v; %s", found, l))
	r.said("and runs nothing")
	code, lines := other.exit(true)
	r.check("the other window closes cleanly", code == 0 && len(lines) == 0, fmt.Sprintf("exit %d; stderr [%s]", code, joined(lines)))
	time.Sleep(300 * time.Millisecond)
	r.activate(r.hwnd)

	r.step("stdout, idling and the way out")
	choose(helpMenu, 0)
	r.said("About names the view", "current workspace: 'viewer' (Viewer)")
	_, b = opened(workMenu, "")
	r.at(b.item(0))
	r.idle("an open menu under a still pointer is idle")
	r.tap(vkEscape)
	r.tap(vkEscape)
	r.idle("a settled window is idle")
	_, b = opened(fileMenu, "menu-file")
	r.click(b.item(0))
	r.finish("File, Exit", false)
}
