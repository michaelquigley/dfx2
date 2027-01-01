package appcore

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/michaelquigley/dfx2/internal/platform"
)

// frameInterval paces active animation with one-shot deadlines from monotonic
// time. It is not a claim of display refresh synchronization.
const frameInterval = time.Second / 60

// Content is the private bridge between a window and the UI package. Every
// method runs on the UI thread inside a guarded dispatch turn, never from a
// window's own native notification. On Win32 that turn may be delivered from
// inside a native size/move loop, by the application dispatch window's timer.
type Content interface {
	// Frame evaluates the view once and renders it. The returned image is only
	// borrowed until Present returns; Animate requests another paced frame.
	Frame(FrameRequest) (FrameResult, error)
	// Release runs once, after native teardown has been acknowledged, so no
	// native use of the window's content remains.
	Release()
}

type FrameRequest struct {
	Now      time.Time // monotonic, sampled at frame start
	Surface  platform.Surface
	Sequence uint64 // this window's frame counter
	// Input is a copy of the window's queued events, oldest first. InputLost
	// reports that the queue overflowed since the last frame: events were
	// discarded, so any active gesture must be canceled.
	Input     []platform.Input
	InputLost bool
}

type FrameResult struct {
	Image   platform.Image
	Animate bool
	// Consumed counts the Input prefix this frame processed; the rest waits for
	// a later frame. It must be positive when Input is not empty and Waiting is
	// not set, so queued input always makes progress.
	Consumed int
	// Waiting reports that the next event needs a node canvas layout that did not
	// exist until this frame: the user or the application moved the canvas's view
	// after it was last recorded. The event may then be the first, with nothing consumed.
	Waiting bool
	// ReleaseCapture asks the backend to end native pointer capture, because a
	// gesture ended without a button-up edge.
	ReleaseCapture bool
	// ActionKeys reports whether actions are attached after this frame, so the
	// backend delivers shortcut keys; see platform.Backend.SetActionKeys.
	ActionKeys bool
	// CursorZones are the areas of this frame that want another pointer shape;
	// see platform.Backend.SetCursorZones.
	CursorZones []platform.CursorZone
	// TextInput is how the backend handles text after this frame; see
	// platform.Backend.SetTextInput.
	TextInput platform.TextInput
	// Reread asks for one more frame that lends no input, because the view has
	// reported a text draft or graph edits, which the application may accept, change
	// or reject. Queued input waits until that frame has read what the application
	// kept.
	Reread bool
	// Awaiting is the clipboard read that later input waits for, or zero. While
	// it is set, the core keeps that input back and lends none of it.
	Awaiting uint64
}

// inputLimit bounds one window's queued input. Overflow cancels rather than
// blocks: native callbacks can never wait for the UI thread that runs them.
const inputLimit = 256

// attachment is one window's scheduling state machine. All fields are guarded
// by App.mu; impl is called only outside it.
type attachment struct {
	impl                 Content
	surface              platform.Surface
	generation, consumed uint64    // invalidations requested / rendered
	deadline             time.Time // next animation frame; zero when settled
	frames               uint64
	rendering            bool
	input                []platform.Input
	inputLent            int                   // leading input events lent to the frame in progress
	inputLost            bool                  // overflow discarded events since the last frame
	overflows, logged    uint64                // overflows, and how many the supervisor has reported
	actionKeys           bool                  // what the backend was last told by SetActionKeys
	cursorZones          []platform.CursorZone // likewise by SetCursorZones
	textInput            platform.TextInput    // likewise by SetTextInput
	awaiting             uint64                // the clipboard read the queued input waits for
	reread               bool                  // the next frame lends no input; see FrameResult.Reread
}

// OpenContent creates a window whose drawing surface is owned by content.
// It follows NewWindow's thread and failure rules, except that a backend
// without content support refuses before native work and nothing is latched.
func OpenContent(a *App, options WindowOptions, content Content) (*Window, error) {
	if content == nil {
		return nil, errors.New("dfx2 ui: nil content")
	}
	return a.newWindow(options, content, nil)
}

// Invalidate requests a frame from any goroutine. It never uses a public post
// slot: it advances a generation under the producer mutex and shares the
// ordinary wake and wake-failure machinery. Repeated calls coalesce.
func Invalidate(w *Window) error {
	a := w.app
	a.mu.Lock()
	defer a.mu.Unlock()
	if w.attachment == nil {
		return errors.New("dfx2 Invalidate: window has no UI content")
	}
	if w.state >= closing || w.ctx.Err() != nil {
		return ErrClosed
	}
	w.attachment.generation++
	// A hidden, unsized or currently rendering window keeps the mark without
	// waking; visibility or render completion reschedules it.
	if a.frameDueLocked(w, a.clock.Now()) {
		a.notifyLocked()
	}
	return nil
}

