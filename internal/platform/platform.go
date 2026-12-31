// Package platform defines the private, policy-free native backend boundary.
// Implementations must not depend on appcore, the public API, or content packages.
package platform

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
)

type ID uint64

// ErrUnsupportedContent reports that a backend cannot host the requested
// content kind yet. Backends return it before starting any native work, so no
// native object exists and the condition is not an application failure.
var ErrUnsupportedContent = errors.New("dfx2: content is not supported by this platform backend yet")

// MaxImageBytes bounds one rendered or retained window image. Exceeding it is a
// reported rendering failure rather than an unbounded allocation.
const MaxImageBytes = 256 << 20

// Counters supports internal native auditions without exposing native handles
// or instrumentation on the public App/Window API.
type Counters struct {
	Wakes, Dispatches uint64
	Windows, Retired  int
	DispatchTargets   int
	// Presents counts images copied into retained native storage; Paints counts
	// native exposure callbacks that painted a retained image. PaintFailures
	// counts failed native paint steps; each one also fails the application.
	Presents, Paints, PaintFailures uint64
	// ModalActive reports an established native size/move loop. ModalLoops
	// counts those entered, ModalTurns the dispatch turns delivered from inside
	// them, ModalTimers the one-shot timers armed for that delivery, and
	// ModalRefusals the timer deliveries a guard refused. Zero outside Win32.
	ModalActive                                        bool
	ModalLoops, ModalTurns, ModalTimers, ModalRefusals uint64
	Problem                                            string
}

// ContentKind names what fills a window's client area. A backend that cannot
// provide a kind returns ErrUnsupportedContent before native work.
type ContentKind uint8

const (
	// PlainContent is an empty native window.
	PlainContent ContentKind = iota
	// DrawnContent is a framework drawing surface fed by Present.
	DrawnContent
	// BrowserContent is a shell whose client area a private browser attachment
	// fills; see BrowserParent. It is not a drawing surface: Present is refused
	// and no input is delivered, while SurfaceChanged reports copied bounds.
	BrowserContent
)

type WindowOptions struct {
	Title         string
	Width, Height int
	Content       ContentKind
}

type Kind uint8

const (
	Wake Kind = iota
	CloseRequested
	Destroyed
	Completed
	// SurfaceChanged carries a drawn or browser window's copied size, scale
	// and visibility. Backends deliver it only when one of those values changes,
	// except for a browser shell that moved: its unchanged surface is delivered
	// again, so an engine that positions popups by screen location can follow.
	SurfaceChanged
	// InputReceived carries one copied native input edge or motion for a
	// content window. For a browser shell only FocusGained is delivered, and
	// only forwarded to an attachment that implements BrowserFocuser.
	InputReceived
)

// Surface is copied from native configure, scale and visibility notifications.
type Surface struct {
	Width, Height int     // physical pixels
	Scale         float64 // physical pixels per logical unit
	// Visible means mapped and not minimized, as far as the native toolkit
	// reports. Compositor occlusion of a mapped window is not detected.
	Visible bool
}

// InputKind names a normalized input event. Pointer and key values are edges,
// delivered in native order. Motion is delivered while the left or middle button
// is held, wherever the pointer goes.
// Otherwise the backend keeps it, showing the cursor of the CursorZone under the
// pointer, except for one PointerMove when the pointer enters or leaves a zone
// that asks for Hover. A wheel event carries the pointer's own position, so
// targeting it needs no hover tracking either.
type InputKind uint8

const (
	PointerMove InputKind = iota + 1
	PointerDown
	PointerUp
	KeyDown
	KeyUp
	FocusGained
	FocusLost
	// CaptureLost reports that native code took the pointer away during a press.
	// A backend's own release after the button-up edge is not a loss.
	CaptureLost
	// Wheel is wheel or scroll movement at X, Y, in Scroll and ScrollX. It is an
	// edge, never coalesced.
	Wheel
	// DoubleClick reports that the left press just delivered, as an ordinary
	// PointerDown, completed a double-click by the system's own time and
	// distance. It follows that press directly.
	DoubleClick
	// TextCommitted carries text the user entered, in Text: ordinary typing, or
	// the result of a composition. It is delivered only as TextInput says. A press
	// that gives both text and a KeyDown delivers them together, in either order.
	TextCommitted
	// ClipboardText answers ReadClipboard, once for each request.
	ClipboardText
)

