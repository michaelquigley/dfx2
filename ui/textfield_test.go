package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// typed is committed text, as a backend delivers ordinary typing.
func typed(s string) platform.Input { return platform.Input{Kind: platform.TextCommitted, Text: s} }

// word types text one character at a time.
func word(s string) (in []platform.Input) {
	for _, r := range s {
		in = append(in, typed(string(r)))
	}
	return in
}

func shifted(k platform.Key) platform.Input {
	return platform.Input{Kind: platform.KeyDown, Key: k, Modifiers: platform.ModShift}
}

func controlled(k platform.Key) platform.Input {
	return platform.Input{Kind: platform.KeyDown, Key: k, Modifiers: platform.ModControl}
}

// fieldBench adds a clipboard to a window, and records what fields report.
type fieldBench struct {
	*bench
	clip            string
	refuse, silent  bool
	writes, request int
}

func newFieldBench(t *testing.T, draw func(b *fieldBench, f *Frame)) *fieldBench {
	t.Helper()
	b := &fieldBench{bench: &bench{t: t, width: 400, height: 400, scale: 1}}
	b.c = testContent(t, func(f *Frame) { draw(b, f) })
	b.c.clipboard = clipboard{write: func(text string) bool {
		if b.writes++; !b.refuse {
			b.clip = text
		}
		return !b.refuse
	}, read: func(request uint64) {
		b.request = int(request)
		if !b.silent {
			b.queue = append(b.queue, b.reply(b.clip)) // the core puts an answer first; these benches queue nothing behind it
		}
	}}
	b.frame()
	b.run(focusGained)
	return b
}

func (b *fieldBench) reply(text string) platform.Input {
	return platform.Input{Kind: platform.ClipboardText, Request: uint64(b.request), Text: text, Failed: text == ""}
}

func (b *fieldBench) run(inputs ...platform.Input) {
	b.t.Helper()
	b.send(inputs...)
	b.settle()
	b.frame()
}

func (b *fieldBench) input(f *Frame, key string, value *string) {
	out, changed := f.Input(key, key, *value)
	if changed {
		b.commands = append(b.commands, fmt.Sprintf("%s=%q", key, out))
		*value = out
	}
}

func (b *fieldBench) submit(f *Frame, key string, value *string) {
	out, changed, submitted := f.InputWithSubmit(key, key, *value)
	if changed {
		b.commands = append(b.commands, fmt.Sprintf("%s=%q", key, out))
		*value = out
	}
	if submitted {
		b.commands = append(b.commands, fmt.Sprintf("%s submitted %q", key, out))
	}
}

// shows checks a field's text and selection, written with | at the caret and ^
// at the anchor where they differ.
func (b *fieldBench) shows(key, want string) {
	b.t.Helper()
	ed := b.c.controls[key].edit
	caret, anchor := ed.caret, ed.anchor
	got := ed.text[:caret] + "|" + ed.text[caret:]
	if anchor > caret {
		got = ed.text[:caret] + "|" + ed.text[caret:anchor] + "^" + ed.text[anchor:]
	} else if anchor < caret {
		got = ed.text[:anchor] + "^" + ed.text[anchor:caret] + "|" + ed.text[caret:]
	}
	if got != want {
		b.t.Fatalf("%s shows %q, want %q", key, got, want)
	}
}

func TestInputTakesATabAndABurstOfTyping(t *testing.T) {
	first, second := "one", ""
	b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.input(f, "a", &first); b.input(f, "b", &second) })
	b.run(tab())
	b.shows("a", "^one|")
	b.run(append([]platform.Input{tab()}, append(word("go"), key(platform.KeySpace), typed(" "), keyUp(platform.KeySpace), typed("now"))...)...)
	b.want(`b="go now"`)
	b.shows("a", "^one|")
	b.run(key(platform.KeySelectAll), typed("x"), key(platform.KeyUndo))
	b.shows("b", "^go now|")
	b.want(`b="go now"`) // replaced and restored before the view looked
	b.run(escape())
	if b.c.focus != "" {
		t.Fatalf("Escape left focus on %q", b.c.focus)
	}
	b.run(word("zz")...)
	b.want(`b="go now"`)
}

