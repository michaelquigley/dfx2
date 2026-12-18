// Package fake provides a controllable backend without native libraries.
package fake

import (
	"errors"
	"sync"

	"github.com/michaelquigley/dfx2/internal/platform"
)

type Window struct {
	Handle   uintptr
	Options  platform.WindowOptions
	Presents int
	Last     platform.Image // a copy, as native retained storage would hold
}

// Backend's hooks and Owner are configured before Open. Hooks execute on the
// test's UI thread; they may Emit events reentrantly. Enqueue and FailWakes are
// safe to call from test control goroutines. The fake deliberately reuses one
// handle: routing must depend on IDs rather than handles.
type Backend struct {
	Owner func() bool
	// BeforeCreate runs at the start of Create, before any refusal, for races
	// against creation that has been admitted but not yet answered.
	BeforeCreate                            func(platform.ID)
	OnCreate                                func(platform.ID)
	OnDestroy                               func(platform.ID)
	BeforePump                              func()
	BeforeRelease                           func()
	AfterEvent                              func(platform.Event)
	OpenError                               error
	PumpErrors                              []error
	CreateError, DestroyError, ReleaseError error
	DelayDestroy                            bool
	// ContentUnsupported mimics a backend without drawing surfaces, and
	// BrowserUnsupported one without browser shells. OnPresent runs before a
	// Present copy and may fail it.
	ContentUnsupported bool
	BrowserUnsupported bool
	// ParentError fails BrowserParent.
	ParentError error
	OnPresent   func(platform.ID, platform.Image) error
	// ReleaseCaptureError fails ReleaseCapture.
	ReleaseCaptureError error

	mu           sync.Mutex
	sink         func(platform.Event)
	windows      map[platform.ID]Window
	events       []item
	changed      chan struct{}
	wakeErrors   []error
	wakes, pumps int
	released     bool
	violations   []string
	releases     map[platform.ID]int
	actionKeys   map[platform.ID][]bool
	cursorZones  map[platform.ID][][]platform.CursorZone
	textInputs   map[platform.ID][]platform.TextInput
	clipboard    Clipboard
}

// Clipboard is the fake system clipboard. Err refuses writes, Empty makes every
// read fail, and Hold keeps replies back until Reply.
type Clipboard struct {
	Text             string
	Err              error
	Empty, Hold      bool
	waiting          []platform.Event
	Writes, Requests int
}

