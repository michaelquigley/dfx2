# Example ports stage 5: dash work order

Mercurius round 4 returned `ready_to_build` on 2026-12-14. The corrected candidate passed the automated Linux checks and Michael's hands-on audition. Native Windows validation and acceptance are pending ([evidence](../../evidence/example-ports/stage-5.md)). This order covers the seven [stage 5 dash decisions](example-ports-extended.md#stage-5-dash) approved on 2026-12-14. If the order conflicts with the design, follow the design and report the conflict.

## Outcome and reference

Build `examples/dfx2_example_dash` and the reusable pieces it needs:

- `Frame.Dash`, with four resizable edge panels around a center;
- `Frame.SizeDebugger`;
- internal backend-owned resize cursors.

Follow dfx at `92848de`. Read `../dfx/dash.go`, `dashManager.go`, `debug.go`, `examples/dfx_example_dash/main.go` and the dash cases in `allocation_test.go`, plus baab studio's `shell.go` and `editor.go` for real use.

- **Keep from dfx:**
  - application-owned panel values configured at setup;
  - four optional slots with horizontal/vertical precedence;
  - drag resizing with minimums;
  - the short visibility animation with an empty face;
  - routing to the focused panel, and to the center when none is focused;
  - the size-debugger panels with their local `Shift+Alt+D`.
- **Change from dfx:**
  - layout instead of overlapping child windows, with a defined shrink order;
  - gutters instead of corner grips;
  - stage 4 regions instead of ImGui window focus;
  - elapsed-time progress instead of per-frame pixel steps;
  - an application-owned label flag.

Read AGENTS.md, `docs/current/ui.md` and the latest journal. The platform layer must not import UI types. Production code stays cgo-free, and native callbacks remain a fixed process-wide set. Keep accepted deferrals deferred, including Win32 keyboard/pointer ordering and the deferred Space release on clipping.

Out of scope:

- docking, floating panels and saved layouts;
- a second component tree;
- a general split primitive;
- scrolling;
- keyboard resizing;
- configurable transitions;
- reduced-motion settings;
- a public cursor API;
- hover reporting to the core;
- persistence helpers;
- change callbacks.

## Public surface

```go
type DashPrecedence int

const (
    HorizontalPrecedence DashPrecedence = iota // zero value: Top and Bottom span the width
    VerticalPrecedence                         // Left and Right span the height
)

// Dash is one edge panel. The application owns it and configures it at setup.
type Dash struct {
    Visible bool
    Size    float64         // preferred size along the resize axis, logical units; resize drags write it
    MinSize float64         // zero means 40, capped at a nonzero MaxSize
    MaxSize float64         // zero means unbounded
    Fixed   bool            // no resize handle; the panel still gives way under constraint
    Actions *ActionRegistry // the panel's local actions; may be nil
}

type DashManager struct {
    Left, Right, Top, Bottom *Dash // nil is absent
    Precedence               DashPrecedence
    MinCenter                float64         // zero means 80; applies on both axes
    CenterActions            *ActionRegistry // may be nil
}

// DashViews holds the draw functions, supplied in the view so they can capture
// the current frame's application data.
type DashViews struct {
    Left, Right, Top, Bottom, Center func(*Frame)
}

func (f *Frame) Dash(key string, layout Layout, m *DashManager, views DashViews)
func (f *Frame) SizeDebugger(showLabel bool)
```

**Ownership.**

- The application owns `DashManager` and each `Dash`.
- The framework reads them during `Frame.Dash`. During a resize gesture it may also write only `Size`, on the UI thread, before the view runs (see Resize gestures).
- It never writes `Visible`, `Precedence`, limits or registries.
- `Frame.Dash` returns nothing. There are no callbacks or change notifications; the application reads `Size` when it saves.
- A `DashManager` shared by several windows needs application invalidation of the other windows, as with any shared model.

**Validation.** Like other programmer mistakes, `Frame.Dash` panics on:

- an empty or duplicate key;
- a nil manager;
- an unknown precedence;
- negative or non-finite `Size`, `MinSize`, `MaxSize` or `MinCenter`;
- `MinSize` above a nonzero `MaxSize`.

`Layout` is validated as for containers. Its `Gap` does not apply, because gutters are fixed. Document that rather than reusing it.

**Absence.** An edge is absent when its slot or its draw function is nil. It takes no space or gutter and records nothing, with no transition. The center always takes the remaining space. A nil `Center` draw function leaves the center region empty, but it is still recorded, so focus, the outline and `CenterActions` work.

