package ui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/michaelquigley/dfx2/internal/text/gotext"
)

// editor is one text field's editing state, without layout or input. Positions
// are byte offsets in text, always between graphemes.
type editor struct {
	multi    bool
	text     string // what the field shows, with edits the view has yet to see
	returned string // what the last evaluation gave the view
	submit   bool   // Enter ended editing, until the view confirms the draft it meant

	caret, anchor int     // the selection lies between them
	goal          float64 // where Up and Down aim on a line, in physical pixels
	aiming        bool    // goal is set
	scroll        Scroll  // the field's own
	show          bool    // bring the caret into view
	drag          fieldDrag

	undos, redos []edit
	retained     int  // bytes of text in undos
	typing       bool // the next typed text may join the last edit

	rows  []textRow // the lines of split
	split string
	scale float64 // at which the rows were measured
}

// edit is one step of history: at a position, removed gave way to inserted.
type edit struct {
	at                int
	removed, inserted string
	before, after     [2]int // caret and anchor
}

func (e *edit) size() int { return len(e.removed) + len(e.inserted) }

// One field's history. The latest edit is kept whatever its size.
const (
	historyEdits = 200
	historyBytes = 1 << 20
)

// supply replaces the draft with the application's. The caret keeps its place as
// nearly as the new text allows.
func (ed *editor) supply(value string) {
	ed.text, ed.returned, ed.submit = value, value, false
	ed.caret = ed.boundary(ed.caret)
	ed.anchor = ed.caret
	ed.undos, ed.redos, ed.retained = nil, nil, 0
	ed.typing, ed.aiming = false, false
}

func (ed *editor) selection() (from, to int) {
	return min(ed.caret, ed.anchor), max(ed.caret, ed.anchor)
}

// normalize turns text from outside into what a field holds: LF for every kind
// of line break, or in a single-line field a space for each break and tab.
func normalize(value string, multi bool) string {
	value = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(value, "�"))
	if !multi {
		value = strings.NewReplacer("\n", " ", "\t", " ").Replace(value)
	}
	return value
}

// insert replaces the selection, or inserts at the caret. Typing continues the
// edit before it until a new word begins.
func (ed *editor) insert(value string, typed bool) {
	from, to := ed.selection()
	if last := len(ed.undos) - 1; typed && ed.typing && from == to && last >= 0 &&
		ed.undos[last].at+len(ed.undos[last].inserted) == from && !beginsWord(ed.undos[last].inserted, value) {
		e := &ed.undos[last]
		ed.splice(from, from, value)
		e.inserted += value
		e.after = [2]int{ed.caret, ed.caret}
		ed.retained += len(value)
		return
	}
	ed.replace(from, to, value)
	ed.typing = typed
}

func beginsWord(before, value string) bool {
	last, _ := utf8.DecodeLastRuneInString(before)
	first, _ := utf8.DecodeRuneInString(value)
	return unicode.IsSpace(last) && !unicode.IsSpace(first)
}

// replace makes one undoable edit and leaves the caret after it.
func (ed *editor) replace(from, to int, value string) {
	if from == to && value == "" {
		return
	}
	e := edit{at: from, removed: strings.Clone(ed.text[from:to]), inserted: strings.Clone(value), before: [2]int{ed.caret, ed.anchor}}
	ed.splice(from, to, value)
	e.after = [2]int{ed.caret, ed.caret}
	ed.undos, ed.redos, ed.typing = append(ed.undos, e), nil, false
	ed.retained += e.size()
	drop := 0
	for drop < len(ed.undos)-1 && (len(ed.undos)-drop > historyEdits || ed.retained > historyBytes) {
		ed.retained -= ed.undos[drop].size()
		drop++
	}
	ed.undos = slices.Delete(ed.undos, 0, drop)
}

// splice changes the text and puts the caret after value. A combining mark can
// join what surrounds it, so the caret settles on a boundary.
func (ed *editor) splice(from, to int, value string) {
	ed.text = ed.text[:from] + value + ed.text[to:]
	ed.caret = ed.boundaryFrom(from + len(value))
	ed.anchor = ed.caret
	ed.aiming, ed.show = false, true
}

func (ed *editor) undo() {
	last := len(ed.undos) - 1
	if ed.typing = false; last < 0 {
		return
	}
	e := ed.undos[last]
	ed.undos, ed.redos = ed.undos[:last], append(ed.redos, e)
	ed.retained -= e.size()
	ed.splice(e.at, e.at+len(e.inserted), e.removed)
	ed.caret, ed.anchor = e.before[0], e.before[1]
}