func TestEnterSubmitsTheTextAndLeaves(t *testing.T) {
	name := "user"
	b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.submit(f, "name", &name) })
	b.c.fallback = NewActionRegistry()
	b.c.fallback.MustRegister("quit", "Ctrl+Q", func() { b.commands = append(b.commands, "quit with "+name) })
	b.run(tab(), key(platform.KeyEnd), ctrl('Q'), typed("s"), enter(), held(enter()), ctrl('Q'))
	b.want(`name="users"`, `name submitted "users"`, "quit with users")
	b.commands = nil
	b.run(tab(), enter(), held(enter()), held(enter())) // unchanged text submits too, once
	b.want(`name submitted "users"`)
	b.commands = nil
	b.run(tab(), held(enter()), escape(), tab(), tab(), platform.Input{Kind: platform.FocusLost}, focusGained)
	b.want()
}

func TestAReplacedDraftDropsTheEditAndTheSubmission(t *testing.T) {
	name, replace := "user", false
	b := newFieldBench(t, func(b *fieldBench, f *Frame) {
		if replace {
			name, replace = "other", false
		}
		b.submit(f, "name", &name)
	})
	b.c.fallback = NewActionRegistry()
	b.c.fallback.MustRegister("quit", "Ctrl+Q", func() { b.commands = append(b.commands, "quit") })
	b.run(tab())
	target := b.c.target
	replace = true
	b.run(typed("x"), enter(), ctrl('Q'))
	b.want()
	b.shows("name", "o|ther")
	if b.c.focus != "name" || b.c.target == target {
		t.Fatalf("focus %q, target %d", b.c.focus, b.c.target)
	}
	b.run(platform.Input{Kind: platform.TextCommitted, Text: "late", Composed: true, Target: target}, key(platform.KeyUndo))
	b.want()
	b.run(platform.Input{Kind: platform.TextCommitted, Text: "日本", Composed: true, Target: b.c.target}, key(platform.KeyUndo))
	b.want()
	b.run(platform.Input{Kind: platform.TextCommitted, Text: "日本", Composed: true, Target: b.c.target})
	b.want(`name="o日本ther"`)
}

// The button runs before the field's draft is selected, so typing replaces the
// draft it restored.
func TestAButtonThenTabThenTyping(t *testing.T) {
	draft, submitted := "zed", "zed"
	b := newFieldBench(t, func(b *fieldBench, f *Frame) {
		if f.Button("reset", "Reset") {
			draft, submitted = "user", "user"
		}
		b.submit(f, "name", &draft)
	})
	x, y := b.center("reset")
	b.run(down(x, y), up(x, y), tab(), typed("x"))
	b.want(`name="x"`)
	if submitted != "user" {
		t.Fatal("not reset")
	}
}

func TestEditingKeys(t *testing.T) {
	for _, c := range []struct {
		text string
		keys []platform.Input
		want string
	}{
		{"one two", []platform.Input{key(platform.KeyArrowLeft)}, "|one two"},
		{"one two", []platform.Input{key(platform.KeyArrowRight)}, "one two|"},
		{"one two", []platform.Input{key(platform.KeyEnd), shifted(platform.KeyArrowLeft), shifted(platform.KeyArrowLeft)}, "one t|wo^"},
		{"one two", []platform.Input{key(platform.KeyHome), controlled(platform.KeyArrowRight)}, "one |two"},
		{"one  two", []platform.Input{key(platform.KeyEnd), controlled(platform.KeyArrowLeft)}, "one  |two"},
		{"one two ", []platform.Input{key(platform.KeyEnd), controlled(platform.KeyBackspace)}, "one |"},
		{"one two", []platform.Input{key(platform.KeyHome), controlled(platform.KeyDelete)}, "|two"},
		{"éx", []platform.Input{key(platform.KeyHome), key(platform.KeyArrowRight)}, "é|x"},
		{"éx", []platform.Input{key(platform.KeyHome), key(platform.KeyDelete)}, "|x"},
		{"aé", []platform.Input{key(platform.KeyEnd), key(platform.KeyBackspace)}, "a|"},
		{"fin", []platform.Input{key(platform.KeyHome), key(platform.KeyArrowRight)}, "f|in"},
		{"one", []platform.Input{key(platform.KeyHome), typed("a")}, "a|one"},
		{"one", []platform.Input{key(platform.KeyArrowRight), typed("a")}, "onea|"},
		{"one two", []platform.Input{key(platform.KeyEnd), shifted(platform.KeyHome), key(platform.KeyBackspace)}, "|"},
	} {
		text := c.text
		b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.input(f, "a", &text) })
		b.run(append([]platform.Input{tab()}, c.keys...)...)
		b.shows("a", c.want)
	}
}

