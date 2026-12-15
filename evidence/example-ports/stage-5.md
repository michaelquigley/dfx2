# Example ports stage 5: dash

Stage 5 of the [extended example ports](../../docs/future/example-ports-extended.md#stage-5-dash) follows its [work order](../../docs/future/example-ports-dash-work-order.md). The candidate is based on `7b9957f`. It adds `Frame.Dash`, `Frame.SizeDebugger`, backend-owned resize cursors and `examples/dfx2_example_dash`. The corrected candidate passed the automated Linux checks and Michael's hands-on audition. Native Windows validation and acceptance are pending.

Host: Linux 7.0.0-48-generic amd64, Go 1.27.4, GTK 3.24.52, Cairo 1.18.4, GNOME Shell 50.1 (nested, headless). Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

## What was added

- **`ui`:**
  - `dash.go`: `DashManager`, `Dash`, `DashViews` and `Frame.Dash`, with the space solve, gutter drags and visibility transitions.
  - `region.go`: the default route to the first dash's center, kept apart from `focusedRegion()`.
  - `Frame.SizeDebugger`, laid out as a leaf with `Flex: 1`.
- **`internal/platform`:** `Cursor`, `CursorZone` and `Backend.SetCursorZones`. The fake backend records the calls.
- **`internal/appcore`:** `FrameResult.CursorZones`, forwarded only when the list changes.
- **GTK and Win32:** `cursor_linux_amd64.go` and `cursor_amd64.go`.
- **`examples/dfx2_example_dash`** and its README, plus the clean lists in the Makefile and root README.

## Choices within the order

- **GTK hover tracking uses `gdk_window_set_events`.** It adds plain motion to the area's live event mask while the window has zones and removes it with the last one. It needed no more code than enabling motion once, and it leaves every other window's mask alone. `gtk_widget_add_events` makes the same GDK call itself.
- **The X11 and Wayland pointer position comes from `gdk_window_get_device_position`.** Its return value is ignored, because GDK shows an area's cursor only over that area.
- **A reversed transition takes a full 100 ms** from where the panel is, as the design says. It does not keep the original speed.
- **`Fixed` set during a drag cancels it,** as hiding does, and so does putting another `*Dash` in the slot. The order did not name these cases. The edge keeps its identity for layout and focus either way.
- **When the trailing panel is clipped out of sight, the center is already zero wide.** Shortcuts then go to the window, not the center.

## Automated checks

**Gates:** `go test ./... -count=1`, `go vet ./...`, Windows vet, gofmt and Windows cross-builds of all the examples pass.

- **`ui/dash_test.go`:**
  - The width table and the height thresholds, under both precedences and back again, with corner positions and stored sizes unchanged.
  - Every pixel covered at scales 1.25, 1.5 and 2 over 20 widths. Limits, hidden panels, unbounded measurement and validation panics.
  - Resizing: the anchor, clicks, stops, application writes during a drag, release-only movement, all four directions, the fixed allowance, fractional limits, 125% scale, a clipped Right and the 600-wide reversal.
  - `Fixed` gutters, focus kept inside a wrapping region, and six ways a drag is canceled. Replacing a panel ends its drag without touching the new panel or the edge's focus. A window that shrinks during a drag keeps it.
  - Transitions: the start after ten idle seconds, midpoints, reversal, the constrained show sequence, and no draw function while moving.
  - Routing: the default, focus outside every region, focused edges with unbound and disabled chords, hiding, clipping, a second dash, the first Tab, and Tab order under both precedences.
  - `SizeDebugger` filling and labels at scale 2, and cursor zones.
- **`internal/appcore`:** zones reach the backend only when they change.
- **GTK, modeled:** hover changes the cursor at scale 1.5 and queues nothing; the event mask with and without zones; a stationary pointer; a press held outside the zone; release, cancellation and a broken grab. The header comparison covers the seven new bindings.
- **Win32, modeled:** `WM_SETCURSOR` in and out of zones, over the frame and under capture; the pointer over another window or unavailable; press, release, cancellation and lost capture; another window's zones stored but not shown during a drag.
- **Race check:** `go test -race` over `./ui`, `./internal/appcore` and `./internal/platform/...` passes once.

## Native Linux audition

[`linux/dash_drive.py`](linux/dash_drive.py) runs inside the nested GNOME Shell from `synthetic-mixer/linux/controls_drive.py --exec`, at scale 1, once on Wayland and once on XWayland (`--gdk-backend x11`). Input comes from the shell's virtual devices. The example has no hooks. The driver measures the dash and its parts in compositor pixels, so window decorations, root padding, toolbar and status line are excluded. It reads operations and stored sizes from stdout, and the cursor from the compositor's own sprite.

The corrected candidate is `f56a467a123a2660…`, which rebuilds identically from the tree. All 77 checks pass on both backends. [`linux/stage-5-corrected/wayland`](linux/stage-5-corrected/wayland/) and [`x11`](linux/stage-5-corrected/x11/) hold `summary.json` with the measured dash rectangles, stderr and screenshots. The Windows cross-build, not run, is `7dd0189e57b4c09c…`.

The [runs before the review](linux/stage-5/) used `76e4e0adaa8887aa…` and passed the driver's earlier 69 checks. They are kept as they were.

| Check | Result (both backends) |
| --- | --- |
| Start, stored sizes 300, 250, 200, 150 | the dash measures 1168 × 696 from (16, 95) in the frame; the center is outlined |
| `Shift+Alt+D`, nothing focused | only the center's label |
| Each edge focused by a background click | only that edge's label |
| Left focused, then the toolbar's Right checkbox | Right hides, Left stays, the shortcut goes to the center |
| Focused Left hidden by `Alt+L` | the shortcut goes to the center |
| `Alt+R` after 3 idle seconds | the widths captured over the slide grow steadily to 250, with an empty face on the way; hiding mirrors it |
| `Alt+P`, then the toolbar button | Left and Right take the corners, Left keeps focus; the button swaps back |
| A 40-unit drag on each gutter, and back | size and panel follow the pointer; the grip mark lights |
| Cursor for each gutter | arrow in the center, resize over the gutter |
| Each gutter dragged 40 units past its panel's minimum | the gutter stops and the pointer goes on, 37 pixels inside the panel and clear of every gutter. The resize cursor holds there, and the release alone restores the arrow |
| Held press on Left's gutter, then `Alt+L` | the arrow returns with the pointer still; the resize cursor comes back when Left does |
| Click on a gutter | nothing printed |
| 80 hover moves across a gutter | 6 CPU ticks on Wayland and 5 on XWayland, against 126 and 97 for 80 drag moves |
| Dash widths 1000, 642, 600, 512, 450, 332, 252, 200 and back | the design's table exactly, with 68 of Right's 120 visible at 200; no stored size printed |
| Dash heights 442, 372, 252 and back | 200/80/150, 200/80/80, 80/80/80, then 200/347/150 |
| Reversal at dash width 600, starting from 300 and 250 | 290/80/218, then 300/80/208; stored sizes back to 300 and 250 |
| Settled window | 0 CPU ticks over 3 s |
| `Ctrl+Q`; closing the window | exit 0, empty stderr |

The mid-transition captures are `dash-hide-right-*ms.png` and `dash-show-right-*ms.png` in each run's directory. The times are when the shell was asked to capture, so they are approximate. The driver refuses an output directory that holds an earlier run, and fails unless every requested capture completes at the window's size.

An earlier round ran binaries built with cgo enabled by mistake. Its results matched, but it was discarded. Its first XWayland pass also failed one check: the hover limit was a guessed 4 ticks and the run used 5. The driver now compares hover with the same number of drag moves.

## Regressions

Press, capture, region routing, the GTK event mask and the Win32 window procedure changed, so the order's two Linux regressions were rerun:

- The **stage 4 actions driver** passes 29/29 on [Wayland](linux/stage-5/actions-wayland/summary.json) and [XWayland](linux/stage-5/actions-x11/summary.json), on `75dfb37d59314785…`.
- The **mixer controls regression** (`controls_drive.py --no-text`) passes [17/17](linux/stage-5/mixer-smoke/summary.json) on Wayland with a clean drain and exit 0, on `af31f1ae94167ebc…`.

These ran before the review fixes and were not repeated. The fixes change dash drag ownership, which neither example uses, and Win32 code.

## Known limits

- **Windows:** nothing has run there. The cursor code is modeled from documented API behavior.
- **Physical devices and scales:** virtual devices at scale 1 only. Other scales are portable tests.
- **Release-only movement:** the compositor always sends motion before a release, so a release that alone carries movement is covered by portable tests.
- **Cursor shape:** the driver tells the arrow from a resize cursor, not horizontal from vertical. That is in the hands-on list.
- **By design:** no keyboard resizing, a fixed 100 ms transition, and no reduced-motion setting.

## Linux hands-on checklist

On 2026-12-15 Michael reported that the corrected dash example looked good on Linux. He gave an overall assessment without separate results by device, cursor direction or display scale.

To repeat the audition, run `CGO_ENABLED=0 go run ./examples/dfx2_example_dash` and follow the [eight steps in the README](../../examples/dfx2_example_dash/README.md#hands-on). Pay particular attention to the following checks.

1. **Cursors (step 5).** Left–right arrows over the two upright gutters, up–down over the two flat ones. The cursor stays during a drag that leaves the gutter. Hold Left's gutter and press `Alt+L`: the arrow returns before you move.
2. **Feel.** Is the 6-unit gutter easy to hit, and does the tenth-of-a-second slide look right (step 3)?
3. **Narrowing by hand (steps 6 and 7).** The order in which parts give way should look deliberate, and every panel should come back.
4. **Display scaling,** if convenient: a drag should track the pointer on a scaled display.

## Windows handoff

On the Windows host, after the Linux candidate is committed, with `CGO_ENABLED=0`:

1. `go test ./... -count=1` and `go vet ./...`. The Win32 model tests also run there.
2. Extend the SendInput driver from [`windows/actions/`](windows/actions/) to cover the same operations as `dash_drive.py`: toggles by shortcut and checkbox, precedence, a drag on each gutter, the reversal at a dash width of 600, the width and height thresholds measured on the dash itself, `Shift+Alt+D` routing, and idle. Use scan codes, and capture with `PrintWindow` if `BitBlt` goes black.
3. Check cursors with `GetCursorInfo` against `LoadCursorW` handles: `IDC_SIZEWE` over an upright gutter, `IDC_SIZENS` over a flat one and `IDC_ARROW` over the center. Then check these in particular:
   - a press on a gutter without hovering it first, with the pointer placed and pressed in one `SendInput` batch;
   - the shape held while a drag is off the gutter. Drag past the panel's minimum, as `dash_drive.py` does, or the gutter follows the pointer and the check proves nothing;
   - the arrow after a release at that same point, and after `Alt+L` cancels a held press, with no further motion;
   - the resize cursor after a release whose final position puts the gutter back under the pointer;
   - the window's own frame cursors at its edges, and another window's cursor on top of this one, unchanged;
   - if convenient, one process with two dash windows, from a temporary diagnostic build: drag in A with the pointer over B while B's panels change. A's cursor holds, and B's is right at the next pointer movement after the release. The example opens one window, so otherwise this stays modeled.
4. Michael works through the README's hands-on list, including `Alt+L`, `Alt+R`, `Alt+T`, `Alt+B` and `Alt+P` with no menu mode and no beep.
5. Rerun the stage 4 actions driver and the mixer controls regression natively. The window procedure and the capture paths changed.

Stage 4's Remote Desktop capture limits apply. Keep native results, operator reports and modeled tests distinct in the section below.

## Windows results

Pending.

## Review status

Terminus `f901c257058a` (project rubric, 11 qualities, all 125 starting-point files covered) was **not clean**: four blocking findings and one advisory, each confirmed against the code. On 2026-12-15 Michael approved fixing the four and deferring the advisory, with no further Terminus round. The fixes are in the corrected candidate.

- **`dash-drag-retargets-replaced-panel` (blocking, fixed).** A drag was matched by path only, so swapping the `*Dash` in a slot let the next motion write to the replacement, below its minimum. The drag now remembers the panel that was pressed and is canceled when the slot holds another. The stable edge identity still serves layout and focus. The regression test fails without the check.
- **`win32-cursor-refresh-overrides-capture` (blocking, fixed, modeled).** New zones in one window could change the cursor during another window's drag. No window refreshes the cursor while any of them has capture, and new zones are still stored. The two-window model test fails without the check.
- **`linux-cursor-audition-does-not-test-capture-boundaries` (blocking, fixed).** The gutter followed the pointer, so the driver never sampled the cursor away from it, and it moved before sampling the arrow. It now drags past each panel's minimum, checks from the capture that the pointer is clear of every gutter, and samples before and after the release at one point.
- **`dash-transition-captures-can-be-stale` (blocking, fixed).** The driver could read captures left by an earlier run in the same directory. It now needs a fresh directory and every capture to succeed. The earlier archived runs used emptied directories, so their captures are their own.
- **`implemented-dash-design-remains-in-future` (advisory, deferred).** The planning documents stay until acceptance.
