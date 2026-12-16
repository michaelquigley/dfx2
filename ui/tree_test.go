package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

func leaf(id string) *TreeNode { return &TreeNode{ID: id, Label: id} }
func branch(id string, children ...*TreeNode) *TreeNode {
	return &TreeNode{ID: id, Label: id, Children: children, Branch: true}
}

// leaves are n leaves named prefix0, prefix1 and so on.
func leaves(prefix string, n int) []*TreeNode {
	out := make([]*TreeNode, n)
	for i := range out {
		out[i] = leaf(fmt.Sprint(prefix, i))
	}
	return out
}

func expanded(ids ...string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

// treeBench is a window around one tree, which logs its callbacks.
type treeBench struct {
	*bench
	tree *Tree
}

// newTreeBench draws the tree with draw, or alone in the window.
func newTreeBench(t *testing.T, tree *Tree, draw func(b *bench, f *Frame)) *treeBench {
	t.Helper()
	b := &treeBench{tree: tree}
	if draw == nil {
		draw = func(_ *bench, f *Frame) { f.Tree("t", Layout{}, tree) }
	}
	b.bench = newBench(t, draw)
	tree.OnSelect = func(n *TreeNode) { b.commands = append(b.commands, "select "+n.ID) }
	tree.OnActivate = func(n *TreeNode) { b.commands = append(b.commands, "activate "+n.ID) }
	b.run(focusGained)
	return b
}

func (b *treeBench) hit() *treeHit {
	b.t.Helper()
	if len(b.c.trees) == 0 {
		b.t.Fatal("no tree")
	}
	return &b.c.trees[0]
}

// rect is a shown row, from its arrow box to its label's end, on the surface.
func (b *treeBench) rect(id string) image.Rectangle {
	b.t.Helper()
	h := b.hit()
	i := rowOf(h.rows, id)
	if i < 0 {
		b.t.Fatalf("no row %q", id)
	}
	top, bottom := h.row(i)
	return image.Rect(h.rows[i].left, top, h.rows[i].left+h.arrow+h.rows[i].width, bottom).Add(h.at)
}

// inView reports whether a row's full height shows in the window.
func (b *treeBench) inView(id string) bool {
	r := b.rect(id)
	v := b.hit().visible
	return r.Min.Y >= v.Min.Y && r.Max.Y <= v.Max.Y
}

// arrow, label and beside are points on a row: in its arrow box, on its label
// and in the empty part of the row to the right.
func (b *treeBench) arrow(id string) (x, y float64) {
	r := b.rect(id)
	return float64(r.Min.X+b.hit().arrow/2) / b.scale, float64(r.Min.Y+r.Max.Y) / 2 / b.scale
}

func (b *treeBench) label(id string) (x, y float64) {
	r := b.rect(id)
	return float64(r.Min.X+b.hit().arrow+3) / b.scale, float64(r.Min.Y+r.Max.Y) / 2 / b.scale
}

func (b *treeBench) beside(id string) (x, y float64) {
	_, y = b.label(id)
	return float64(b.hit().visible.Max.X-2) / b.scale, y
}

func click(x, y float64) []platform.Input { return []platform.Input{down(x, y), up(x, y)} }

// doubled is what a backend delivers for two quick presses.
func doubled(x, y float64) []platform.Input {
	return []platform.Input{down(x, y), up(x, y), down(x, y), {Kind: platform.DoubleClick, Button: platform.ButtonLeft, X: x, Y: y}, up(x, y)}
}

// open lists the open branches.
func (b *treeBench) open() string {
	var ids []string
	for id, on := range b.tree.Expanded {
		if !on {
			b.t.Fatalf("%q is kept closed", id)
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return strings.Join(ids, " ")
}

// state checks the selection and the open branches together.
func (b *treeBench) state(selected, open string) {
	b.t.Helper()
	if b.tree.Selected != selected || b.open() != open {
		b.t.Fatalf("selected %q open %q, want %q and %q", b.tree.Selected, b.open(), selected, open)
	}
}

func (b *treeBench) filled(color any) []image.Rectangle {
	var out []image.Rectangle
	for _, cmd := range b.c.last.commands {
		if cmd.op == opFill && any(cmd.color) == color {
			out = append(out, cmd.rect)
		}
	}
	return out
}

func TestInvalidTreesPanic(t *testing.T) {
	deep := func(n *TreeNode) []*TreeNode { return append(leaves("r", 100), n) } // far below the view
	for name, c := range map[string]struct {
		tree *Tree
		want string
	}{
		"nil tree":           {nil, `Tree "t" requires a *Tree`},
		"nil node":           {&Tree{Roots: deep(nil)}, `Tree "t" has a nil node`},
		"empty ID":           {&Tree{Roots: deep(&TreeNode{Label: "x"})}, `Tree "t" node "x" requires an ID`},
		"duplicate":          {&Tree{Roots: deep(leaf("r3"))}, `Tree "t" has two nodes with the ID "r3"`},
		"in an open branch":  {&Tree{Roots: []*TreeNode{branch("a", leaf("a"))}, Expanded: expanded("a")}, `two nodes with the ID "a"`},
		"in a closed branch": {&Tree{Roots: []*TreeNode{branch("a", leaf("a"), nil, leaf(""))}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := fmt.Sprint(recover()); c.want == "" && got != "<nil>" || !strings.Contains(got, c.want) {
					t.Fatalf("panic %q, want %q", got, c.want)
				}
			}()
			testContent(t, func(f *Frame) { f.Tree("t", Layout{}, c.tree) }).Frame(request(0, 200, 200, 1))
		})
	}
}

func TestSelectionAndExpansionFollowIDs(t *testing.T) {
	b := newTreeBench(t, &Tree{Roots: []*TreeNode{branch("a", leaf("a/1"), leaf("a/2")), branch("b", leaf("b/1"))}}, nil)
	b.run(click(b.arrow("a"))...)
	b.run(click(b.label("a/2"))...)
	b.state("a/2", "a")
	top := b.rect("a/2").Min.Y

	// New nodes in a new order, with a new label.
	b.tree.Roots = []*TreeNode{branch("b", leaf("b/1")), branch("a", &TreeNode{ID: "a/2", Label: "renamed"}, leaf("a/0"))}
	b.frame()
	if b.state("a/2", "a"); b.rect("a/2").Min.Y != top { // the third row both times
		t.Fatalf("row at %v", b.rect("a/2"))
	}

	gone := b.tree.Roots[1].Children
	b.tree.Roots[1].Children = nil
	b.frame()
	if b.state("a/2", "a"); len(b.filled(treeHighlight))+len(b.filled(buttonFace)) != 0 {
		t.Fatal("a missing selection is highlighted")
	}
	b.tree.Roots[1].Children = gone
	b.frame()
	if b.state("a/2", "a"); len(b.filled(treeHighlight)) != 1 {
		t.Fatal("a returned selection is not highlighted")
	}
	b.want("select a/2")

	if n := b.tree.Node("b/1"); n == nil || n.ID != "b/1" || b.tree.Node("c") != nil || b.tree.Node("") != nil {
		t.Fatalf("b/1 under a closed branch %v", n)
	}
	if !branch("e").IsBranch() || !(&TreeNode{Children: gone}).IsBranch() || leaf("l").IsBranch() {
		t.Fatal("IsBranch")
	}
}

func TestEveryTreePress(t *testing.T) {
	type outcome struct {
		selected, open string
		commands       []string
	}
	const blankY = 300
	for name, c := range map[string]struct {
		at     func(b *treeBench) (x, y float64)
		once   outcome
		double outcome
	}{
		"a branch's arrow": {func(b *treeBench) (x, y float64) { return b.arrow("a") },
			outcome{"", "a", nil}, outcome{"", "", nil}},
		"a leaf's label": {func(b *treeBench) (x, y float64) { return b.label("z") },
			outcome{"z", "", []string{"select z"}}, outcome{"z", "", []string{"select z", "activate z"}}},
		"a leaf's blank arrow box": {func(b *treeBench) (x, y float64) { return b.arrow("z") },
			outcome{"z", "", []string{"select z"}}, outcome{"z", "", []string{"select z", "activate z"}}},
		"a branch's label": {func(b *treeBench) (x, y float64) { return b.label("a") },
			outcome{"a", "", []string{"select a"}}, outcome{"a", "a", []string{"select a", "activate a"}}},
		"beside an empty branch": {func(b *treeBench) (x, y float64) { return b.beside("e") },
			outcome{"e", "", []string{"select e"}}, outcome{"e", "e", []string{"select e", "activate e"}}},
		"blank space": {func(b *treeBench) (x, y float64) { return 100, blankY },
			outcome{"", "", nil}, outcome{"", "", nil}},
	} {
		for _, mods := range []platform.Modifiers{0, platform.ModShift | platform.ModControl} {
			t.Run(fmt.Sprint(name, " ", mods), func(t *testing.T) {
				for i, want := range []outcome{c.once, c.double} {
					b := newTreeBench(t, &Tree{Roots: []*TreeNode{branch("a", leaf("a/1")), branch("e"), leaf("z")}}, nil)
					inputs := [][]platform.Input{click(c.at(b)), doubled(c.at(b))}[i]
					for i := range inputs {
						inputs[i].Modifiers = mods
					}
					b.run(inputs...)
					b.frame()
					b.state(want.selected, want.open)
					if b.want(want.commands...); b.c.focus != "t" || b.c.capture != "" {
						t.Fatalf("focus %q capture %q", b.c.focus, b.c.capture)
					}
				}
			})
		}
	}

	b := newTreeBench(t, &Tree{Roots: leaves("r", 3)}, nil)
	x, y := b.label("r1")
	right := down(x, y)
	right.Button = platform.ButtonRight
	b.run(right)
	if b.want(); b.c.focus != "" {
		t.Fatal("the right button pressed the tree")
	}
}

func TestADoubleClickNeedsTwoPressesOnOneRowsBody(t *testing.T) {
	double := platform.Input{Kind: platform.DoubleClick, Button: platform.ButtonLeft}
	other := &Tree{Roots: []*TreeNode{leaf("a")}}
	build := func() *treeBench {
		tree := &Tree{Roots: []*TreeNode{branch("a", leaf("a/1")), leaf("b")}}
		return newTreeBench(t, tree, func(b *bench, f *Frame) {
			f.Row(Layout{Flex: 1}, func(f *Frame) { f.Tree("t", Layout{}, tree); f.Tree("u", Layout{}, other) })
		})
	}
	press := func(x, y float64) platform.Input { return down(x, y) }

	b := build()
	b.run(press(b.arrow("a")), press(b.label("a")), double)
	b.want("select a")
	b = build()
	b.run(press(b.label("a")), press(b.label("b")), double)
	b.want("select a", "select b")
	b = build()
	u := b.c.treeAt("u")
	b.run(press(b.label("a")), press(float64(u.at.X+30), float64(u.at.Y+5)), double)
	if b.want("select a"); other.Selected != "a" {
		t.Fatal("the other tree was not pressed")
	}

	// The first press's handler replaces what lies under the second.
	b = build()
	x, y := b.label("b")
	b.tree.OnSelect = func(n *TreeNode) {
		b.commands = append(b.commands, "select "+n.ID)
		b.tree.Roots = []*TreeNode{leaf("b"), leaf("c")}
	}
	b.run(doubled(x, y)...)
	b.want("select b", "select c")
}

func TestClosingABranchOverTheSelectionKeepsIt(t *testing.T) {
	b := newTreeBench(t, &Tree{Roots: []*TreeNode{branch("a", leaf("a/1"))}, Expanded: expanded("a"), Selected: "a/1"}, nil)
	b.run(click(b.arrow("a"))...)
	if b.state("a/1", ""); len(b.filled(buttonFace))+len(b.filled(treeHighlight)) != 0 {
		t.Fatal("a hidden row is highlighted")
	}
	b.run(click(b.arrow("a"))...)
	if b.state("a/1", "a"); len(b.filled(treeHighlight)) != 1 {
		t.Fatal("the reopened row is not highlighted")
	}
	b.want()
}

// The view sees every change the user makes, with no callback to announce it.
func TestEachTreeChangeReachesTheViewWithoutCallbacks(t *testing.T) {
	tree := &Tree{Roots: []*TreeNode{leaf("a"), leaf("b"), branch("c", leaf("c/1"))}}
	var seen []string
	b := newTreeBench(t, tree, func(_ *bench, f *Frame) {
		if now := fmt.Sprint(tree.Selected, " ", tree.Expanded["c"]); len(seen) == 0 || seen[len(seen)-1] != now {
			seen = append(seen, now)
		}
		f.Tree("t", Layout{}, tree)
	})
	tree.OnSelect, tree.OnActivate = nil, nil
	enter := key(platform.KeyEnter)
	for _, c := range []struct {
		name   string
		inputs []platform.Input
		want   []string
	}{
		{"presses on two rows", append(click(b.label("a")), click(b.label("b"))...), []string{"a false", "b false"}},
		{"two presses on an arrow", append(click(b.arrow("c")), click(b.arrow("c"))...), []string{"b true", "b false"}},
		{"a double-click and Enter", append(doubled(b.label("c")), enter), []string{"c false", "c true", "c false"}},
		{"Right and Left", []platform.Input{key(platform.KeyArrowRight), key(platform.KeyArrowLeft)}, []string{"c true", "c false"}},
	} {
		seen = nil
		b.frame()
		b.run(c.inputs...)
		b.frame()
		if !slices.Equal(seen[1:], c.want) {
			t.Errorf("%s: the view saw %q after %q, want %q", c.name, seen[1:], seen[0], c.want)
		}
	}

	// What changes nothing holds nothing up.
	evaluations := b.c.frames
	b.run(append(append(click(b.label("c")), click(b.label("c"))...), key(platform.KeyArrowLeft))...)
	if got := b.c.frames - evaluations; got != 1 {
		t.Fatalf("%d evaluations for input that changed nothing", got)
	}
}

// What a button does with the selection must not depend on a press queued
// behind it.
func TestAPressOnARowWaitsForAnUnseenActivation(t *testing.T) {
	tree := &Tree{Roots: []*TreeNode{leaf("a"), leaf("b"), leaf("c")}, Selected: "a"}
	above := false
	onGo := func() {}
	b := newTreeBench(t, tree, func(b *bench, f *Frame) {
		if f.Button("go", "go") {
			b.commands = append(b.commands, "go with "+tree.Selected)
			onGo()
		}
		if above {
			block(f, 10, 44)
		}
		f.Tree("t", Layout{}, tree)
	})
	x, y := b.center("go")
	b.run(append(click(x, y), click(b.label("b"))...)...)
	b.want("go with a", "select b")

	// As an Opened entry for b does, with a press on a behind it.
	b.commands, tree.Selected = nil, "a"
	onGo = func() { tree.Selected = "b" }
	b.run(append(click(x, y), click(b.label("a"))...)...)
	b.want("go with a", "select a")

	// The row moves, and then goes, while its press waits.
	b.commands = nil
	onGo = func() { above = true }
	b.run(append(click(x, y), click(b.label("b"))...)...)
	b.want("go with a", "select b")
	b.commands = nil
	onGo = func() { tree.Roots = tree.Roots[:2] }
	b.run(append(click(x, y), doubled(b.label("c"))...)...)
	b.frame()
	if b.want("go with b"); tree.Selected != "b" {
		t.Fatalf("selected %q", tree.Selected)
	}

}

// Keys wait the same way. The wheel edits a fader without taking focus.
func TestATreesKeysWaitForAnUnseenEdit(t *testing.T) {
	tree := &Tree{Roots: leaves("r", 5)}
	pick := 0.5
	b := newTreeBench(t, tree, func(b *bench, f *Frame) {
		if v, changed := f.Fader("pick", pick); changed {
			pick, tree.Selected = v, "r3"
		}
		f.Tree("t", Layout{}, tree)
	})
	b.run(tab(), tab())
	x, y := b.center("pick")
	b.run(platform.Input{Kind: platform.Wheel, X: x, Y: y, Scroll: 1}, key(platform.KeyArrowDown), key(platform.KeyEnter))
	b.want("select r4", "activate r4")
}

// A key means what the screen showed, even if a posted callback has changed the
// tree since.
func TestAKeyActsOnTheSelectionThatWasShown(t *testing.T) {
	build := func() *treeBench {
		tree := &Tree{Roots: []*TreeNode{leaf("a"), leaf("b"), branch("c", leaf("c/1")), leaf("d")}, Selected: "a"}
		b := newTreeBench(t, tree, nil)
		b.run(tab())
		return b
	}
	b := build()
	b.send(key(platform.KeyEnter))
	b.tree.Selected = "b"
	b.settle()
	b.want("activate a")
	b.state("b", "") // the application's newer choice stands

	b = build()
	b.send(key(platform.KeyArrowDown))
	b.tree.Selected = "d"
	b.settle()
	b.want("select b")

	// A branch the application opens first is neither closed nor entered.
	b = build()
	b.tree.Selected = "c"
	b.frame()
	b.send(key(platform.KeyArrowRight))
	b.tree.Expanded = expanded("c")
	b.settle()
	b.want()
	b.state("c", "c")

	// Without its node a key does nothing: a selected one, then the next one.
	for _, c := range []struct {
		key  platform.Key
		gone string
	}{{platform.KeyEnter, "a"}, {platform.KeyArrowDown, "b"}} {
		b = build()
		b.send(key(c.key))
		b.tree.Roots = slices.DeleteFunc(b.tree.Roots, func(n *TreeNode) bool { return n.ID == c.gone })
		b.settle()
		b.want()
		b.state("a", "")
	}
}

func TestTreeKeysMoveTheSelection(t *testing.T) {
	// a open with two children, e open and empty, f closed, then enough leaves
	// to scroll. The tree shows ten whole rows.
	build := func(selected string) *treeBench {
		tree := &Tree{Roots: append([]*TreeNode{branch("a", leaf("a/1"), branch("a/2", leaf("a/2/x"))), branch("e"), branch("f", leaf("f/1"))}, leaves("r", 30)...),
			Expanded: expanded("a", "e"), Selected: selected}
		b := newTreeBench(t, tree, func(_ *bench, f *Frame) { f.Tree("t", Layout{Height: 225}, tree) })
		b.run(tab())
		return b
	}
	const up, dn, left, right, pgup, pgdn, home, end, enter = platform.KeyArrowUp, platform.KeyArrowDown, platform.KeyArrowLeft, platform.KeyArrowRight,
		platform.KeyPageUp, platform.KeyPageDown, platform.KeyHome, platform.KeyEnd, platform.KeyEnter
	for _, c := range []struct {
		from     string
		key      platform.Key
		to, open string
		activate bool
	}{
		{"a", dn, "a/1", "a e", false},
		{"a/1", up, "a", "a e", false},
		{"a", up, "a", "a e", false},
		{"r29", dn, "r29", "a e", false},
		{"a", pgdn, "r4", "a e", false}, // ten whole rows, less one
		{"r4", pgup, "a", "a e", false},
		{"r28", pgdn, "r29", "a e", false},
		{"r5", home, "a", "a e", false},
		{"a", end, "r29", "a e", false},
		{"f", right, "f", "a e f", false},
		{"a", right, "a/1", "a e", false},
		{"e", right, "e", "a e", false},
		{"a/1", right, "a/1", "a e", false},
		{"a", left, "a", "e", false},
		{"a/1", left, "a", "a e", false},
		{"f", left, "f", "a e", false},
		{"f", enter, "f", "a e f", true},
		{"a", enter, "a", "e", true},
		{"a/1", enter, "a/1", "a e", true},

		// Under a closed branch, the nearest ancestor that shows.
		{"a/2/x", dn, "a/2", "a e", false},
		{"a/2/x", enter, "a/2", "a e", false},
		{"a/2/x", right, "a/2", "a e", false},
		{"a/2/x", home, "a", "a e", false},
		{"a/2/x", end, "r29", "a e", false},

		// None or missing.
		{"", dn, "a", "a e", false},
		{"", left, "a", "a e", false},
		{"gone", up, "a", "a e", false},
		{"gone", pgdn, "a", "a e", false},
		{"gone", end, "r29", "a e", false},
		{"gone", enter, "gone", "a e", false},
	} {
		b := build(c.from)
		b.run(key(c.key))
		b.state(c.to, c.open)
		var want []string
		if c.to != c.from {
			want = append(want, "select "+c.to)
		}
		if c.activate {
			want = append(want, "activate "+c.to)
		}
		if !slices.Equal(b.commands, want) {
			t.Errorf("%q key %d: %q, want %q", c.from, c.key, b.commands, want)
		}
		if c.to != "gone" && !b.inView(c.to) {
			t.Errorf("%q key %d: %q is out of view", c.from, c.key, c.to)
		}
	}

	// A fresh press acts once however long it is held, and the next acts again.
	b := build("f")
	b.run(key(enter), held(key(enter)), held(key(enter)), keyUp(enter), key(enter))
	b.want("activate f", "activate f")
	b.state("f", "a e")

	// Queued together, the second key waits for the first one's row.
	b = build("a/1")
	b.run(key(pgdn), key(enter))
	b.want("select r5", "activate r5")
}

// A row scrolled away comes back before Left, Right or Enter acts on it, even
// when its highlight still shows.
func TestKeysThatActOnARowFirstBringItBack(t *testing.T) {
	long := &TreeNode{ID: "long", Label: strings.Repeat("long ", 60)}
	tree := &Tree{Roots: append([]*TreeNode{branch("a", leaf("a/1")), long}, leaves("r", 30)...), Selected: "a"}
	b := newTreeBench(t, tree, func(_ *bench, f *Frame) { f.Tree("t", Layout{Height: 225}, tree) })
	b.run(tab())
	enter := key(platform.KeyEnter)
	for _, c := range []struct {
		name string
		away Scroll
	}{{"below", Scroll{Y: 300}}, {"sideways", Scroll{X: 200}}} {
		for _, k := range []platform.Key{platform.KeyEnter, platform.KeyArrowRight} {
			tree.Scroll, tree.Expanded, b.commands = c.away, nil, nil
			b.frame()
			if highlighted := len(b.filled(treeHighlight)) == 1; highlighted != (c.name == "sideways") {
				t.Fatalf("%s: highlight shown %t", c.name, highlighted)
			}
			b.run(key(k), held(key(k)), held(key(k)), keyUp(k))
			b.want()
			if b.state("a", ""); tree.Scroll != (Scroll{}) {
				t.Fatalf("%s: scrolled to %v", c.name, tree.Scroll)
			}
			b.run(key(k))
			b.state("a", "a")
		}
	}

	// Any part of the arrow or the label is enough.
	for _, c := range []struct {
		selected string
		x        float64
	}{{"a", treeArrow + 2}, {"a", 3}, {"long", 400}} {
		tree.Selected, tree.Scroll, b.commands = c.selected, Scroll{X: c.x}, nil
		b.frame()
		b.run(enter)
		if b.want("activate " + c.selected); tree.Scroll.X != c.x {
			t.Fatalf("%s at %v scrolled to %v", c.selected, c.x, tree.Scroll)
		}
	}

	// Up and Down act at once from out of view.
	tree.Selected, tree.Scroll, b.commands = "a", Scroll{Y: 300}, nil
	tree.Expanded = nil
	b.frame()
	b.run(key(platform.KeyArrowDown))
	b.want("select long")
	if tree.Scroll.Y != 22 || !b.inView("long") {
		t.Fatalf("scrolled to %v", tree.Scroll)
	}
}

func TestATreeLeavesOtherKeysToShortcuts(t *testing.T) {
	keys := []platform.Key{platform.KeyArrowUp, platform.KeyArrowDown, platform.KeyArrowLeft, platform.KeyArrowRight,
		platform.KeyPageUp, platform.KeyPageDown, platform.KeyHome, platform.KeyEnd, platform.KeyEnter}
	names := []string{"Up", "Down", "Left", "Right", "PageUp", "PageDown", "Home", "End", "Enter"}
	tree := &Tree{Roots: leaves("r", 5), Selected: "r2"}
	b := newTreeBench(t, tree, func(b *bench, f *Frame) { f.Tree("t", Layout{Height: 200}, tree); b.button(f, "go", "go") })
	b.c.fallback = NewActionRegistry()
	for _, name := range append(names, "Space", "A") {
		for _, prefix := range []string{"", "Ctrl+", "Shift+"} {
			if prefix == "Shift+" && name == "Space" {
				continue
			}
			b.c.fallback.MustRegister(prefix+name, prefix+name, func() { b.commands = append(b.commands, prefix+name) })
		}
	}
	b.run(tab())
	for i, k := range keys {
		tree.Selected, b.commands = "r2", nil
		b.run(widgetKey(k, platform.ModControl), widgetKey(k, platform.ModShift))
		b.want("Ctrl+"+names[i], "Shift+"+names[i])
		if tree.Selected != "r2" {
			t.Fatalf("a modified %s selected %q", names[i], tree.Selected)
		}
		b.commands = nil
		b.run(widgetKey(k, 0))
		if slices.Contains(b.commands, names[i]) {
			t.Fatalf("the tree's %s reached a shortcut", names[i])
		}
	}
	b.commands = nil
	b.run(widgetKey(platform.KeySpace, 0), chord('A', 0), tab(), widgetKey(platform.KeyEnter, 0))
	b.want("Space", "A", "Enter") // a button leaves Enter to shortcuts
}

// tallTree is a tree taller than the scroll area around it.
func tallTree(t *testing.T) (b *treeBench, page *Scroll) {
	page = &Scroll{}
	tree := &Tree{Roots: leaves("r", 60), Selected: "r25"}
	b = newTreeBench(t, tree, func(_ *bench, f *Frame) {
		f.Scroll("page", Layout{Height: 200}, page, func(f *Frame) { block(f, 10, 100); f.Tree("t", Layout{Height: 660}, tree); block(f, 10, 400) })
	})
	return b, page
}

func TestRevealingShowsARowThroughEveryArea(t *testing.T) {
	b, page := tallTree(t)
	b.run(tab())
	want := 100 + 26*22.0 - 200 // the row's bottom at the page's
	if !b.inView("r25") || page.Y != want || b.tree.Scroll != (Scroll{}) {
		t.Fatalf("Tab: page %v tree %v", page, b.tree.Scroll)
	}
	page.Y = 900 // the whole tree is above
	b.frame()
	b.run(key(platform.KeyHome))
	if b.state("r25", ""); !b.inView("r25") || page.Y != 100+25*22 {
		t.Fatalf("a reveal-only key: page %v", page)
	}
	page.Y = 0 // the tree shows, its selected row does not
	b.frame()
	b.run(key(platform.KeyEnter))
	if b.want(); page.Y != want {
		t.Fatalf("Enter: page %v", page)
	}
	page.Y = 900
	b.tree.Reveal("r35") // centered in the tree, then as little as shows it
	b.frame()
	if !b.inView("r35") || b.tree.Scroll.Y != 35*22+11-330 || page.Y != 100+330-11 {
		t.Fatalf("Reveal: page %v tree %v", page, b.tree.Scroll)
	}
	// With no shown selection Tab brings in the viewport, or its start.
	b.c.focus, page.Y, b.tree.Selected = "", 900, "gone"
	b.frame()
	b.run(tab())
	if page.Y != 100 {
		t.Fatalf("Tab without a selection: page %v", page)
	}
}

func TestRevealMovesNoMoreThanItMust(t *testing.T) {
	long := strings.Repeat("a long name ", 60)
	tree := &Tree{Roots: append(leaves("r", 50), branch("a", branch("a/b", &TreeNode{ID: "deep", Label: long}))), Selected: "r2"}
	b := newTreeBench(t, tree, func(_ *bench, f *Frame) { f.Tree("t", Layout{Height: 220, Width: 200}, tree) })
	view := b.area("t").view

	tree.Reveal("deep")
	if b.open() != "a a/b" {
		t.Fatalf("open %q before the next frame", b.open())
	}
	b.frame()
	height := b.area("t").view[axisY]
	if y := int(tree.Scroll.Y); !b.inView("deep") || y != 53*22-height { // as centered as the end allows
		t.Fatalf("position %v in %d", tree.Scroll, height)
	}
	if b.state("r2", "a a/b"); tree.Scroll.X != 0 || b.c.focus != "" || view == b.area("t").view {
		t.Fatalf("sideways %v focus %q", tree.Scroll.X, b.c.focus)
	}
	b.want()

	tree.Reveal("r20")
	b.frame()
	middle := float64(20*22+11) - float64(height)/2
	if tree.Scroll.Y != middle {
		t.Fatalf("position %v, want %v", tree.Scroll.Y, middle)
	}
	// What already shows stays, off to one side or not: again, above and below.
	tree.Scroll.X = treeArrow
	for _, id := range []string{"r20", "r18", "r22"} {
		tree.Reveal(id)
		b.frame()
		if tree.Scroll != (Scroll{X: treeArrow, Y: middle}) {
			t.Fatalf("revealing %s moved to %v", id, tree.Scroll)
		}
	}
	// Once the label's start is gone, the arrow's box comes back with it.
	tree.Scroll.X = treeArrow + 1
	tree.Reveal("r20")
	b.frame()
	if tree.Scroll.X != 0 {
		t.Fatalf("sideways %v", tree.Scroll.X)
	}
	tree.Scroll = Scroll{X: 300, Y: 53 * 22}
	tree.Reveal("deep")
	b.frame()
	if tree.Scroll.X != 2*treeIndent {
		t.Fatalf("sideways %v for a nested row", tree.Scroll.X)
	}
	before := tree.Scroll
	tree.Reveal("unknown")
	b.frame()
	if tree.Scroll != before {
		t.Fatalf("an unknown ID moved to %v", tree.Scroll)
	}
}

func TestARevealAfterTheTreeWaitsForTheNextFrame(t *testing.T) {
	tree := &Tree{Roots: append(leaves("r", 50), branch("a", leaf("x")), branch("b", leaf("y")))}
	hide := false
	b := newTreeBench(t, tree, func(b *bench, f *Frame) {
		if !hide {
			f.Tree("t", Layout{Height: 220}, tree)
		}
		for _, id := range []string{"x", "y", "r0"} {
			if b.button(f, id, id) {
				tree.Selected = id
				tree.Reveal(id)
			}
		}
	})
	press := func(id string) []platform.Input { x, y := b.center(id); return click(x, y) }
	b.send(press("x")...)
	b.frame()
	if tree.Scroll.Y != 0 || b.open() != "a" {
		t.Fatalf("this frame: %v open %q", tree.Scroll, b.open())
	}
	b.frame()
	if !b.inView("x") {
		t.Fatalf("next frame: %v", tree.Scroll)
	}
	// Two quick presses: each evaluation's request takes effect.
	b.send(press("r0")...)
	b.send(press("y")...)
	b.frame()
	b.frame()
	if !b.inView("r0") {
		t.Fatalf("the first: %v", tree.Scroll)
	}
	b.frame()
	if b.state("y", "a b"); !b.inView("y") {
		t.Fatalf("the second: %v", tree.Scroll)
	}

	// A view that leaves the tree out keeps the request without holding a key.
	hide = true
	tree.Reveal("r0")
	b.frame()
	b.run(tab(), space(), unspace())
	hide = false
	b.frame()
	if !b.inView("r0") {
		t.Fatalf("once drawn: %v", tree.Scroll)
	}

	// Reveal wins over a key's own request in the same frame.
	b.c.focus = "t"
	b.frame()
	tree.OnSelect = func(*TreeNode) { tree.Reveal("r30") }
	b.run(key(platform.KeyEnd))
	if !b.inView("r30") || b.inView("y") {
		t.Fatalf("a key's reveal won: %v", tree.Scroll)
	}
	tree.Scroll.Y += 30 // off center, still showing r30
	b.frame()
	before := tree.Scroll
	b.run(key(platform.KeyHome)) // so nothing moves at all
	if tree.Selected != "r0" || tree.Scroll != before {
		t.Fatalf("selected %q, moved from %v to %v", tree.Selected, before, tree.Scroll)
	}
}

func TestASelectionThatShrinksTheTreeStaysInView(t *testing.T) {
	tree := &Tree{Roots: leaves("r", 50), Selected: "r8"}
	details := false
	b := newTreeBench(t, tree, func(_ *bench, f *Frame) {
		f.Tree("t", Layout{}, tree)
		if details {
			block(f, 10, 250)
		}
	})
	tree.OnSelect = func(*TreeNode) { details = true }
	b.run(tab(), key(platform.KeyArrowDown))
	if !details || !b.inView("r9") {
		t.Fatalf("details %t position %v", details, tree.Scroll)
	}
}

func TestTheRingShowsOnlyWithoutAShownSelection(t *testing.T) {
	tree := &Tree{Roots: append([]*TreeNode{branch("a", leaf("a/1"))}, leaves("r", 50)...)}
	b := newTreeBench(t, tree, func(b *bench, f *Frame) { b.button(f, "go", "go"); f.Tree("t", Layout{Height: 220}, tree) })
	b.run(tab(), tab())
	b.state("", "") // Tab selects and opens nothing
	b.want()
	check := func(name string, ring, blue, gray int) {
		t.Helper()
		b.frame()
		view := b.hit().visible
		rings, highlights := 0, []int{0, 0}
		for _, r := range append(b.filled(accent), b.filled(idleFocus)...) {
			if r == image.Rect(view.Min.X, view.Min.Y, view.Max.X, view.Min.Y+2) {
				rings++
			}
		}
		for i, color := range []any{treeHighlight, buttonFace} {
			for _, r := range b.filled(color) {
				if r.Min.X == view.Min.X && r.Max.X == view.Max.X {
					highlights[i]++
				}
			}
		}
		if rings != ring || highlights[0] != blue || highlights[1] != gray {
			t.Fatalf("%s: ring %d, blue %d, gray %d", name, rings, highlights[0], highlights[1])
		}
	}
	check("no selection", 1, 0, 0)
	tree.Selected = "r1"
	check("a shown selection", 0, 1, 0)
	tree.Scroll.Y = 2*22 + 21 // one pixel of it
	check("a sliver", 0, 1, 0)
	tree.Scroll.Y = 300
	check("scrolled away", 1, 0, 0)
	tree.Selected = "a/1"
	check("in a closed branch", 1, 0, 0)
	tree.Selected = "missing"
	check("missing", 1, 0, 0)
	b.run(platform.Input{Kind: platform.FocusLost})
	check("an inactive window", 1, 0, 0)
	tree.Selected, tree.Scroll.Y = "r1", 0
	check("a selection in an inactive window", 0, 0, 1)
	b.run(focusGained)
	check("active again", 0, 1, 0)
	b.run(shiftTab())
	check("without focus", 0, 0, 1)
}

func TestEveryRowIsTheSameWholePixelsHighAtScale(t *testing.T) {
	tree := &Tree{Roots: leaves("r", 333)}
	b := newTreeBench(t, tree, func(_ *bench, f *Frame) { f.Tree("t", Layout{Padding: 3}, tree) })
	b.width, b.height, b.scale = 500, 503, 1.25
	b.frame()
	b.run(tab(), key(platform.KeyEnd))
	b.want("select r332")
	if h := b.hit(); h.height != 28 || !b.inView("r332") {
		t.Fatalf("rows %d high, the last at %v in %v", h.height, b.rect("r332"), h.visible)
	}
	tree.Selected, b.commands = "", nil
	b.run(click(b.beside("r332"))...)
	b.want("select r332")
}

func TestOnlyRowsInViewAreShaped(t *testing.T) {
	tree := &Tree{Roots: leaves("row ", 600)} // more than the window's text cache holds
	b := newTreeBench(t, tree, func(_ *bench, f *Frame) { f.Tree("t", Layout{Height: 220}, tree) })
	b.frame()
	shapes := func() uint64 { return b.c.TextStats().Shapes }
	before := shapes()
	for range 3 {
		b.frame()
	}
	if got := shapes() - before; got != 0 {
		t.Fatalf("a settled tree shaped %d labels", got)
	}
	tree.Scroll.Y = 300 * 22
	b.frame()
	if got := shapes() - before; got > 12 {
		t.Fatalf("scrolling shaped %d labels", got)
	}
	b.frame() // the full cache admits them

	width := func(id string) int { return b.rect(id).Dx() }
	short := width("row 5")
	tree.Roots[5].Label = "row 5 with a longer label"
	before = shapes()
	b.frame()
	if long := width("row 5"); long <= short+50 || shapes()-before != 1 {
		t.Fatalf("a changed label is %d wide after %d, with %d shapes", long, short, shapes()-before)
	}
	one := width("row 7")
	b.width, b.height, b.scale = 800, 800, 2
	b.frame()
	if two := width("row 7"); two < 2*one-4 || two > 2*one+4 {
		t.Fatalf("%d wide at scale 1, %d at 2", one, two)
	}
	tree.Roots = tree.Roots[:10]
	b.frame()
	if n := len(b.c.controls["t"].widths); n != 10 {
		t.Fatalf("%d widths kept for 10 rows", n)
	}
}

func TestASettledTreeAndAreaAreIdle(t *testing.T) {
	tree := &Tree{Roots: append(leaves("r", 50), branch("a", leaf("a/1")))}
	var page Scroll
	c := runCore(t, func(_ *coreBench, f *Frame) {
		f.Scroll("page", Layout{}, &page, func(f *Frame) { f.Tree("t", Layout{Height: 600}, tree) })
	})
	c.onUIThread(func() { tree.Reveal("a/1") })
	c.input(tab(), key(platform.KeyEnd), key(platform.KeyHome), platform.Input{Kind: platform.Wheel, X: 50, Y: 50, Scroll: -2})
	c.waitIdle()
}