// Button is a pointer button.
type Button uint8

const (
	ButtonLeft Button = iota + 1
	ButtonMiddle
	ButtonRight
)

// Key names a key. Tab through Escape are the keys widgets use; a backend
// reports them in Input.Key for every drawn window, the keypad's Enter too.
// Backspace and Delete join them while TextInput is on. The rest exist only as
// shortcut symbols in Input.Chord, delivered while a window has actions attached.
// Printable symbols use their ASCII code: uppercase letters, digits
// and the punctuation in IsShortcutSymbol. Backends drop every other key, so
// typing requests no frames unless TextInput is on, and the native toolkit keeps
// its own shortcuts.
type Key uint8

const (
	KeyTab Key = iota + 1
	KeySpace
	KeyArrowUp
	KeyArrowDown
	KeyArrowLeft
	KeyArrowRight
	KeyPageUp
	KeyPageDown
	KeyHome
	KeyEnd
	KeyEnter
	KeyEscape
	KeyBackspace
	KeyDelete
	KeyF1 // through KeyF1+11 for F12
)

// The editing commands, as widget keys. Like Backspace and Delete they appear in
// Input.Key only while TextInput is on.
const (
	KeySelectAll Key = iota + 0x80
	KeyCopy
	KeyCut
	KeyPaste
	KeyUndo
	KeyRedo
)

// EditingKey is the editing command a chord gives, or zero.
func EditingKey(c Chord) Key {
	switch c {
	case Chord{'A', ModControl}:
		return KeySelectAll
	case Chord{'C', ModControl}:
		return KeyCopy
	case Chord{'X', ModControl}:
		return KeyCut
	case Chord{'V', ModControl}:
		return KeyPaste
	case Chord{'Z', ModControl}:
		return KeyUndo
	case Chord{'Z', ModControl | ModShift}, Chord{'Y', ModControl}:
		return KeyRedo
	}
	return 0
}

// TextInput says what a drawn window does with text. While On, the backend
// delivers committed text and the editing keys, whether or not actions are
// attached. Target is the draft being edited, or zero while no editor has focus,
// and Caret is its insertion point in physical pixels.
//
// Only a target owns native composition. A backend marks each composition's
// result with the Target under which it began, and cancels an unfinished one
// when Target changes, when a primary press arrives, when the input method lets
// Tab through, and when the window loses focus. After a press or a Tab it has no
// target until the core supplies the next one, which it always does.
type TextInput struct {
	On     bool
	Target uint64
	Caret  image.Rectangle
}

// shortcutPunctuation lists the standalone punctuation symbols shortcuts name.
const shortcutPunctuation = "-=[];',./\\`"

// IsShortcutSymbol reports whether k is a printable shortcut symbol: an
// uppercase ASCII letter, a digit or supported punctuation.
func IsShortcutSymbol(k Key) bool {
	return k >= 'A' && k <= 'Z' || k >= '0' && k <= '9' || k < 0x80 && k > ' ' && strings.IndexByte(shortcutPunctuation, byte(k)) >= 0
}

// IsShortcutKey reports whether k can appear in a Chord.
func IsShortcutKey(k Key) bool { return k >= KeyTab && k < KeyF1+12 || IsShortcutSymbol(k) }

// Modifiers holds the modifier keys down when an edge happened.
type Modifiers uint8

const (
	ModShift Modifiers = 1 << iota
	ModControl
	ModAlt
)