func (b *Backend) Open(sink func(platform.Event)) error {
	if b.OpenError != nil {
		return b.OpenError
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sink = sink
	b.windows = make(map[platform.ID]Window)
	b.changed = make(chan struct{}, 1)
	return nil
}

func (b *Backend) IsOwner() bool { return b.Owner == nil || b.Owner() }

func (b *Backend) Create(id platform.ID, options platform.WindowOptions) error {
	if b.BeforeCreate != nil {
		b.BeforeCreate(id)
	}
	if options.Content == platform.DrawnContent && b.ContentUnsupported ||
		options.Content == platform.BrowserContent && b.BrowserUnsupported {
		return platform.ErrUnsupportedContent
	}
	b.mu.Lock()
	b.windows[id] = Window{Handle: 1, Options: options}
	b.mu.Unlock()
	if b.OnCreate != nil {
		b.OnCreate(id)
	}
	if b.CreateError != nil {
		b.mu.Lock()
		delete(b.windows, id)
		b.mu.Unlock()
	}
	return b.CreateError
}

func (b *Backend) Destroy(id platform.ID) error {
	if b.OnDestroy != nil {
		b.OnDestroy(id)
	}
	if !b.DelayDestroy {
		b.Emit(platform.Event{Kind: platform.Destroyed, Window: id})
	}
	return b.DestroyError
}

func (b *Backend) SetTitle(id platform.ID, title string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	w, ok := b.windows[id]
	if !ok {
		return errors.New("fake: title on absent window")
	}
	w.Options.Title = title
	b.windows[id] = w
	return nil
}

// Present is the fake presentation sink. Use after teardown, on a window
// without content, or after Release is recorded as a violation and rejected.
func (b *Backend) Present(id platform.ID, image platform.Image) error {
	if err := image.Validate(); err != nil {
		return err
	}
	b.mu.Lock()
	w, ok := b.windows[id]
	switch {
	case b.released:
		b.violations = append(b.violations, "present after release")
	case !ok:
		b.violations = append(b.violations, "present after teardown")
	case w.Options.Content != platform.DrawnContent:
		b.violations = append(b.violations, "present on a window without content")
	}
	b.mu.Unlock()
	if b.released || !ok || w.Options.Content != platform.DrawnContent {
		return errors.New("fake: present rejected")
	}
	if b.OnPresent != nil {
		if err := b.OnPresent(id, image); err != nil {
			return err
		}
	}
	copied := image
	copied.Pix = append([]byte(nil), image.Pix...)
	b.mu.Lock()
	defer b.mu.Unlock()
	if w, ok = b.windows[id]; ok {
		w.Presents++
		w.Last = copied
		b.windows[id] = w
	}
	return nil
}

// BrowserParent describes a live browser shell with a placeholder handle.
func (b *Backend) BrowserParent(id platform.ID) (platform.BrowserParent, error) {
	if b.ParentError != nil {
		return platform.BrowserParent{}, b.ParentError
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	w, ok := b.windows[id]
	if !ok || w.Options.Content != platform.BrowserContent {
		b.violations = append(b.violations, "browser parent for a window without a browser shell")
		return platform.BrowserParent{}, errors.New("fake: no browser shell")
	}
	return platform.BrowserParent{Window: id, Handle: w.Handle}, nil
}

// ReleaseCapture records the request; the fake holds no native capture.
func (b *Backend) ReleaseCapture(id platform.ID) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.releases == nil {
		b.releases = make(map[platform.ID]int)
	}
	b.releases[id]++
	return b.ReleaseCaptureError
}

// SetActionKeys records each change of a window's shortcut key interest.
func (b *Backend) SetActionKeys(id platform.ID, on bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.actionKeys == nil {
		b.actionKeys = make(map[platform.ID][]bool)
	}
	b.actionKeys[id] = append(b.actionKeys[id], on)
	return nil
}

// ActionKeys lists one window's SetActionKeys calls in order.
func (b *Backend) ActionKeys(id platform.ID) []bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]bool(nil), b.actionKeys[id]...)
}

// SetCursorZones records each change of a window's cursor zones.
func (b *Backend) SetCursorZones(id platform.ID, zones []platform.CursorZone) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cursorZones == nil {
		b.cursorZones = make(map[platform.ID][][]platform.CursorZone)
	}
	b.cursorZones[id] = append(b.cursorZones[id], append([]platform.CursorZone(nil), zones...))
	return nil
}

// CursorZones lists one window's SetCursorZones calls in order.
func (b *Backend) CursorZones(id platform.ID) [][]platform.CursorZone {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([][]platform.CursorZone(nil), b.cursorZones[id]...)
}

// SetTextInput records each change of a window's text state.
func (b *Backend) SetTextInput(id platform.ID, t platform.TextInput) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.textInputs == nil {
		b.textInputs = make(map[platform.ID][]platform.TextInput)
	}
	b.textInputs[id] = append(b.textInputs[id], t)
	return nil
}

// TextInputs lists one window's SetTextInput calls in order.
func (b *Backend) TextInputs(id platform.ID) []platform.TextInput {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]platform.TextInput(nil), b.textInputs[id]...)
}

// SetClipboard changes the fake clipboard.
func (b *Backend) SetClipboard(change func(*Clipboard)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change(&b.clipboard)
}

func (b *Backend) WriteClipboard(id platform.ID, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.clipboard.Writes++
	if b.clipboard.Err == nil {
		b.clipboard.Text = text
	}
	return b.clipboard.Err
}

// ReadClipboard answers before it returns, as GTK may, unless replies are held.
func (b *Backend) ReadClipboard(id platform.ID, request uint64) error {
	b.mu.Lock()
	c := &b.clipboard
	c.Requests++
	e := platform.Event{Kind: platform.InputReceived, Window: id, Input: platform.Input{Kind: platform.ClipboardText, Request: request, Failed: c.Empty}}
	if !c.Empty {
		e.Input.Text = c.Text
	}
	if c.Hold {
		c.waiting = append(c.waiting, e)
		b.mu.Unlock()
		return nil
	}
	b.mu.Unlock()
	b.Emit(e)
	return nil
}