func TestUndoGroupsTypingByWord(t *testing.T) {
	a, other := "", "q"
	b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.input(f, "a", &a); b.input(f, "b", &other) })
	b.c.fallback = NewActionRegistry()
	b.c.fallback.MustRegister("undo", "Ctrl+Z", func() { b.commands = append(b.commands, "app undo") })
	undo := widgetKey(platform.KeyUndo, 0)
	undo.Modifiers, undo.Chord = platform.ModControl, platform.Chord{Key: 'Z', Modifiers: platform.ModControl}
	b.run(tab())
	for _, in := range word("one two") {
		b.run(in) // a frame between keys changes nothing
	}
	b.run(tab(), typed("z"), tab())
	b.shows("a", "^one two|")
	for _, want := range []string{"one |", "|", "|"} {
		b.run(undo)
		b.shows("a", want)
	}
	b.run(key(platform.KeyRedo))
	b.shows("a", "one |")
	b.run(typed("x"), key(platform.KeyRedo))
	b.shows("a", "one x|")
	b.commands = nil
	b.run(escape(), undo)
	b.want("app undo")
	if b.run(); other != "z" {
		t.Fatalf("b is %q", other)
	}
}

func TestClipboardKeys(t *testing.T) {
	text := "one two"
	b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.input(f, "a", &text) })
	b.run(tab(), key(platform.KeyEnd), key(platform.KeyCut), key(platform.KeyCopy))
	if b.writes != 0 {
		t.Fatal("wrote an empty selection")
	}
	b.refuse = true
	b.run(controlled(platform.KeyArrowLeft), shifted(platform.KeyEnd), key(platform.KeyCut))
	b.shows("a", "one ^two|")
	b.refuse = false
	b.run(key(platform.KeyCut))
	b.shows("a", "one |")
	b.clip = "x\r\ny\tz\rw"
	b.run(key(platform.KeyPaste))
	b.shows("a", "one x y z w|")
	b.run(key(platform.KeyUndo))
	b.shows("a", "one |")
	b.clip = ""
	b.run(key(platform.KeySelectAll), key(platform.KeyPaste))
	b.shows("a", "^one |")
	b.want(`a="one "`, `a="one x y z w"`, `a="one "`)
}

func TestPointerPlacesTheCaretAndSelects(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 2} {
		text := "office éclair  end"
		b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.input(f, "a", &text) })
		b.scale = scale
		b.width, b.height = int(400*scale), int(400*scale)
		b.frame()
		h := b.c.fieldAt("a")
		b.c.text.BeginFrame()
		l, err := b.c.shapeLine(text, scale)
		b.c.text.EndFrame()
		if err != nil {
			t.Fatal(err)
		}
		y := float64(h.at.Y+h.row/2) / scale
		at := func(i int) float64 { return (float64(h.at.X) + l.x(i)) / scale }
		last := -1.0
		for i := 0; i <= len(text); i = b.c.controls["a"].edit.next(i) {
			if at(i) <= last {
				t.Fatalf("scale %g: no room before byte %d", scale, i)
			}
			last = at(i)
			b.run(down(at(i), y), up(at(i), y))
			if ed := b.c.controls["a"].edit; ed.caret != i || ed.anchor != i {
				t.Fatalf("scale %g: press at %d put the caret at %d", scale, i, ed.caret)
			}
			if i == len(text) {
				break
			}
		}
		b.run(down(at(1), y), motion(at(4), y), up(at(4), y))
		b.shows("a", "o^ffi|ce éclair  end")
		shift := down(at(7), y)
		shift.Modifiers = platform.ModShift
		b.run(shift, up(at(7), y))
		b.shows("a", "o^ffice |éclair  end")
		middle := (at(1) + at(2)) / 2
		twice := platform.Input{Kind: platform.DoubleClick, Button: platform.ButtonLeft, X: middle, Y: y}
		b.run(down(middle, y), up(middle, y), down(middle, y), twice)
		b.shows("a", "^office| éclair  end")
		b.run(motion(at(10), y))
		b.shows("a", "^office éclair|  end")
		b.run(up(at(10), y))
	}
}