// Chord is a key event's shortcut identity: the logical key under the active
// layout, with locks ignored, and the modifiers that remain after any Shift
// used to produce a digit or punctuation symbol. A letter keeps its Shift.
// Backends leave it zero for keys shortcuts cannot use: unsupported symbols,
// keypad keys, AltGr and dead-key input, and any Super gesture.
type Chord struct {
	Key       Key
	Modifiers Modifiers
}

// Input is one copied native event. X and Y are logical client coordinates:
// physical pixels over the surface scale. They may lie outside the window while
// the pointer is captured.
type Input struct {
	Kind      InputKind
	X, Y      float64
	Button    Button
	Key       Key
	Modifiers Modifiers
	// Scroll is a Wheel event's vertical movement in notches of a discrete
	// wheel: positive is away from the user (up). Smooth devices report
	// fractions in the same units.
	Scroll float64
	// ScrollX is its sideways movement in the same units, positive to the right.
	ScrollX float64
	// Chord is a KeyDown's shortcut identity, set only while the window has
	// actions attached. A key event with a Chord and no Key is a shortcut
	// candidate only, such as a Win32 Alt system key: widgets never see it.
	Chord Chord
	// Repeat marks a KeyDown the native key repeat produced while the key
	// stayed held, with or without a Chord, and text such a repeat produced.
	Repeat bool
	// Refreshed marks a PointerMove found by looking the pointer up when hover
	// zones changed, rather than by its moving.
	Refreshed bool
	// Text is a TextCommitted's or a ClipboardText's, copied into Go storage.
	// Composed text belongs to Target and nothing else; other text goes to
	// whatever has focus when its turn comes.
	Text     string
	Composed bool
	Target   uint64
	// Request identifies the read a ClipboardText answers, and Failed reports
	// that the clipboard had no text to give. Held is filled in by the core: how
	// many events that waited for this answer follow it directly.
	Request uint64
	Failed  bool
	Held    int
}

// Event contains numeric routing IDs and Go-owned values, never borrowed native
// memory. Completion IDs settle operations admitted by the core before starting
// native work. Duplicate or stale notifications must be harmless.
type Event struct {
	Kind       Kind
	Window     ID
	Completion ID
	Err        error
	Surface    Surface
	Input      Input
}

// Image is a complete opaque frame: premultiplied BGRA, rows top-down, Stride
// bytes apart. Scale is physical pixels per logical unit.
type Image struct {
	Width, Height, Stride int
	Scale                 float64
	Pix                   []byte
}

// ImageSize returns the tight stride and byte size for a width×height BGRA
// image, with checked arithmetic and the MaxImageBytes limit.
func ImageSize(width, height int) (stride, size int, err error) {
	if width <= 0 || height <= 0 {
		return 0, 0, fmt.Errorf("image dimensions must be positive (got %dx%d)", width, height)
	}
	if width > math.MaxInt32/4 || height > math.MaxInt32 {
		return 0, 0, fmt.Errorf("image dimensions %dx%d overflow", width, height)
	}
	stride = width * 4
	if height > MaxImageBytes/stride {
		return 0, 0, fmt.Errorf("image %dx%d exceeds the %d MiB limit", width, height, MaxImageBytes>>20)
	}
	return stride, stride * height, nil
}

// Validate checks dimensions, stride and pixel length before any copy.
func (i Image) Validate() error {
	tight, _, err := ImageSize(i.Width, i.Height)
	if err != nil {
		return err
	}
	if i.Stride < tight || i.Stride > math.MaxInt32 {
		return fmt.Errorf("image stride %d invalid for width %d", i.Stride, i.Width)
	}
	if i.Height > MaxImageBytes/i.Stride {
		return fmt.Errorf("image stride %d × height %d exceeds the %d MiB limit", i.Stride, i.Height, MaxImageBytes>>20)
	}
	if len(i.Pix) < i.Stride*(i.Height-1)+tight {
		return fmt.Errorf("image pixels too short: %d bytes for %dx%d stride %d", len(i.Pix), i.Width, i.Height, i.Stride)
	}
	if !(i.Scale > 0) || math.IsInf(i.Scale, 0) {
		return fmt.Errorf("image scale %v invalid", i.Scale)
	}
	return nil
}

