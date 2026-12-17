package ui

import (
	"fmt"
	"math"
)

// Workspace switches among named views, showing one at a time. The application
// owns it, registers the views at setup with NewWorkspace and Add, and records it
// with Frame.Workspace. Each view has a stable ID, which switching, saved state
// and control identity use, and a display name, which may change. What the views
// show and edit stays in the application, so it survives switching away. Use a
// Workspace only on the UI thread.
type Workspace struct {
	ShowSelector  bool    // show a combo of the view names above the current view
	SelectorLabel string  // the selector's caption; empty leaves it out
	SelectorWidth float64 // the selector field's width, logical units; zero means 200
	// OnSwitch, when set, runs inside Switch each time the current view changes,
	// whoever asked. Current already reports newID.
	OnSwitch func(oldID, newID string)

	views   []*workspaceView
	current int
}

type workspaceView struct {
	id, name string
	draw     func(*Frame)
	actions  *ActionRegistry // created on first use
}

// NewWorkspace returns an empty workspace that shows its selector, labeled
// "Workspace".
func NewWorkspace() *Workspace {
	return &Workspace{ShowSelector: true, SelectorLabel: "Workspace", SelectorWidth: comboWidth}
}

func (w *Workspace) view(id string) *workspaceView {
	for _, v := range w.views {
		if v.id == id {
			return v
		}
	}
	return nil
}

// Add registers a view. Views keep the order they were added in, and the first
// becomes current without a call to OnSwitch. Adding an ID again replaces its
// name and draw function in place and keeps its actions. It panics on an empty
// ID or a nil draw.
func (w *Workspace) Add(id, name string, draw func(*Frame)) {
	if id == "" {
		panic("dfx2 ui: Workspace.Add requires a non-empty id")
	}
	if draw == nil {
		panic(fmt.Sprintf("dfx2 ui: Workspace.Add %q requires a draw function", id))
	}
	if v := w.view(id); v != nil {
		v.name, v.draw = name, draw
		return
	}
	w.views = append(w.views, &workspaceView{id: id, name: name, draw: draw})
}

// Switch makes a view current, as the selector does, and reports whether the ID
// is registered. A change of view calls OnSwitch before Switch returns.
//
// A switch before Frame.Workspace records the workspace, as from a shortcut,
// shows in that same frame. One made later in the frame, such as inside the
// current view, needs Window.Invalidate. From another goroutine, switch and
// invalidate inside Window.Post.
func (w *Workspace) Switch(id string) bool {
	for i, v := range w.views {
		if v.id != id {
			continue
		}
		if old := w.Current(); old != id {
			w.current = i
			if w.OnSwitch != nil {
				w.OnSwitch(old, id)
			}
		}
		return true
	}
	return false
}

// Current returns the current view's ID, or "" before the first Add.
func (w *Workspace) Current() string {
	if len(w.views) == 0 {
		return ""
	}
	return w.views[w.current].id
}

// GetName returns a view's display name, or "" for an unknown ID.
func (w *Workspace) GetName(id string) string {
	if v := w.view(id); v != nil {
		return v.name
	}
	return ""
}

// SetName changes a view's display name and nothing else. It reports whether the
// ID is registered.
func (w *Workspace) SetName(id, name string) bool {
	v := w.view(id)
	if v != nil {
		v.name = name
	}
	return v != nil
}

// Actions returns a view's own registry, whose shortcuts run only while that
// view is current. It panics on an unknown ID. Register what serves every view,
// such as switching itself, with Window.SetActions.
func (w *Workspace) Actions(id string) *ActionRegistry {
	v := w.view(id)
	if v == nil {
		panic(fmt.Sprintf("dfx2 ui: Workspace.Actions of unknown view %q", id))
	}
	if v.actions == nil {
		v.actions = NewActionRegistry()
	}
	return v.actions
}

// hasActions reports whether any view has a registry.
func (w *Workspace) hasActions() bool {
	for _, v := range w.views {
		if v.actions != nil {
			return true
		}
	}
	return false
}

// Keys inside a workspace's scope. Views have their own level, so that no view ID
// can collide with the selector.
const (
	workspaceSelector = "selector"
	workspaceViews    = "views"
)

// Workspace records w's selector, if shown, and its current view below, in a
// column with a gap of 10. layout sizes the whole, which fills the room it is
// offered, and its Padding applies; its Gap does not. The current view fills the
// rest. Controls inside it are scoped by key and the view's ID, so two views may
// use the same keys. A workspace with no views draws nothing.
//
// A choice in the selector switches before the view is drawn, so the new view
// shows in the same frame.
//
// The workspace is an ActionRegion with the current view's actions. While no
// region in the window is focused, shortcuts start at the first workspace
// recorded. If the view records a Dash, they start at its default center instead,
// and at the first workspace inside that center if there is one.
func (f *Frame) Workspace(key string, layout Layout, w *Workspace) {
	f.check("Workspace")
	if w == nil {
		panic(fmt.Sprintf("dfx2 ui: Workspace %q requires a *Workspace", key))
	}
	width := w.SelectorWidth
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		panic(fmt.Sprintf("dfx2 ui: Workspace %q SelectorWidth %v must be finite and not negative", key, width))
	}
	if width == 0 {
		width = comboWidth
	}
	layout.Gap = gap
	if len(w.views) == 0 {
		f.claim("Workspace", key)
		f.container("Workspace", &node{main: axisY, layout: layout}, func(*Frame) {})
		return
	}
	mark := regionMark{workspace: w}
	if first := !f.spaced[f.place]; first {
		f.spaced[f.place] = true
		mark.standby, mark.standalone = f.place == placeCenter, f.place == placeWindow
	}
	f.region("Workspace", key, layout, mark, func(f *Frame) {
		if w.ShowSelector {
			names := make([]string, len(w.views))
			for i, v := range w.views {
				names[i] = v.name
			}
			if i, changed := f.combo("Workspace", workspaceSelector, w.SelectorLabel, width, w.current, names); changed {
				w.Switch(w.views[i].id)
			}
		}
		// The selector has had its say: this view supplies both the region's
		// shortcuts and its content.
		v, region := w.views[w.current], f.current
		region.fill = true
		region.region.view, region.region.actions = v.id, v.actions
		f.Scope(workspaceViews, func(f *Frame) {
			f.Scope(v.id, func(f *Frame) {
				f.container("Workspace", &node{main: axisY, layout: Layout{Flex: 1, Gap: gap}, fill: true}, v.draw)
			})
		})
	})
}

// framePlace is where the view is recording, for the default shortcut route: in
// the window at large, in the first dash's center, or in any other dash part.
type framePlace uint8

const (
	placeWindow framePlace = iota
	placeCenter
	placePart
)

// departed reports a workspace that has switched since this layout was recorded.
// Nothing in the view shown there takes keys any more, and the view that will is
// not drawn yet.
func (r *regionHit) departed() bool {
	return r.workspace != nil && r.workspace.Current() != r.view
}

// departing reports whether a control belongs to a departed view. The selector
// belongs to the workspace itself and stays.
func (c *content) departing(h *hit) bool {
	for r := h.region; r >= 0; r = c.regions[r].parent {
		if w := &c.regions[r]; w.departed() && h.path != w.path+"/"+workspaceSelector {
			return true
		}
	}
	return false
}