func TestALongLineScrollsWithTheCaretAndTheDrag(t *testing.T) {
	text := strings.Repeat("word ", 40)
	b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.input(f, "a", &text) })
	b.run(tab(), key(platform.KeyEnd))
	h := b.c.fieldAt("a")
	if h.offset[0] != h.limit[0] || h.limit[0] == 0 || !b.c.last.caret.In(h.view) {
		t.Fatalf("offset %v of %v, caret %v in %v", h.offset, h.limit, b.c.last.caret, h.view)
	}
	b.run(key(platform.KeyHome))
	if h = b.c.fieldAt("a"); h.offset[0] != 0 {
		t.Fatalf("offset %v", h.offset)
	}
	y := float64(h.view.Min.Y + 5)
	b.send(down(float64(h.view.Min.X), y), motion(float64(h.view.Max.X+40), y))
	b.frame()
	for i := 0; b.c.scrolling; i++ {
		if i > 2000 {
			t.Fatal("scrolls for ever")
		}
		b.now += 16_000_000
		b.frame()
	}
	if ed := b.c.controls["a"].edit; ed.caret != len(text) || ed.anchor != 0 {
		t.Fatalf("selected %d to %d of %d", ed.anchor, ed.caret, len(text))
	}
	b.run(up(float64(h.view.Max.X+40), y))
}

// Escape and focus loss end a paste at once and take what waited with it, and a
// late answer does nothing.
func TestACanceledPasteDropsWhatWaited(t *testing.T) {
	for _, end := range []platform.Input{escape(), {Kind: platform.FocusLost}} {
		text := "one"
		b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.submit(f, "a", &text) })
		b.silent = true
		b.run(tab(), key(platform.KeyPaste))
		if b.c.paste == nil {
			t.Fatal("no paste waits")
		}
		b.run(end)
		if b.c.paste != nil || (b.c.focus == "a") != (end.Kind == platform.FocusLost) {
			t.Fatalf("after %+v: paste %+v, focus %q", end, b.c.paste, b.c.focus)
		}
		b.run(b.reply("late"))
		b.want()
	}
}

func TestInputCheckedOutsideItsFrameAndKey(t *testing.T) {
	for what, draw := range map[string]func(f *Frame){
		"empty key": func(f *Frame) { f.Input("", "x", "") },
		"twice":     func(f *Frame) { f.Input("a", "x", ""); f.InputWithSubmit("a", "x", "") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", what)
				}
			}()
			c := testContent(t, draw)
			frame(t, c, request(0, 100, 100, 1))
		}()
	}
}

func (b *fieldBench) multiline(f *Frame, key string, layout Layout, value *string) {
	out, changed := f.InputMultiline(key, layout, *value)
	if changed {
		b.commands = append(b.commands, fmt.Sprintf("%s=%q", key, out))
		*value = out
	}
}

func newMultiline(t *testing.T, text *string) *fieldBench {
	return newFieldBench(t, func(b *fieldBench, f *Frame) {
		b.multiline(f, "m", Layout{Height: 120}, text)
		f.Button("after", "After")
	})
}

