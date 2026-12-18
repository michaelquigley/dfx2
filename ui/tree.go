package ui

import (
	"fmt"
	"image"

	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/render"
	"github.com/michaelquigley/dfx2/internal/text"
)

// TreeNode is one node of application-owned data.
type TreeNode struct {
	ID       string // unique within the tree, never displayed
	Label    string
	Children []*TreeNode
	Branch   bool // a branch even with no children
}

// IsBranch reports whether the node opens and closes: it is marked as a branch
// or has children.
func (n *TreeNode) IsBranch() bool { return n.Branch || len(n.Children) > 0 }

// Tree is a tree's data and interaction state. The application owns it,
// configures it once and draws it with Frame.Tree. It may replace Roots, edit
// nodes or set any field at any time on the UI thread, then call
// Window.Invalidate. Selection and expansion follow IDs, so they survive nodes
// that are rebuilt, and one that is missing for a while shows again when its
// node returns.
//
// User input writes Selected, Expanded and Scroll before the view runs.
// OnSelect runs when it changes the selection, after Selected is set. OnActivate
// runs for a double-click or Enter, after a branch has been toggled. Both run on
// the UI thread, outside the view and before it.
type Tree struct {
	Roots      []*TreeNode
	Selected   string          // node ID; empty means none
	Expanded   map[string]bool // by node ID; nil means none
	Scroll     Scroll
	OnSelect   func(*TreeNode)
	OnActivate func(*TreeNode)

	reveal string // a pending Reveal, until the tree is next recorded
}

// Node returns the node with id anywhere in the hierarchy, under closed
// branches too, or nil.
func (t *Tree) Node(id string) *TreeNode {
	if chain := t.find(id); chain != nil {
		return chain[len(chain)-1]
	}
	return nil
}

// Reveal opens the branches above a node, not the node itself, and scrolls the
// tree to it the next time the tree is drawn. A row whose full height already
// shows stays where it is; otherwise it lands in the middle. Scroll areas around
// the tree then move as little as shows the row. An unknown id does nothing.
// Reveal never selects, moves focus or calls back.
func (t *Tree) Reveal(id string) {
	chain := t.find(id)
	if chain == nil {
		return
	}
	for _, n := range chain[:len(chain)-1] {
		if !t.Expanded[n.ID] {
			t.toggle(n)
		}
	}
	t.reveal = id
}

// find returns the nodes from a root down to id, or nil.
func (t *Tree) find(id string) []*TreeNode {
	var chain []*TreeNode
	var within func(nodes []*TreeNode) bool
	within = func(nodes []*TreeNode) bool {
		for _, n := range nodes {
			if n == nil {
				continue // it panics once its branch opens
			}
			chain = append(chain, n)
			if n.ID == id || within(n.Children) {
				return true
			}
			chain = chain[:len(chain)-1]
		}
		return false
	}
	if id == "" || !within(t.Roots) {
		return nil
	}
	return chain
}

func (t *Tree) open(n *TreeNode) bool { return n.IsBranch() && t.Expanded[n.ID] }

// toggle opens or closes a branch. Closing deletes its entry, so a saved map
// lists only open branches.
func (t *Tree) toggle(n *TreeNode) {
	if t.Expanded[n.ID] {
		delete(t.Expanded, n.ID)
		return
	}
	if t.Expanded == nil {
		t.Expanded = make(map[string]bool)
	}
	t.Expanded[n.ID] = true
}

// treeRow is one shown row, as its node was when the tree was recorded. left
// and width, in physical pixels, are where it starts from the content's left
// edge and its label's width, known once the tree is solved. The arrow box lies
// between left and the label.
type treeRow struct {
	id, label    string
	branch, open bool
	parent       int // row index, or -1
	depth        int
	left, width  int
}