**Identity.** The dash key scopes everything inside it. The five regions are recorded under `left`, `right`, `top`, `bottom` and `center`, independent of precedence and visibility, so control state and focus survive a precedence switch. Each body runs inside its region's scope.

## Geometry and constrained space

Use decision 3's layout and shrink order exactly.

- **Precedence.** Horizontal precedence gives Top and Bottom the full width, and the middle band holds Left, Center and Right. Vertical precedence is the transpose.
- **Gutters.** A shown panel is separated from the band by a 6-unit gutter. A hidden panel takes neither space nor gutter.
- **Axes.** Each axis solves independently as leading panel, gutter, center, gutter, trailing panel. The outer axis treats the band as its center.
- **Shrinking.** As space runs short, the center shrinks to `MinCenter`. Then the trailing panel (Right or Bottom) shrinks to its minimum, then the leading panel (Left or Top). Then the center shrinks to zero. After that, minimums hold and the dash clips at its trailing edge under the existing overflow rule. Growth reverses the order.
- **Stored preferences.** Lack of room never changes stored `Size`. A `Size` below the effective minimum displays at the minimum, and a nonzero `MaxSize` caps the display.
- **Precision.** Solve in physical pixels without losing a pixel to rounding. Panel and center bodies are columns with exact sizes on both axes, no padding and a 10-unit gap. Their content clips to them.
- **Available room.** Apply the container's normal layout constraints and padding. The dash fills a bounded offer on each axis. On an unbounded axis use the displayed panel preferences, `MinCenter` and gutters.
- **Clipped panels.** A panel clipped to nothing still has its draw function called. Its control state and focus identity survive as for other clipped content, and stage 4's eligibility rule removes it from routing.

Panels and the center draw the existing region face. A gutter shows the window background with a grip mark about 24 units long, 2 units thick, centered and aligned with the gutter. The mark is accent-colored while its gesture is active. Gutters of `Fixed` panels, and of panels in transition, are plain spacing with no mark.

## Resize gestures

A live gutter belongs to a shown, settled, non-`Fixed` panel. Its hit area is the gutter as clipped in the last completed layout. It is not a control: it never takes focus, is never a Tab stop, takes no keys and is not offered to the wheel. Gutters are disjoint from each other and from the neighboring panels. An enclosing `ActionRegion` can cover the whole dash. Resolve a gutter press before that region's background so it cannot steal focus. Inert spacing starts no gesture.

- **Press.** A left press on a live gutter takes UI capture, the same capture faders use, and cancels any other gesture. It leaves control and region focus unchanged and writes nothing.
  - Record the press coordinate along the resize axis. Let `P` be the solved panel extent in physical pixels before clipping, and `S` the center's spare pixels above its pixel minimum, floored at zero. At width 200 and scale 1, Right contributes 120 even though only 68 are visible.
  - Divide `P` and `P + S` by the press scale and clamp both to the effective logical panel limits. These are the anchor and fixed upper bound. The lower bound is the effective minimum. Use the layout's pixel rounding throughout.
- **Motion.** Subtract the press coordinates from `platform.Input.X` and `.Y` for `dx` and `dy`, positive rightward and downward. These inputs are already logical. Do not divide by scale again. Add `dx` for Left, `-dx` for Right, `dy` for Top or `-dy` for Bottom to the anchor. Thus moving any gutter toward the center grows its panel.
  - Round the target to whole logical units, then clamp to the drag bounds. Keep fractional bounds where needed and use the exact bounded anchor on return. Compare successive targets in press-scale pixels, starting at `P`. Write `Size` when the pixel target changes or the application has changed `Size` since the press or the gesture's last write. This preserves a constrained preference on a push against a stop. At 125% scale a preference of 300 capped at 250 solves to 313 pixels. Its anchor and upper bound are both 250 and a push to grow keeps 300.
  - The write happens while queued input is processed, before the view runs, where stage 4 runs shortcut handlers. It goes to the `*Dash` recorded at that edge in the last completed frame.
  - Writes are immediate. They do not join the one-edit-per-evaluation deferral, and later input does not wait for them.
  - Keep the `Size` observed at press or last written by the gesture for that comparison. An application edit during capture therefore yields to the next motion even at a stop.
