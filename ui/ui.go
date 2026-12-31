// Package ui draws immediate-mode content in dfx2 windows.
//
// Open creates a window whose content is the application's draw function.
// The framework calls draw once per frame on the UI thread; a frame arises
// from input, Invalidate, resize, scale or visibility changes, or active
// animation. Exposing an unchanged window repaints its retained image without
// calling draw. Ordinary Go functions compose the view: there is no component
// base type and no framework-owned application state.
//
// A view nests rows, columns and scopes around labels, meters, faders,
// checkboxes, buttons, combos, text fields and node canvases, rendered on the CPU
// with pure-Go text. The application owns its values. Controls keep only interaction state,
// under the path of their keys, and report user edits and activations, never a
// value the application supplied. Linux/amd64 presents through GTK 3 and
// Windows/amd64 through GDI.
package ui

import (
	"context"
	"errors"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/internal/appcore"
	"github.com/michaelquigley/dfx2/internal/platform"
)

// Window is a dfx2 window with UI content. It forwards the ordinary window
// operations, with their thread rules, and adds Invalidate. It exposes no
// native resources.
type Window struct {
	w *dfx2.Window
	c *content
}

// Open creates a content window on the UI thread. Creation follows
// App.NewWindow's rules: failures are returned and latch application failure.
// A backend without content support returns an error matching
// errors.Is(err, ErrUnsupportedContent) before any native work, and nothing
// is latched. The draw function runs only on the UI thread, once per frame.
func Open(app *dfx2.App, options dfx2.WindowOptions, draw func(*Frame)) (*Window, error) {
	if app == nil {
		return nil, errors.New("dfx2 ui.Open: nil app")
	}
	if draw == nil {
		return nil, errors.New("dfx2 ui.Open: nil draw function")
	}
	c := newContent(draw)
	w, err := appcore.OpenContent(app, options, c)
	if w == nil {
		return nil, err
	}
	c.window = w.Context() // frames run in later dispatch turns, never during creation
	c.clipboard = windowClipboard(w)
	return &Window{w: w, c: c}, err
}

// SetActions attaches actions as the window's fallback, replacing any
// registry attached before; nil detaches it. A shortcut that no focused action
// region handles tries these, so they serve the whole window. Shortcuts run
// only in the window with native keyboard focus; one registry may serve
// several windows. Handlers run on the UI thread, before the view evaluates,
// and the window draws their result in the same frame. Attach the registry
// during setup, after Open. SetActions requests a frame. It is a UI-thread
// operation and returns dfx2.ErrClosed once the window is closing.
func (w *Window) SetActions(actions *ActionRegistry) error {
	if err := appcore.CheckContentCall(w.w); err != nil {
		return err
	}
	w.c.fallback = actions
	if err := appcore.SetActionKeys(w.w, w.c.actionKeys()); err != nil {
		return err
	}
	return w.Invalidate()
}

// SetMenuBar shows bar across the top of the window's drawing area, above the
// view, which gets the rest; it replaces any bar before it, and nil removes it.
// Either closes an open menu. A bar without menus takes no space. The window
// keeps the pointer and reads the application's menus as they stand when it
// draws; see MenuBar.
//
// A click or F10 opens the menus, which then take all of the window's input, as
// an open combo does. Choosing a command closes them and runs its handler once on
// the UI thread, before the view evaluates. The focused control and the route
// that action IDs are looked up on stay as they were.
//
// Attach the bar during setup, after Open. SetMenuBar requests a frame. It is a
// UI-thread operation and returns dfx2.ErrClosed once the window is closing.
func (w *Window) SetMenuBar(bar *MenuBar) error {
	if err := appcore.CheckContentCall(w.w); err != nil {
		return err
	}
	w.c.closeMenu()
	w.c.menuBar = bar
	if err := appcore.SetActionKeys(w.w, w.c.actionKeys()); err != nil {
		return err
	}
	return w.Invalidate()
}

// ErrUnsupportedContent reports a platform backend that cannot present UI
// content yet.
var ErrUnsupportedContent = platform.ErrUnsupportedContent

// Invalidate requests a frame. It is safe from any goroutine, never waits,
// coalesces with other pending requests and does not consume a Post slot.
// An invalidation that races with a frame in progress causes a later frame.
// It returns dfx2.ErrClosed once the window is closing.
func (w *Window) Invalidate() error { return appcore.Invalidate(w.w) }

// Close seals admission and requests native cleanup without waiting; any goroutine.
func (w *Window) Close() { w.w.Close() }

// Context is canceled when the window starts closing; any goroutine.
func (w *Window) Context() context.Context { return w.w.Context() }

// Done closes after native teardown, content release and owned tasks have
// drained. Never wait for it on the UI thread; any goroutine.
func (w *Window) Done() <-chan struct{} { return w.w.Done() }

// SetTitle is a UI-thread operation.
func (w *Window) SetTitle(title string) error { return w.w.SetTitle(title) }

// Post queues f for the UI thread without waiting; any goroutine.
func (w *Window) Post(f func()) error { return w.w.Post(f) }

// Go registers a task owned by this window; UI thread.
func (w *Window) Go(name string, work func(context.Context) error) error { return w.w.Go(name, work) }