// shown lists the expanded hierarchy in order, checking every node in it.
func (t *Tree) shown(path string) []treeRow {
	var rows []treeRow
	seen := make(map[string]bool)
	var walk func(nodes []*TreeNode, parent, depth int)
	walk = func(nodes []*TreeNode, parent, depth int) {
		for _, n := range nodes {
			switch {
			case n == nil:
				panic(fmt.Sprintf("dfx2 ui: Tree %q has a nil node", path))
			case n.ID == "":
				panic(fmt.Sprintf("dfx2 ui: Tree %q node %q requires an ID", path, n.Label))
			case seen[n.ID]:
				panic(fmt.Sprintf("dfx2 ui: Tree %q has two nodes with the ID %q", path, n.ID))
			}
			seen[n.ID] = true
			open := t.open(n)
			rows = append(rows, treeRow{id: n.ID, label: n.Label, branch: n.IsBranch(), open: open, parent: parent, depth: depth})
			if open {
				walk(n.Children, len(rows)-1, depth+1)
			}
		}
	}
	walk(t.Roots, -1, 0)
	return rows
}

func rowOf(rows []treeRow, id string) int {
	for i := range rows {
		if id != "" && rows[i].id == id {
			return i
		}
	}
	return -1
}

// Tree records t as rows that open, select and activate, scrolling both ways.
// It reads t now, and takes its pending Reveal; a view that changes t after
// this call invalidates the window for another frame. key identifies the tree,
// and layout sizes it as it would a scroll area, with Padding around the rows.
// Gap does not apply.
//
// A left press on a row selects it, and on a branch's arrow opens or closes it
// without selecting. Double-clicking a row toggles it if it is a branch, then
// activates it. With focus, Up, Down, Page Up, Page Down, Home and End move the
// selection, Right opens a branch or enters it, Left closes it or goes to its
// parent, and Enter does what a double-click does. The tree takes these keys
// only without modifiers, and leaves every other key to shortcuts. Left, Right
// and Enter act on a row that shows; for one scrolled out of view they only
// bring it back.
//
// An empty or duplicate ID, or a nil node, panics anywhere in the expanded
// hierarchy. Nodes under a closed branch go unchecked until it opens.
func (f *Frame) Tree(key string, layout Layout, t *Tree) {
	f.check("Tree")
	if t == nil {
		panic(fmt.Sprintf("dfx2 ui: Tree %q requires a *Tree", key))
	}
	path := f.claim("Tree", key)
	rows := t.shown(path)
	mark := &treeNode{path: path, tree: t, rows: rows, choice: t.Selected, selected: rowOf(rows, t.Selected), reveal: rowOf(rows, t.reveal), padding: layout.Padding}
	t.reveal = ""
	f.trees = append(f.trees, mark)
	f.c.control(path, roleTree, 0).seen = true
	layout.validate("Tree")
	layout.Padding, layout.Gap = 0, 0
	area := &node{main: axisY, layout: fillMain(layout, f.current.main), scroll: newScrollNode("Tree", path, path, &t.Scroll, true)}
	f.container("Tree", area, func(f *Frame) {
		f.leaf(item{role: roleTree, key: path, name: key, focused: f.c.focus == path}).tree = mark
	})
}

// Tree metrics, logical units.
const (
	treeRowHeight = 22.0
	treeIndent    = 16.0
	treeArrow     = 20.0 // the arrow's box, left blank for a leaf
	treeLabelLead = 48.0 // how much of a label's start has to show
)

var treeHighlight = render.Mix(background, accent, 0.35)

// treeNode is a recorded tree, kept on the leaf inside its scroll area.
type treeNode struct {
	path             string
	tree             *Tree
	rows             []treeRow
	choice           string // Selected as recorded, shown or not
	selected, reveal int    // row indexes, or -1
	padding          float64

	// Solved, in physical pixels.
	top, height, arrow int // the first row's offset in the content, a row's height and the arrow box's width
}

func (m *treeNode) row(i int) (top, bottom int) {
	return m.top + i*m.height, m.top + (i+1)*m.height
}

// labelWidth is a measured label. It holds for one text at one scale.
type labelWidth struct {
	label string
	scale float64
	width int
}