- **Release.** Compare the release coordinate with the last processed coordinate on this axis, initially the press coordinate. If different, process a final motion, including a return to the anchor. Then end capture. A click writes nothing, so a panel preferring 300 but shown at 200 keeps 300.
- **Cancellation.** The gesture ends with no further write on native focus loss, capture loss, Tab, queue overflow, the panel starting to hide or becoming absent, or removal of the dash. Writes already made remain. Native capture is released through the existing path.
- **Window shrinking mid-drag.** If the window shrinks during a drag, the allowance stays fixed and the shrink order decides what is displayed.

The 600-wide example must hold: Left 300, Center 80, Right 208 (preferring 250). Dragging Left in to 290 lets Right recover to 218. Releasing at the original press coordinate restores Left to 300 and Right to 208 even if no move event reported the return.

## Resize cursors (internal)

Add backend-owned cursor zones on the pattern of `FrameResult.ActionKeys` → `Backend.SetActionKeys`. Hover never reaches the core and requests no frames. The API stays internal.

- **`platform`:**
  - `Cursor` with `CursorDefault`, `CursorResizeHorizontal` and `CursorResizeVertical`;
  - `CursorZone{Rect image.Rectangle; Cursor Cursor}` in the surface's physical pixels;
  - `Backend.SetCursorZones(ID, []CursorZone) error`, which never delivers events.
  - The fake backend records the calls.
  - Plain and browser windows never receive zones.
- **`appcore`:** a `FrameResult` field carries the zones. The core forwards them only when they differ from what it last sent, on the UI thread, under the closed-window conventions of `SetActionKeys`. An empty list turns zones off.
- **`ui`:** zones are the live gutters as clipped by hit testing in the last completed layout. Left and Right use the horizontal resize cursor, Top and Bottom the vertical one. `Fixed` panels, panels in transition and fully clipped gutters have no zone.
- **Capture.** At left press, hit-test the press position against the current zones and set the matching resize cursor even if no hover preceded the press. Hold it throughout capture, including outside the gutter. At button release or cancellation, clear the hold and refresh from the current pointer position and zones without waiting for movement. Restore the default off a gutter and leave other windows' cursors alone. Use the existing capture and cancellation paths.
- **GTK:**
  - Bind `gdk_cursor_new_from_name` (`ew-resize`, `ns-resize`), `gdk_window_set_cursor` and `gtk_widget_get_window`. Create the cursors once and cache them.
  - The backend handles motion without button 1 itself: it sets the zone's cursor, or NULL outside zones, only when the shape changes. That motion is never queued.
  - Use the implicit grab during a drag. Clear the cursor hold on release, a broken grab or a core `ReleaseCapture` request, even though GTK manages the grab itself. Clear any cached override when the last zone goes away outside a drag.
  - Hover tracking: `gtk_widget_add_events` (used today) only adds events, and `gtk_widget_set_events` needs an unrealized widget. Investigate `gdk_window_set_events` on the area's window to enable hover motion only while zones exist. If that becomes complicated, enable motion once for a window when it first receives zones and filter internally.
  - Record which approach was used. Windows that never receive zones must see no change in event mask or idle behavior.
- **Win32:**
  - Load `IDC_SIZEWE` (32644) and `IDC_SIZENS` (32645) once.
  - On `WM_SETCURSOR` with `HTCLIENT`, read `GetCursorPos`, convert with the existing `ScreenToClient`, and hit-test the zones. On a hit, call `SetCursor` and return TRUE. Otherwise fall through to `DefWindowProc`, which uses the class arrow.
  - Use the same zone lookup on press and at the end of capture. Do not rely on `WM_SETCURSOR` during capture or on a later motion to clear the resize shape.
  - Add no `WM_MOUSEMOVE` tracking.
- **Final layout.** Native button-up can precede the frame that applies the release position. When changed zones arrive outside capture, refresh the cursor from the new zones if the pointer is over this window's client area. Reuse the backend lookup. No polling or additional frame is needed.

## Visibility transitions

Each edge keeps a framework record under its stable path: progress `p` from 0 (hidden) to 1 (shown), the progress when the current transition started, and its start time.