// Reply queues the oldest held clipboard answer as a native event. It reports
// false when there is none.
func (b *Backend) Reply() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.clipboard.waiting) == 0 {
		return false
	}
	e := b.clipboard.waiting[0]
	b.clipboard.waiting = b.clipboard.waiting[1:]
	b.enqueueLocked(item{event: e})
	return true
}

// CaptureReleases counts ReleaseCapture calls for one window.
func (b *Backend) CaptureReleases(id platform.ID) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.releases[id]
}

// Violations lists rejected presentation uses, for assertions.
func (b *Backend) Violations() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.violations...)
}

// Window returns a copy of one live fake window.
func (b *Backend) Window(id platform.ID) (Window, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	w, ok := b.windows[id]
	return w, ok
}

// Emit delivers on the calling thread, for reentrancy tests. Use Enqueue from
// controllers/workers so that ordinary native delivery happens inside Pump.
func (b *Backend) Emit(e platform.Event) {
	b.mu.Lock()
	if e.Kind == platform.Destroyed {
		delete(b.windows, e.Window)
	}
	sink := b.sink
	b.mu.Unlock()
	sink(e)
	if b.AfterEvent != nil {
		b.AfterEvent(e)
	}
}

// DeliverNext pops the oldest queued event and delivers it on the calling
// thread, as a native loop running inside application code would, consuming
// that event for good. It reports whether an event was queued.
func (b *Backend) DeliverNext() bool {
	b.mu.Lock()
	if len(b.events) == 0 {
		b.mu.Unlock()
		return false
	}
	next := b.events[0]
	b.events = b.events[1:]
	b.mu.Unlock()
	b.deliver(next)
	return true
}

// item is one queued native delivery: an event, or a native callback that
// calls into the core the way a browser's own callbacks do.
type item struct {
	event platform.Event
	call  func()
}

func (b *Backend) deliver(next item) {
	if next.call != nil {
		next.call()
		return
	}
	b.Emit(next.event)
}

func (b *Backend) Enqueue(e platform.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.enqueueLocked(item{event: e})
}

// Call queues f as a native callback: Pump runs it on the UI thread, outside
// any dispatch turn, in order with queued events. Safe from any goroutine.
func (b *Backend) Call(f func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.enqueueLocked(item{call: f})
}

func (b *Backend) enqueueLocked(e item) {
	if b.released {
		panic("fake: event posted after Release")
	}
	b.events = append(b.events, e)
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

// Queued reports events posted but not yet pumped, including wakes.
func (b *Backend) Queued() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.events)
}

func (b *Backend) Wake() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.wakes++
	if len(b.wakeErrors) > 0 {
		err := b.wakeErrors[0]
		b.wakeErrors = b.wakeErrors[1:]
		if err != nil {
			return err
		}
	}
	b.enqueueLocked(item{event: platform.Event{Kind: platform.Wake}})
	return nil
}

func (b *Backend) FailWakes(errs ...error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.wakeErrors = append(b.wakeErrors, errs...)
}

func (b *Backend) Pump() error {
	if b.BeforePump != nil {
		b.BeforePump()
	}
	b.mu.Lock()
	if len(b.PumpErrors) > 0 {
		err := b.PumpErrors[0]
		b.PumpErrors = b.PumpErrors[1:]
		b.mu.Unlock()
		if err != nil {
			return err
		}
	} else {
		b.mu.Unlock()
	}
	for {
		b.mu.Lock()
		if len(b.events) > 0 {
			next := b.events[0]
			b.events = b.events[1:]
			b.pumps++
			b.mu.Unlock()
			b.deliver(next)
			return nil
		}
		changed := b.changed
		b.mu.Unlock()
		<-changed
	}
}

func (b *Backend) Release() error {
	if b.BeforeRelease != nil {
		b.BeforeRelease()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.windows) != 0 {
		panic("fake: Release with live native windows")
	}
	b.released = true
	b.events = nil
	return b.ReleaseError
}

func (b *Backend) Snapshot() (map[platform.ID]Window, int, int, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ws := make(map[platform.ID]Window)
	for id, w := range b.windows {
		ws[id] = w
	}
	return ws, b.wakes, b.pumps, b.released
}