// solveTree sizes a tree's rows. Every shown label is measured once and its
// width kept with the control; a row that goes takes its width with it.
func (s *solver) solveTree(n *node) error {
	m, ctl := n.tree, s.c.controls[n.tree.path]
	m.top, m.height, m.arrow = s.px(m.padding), max(s.px(treeRowHeight), 1), s.px(treeArrow)
	widths := make(map[string]labelWidth, len(m.rows))
	right := m.top
	for i := range m.rows {
		row := &m.rows[i]
		w, ok := ctl.widths[row.id]
		if !ok || w.label != row.label || w.scale != s.scale {
			_, width, _, err := s.line(row.label)
			if err != nil {
				return err
			}
			w = labelWidth{row.label, s.scale, width}
		}
		widths[row.id] = w
		row.left, row.width = s.px(m.padding+float64(row.depth)*treeIndent), w.width
		right = max(right, row.left+m.arrow+row.width)
	}
	ctl.widths = widths
	n.size = [2]int{right + m.top, 2*m.top + len(m.rows)*m.height}
	return nil
}

// line shapes a row's label, which keeps to its first line.
func (s *solver) line(value string) (lines []text.Line, width, height int, err error) {
	lines, _, _, err = s.text(value, unbounded)
	lines = lines[:min(len(lines), 1)]
	width, height = extent(lines)
	return lines, width, height, err
}

// rowTarget is what has to show of a row: its full height and the start of its
// label, and its arrow box too if that start does not already show.
func (s *solver) rowTarget(m *treeNode, i int) target {
	top, bottom := m.row(i)
	row := &m.rows[i]
	label := row.left + m.arrow
	end := label + max(min(row.width, s.px(treeLabelLead)), 1)
	return target{need: image.Rect(label, top, end, bottom), want: image.Rect(row.left, top, end, bottom)}
}

// treeHit is a tree in the last completed layout. at is its content's origin on
// the surface.
type treeHit struct {
	*treeNode
	at      image.Point
	visible image.Rectangle
}

// emitTree draws the rows the clip shows, under the tree's viewport. in is the
// placing inside its scroll area, whose own reach decides the tree's.
func (c *content) emitTree(s *scene, sv *solver, n *node, view image.Rectangle, reachable bool, in placing) {
	m, it := n.tree, &s.items[n.item]
	h := treeHit{treeNode: m, at: view.Min.Add(image.Pt(n.pos[axisX], n.pos[axisY])), visible: in.clip}
	s.rects[n.item] = view
	s.trees = append(s.trees, h)
	s.hits = append(s.hits, hit{path: m.path, role: roleTree, rect: view, visible: in.clip, reachable: reachable, region: in.region, area: in.area})

	first, last := h.rowsIn(in.clip, false)
	for i := first; i < last; i++ {
		row := &m.rows[i]
		top, bottom := m.row(i)
		r := image.Rect(view.Min.X, h.at.Y+top, view.Max.X, h.at.Y+bottom)
		if i == m.selected {
			color := buttonFace
			if it.focused && c.active {
				color = treeHighlight
			}
			s.commands = append(s.commands, command{op: opFill, rect: r, color: color})
		}
		left := h.at.X + row.left
		if row.branch {
			s.commands = append(s.commands, sv.chevron(image.Rect(left, r.Min.Y, left+m.arrow, r.Max.Y), row.open)...)
		}
		lines, _, height, err := sv.line(row.label)
		if err != nil {
			sv.err = err
			return
		}
		at := image.Rect(left+m.arrow, r.Min.Y+(m.height-height)/2, left+m.arrow+row.width, r.Max.Y)
		s.commands = append(s.commands, command{op: opText, rect: at, color: foreground, lines: lines})
	}
	if m.selected < 0 || h.highlight(m.selected).Empty() {
		s.commands = append(s.commands, sv.focusCommands(it, view)...)
	}
}