- **Starting.** `Frame.Dash` starts a transition at the frame that first observes a change of `Visible`, using that frame's `f.now`. Time elapsed before that frame never counts: after ten idle seconds, `Alt+R` still animates over the next 100 ms.
- **Timing.** Progress moves linearly over 100 ms from the start. A reversal mid-flight restarts from the current progress at the observing frame.
- **Frames.** An unfinished transition sets `f.animate`. A settled dash leaves other animation requests alone. A window hidden mid-transition finishes it on return under the existing scheduler.
- **New records.** The first frame that records a dash or an edge starts settled at the current `Visible`. Drop records for absent edges and missing dashes. A hidden edge with a slot and draw function remains present.
- **Geometry.** Resolve the effective minimum and clamp the preferred size to the panel limits first. Scale that size, the effective minimum and the gutter by `p` before the space solve so the endpoints match the hidden and settled layouts.
- **Content.**
  - The empty face and inert gutter animate.
  - The draw function is called only once the panel has settled shown. It stops at the frame that starts hiding, so the panel's region and controls leave at once, under the existing removal rules.
  - A drag on a panel that starts hiding is cancelled.
- **Immediate changes.** Precedence switches, slot changes and drags are immediate. The duration is fixed; there is no `TransitionMs`. Reduced-motion settings are a recorded limitation.

## Focus and routing

Each edge panel and the center is an action region with its registry. Stage 4 behavior is unchanged: background press focus, child focus activating its region, Tab entry from a focused background, the outline dimmed without native focus, and clipped or removed regions leaving routing. A gutter press does not change focus. Showing a panel does not focus it.

- **The default route.** When no region is active, the first dash recorded in the last completed layout owns the default route. Routing always reads that layout, as stage 4's does. "No region active" means nothing is focused or focus is on a control outside every region.
  - Shortcuts then try that dash's center, its enclosing regions, and then the window.
  - The center is outlined while it holds the default.
  - If that center is fully clipped, shortcuts go to the window. Do not search other dashes for a replacement.
- **Routing is not focus.** Keep the default-route lookup separate from `focusedRegion()`, which `enterRegion()` and traversal use. Tab from an unfocused window follows ordinary traversal.
- **A default, not a fallback.** With an edge focused, an unbound or disabled chord goes through that edge's enclosing regions and then the window, never the center.
- **Implementation.** Identify the first dash when recording it, before visiting its children. Mark only its center as the default candidate. A helper shared by `shortcut()` and the outline uses the focused region if any, otherwise that one center if eligible, otherwise no local route.
- **Draw order.** Draw functions run in reading order for the current precedence. Horizontal runs Top, Left, Center, Right, Bottom; vertical runs Left, Top, Center, Bottom, Right. That order sets Tab order. Document it, since applications can observe it.
- **Dash-wide actions.** The application wraps the dash in an `ActionRegion`. Add no manager-wide registry.

## SizeDebugger

`Frame.SizeDebugger(showLabel bool)` is keyless, stateless and independent of `Dash`.

- **Size.** It fills the room left in its row or column as if it had `Flex: 1`, and takes the container's full cross size. Implement it as an internal fill node, so the documented flex rules apply unchanged. On an unbounded axis use its intrinsic extent, 120 wide or 80 high.
- **Drawing.** It draws a 4-unit inset outline and both diagonals in a muted accent.
- **Label.** With `showLabel`, it centers `( x: W, y: H )`, its own allocated size in whole logical units (physical size divided by scale, rounded), clipped to itself. The label is shaped at layout from the solved size; nothing re-enters the view.

## Example

`examples/dfx2_example_dash`: a 1200 × 800 window titled "Dash", with horizontal precedence.

- **Panels.**
  - Sizes: Left 300, Right 250, Top 200 and Bottom 150.
  - Minimums: 120 for Left and Right, 80 for Top and Bottom.
  - `MinCenter` keeps its default.
  - Each of the five parts has a `sizePanel`: its `showLabel` flag, starting true, and a registry with `Shift+Alt+D` → toggle label. The center's registry is `CenterActions`.
- **Window bindings.** `Alt+L`, `Alt+R`, `Alt+T` and `Alt+B` toggle the edges, `Alt+P` swaps precedence and `Ctrl+Q` quits.
- **Toolbar.** The view starts with a toolbar row: checkboxes "Left  Alt+L", "Right  Alt+R", "Top  Alt+T" and "Bottom  Alt+B" bound to `Visible`, and a "Swap precedence  Alt+P" button. Each calls the same operation as its shortcut. Because the toolbar is recorded before `Frame.Dash`, its edits take effect in the same frame.
- **The dash.** `f.Dash("dash", ui.Layout{Flex: 1}, …)` follows. Each part holds a "Size label  Shift+Alt+D" checkbox and a `SizeDebugger`, arranged so the debugger keeps the dimension being resized:
  - **Left and Right:** checkbox above the debugger.
  - **Top and Bottom:** a `Row{Flex: 1, Gap: 10}` with the checkbox beside the debugger.
  - **Center:** checkbox above.

  When a panel is unconstrained, its debugger's resized dimension equals its preference.