// CheckContentCall reports whether a UI-thread content operation may run now:
// ErrWrongThread off the UI thread, ErrClosed once the window is closing.
func CheckContentCall(w *Window) error {
	a := w.app
	if !a.backend.IsOwner() {
		return ErrWrongThread
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if w.state >= closing || w.ctx.Err() != nil {
		return ErrClosed
	}
	return nil
}

// SetActionKeys tells the backend whether a drawn window has actions attached,
// on the UI thread, before any input that depends on it. Unchanged state makes
// no native call. A closing window returns ErrClosed; a native failure is
// returned and fails the application, as SetTitle's does.
func SetActionKeys(w *Window, on bool) error {
	a := w.app
	if !a.backend.IsOwner() {
		return ErrWrongThread
	}
	err := a.setActionKeys(w, on)
	if err != nil && !errors.Is(err, ErrClosed) {
		a.mu.Lock()
		a.failLocked(err)
		a.notifyLocked()
		a.mu.Unlock()
	}
	return err
}

// setActionKeys forwards a change of action attachment to the backend, on the
// UI thread and outside the mutex, without latching a failure itself.
func (a *App) setActionKeys(w *Window, on bool) error {
	a.mu.Lock()
	at := w.attachment
	if at == nil {
		a.mu.Unlock()
		return errors.New("dfx2 actions: window has no UI content")
	}
	if w.state >= closing || w.ctx.Err() != nil {
		a.mu.Unlock()
		return ErrClosed
	}
	changed := at.actionKeys != on
	at.actionKeys = on
	a.mu.Unlock()
	if !changed {
		return nil
	}
	if err := a.backend.SetActionKeys(w.id, on); err != nil {
		return fmt.Errorf("dfx2 actions: %w", err)
	}
	return nil
}

// setCursorZones forwards a changed list of cursor zones to the backend, under
// setActionKeys' rules.
func (a *App) setCursorZones(w *Window, zones []platform.CursorZone) error {
	a.mu.Lock()
	if w.state >= closing || w.ctx.Err() != nil {
		a.mu.Unlock()
		return ErrClosed
	}
	changed := !slices.Equal(w.attachment.cursorZones, zones)
	w.attachment.cursorZones = zones
	a.mu.Unlock()
	if !changed {
		return nil
	}
	if err := a.backend.SetCursorZones(w.id, zones); err != nil {
		return fmt.Errorf("dfx2 cursor zones: %w", err)
	}
	return nil
}

// setTextInput forwards a changed text state to the backend, under
// setActionKeys' rules.
func (a *App) setTextInput(w *Window, t platform.TextInput) error {
	a.mu.Lock()
	if w.state >= closing || w.ctx.Err() != nil {
		a.mu.Unlock()
		return ErrClosed
	}
	changed := w.attachment.textInput != t
	w.attachment.textInput = t
	a.mu.Unlock()
	if !changed {
		return nil
	}
	if err := a.backend.SetTextInput(w.id, t); err != nil {
		return fmt.Errorf("dfx2 text input: %w", err)
	}
	return nil
}

// WriteClipboard puts text on the system clipboard, on the UI thread, and
// reports whether the clipboard took it. A refusal is ordinary.
func WriteClipboard(w *Window, text string) bool {
	return w.app.backend.WriteClipboard(w.id, text) == nil
}

// ReadClipboard asks for the clipboard's text, on the UI thread. Exactly one
// ClipboardText event with this request follows in the window's input, marked
// Failed if the read could not start.
func ReadClipboard(w *Window, request uint64) {
	a := w.app
	if a.backend.ReadClipboard(w.id, request) != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.inputLocked(w, platform.Input{Kind: platform.ClipboardText, Request: request, Failed: true})
	}
}

// ContentStatus is a synchronized snapshot for internal tests and auditions.
type ContentStatus struct {
	Frames               uint64
	Generation, Consumed uint64
	Animating            bool
	Surface              platform.Surface
	InputQueued          int
	InputOverflows       uint64
}

func InspectContent(w *Window) (ContentStatus, bool) {
	a := w.app
	a.mu.Lock()
	defer a.mu.Unlock()
	at := w.attachment
	if at == nil {
		return ContentStatus{}, false
	}
	return ContentStatus{Frames: at.frames, Generation: at.generation, Consumed: at.consumed,
		Animating: !at.deadline.IsZero(), Surface: at.surface, InputQueued: len(at.input), InputOverflows: at.overflows}, true
}