// chevron points right in a closed branch's arrow box and down in an open one's.
func (s *solver) chevron(box image.Rectangle, open bool) []command {
	u := s.scale
	x, y := float64(box.Min.X+box.Max.X)/2, float64(box.Min.Y+box.Max.Y)/2
	points := [3][2]float64{{-2 * u, -4 * u}, {2 * u, 0}, {-2 * u, 4 * u}}
	if open {
		points = [3][2]float64{{-4 * u, -2 * u}, {0, 2 * u}, {4 * u, -2 * u}}
	}
	line := func(a, b [2]float64) command {
		return command{op: opLine, x0: float32(x + a[0]), y0: float32(y + a[1]), x1: float32(x + b[0]), y1: float32(y + b[1]),
			w: float32(1.5 * u), color: foreground}
	}
	return []command{line(points[0], points[1]), line(points[1], points[2])}
}

// rowsIn is the range of rows r touches, or with whole, contains.
func (h *treeHit) rowsIn(r image.Rectangle, whole bool) (first, last int) {
	if r.Empty() {
		return 0, 0
	}
	from, to := r.Min.Y-h.at.Y-h.top, r.Max.Y-h.at.Y-h.top
	if whole {
		from += h.height - 1
	} else {
		to += h.height - 1
	}
	first = min(max(from, 0)/h.height, len(h.rows))
	return first, max(min(max(to, 0)/h.height, len(h.rows)), first)
}

// highlight is the part of a row's full-width strip that shows in the window.
func (h *treeHit) highlight(i int) image.Rectangle {
	top, bottom := h.row(i)
	return image.Rect(h.visible.Min.X, h.at.Y+top, h.visible.Max.X, h.at.Y+bottom).Intersect(h.visible)
}

// identifies reports whether any part of a row's label, or of a branch's arrow
// box, shows in the window. The highlight alone does not say which row it is.
func (h *treeHit) identifies(i int) bool {
	row := &h.rows[i]
	from, to := row.left+h.arrow, row.left+h.arrow+max(row.width, 1)
	if row.branch {
		from = row.left
	}
	top, bottom := h.row(i)
	return !image.Rect(from, top, to, bottom).Add(h.at).Intersect(h.visible).Empty()
}

// treeAt finds a tree of the last completed layout by identity.
func (c *content) treeAt(path string) *treeHit {
	for i := range c.trees {
		if c.trees[i].path == path {
			return &c.trees[i]
		}
	}
	return nil
}

// rowPress is a left press in a tree: the node and the part of its row, or no
// node for blank space. It outlives the layout it hit, so a press that has to
// wait for the view is not redirected by a newer one.
type rowPress struct {
	path, id string
	arrow    bool
	field    bool // or one in a text field, with no node
}

func (c *content) rowPressAt(path string, in platform.Input) rowPress {
	p := rowPress{path: path}
	h := c.treeAt(path)
	at := c.pixel(in.X, in.Y).Sub(h.at)
	if at.Y < h.top || (at.Y-h.top)/h.height >= len(h.rows) {
		return p
	}
	row := &h.rows[(at.Y-h.top)/h.height]
	p.id = row.id
	p.arrow = row.branch && at.X >= row.left && at.X < row.left+h.arrow
	return p
}

// pressTree focuses a tree and acts on the row pressed. The press takes no drag.
func (c *content) pressTree(p rowPress) {
	h := c.treeAt(p.path)
	if h == nil {
		return // the tree left the view while the press waited
	}
	n := h.tree.Node(p.id)
	if n == nil && p.id != "" {
		return // and here its node did
	}
	c.focus, c.regionFocus = p.path, ""
	switch {
	case n == nil:
	case p.arrow:
		c.toggleNode(h.tree, n)
	default:
		c.selectNode(h.tree, n)
	}
}

// selectNode changes the selection for the user. Like every change to a tree,
// with a callback or without, it is the last input of its evaluation, so the
// view sees each one.
func (c *content) selectNode(t *Tree, n *TreeNode) {
	if t.Selected == n.ID {
		return
	}
	t.Selected, c.invoked = n.ID, true
	if t.OnSelect != nil {
		t.OnSelect(n)
	}
}

// toggleNode opens or closes a branch for the user.
func (c *content) toggleNode(t *Tree, n *TreeNode) {
	t.toggle(n)
	c.invoked = true
}