- **Status line.** A label after the dash shows the precedence and the four stored preferences.
- **Stdout.** Every operation prints one line naming the part or edge, as in stage 4. The view also prints the stored preferences whenever they differ from the last printed values, so drivers can observe drag writes without framework hooks.

**README.** It includes:

- the bindings;
- run instructions and prerequisites;
- the routing rule, including the outlined center default;
- an example of a stored preference under constraint. At a dash width of 450, Left prefers 300 and shows 238. Widening alone restores 300. Dragging Left smaller and back to 238 first makes 238 the new preference.
- a short "Differences from dfx" section;
- the hands-on checklist.

The differences to cover: layout instead of overlap, with a shrink order; the gutter instead of the corner grip; the empty face drawn by elapsed time; region focus with the center default; the app-owned label flag; no `TopMargin`.

Add the example to the `make clean` list in the Makefile and root README together.

## Proportionate checks

Use a few focused tests that combine related checks.

- **Geometry.**
  - Decision 3's width table under horizontal precedence, and the height thresholds (442, 372, 252, 172).
  - The same rows transposed under vertical precedence.
  - Hidden panels take no gutter.
  - Overflow clipping.
  - Scale 1.25 and 2 without lost pixels.
  - Unbounded measurement.
  - `Size` below its minimum.
  - Validation panics.
- **Resize.**
  - The anchor is the displayed size: shown 200, preferring 300, drag in 10 → 190.
  - Click without motion writes nothing.
  - A release carrying final movement applies it; one without movement adds no write.
  - The 600-wide reversal with the return carried by release alone. Check the direction on all four edges.
  - Clamps at minimum, maximum and allowance, including the 125% stop, a fractional limit and the clipped Right at width 200. At 125%, also move Left 25 physical pixels left without hitting a limit. A 200-unit panel becomes 180.
  - `Fixed` and transitioning gutters are inert.
  - A gutter press inside a wrapping `ActionRegion` keeps child focus and starts the drag.
  - With a drag at its 200-unit ceiling, an application write of 180 yields to 200 on the next motion against the same stop.
  - Cancellation on focus loss and on hiding.
  - A label recorded before the dash shows the new `Size` in the same frame.
- **Transitions.**
  - Progress at 0, 50 and 100 ms.
  - A transition starting after a ten-second idle gap still takes 100 ms.
  - No animation request once settled.
  - Reversal.
  - The constrained show sequence at width 600.
  - No transition on first appearance.
  - No draw-function call while hiding or before the panel settles shown.
- **Routing.**
  - With nothing focused, with focus on a control outside the dash, and with edge focus.
  - With Left focused, an unbound and a disabled chord skip the center.
  - The focused edge hiding.
  - The focused edge clipped out and back.
  - With the first center clipped to zero and a second dash visible, no center gets the default outline and the window gets the shortcut.
  - Tab order under both precedences.
  - Initial Tab traversal from an unfocused window with the default active.
- **SizeDebugger.**
  - Filling in a column and a row.
  - Logical label dimensions at scale 2.
  - The unbounded size.
- **Cursors.**
  - Zones from clipped live gutters only.
  - The core forwards zones only when they change.
  - GTK: the hover filter never queues; opt-in or first-use enabling; zone lookup at scale.
  - Win32: `WM_SETCURSOR` with `HTCLIENT` in and out of zones, fallthrough, and no handling under capture.
  - Press a live gutter without prior hover, hold outside it, then release or cancel. In the release-only reversal, check that the stationary pointer over the restored gutter gets its resize cursor when the new zones arrive.
  - Hover over a zone does no frame work (idle).

Run the full no-cgo suite and vet, Windows vet and the examples' cross-build. A race check is needed only if zone storage is shared across goroutines.

**Regressions.** Press, capture and region routing are shared, and the GTK event mask and Win32 window procedure change. On Linux, rerun the stage 4 actions driver and the mixer controls regression (`synthetic-mixer/linux/controls_drive.py --no-text`). On Windows, the implementer reruns the actions driver and the mixer controls regression natively. Do not repeat the browser or lifetime archives.

**Linux native audition.** Add `evidence/example-ports/linux/dash_drive.py` on the pattern of `actions_drive.py`, inside the nested GNOME Shell. Run it once on Wayland and once on XWayland at scale 1, using stdout lines and compositor pixels. It should cover:

- toggles by shortcut and by checkbox, including a toggle after an idle gap with mid-transition captures;
- precedence swaps;
- a drag on each gutter, observing the stored-preference lines;
- the reversal sequence;
- window resizes through the shrink thresholds and back, with preferences restored. For this and the reversal, record the measured dash rectangle and the starting preference line with the captures. Compare the thresholds with the dash itself, excluding window decorations, root padding, toolbar and status line.
- `Shift+Alt+D` routing with nothing focused, then each edge. Focus Left and toggle Right in the toolbar so Left stays visible. Check that only the center label toggles. Separately hide the focused edge and check the center route.
- idle after settling.

Cursor shape is not visible in captures; cover it in the modeled tests and by hand.

**Linux hands-on checklist** (for Michael):

1. Start the example. All five size labels show. Press `Shift+Alt+D`: the center's label toggles, and the center is outlined.
2. Click Left's background, then press `Shift+Alt+D`: only Left toggles. Repeat for Right, Top and Bottom. Focus Left and click Right's toolbar checkbox. Left stays visible and the shortcut toggles only the center label.
3. `Alt+L/R/T/B` and the toolbar checkboxes hide and show the panels with a short slide and no content while moving. Hide the focused panel: the next `Shift+Alt+D` goes to the center.
4. Focus Left and press `Alt+P`. Check the corners swap and `Shift+Alt+D` still toggles Left. Swap back with the toolbar button and check the corner positions and label states. The click itself focuses the button.
5. Hover each gutter: the cursor becomes the matching resize cursor, and the arrow returns off it. Drag each gutter: the panel follows, the grip mark lights, the cursor holds outside the gutter, and the status line updates. A click without movement changes nothing. To check cancellation, hold Left's gutter still and press `Alt+L`. Look for the arrow before moving or releasing the pointer. Show Left again.
6. Narrow the window slowly: the center gives way, then Right, then Left; then the center vanishes; then the trailing panel clips. Widen it again: every panel returns to its status-line preference.
7. In a narrowed window, drag a panel in and back to its start: the other panel recovers and then returns.
8. Leave the window alone, and hover a gutter without clicking: the window stays idle. `Ctrl+Q` exits 0. Closing the window also exits 0.

**Windows.** The Windows implementer runs native tests and vet, extends the SendInput driver for the same operations, and checks cursors with `GetCursorInfo` over a vertical gutter, a horizontal gutter and the center. Michael works through the same hands-on checklist, including `Alt+L/R/T/B/P` with no menu mode. Remote Desktop capture limits from stage 4 apply.

## Evidence

Keep `evidence/example-ports/stage-5.md` compact, distinguishing modeled tests, automated native runs and operator reports. It records:

- the candidate revision and binary hashes;
- host details;
- focused test and suite results;
- which GTK hover-tracking approach was used and why;
- the native driver summaries for Wayland and XWayland, with mid-transition captures;
- the regression results;
- Michael's hands-on report;
- known limits including reduced motion, the fixed transition and no keyboard resizing;
- the Windows handoff, with a section for Windows results.

Update `docs/current/ui.md` and `runtime.md` only for implemented behavior.

## Review and handoff

Once authorized, implement stage 5 only. Run one Terminus stage review with the calibrated project canon and present material findings for disposition. Do not chase unrelated hardening or reopen accepted deferrals. A change to auditioned behavior needs the affected check, not every historical matrix.

Michael's Linux hands-on pass precedes his candidate commit and the Windows transfer. Return for acceptance after both hosts. Agents do not commit or push. This order authorizes no canon changes and no work on filetree, workspace, nodecanvas or Sessionmixer.

## Plan review status

Mercurius `s_iMt0vz66MM4u`, round 1, returned `needs_changes`. The revisions clarify drag direction and release, pre-clip sizes and rounding, cursor behavior at capture boundaries, default ownership and gutter priority. The planned native checks use the measured dash bounds.

Round 2 returned `needs_changes`. The order now uses the press layout's pixels to preserve preferences at a stop, refreshes the cursor when the final zones arrive and isolates toolbar focus from removal in the audition.

Round 3 returned `needs_changes`. The order makes the logical units of `platform.Input` explicit, covers an intervening application write at the drag limit and uses `Alt+P` to test focus across a precedence switch.

Round 4 returned `ready_to_build` on 2026-12-14 with no concerns or questions. Both advisories are reflected above in the hands-on cursor cancellation check and the README example of a resize under constraint. This was a plan review. Implementation status is at the top.