func TestMultilineEditing(t *testing.T) {
	for _, c := range []struct {
		text string
		keys []platform.Input
		want string
	}{
		{"one\ntwo", nil, "|one\ntwo"},
		{"one\ntwo", []platform.Input{key(platform.KeyEnd), enter(), held(enter()), typed("x")}, "one\n\nx|\ntwo"},
		{"one\ntwo", []platform.Input{key(platform.KeyEnd), key(platform.KeyArrowRight)}, "one\n|two"},
		{"one\ntwo", []platform.Input{key(platform.KeyEnd), key(platform.KeyDelete)}, "one|two"},
		{"a\n\nb", []platform.Input{key(platform.KeyArrowDown), key(platform.KeyArrowDown), key(platform.KeyBackspace)}, "a\n|b"},
		{"long line\nx\nlong line", []platform.Input{key(platform.KeyEnd), key(platform.KeyArrowDown), key(platform.KeyArrowDown)}, "long line\nx\nlong line|"},
		{"long line\nx\nlong line", []platform.Input{key(platform.KeyEnd), shifted(platform.KeyArrowDown)}, "long line^\nx|\nlong line"},
		{"one\ntwo\n", []platform.Input{controlled(platform.KeyEnd), typed("x")}, "one\ntwo\nx|"},
		{"one\ntwo", []platform.Input{key(platform.KeyArrowUp)}, "|one\ntwo"},
		{"a  \nb", []platform.Input{key(platform.KeyEnd), typed("\t")}, "a  \t|\nb"},
		{"one\ntwo", []platform.Input{controlled(platform.KeyArrowRight), controlled(platform.KeyArrowRight), controlled(platform.KeyArrowRight)}, "one\ntwo|"},
		{"one\ntwo", []platform.Input{key(platform.KeyEnd), enter(), typed("x"), key(platform.KeyUndo)}, "one\n|\ntwo"},
	} {
		text := c.text
		b := newMultiline(t, &text)
		b.run(append([]platform.Input{tab()}, c.keys...)...)
		b.shows("m", c.want)
	}
}

func TestMultilineLeavesByTabAndKeepsItsCaret(t *testing.T) {
	text := "one\ntwo"
	b := newMultiline(t, &text)
	b.run(tab(), key(platform.KeyArrowDown), typed("x"), tab())
	b.want(`m="one\nxtwo"`)
	if b.c.focus != "after" {
		t.Fatalf("focus on %q", b.c.focus)
	}
	b.run(shiftTab())
	b.shows("m", "one\nx|two")
	b.clip = "a\r\n\tb\r"
	b.run(key(platform.KeyPaste))
	b.shows("m", "one\nxa\n\tb\n|two")
	b.run(key(platform.KeyUndo), key(platform.KeySelectAll), key(platform.KeyCopy))
	if b.clip != "one\nxtwo" {
		t.Fatalf("copied %q", b.clip)
	}
}