// activateNode toggles a branch, then reports the activation.
func (c *content) activateNode(t *Tree, n *TreeNode) {
	if n.IsBranch() {
		c.toggleNode(t, n)
	}
	if t.OnActivate != nil {
		c.invoked = true
		t.OnActivate(n)
	}
}

// doubleClick activates a node whose row body took the last two left presses.
// Those presses decide, since the first may have moved what lies here.
func (c *content) doubleClick() bool {
	p := c.presses[1]
	if p.field && p == c.presses[0] {
		c.selectWord(p.path)
	}
	if p.id == "" || p.arrow || p != c.presses[0] {
		return true
	}
	if c.awaitingView() {
		return false
	}
	if h := c.treeAt(p.path); h != nil {
		if n := h.tree.Node(p.id); n != nil {
			c.activateNode(h.tree, n)
		}
	}
	return true
}

// treeKey applies a key to the focused tree, whose viewport shown says is in
// view. It reports whether the tree uses the key, and whether the key is done
// with: one that could run a callback waits until the view has seen every
// earlier edit and activation.
//
// The rows and the selection on screen decide what a key means, since the
// application may have changed either since. Its node is then looked up in the
// current data, and a key whose node has gone does nothing.
func (c *content) treeKey(in platform.Input, shown bool) (used, done bool) {
	switch in.Key {
	case platform.KeyArrowUp, platform.KeyArrowDown, platform.KeyArrowLeft, platform.KeyArrowRight,
		platform.KeyPageUp, platform.KeyPageDown, platform.KeyHome, platform.KeyEnd, platform.KeyEnter:
	default:
		return false, false
	}
	if in.Modifiers != 0 {
		return false, false
	}
	if c.awaitingView() {
		return true, false
	}
	enter := in.Key == platform.KeyEnter
	if c.capture != "" || enter && in.Repeat {
		return true, true // a scrollbar drag, or an Enter that has already acted
	}
	h := c.treeAt(c.focus)
	if !shown {
		c.reveal, c.spent = c.focus, in.Key
		return true, true
	}

	t, rows := h.tree, h.rows
	if len(rows) == 0 {
		return true, true
	}
	choose := func(i int) {
		if n := t.Node(rows[min(max(i, 0), len(rows)-1)].id); n != nil {
			c.reveal = h.path
			c.selectNode(t, n)
		}
	}
	at := h.selected
	switch in.Key {
	case platform.KeyHome:
		choose(0)
		return true, true
	case platform.KeyEnd:
		choose(len(rows) - 1)
		return true, true
	}
	if at < 0 {
		// Under a closed branch, the nearest ancestor that shows; gone, the first
		// row, which Enter leaves alone.
		chain := t.find(h.choice)
		for i := len(chain) - 1; i >= 0 && at < 0; i-- {
			at = rowOf(rows, chain[i].ID)
		}
		if at >= 0 || !enter {
			choose(at)
		}
		return true, true
	}

	first, last := h.rowsIn(h.visible, true)
	page := max(last-first-1, 1)
	switch in.Key {
	case platform.KeyArrowUp:
		choose(at - 1)
		return true, true
	case platform.KeyArrowDown:
		choose(at + 1)
		return true, true
	case platform.KeyPageUp:
		choose(at - page)
		return true, true
	case platform.KeyPageDown:
		choose(at + page)
		return true, true
	}
	if !h.identifies(at) {
		c.reveal, c.spent = h.path, in.Key
		return true, true
	}
	row := &rows[at]
	n := t.Node(row.id)
	right, left := in.Key == platform.KeyArrowRight, in.Key == platform.KeyArrowLeft
	switch {
	case n == nil:
	case enter:
		c.activateNode(t, n)
	case right && row.branch && !row.open, left && row.open:
		if n.IsBranch() && t.open(n) == row.open { // unless the application has done it
			c.toggleNode(t, n)
		}
	case right && at+1 < len(rows) && rows[at+1].parent == at:
		choose(at + 1)
	case left && row.parent >= 0:
		choose(row.parent)
	}
	return true, true
}