// inputLocked queues one native event for the next frame. It only copies: a
// native callback never runs the view. Adjacent motion coalesces, because
// nothing between two motions can have changed the gesture; edges never do, and
// an event already lent to a frame stays as that frame read it.
func (a *App) inputLocked(w *Window, in platform.Input) {
	at := w.attachment
	if at == nil || w.state >= closing {
		return
	}
	if n := len(at.input); in.Kind == platform.PointerMove && n > at.inputLent && at.input[n-1].Kind == platform.PointerMove {
		at.input[n-1] = in
		return
	}
	if len(at.input) >= inputLimit {
		// The frame in progress keeps its own copy and may still finish, but it
		// no longer owns a prefix of this queue. The next frame cancels the gesture.
		at.input, at.inputLent, at.inputLost = nil, 0, true
		at.overflows++
		a.inputLog = true
		return
	}
	at.input = append(at.input, in)
	at.settlePaste()
}

// settlePaste ends the wait for a clipboard read at the first queued event that
// decides it. An answer goes ahead of the input that waited for it. Escape and
// the loss of native focus cancel the read, and that input goes with it.
func (at *attachment) settlePaste() {
	if at.awaiting == 0 {
		return
	}
	for i := at.inputLent; i < len(at.input); i++ {
		switch in := at.input[i]; {
		case in.Kind == platform.ClipboardText && in.Request == at.awaiting:
			in.Held = i - at.inputLent
			at.input = slices.Insert(slices.Delete(at.input, i, i+1), at.inputLent, in)
		case in.Kind == platform.FocusLost, in.Kind == platform.KeyDown && in.Key == platform.KeyEscape:
			at.input = slices.Delete(at.input, at.inputLent, i)
		default:
			continue
		}
		at.awaiting = 0
		return
	}
}

// takesCapture reports a press that starts a native capture; see
// platform.PointerMove.
func takesCapture(in platform.Input) bool {
	return in.Kind == platform.PointerDown && (in.Button == platform.ButtonLeft || in.Button == platform.ButtonMiddle)
}

// inputDiagnosticsLocked reports each window's unreported overflows once, for
// the supervisor to log outside the mutex.
func (a *App) inputDiagnosticsLocked() []string {
	if !a.inputLog {
		return nil
	}
	a.inputLog = false
	var messages []string
	for id, w := range a.windows {
		if at := w.attachment; at != nil && at.overflows != at.logged {
			messages = append(messages, fmt.Sprintf("dfx2 ui window %d: input queue overflowed at %d events; pending input discarded and any active gesture canceled (%d overflows so far)", id, inputLimit, at.overflows))
			at.logged = at.overflows
		}
	}
	slices.Sort(messages)
	return messages
}

func (a *App) surfaceChangedLocked(w *Window, s platform.Surface) {
	at := w.attachment
	if at == nil {
		return
	}
	old := at.surface
	at.surface = s
	if old.Width != s.Width || old.Height != s.Height || old.Scale != s.Scale {
		at.generation++
	}
	// Becoming visible needs no mark: a suspended deadline is already due and
	// a dirty mark is retained. Exposure of a valid image never reaches here.
}

func eligibleLocked(w *Window) bool {
	at := w.attachment
	return at != nil && w.state == open && at.surface.Visible && at.surface.Width > 0 && at.surface.Height > 0
}

func (a *App) frameDueLocked(w *Window, now time.Time) bool {
	if !eligibleLocked(w) || w.attachment.rendering {
		return false
	}
	at := w.attachment
	return at.generation != at.consumed || len(at.input) > 0 && at.awaiting == 0 || at.reread || at.inputLost || (!at.deadline.IsZero() && !at.deadline.After(now))
}

// nextDeadlineLocked returns the earliest deadline of a window that may
// render, due or not. Hidden, unsized and closing windows suspend theirs.
func (a *App) nextDeadlineLocked() time.Time {
	var next time.Time
	for _, w := range a.windows {
		if !eligibleLocked(w) {
			continue
		}
		if d := w.attachment.deadline; !d.IsZero() && (next.IsZero() || d.Before(next)) {
			next = d
		}
	}
	return next
}