func TestMultilineScrolls(t *testing.T) {
	var lines []string
	for i := range 60 {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	lines[30] = strings.Repeat("long ", 60)
	text := strings.Join(lines, "\n")
	b := newMultiline(t, &text)
	ed := b.c.controls["m"].edit
	b.run(tab(), key(platform.KeyPageDown))
	h := b.c.fieldAt("m")
	if page := h.view.Dy()/h.row - 1; ed.rowAt(ed.caret) != page {
		t.Fatalf("Page Down went to line %d, want %d", ed.rowAt(ed.caret), page)
	}
	// Reading leaves the caret alone, and typing comes back to it.
	caret := ed.caret
	x, y := b.center("m")
	b.run(wheel(x, y, -10, 0))
	if h = b.c.fieldAt("m"); h.offset[axisY] == 0 || ed.caret != caret || b.c.last.caret.In(h.view) && b.c.last.caret.Dy() > 1 && h.offset[axisY] < h.row {
		t.Fatalf("offset %v, caret %d", h.offset, ed.caret)
	}
	b.run(typed("x"))
	h = b.c.fieldAt("m")
	if !b.c.last.caret.In(h.view) || ed.caret != caret+1 {
		t.Fatalf("caret %v outside %v", b.c.last.caret, h.view)
	}
	b.run(controlled(platform.KeyEnd))
	if h = b.c.fieldAt("m"); h.offset[axisY] != h.limit[axisY] {
		t.Fatalf("offset %v of %v", h.offset, h.limit)
	}
	for range 29 {
		b.run(key(platform.KeyArrowUp))
	}
	b.run(key(platform.KeyEnd))
	if h = b.c.fieldAt("m"); h.offset[axisX] < h.limit[axisX]-1 || h.limit[axisX] == 0 {
		t.Fatalf("offset %v of %v", h.offset, h.limit)
	}
	b.run(key(platform.KeyHome))
	if h = b.c.fieldAt("m"); h.offset[axisX] != 0 {
		t.Fatalf("Home left offset %v", h.offset)
	}
	// A selection dragged past the bottom scrolls to the end and stops there.
	b.run(controlled(platform.KeyHome))
	h = b.c.fieldAt("m")
	left, bottom := float64(h.at.X), float64(h.view.Max.Y)
	b.send(down(left, float64(h.at.Y+2)), motion(left+500, bottom+200))
	b.frame()
	for i := 0; b.c.scrolling; i++ {
		if i > 2000 {
			t.Fatal("scrolls for ever")
		}
		b.now += 16_000_000
		b.frame()
	}
	if h = b.c.fieldAt("m"); ed.anchor != 0 || ed.caret != len(ed.text) || h.offset[axisY] != h.limit[axisY] {
		t.Fatalf("selected %d to %d of %d, offset %v", ed.anchor, ed.caret, len(ed.text), h.offset)
	}
	b.run(up(left, bottom+200))
	if b.c.scrolling {
		t.Fatal("still scrolling")
	}
}

// A field scrolled wholly out of sight comes back before anything edits it.
func TestAHiddenFieldIsShownFirst(t *testing.T) {
	name := "user"
	var at Scroll
	b := newFieldBench(t, func(b *fieldBench, f *Frame) {
		f.Scroll("s", Layout{Height: 200}, &at, func(f *Frame) {
			b.submit(f, "name", &name)
			f.Column(Layout{Height: 900}, func(*Frame) {})
		})
	})
	b.c.fallback = NewActionRegistry()
	b.c.fallback.MustRegister("view", "Ctrl+2", func() { b.commands = append(b.commands, "view") })
	hide := func() {
		t.Helper()
		at.Y = 600
		b.frame()
		if _, shown := b.c.editing(); shown || b.c.focus != "s/name" {
			t.Fatalf("shown %t, focus %q", shown, b.c.focus)
		}
	}
	b.run(tab(), key(platform.KeyEnd))
	hide()
	b.run(enter(), held(enter()), held(enter()))
	b.want()
	if at.Y != 0 {
		t.Fatalf("at %v", at)
	}
	b.run(enter())
	b.want(`name submitted "user"`)
	b.commands = nil
	b.run(tab(), key(platform.KeyEnd))
	hide()
	b.run(typed("x"), held(typed("x")), held(typed("x")))
	b.want()
	b.shows("s/name", "user|")
	b.run(typed("x"))
	b.want(`name="userx"`)
	b.commands = nil
	hide()
	b.run(escape(), ctrl('2'))
	b.want("view")
}

func TestLinesKeepTheWidthsAnEditLeaves(t *testing.T) {
	ed := &editor{multi: true, text: "a\nb\nc\nd"}
	measured := func() (n int) {
		rows := ed.lines()
		for i := range rows {
			if rows[i].width >= 0 {
				n++
			}
			rows[i].width = i
		}
		return n
	}
	measured()
	ed.caret, ed.anchor = 2, 2
	ed.insert("x\ny", false)
	if n := measured(); n != 3 || len(ed.rows) != 5 {
		t.Fatalf("%d of %d lines kept their width", n, len(ed.rows))
	}
	ed.undo()
	if n := measured(); n != 3 || ed.text != "a\nb\nc\nd" {
		t.Fatalf("%d lines kept their width in %q", n, ed.text)
	}
}

func TestHistoryIsBounded(t *testing.T) {
	ed := &editor{}
	for range 3 * historyEdits {
		ed.insert("x", false)
	}
	if len(ed.undos) != historyEdits || ed.retained != historyEdits {
		t.Fatalf("%d edits, %d bytes", len(ed.undos), ed.retained)
	}
	ed.insert(strings.Repeat("y", 2*historyBytes), false)
	if len(ed.undos) != 1 {
		t.Fatalf("%d edits beside a huge one", len(ed.undos))
	}
	if ed.undo(); ed.text != strings.Repeat("x", 3*historyEdits) || ed.retained != 0 {
		t.Fatalf("%d left, %d retained", len(ed.text), ed.retained)
	}
}

// Every grapheme takes room where it is drawn, whichever way it runs, and a
// press on it finds it.
func TestAShapedLineMapsPositionsBothWays(t *testing.T) {
	text := "ab שלום\tcd  "
	b := newFieldBench(t, func(b *fieldBench, f *Frame) {})
	b.c.text.BeginFrame()
	defer b.c.text.EndFrame()
	for _, scale := range []float64{1, 1.5} {
		l, err := b.c.shapeLine(text, scale)
		if err != nil {
			t.Fatal(err)
		}
		total := 0.0
		for _, s := range l.stops {
			total += s.right - s.left
			if _, grapheme := l.locate((s.left + s.right) / 2); s.right <= s.left || grapheme != s.from {
				t.Errorf("scale %g: stop %+v found at %d", scale, s, grapheme)
			}
			leading, trailing := s.left+0.1, s.right-0.1
			if s.rtl {
				leading, trailing = trailing, leading
			}
			if at, _ := l.locate(leading); at != s.from {
				t.Errorf("scale %g: before %+v is %d", scale, s, at)
			}
			if at, _ := l.locate(trailing); at != s.to {
				t.Errorf("scale %g: after %+v is %d", scale, s, at)
			}
		}
		if diff := total - l.width; diff > 0.1 || diff < -0.1 {
			t.Errorf("scale %g: graphemes cover %g of %g", scale, total, l.width)
		}
		covered := 0.0
		for _, span := range l.spans(0, len(text)) {
			covered += span[1] - span[0]
		}
		if diff := covered - l.width; diff > 0.1 || diff < -0.1 {
			t.Errorf("scale %g: selecting the line covers %g of %g", scale, covered, l.width)
		}
	}
}

// rewriting types into a field whose application keeps rule(old, proposed), one
// key a batch or all in one.
func rewriting(t *testing.T, keys []platform.Input, burst bool, rule func(old, proposed string) string) (string, []string) {
	value := ""
	b := newFieldBench(t, func(b *fieldBench, f *Frame) {
		out, changed, submitted := f.InputWithSubmit("f", "F", value)
		if changed {
			value = rule(value, out)
		}
		if submitted {
			b.commands = append(b.commands, "submit "+value)
		}
	})
	b.run(tab())
	if burst {
		b.run(keys...)
	} else {
		for i, in := range keys {
			if in.Kind == 0 {
				continue
			}
			b.send(in)
			b.frame()
			if i+1 < len(keys) {
				b.send(keys[i+1]) // before the follow-up frame, which takes no input
				keys[i+1] = platform.Input{}
			}
			b.settle()
		}
	}
	b.settle()
	return value, b.commands
}

// A field reports one proposed draft per evaluation, which the application takes,
// transforms or rejects whole, and the next key meets what it kept.
func TestTheApplicationTakesTransformsOrRejectsEachDraft(t *testing.T) {
	upper := func(_, proposed string) string { return strings.ToUpper(proposed) }
	digits := func(old, proposed string) string {
		if strings.Trim(proposed, "0123456789") != "" {
			return old
		}
		return proposed
	}
	for _, c := range []struct {
		name  string
		keys  []platform.Input
		burst bool
		rule  func(string, string) string
		want  string
	}{
		{"uppercase, a key at a time", word("abcd"), false, upper, "ABCD"},
		{"uppercase, in one burst", word("abcd"), true, upper, "ABCD"},
		{"digits, a key at a time", word("1x2"), false, digits, "12"},
		{"digits, a burst is rejected whole", word("1x2"), true, digits, ""},
		{"undo takes back the typing of a word", append(word("12"), key(platform.KeyUndo)), false, digits, ""},
	} {
		if got, _ := rewriting(t, c.keys, c.burst, c.rule); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// Changed and submitted together: the application takes the draft first.
	if got, commands := rewriting(t, append(word("ab"), enter()), true, upper); got != "AB" || strings.Join(commands, ",") != "submit AB" {
		t.Errorf("submitted %q: %q", got, commands)
	}
}

// Moving the caret and submitting an unchanged draft report nothing to reread.
func TestOnlyAReportedDraftAsksForAnotherFrame(t *testing.T) {
	value := "abc"
	b := newFieldBench(t, func(b *fieldBench, f *Frame) { b.submit(f, "f", &value) })
	b.run(tab())
	for _, in := range []platform.Input{key(platform.KeyHome), key(platform.KeyArrowRight), enter()} {
		b.send(in)
		b.frame()
		if b.reread {
			t.Fatalf("%v asked for a reread", in.Key)
		}
	}
	b.send(tab(), typed("x"))
	b.frame()
	b.frame()
	if b.reread || len(b.queue) != 0 {
		t.Fatalf("the reread frame asked for another: queue %d, reread %t", len(b.queue), b.reread)
	}
}