// Backend owns one dispatch target, independent of its content windows.
// Except Wake, all methods and event delivery run on the owner thread.
// Native callbacks use permanent trampolines and numeric routing IDs.
type Backend interface {
	// Open establishes the owner thread and dispatch target. On error it must
	// release partial initialization itself. Libraries load here, not in init.
	Open(func(Event)) error
	IsOwner() bool
	// Create may deliver events reentrantly. On error no native window remains.
	// On success exactly one Destroyed event is owed, possibly during Create.
	Create(ID, WindowOptions) error
	// Destroy disconnects interactive callbacks and starts teardown. It may
	// deliver events reentrantly. Even on error, Destroyed is still owed;
	// an error is not permission to forget a live native object.
	Destroy(ID) error
	SetTitle(ID, string) error
	// Present validates a content window's complete image and copies it
	// synchronously into backend-owned retained storage, then schedules native
	// exposure. Native code never retains the Pix slice. Replacement storage is
	// installed only after it was allocated successfully; retained storage is
	// freed after the window's final native use. It never delivers events.
	Present(ID, Image) error
	// SetActionKeys tells a drawn window whether actions are attached to it.
	// While they are, the backend also delivers the shortcut key family as
	// KeyDown events with a Chord (Win32 also claims the supported Alt system
	// keys from native menu handling); without them, those keys keep their
	// native meaning. It never delivers events.
	SetActionKeys(ID, bool) error
	// SetTextInput says how a drawn window handles text from now on. It never
	// delivers events.
	SetTextInput(ID, TextInput) error
	// WriteClipboard offers plain text on the system clipboard and reports
	// whether the clipboard accepted it. It never delivers events.
	WriteClipboard(ID, string) error
	// ReadClipboard asks for the clipboard's plain text without waiting for it.
	// Exactly one ClipboardText carrying request answers a successful call,
	// possibly before it returns, unless the window closes first.
	ReadClipboard(id ID, request uint64) error
	// SetCursorZones replaces a drawn window's cursor zones; an empty list turns
	// them off. The backend resolves hover against them itself, and reports a
	// PointerMove only when the zone with Hover under the pointer changes: to
	// another, to none, or to PointerAway outside the window. A left or middle
	// press fixes the cursor under it until its button is released or ReleaseCapture ends
	// the gesture; zones that arrive at any other time apply to a stationary
	// pointer at once. The caller does not modify the slice afterward. The one
	// event it may deliver is that PointerMove, for zones that arrive under a
	// pointer the core last heard of elsewhere.
	SetCursorZones(ID, []CursorZone) error
	// ReleaseCapture ends the window's native pointer capture, if it holds one,
	// because the gesture ended without a button-up edge. It reports no
	// CaptureLost for this release. A toolkit whose implicit grab cannot be
	// revoked may do nothing: the core ignores pointer events that have no
	// gesture, and the grab ends at the button-up edge.
	ReleaseCapture(ID) error
	// BrowserParent describes a live BrowserContent shell for the matching
	// browser factory. It never delivers events.
	BrowserParent(ID) (BrowserParent, error)
	// Wake is nonblocking, safe from any goroutine and never delivers inline.
	// It queues a Wake event or returns an error without queuing one. A Wake
	// event normally arrives from Pump. A backend whose native toolkit runs its
	// own loop may also deliver it from there, but never while a native creation
	// or destruction it started is unfinished. The core refuses a Wake that
	// arrives during another turn and re-requests any remaining work afterward.
	Wake() error
	// Pump processes one native dispatch turn, blocking when idle. On failure
	// the target and routing remain valid: the core cancels and keeps pumping.
	Pump() error
	// Release stops queued sources before dropping routing. Called only after
	// all owners, completions and background wake retries have drained.
	Release() error
}