// frames services at most one frame per due window in this dispatch turn, in
// rotating window order. A frame requested while rendering waits for a later turn.
func (a *App) frames() {
	a.mu.Lock()
	var ids []platform.ID
	for id, w := range a.windows {
		if w.attachment != nil {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	start, _ := slices.BinarySearch(ids, a.frameCursor+1)
	ids = append(ids[start:], ids[:start]...)
	now := a.clock.Now()
	var due []*Window
	for _, id := range ids {
		if w := a.windows[id]; a.frameDueLocked(w, now) {
			w.attachment.rendering = true
			due = append(due, w)
		}
	}
	if len(due) > 0 {
		a.frameCursor = due[0].id
	}
	a.mu.Unlock()
	for _, w := range due {
		a.frame(w)
	}
}

func (a *App) frame(w *Window) {
	at := w.attachment
	a.mu.Lock()
	if !eligibleLocked(w) {
		// Closing sealed content work, or the window became hidden or
		// zero-sized, after it was selected: an earlier window's frame in this
		// turn can cause a synchronous surface change. Its queued input and
		// invalidation stay pending for the frame its restoration requests.
		at.rendering = false
		a.mu.Unlock()
		return
	}
	generation, surface := at.generation, at.surface
	at.deadline = time.Time{} // widgets renew animation only if still needed
	at.frames++
	sequence := at.frames
	now := a.clock.Now()
	input, inputLost := slices.Clone(at.input), at.inputLost
	if at.awaiting != 0 || at.reread {
		input = nil // it waits for the clipboard, or for the view to show what the application kept
	}
	at.reread = false
	at.inputLent, at.inputLost = len(input), false
	a.mu.Unlock()

	var result FrameResult
	err := invoke("ui frame", func() (err error) {
		result, err = at.impl.Frame(FrameRequest{Now: now, Surface: surface, Sequence: sequence, Input: input, InputLost: inputLost})
		return err
	})
	if err == nil && (result.Consumed < 0 || result.Consumed > len(input) || (result.Consumed == 0 && len(input) > 0 && !result.Waiting)) {
		// A frame that consumes nothing would be rendered again at once, forever.
		err = fmt.Errorf("content consumed %d of %d input events", result.Consumed, len(input))
	}
	if err == nil {
		a.mu.Lock()
		present := eligibleLocked(w)
		if !present && w.state == open && at.generation == generation {
			// An input-only or animation frame may have no outstanding
			// invalidation. Its edits still need a fresh image on restore.
			at.generation++
		}
		a.mu.Unlock()
		// The native window cannot be destroyed concurrently: destruction is
		// initiated only by this UI thread after content work is sealed.
		if present {
			if perr := a.backend.Present(w.id, result.Image); perr != nil {
				err = fmt.Errorf("present: %w", perr)
			}
		}
		if err == nil {
			// The last completed layout decides which actions are attached.
			if kerr := a.setActionKeys(w, result.ActionKeys); kerr != nil && !errors.Is(kerr, ErrClosed) {
				err = kerr
			}
		}
		if err == nil {
			// Before ReleaseCapture, so a canceled gesture's cursor is
			// refreshed against this layout.
			if zerr := a.setCursorZones(w, result.CursorZones); zerr != nil && !errors.Is(zerr, ErrClosed) {
				err = zerr
			}
		}
		if err == nil {
			if terr := a.setTextInput(w, result.TextInput); terr != nil && !errors.Is(terr, ErrClosed) {
				err = terr
			}
		}
		if err == nil && result.ReleaseCapture {
			a.mu.Lock()
			// A press still queued has its own capture, taken after the gesture
			// this request ended. Native input cannot arrive before the call below.
			newer := at.inputLent > 0 && slices.ContainsFunc(at.input[result.Consumed:], takesCapture) ||
				at.inputLent == 0 && slices.ContainsFunc(at.input, takesCapture)
			release := w.state == open && !newer
			a.mu.Unlock()
			if release {
				if rerr := a.backend.ReleaseCapture(w.id); rerr != nil {
					err = fmt.Errorf("release capture: %w", rerr)
				}
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	at.rendering = false
	// An overflow during the frame already dropped the lent prefix.
	if err == nil && at.inputLent > 0 {
		at.input = slices.Delete(at.input, 0, result.Consumed)
	}
	at.inputLent = 0
	if at.awaiting != 0 && result.Awaiting == 0 {
		at.input = nil // the view canceled the read, and the input held behind it
	}
	at.awaiting = result.Awaiting
	at.settlePaste()
	at.reread = err == nil && result.Reread && w.state == open
	if err != nil {
		a.failLocked(fmt.Errorf("dfx2 ui window %d frame %d: %w", w.id, sequence, err))
		a.notifyLocked()
		return
	}
	// Clear only the generation this frame consumed; later marks survive.
	at.consumed = generation
	if result.Animate && w.state == open {
		at.deadline = now.Add(frameInterval)
	}
	a.signalLocked() // the supervisor re-evaluates the shared deadline timer
}