func (ed *editor) redo() {
	last := len(ed.redos) - 1
	if ed.typing = false; last < 0 {
		return
	}
	e := ed.redos[last]
	ed.redos, ed.undos = ed.redos[:last], append(ed.undos, e)
	ed.retained += e.size()
	ed.splice(e.at, e.at+len(e.removed), e.inserted)
	ed.caret, ed.anchor = e.after[0], e.after[1]
}

// move takes the caret to a position, with the selection's anchor left behind if
// extend is set.
func (ed *editor) move(to int, extend bool) {
	ed.caret = to
	if !extend {
		ed.anchor = to
	}
	ed.typing, ed.aiming, ed.show = false, false, true
}

// line is the extent of the line around a position, without its line break.
func (ed *editor) line(at int) (start, end int) {
	start = strings.LastIndexByte(ed.text[:at], '\n') + 1
	if end = strings.IndexByte(ed.text[at:], '\n'); end < 0 {
		return start, len(ed.text)
	}
	return start, at + end
}

// boundary is the last grapheme boundary at or before a position.
func (ed *editor) boundary(at int) int {
	at = min(at, len(ed.text))
	start, end := ed.line(at)
	last := start
	for _, stop := range gotext.Graphemes(ed.text[start:end]) {
		if start+stop > at {
			break
		}
		last = start + stop
	}
	return last
}

// boundaryFrom is the first at or after it.
func (ed *editor) boundaryFrom(at int) int {
	if last := ed.boundary(at); last < at {
		return ed.next(last)
	}
	return at
}

// next and previous are the neighboring grapheme boundaries. A line break is one
// grapheme.
func (ed *editor) next(at int) int {
	_, end := ed.line(at)
	if at == end {
		return min(at+1, len(ed.text))
	}
	return at + gotext.Graphemes(ed.text[at:end])[0]
}

func (ed *editor) previous(at int) int {
	start, _ := ed.line(at)
	if at == start {
		return max(at-1, 0)
	}
	stops := gotext.Graphemes(ed.text[start:at])
	if len(stops) < 2 {
		return start
	}
	return start + stops[len(stops)-2]
}

// nextWord is the start of the next word, or the end of the line on the way
// there. previousWord is the start of this word or the one before.
func (ed *editor) nextWord(at int) int {
	_, end := ed.line(at)
	if at == end {
		return min(at+1, len(ed.text))
	}
	for i, s := range gotext.Segments(ed.text[at:end]) {
		if i > 0 && !s.Space {
			return at + s.Start
		}
	}
	return end
}

func (ed *editor) previousWord(at int) int {
	start, _ := ed.line(at)
	if at == start {
		return max(at-1, 0)
	}
	segments := gotext.Segments(ed.text[start:at])
	for i := len(segments) - 1; i >= 0; i-- {
		if !segments[i].Space {
			return start + segments[i].Start
		}
	}
	return start
}

// word is the segment around the grapheme at a position.
func (ed *editor) word(at int) (from, to int) {
	start, end := ed.line(at)
	from, to = start, start
	for _, s := range gotext.Segments(ed.text[start:end]) {
		from, to = start+s.Start, start+s.End
		if at < to {
			break
		}
	}
	return from, to
}

// textRow is one line of a field's text, its break left out, and its measured
// width in physical pixels, or -1.
type textRow struct{ start, end, width int }

// lines splits the text. Lines an edit left alone keep their widths.
func (ed *editor) lines() []textRow {
	if ed.rows != nil && ed.split == ed.text {
		return ed.rows
	}
	was, before := ed.rows, ed.split
	rows := make([]textRow, 0, max(len(was), 1))
	for start := 0; ; {
		end := strings.IndexByte(ed.text[start:], '\n')
		if end < 0 {
			rows = append(rows, textRow{start, len(ed.text), -1})
			break
		}
		rows = append(rows, textRow{start, start + end, -1})
		start += end + 1
	}
	same := func(i, j int) bool {
		if before[was[i].start:was[i].end] != ed.text[rows[j].start:rows[j].end] {
			return false
		}
		rows[j].width = was[i].width
		return true
	}
	shared, kept := min(len(was), len(rows)), 0
	for kept < shared && same(kept, kept) {
		kept++
	}
	for back := 1; back <= shared-kept && same(len(was)-back, len(rows)-back); back++ {
	}
	ed.rows, ed.split = rows, ed.text
	return rows
}

// rowAt is the index of the line that holds a position.
func (ed *editor) rowAt(at int) int {
	i, found := slices.BinarySearchFunc(ed.lines(), at, func(r textRow, at int) int { return r.start - at })
	if found {
		return i
	}
	return i - 1
}
