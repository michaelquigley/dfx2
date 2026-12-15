# Example ports stage 5: dash

Michael accepted stage 5 on 2026-12-15 with the recorded [coverage limits](#known-limits) and [review dispositions](#review-status). Candidate `8023c02` added [dash panels](../../docs/current/ui.md#dash), `Frame.SizeDebugger`, backend-owned resize cursors and `examples/dfx2_example_dash`. It passed automated and hands-on checks on Linux and [Windows](#windows-results). The Windows return is `ff82a25`. The [design](../../docs/future/example-ports-extended.md#stage-5-dash) and [completed order](../../docs/future/example-ports-dash-work-order.md) preserve the original scope.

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

- **Input and scale.** The automated native runs used synthetic input at scale 1, with one 96 DPI display on Windows. Other scales have portable test coverage. The hands-on results are separate operator reports.
- **Release-only movement.** The native runs delivered motion before release. Portable tests cover movement reported only on release.
- **Cursor shape.** The Linux driver distinguishes the arrow from a resize cursor. The Windows driver also verified the horizontal and vertical shapes and capture across two windows.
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

For screen capture, see the [Windows driver findings](#windows-results) on bitmap readback. Keep native results, operator reports and modeled tests distinct in the section below.

## Windows results

Run on the Windows host at **`8023c0250c7c486daf53f940f46d35308dd39d1a`** (the committed candidate), clean tree before the runs, `CGO_ENABLED=0` throughout, no production code changed. Host: Windows 10 Pro 10.0.19045, Go 1.27.4, Remote Desktop session `rdp-tcp#11` `Active`, one display at 3440×1440 and 96 DPI, `en-US` the only layout. Input is **synthetic `SendInput` in the interactive session** from a new driver, [`windows/dash/`](windows/dash/), adapted from the stage 4 actions driver and following [`linux/dash_drive.py`](linux/dash_drive.py) operation for operation; no physical mouse or keyboard. The cursor is read with `GetCursorInfo` and compared with the `LoadCursorW` handles of the stock cursors, so unlike the Linux driver this one tells `IDC_SIZEWE` from `IDC_SIZENS`. The dash and its parts are measured in client pixels from their colors; the toolbar and the status line never count. Michael's hands-on pass, below, is reported clean. Evidence: [`windows/stage-5-dash/`](windows/stage-5-dash/), the binaries' SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** `dfx2_example_dash` from the clean tree, `34771d01…05acd` (`vcs.modified=false`); a diagnostic build, `faeb0d7a…1e173`, from [`diagnostics.patch`](windows/stage-5-dash/diagnostics.patch): a `-two` flag that opens a second window, `Dash B`, whose right panel toggles every second through `Window.Go` and `Post`. The patch was removed before the final suite run. The regression binaries were built from the same tree while untracked evidence files existed, so their stamps read `vcs.modified=true`; no tracked file differed.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 19 packages and `go vet ./...` is clean, both before the driver work and after the diagnostic came out. The Win32 model tests ran here as part of the suite.

**The dash example, scripted** (`main.result.json`, clean build, **85 of 85** checks; `close.result.json`, 2 of 2; `two.result.json`, diagnostic build, 6 of 6). Stored sizes come from the example's stdout, the dash from screenshots of the client area, the cursor from the desktop. The window is 1200×800 logical at scale 1.

| Check | Result |
| --- | --- |
| Start, stored sizes 300, 250, 200, 150 | the dash measures 1168 × 700 from (16, 56) in the client; across 300, 606, 250 and down 200, 338, 150; the center is outlined |
| `Shift+Alt+D`, nothing focused | only the center's label |
| Each edge focused by a background click | only that edge's label; Left's outline replaces the center's |
| Left focused, then the toolbar's Right checkbox | Right hides, Left stays at 300, the shortcut goes to the center; the checkbox shows Right again at 250 |
| Focused Left hidden by `Alt+L` | the shortcut goes to the center; `Alt+L` shows it |
| `Alt+T`, `Alt+B` | two bands while hidden, three again |
| `Alt+R` after 3 idle seconds | Right's width in screen copies: 207 at 54 ms, 36 at 114 ms, 0 from 175 ms; showing: 42 at 52 ms, 217 at 114 ms, 250 from 174 ms; every mid-transition capture is an empty face |
| `Alt+P`, then the toolbar button | Left and Right take the full height at 300 and 250, Left keeps focus; the button swaps back |
| A 40-unit drag on each gutter, and back | size and panel follow the pointer, the stored sizes line prints on the way, the grip mark is accent; motion along the gutter's own axis changes nothing |
| Cursor for each gutter | arrow in the center, `IDC_SIZEWE` over Left's and Right's gutters, `IDC_SIZENS` over Top's and Bottom's |
| A release whose final position puts the gutter back under the pointer | the resize cursor stays, with no further motion |
| Each gutter dragged 40 units past its panel's minimum | the gutter stops at 120 (Left, Right) or 80 (Top, Bottom) and the pointer goes on, 37 pixels inside the panel and clear of every gutter; the resize cursor holds there and the release alone restores the arrow |
| Held press on Left's gutter, then `Alt+L` | the arrow returns with the pointer still; `IDC_SIZEWE` comes back when Left does |
| Click on a gutter | nothing printed |
| Pointer placed on Left's gutter and pressed in one `SendInput` batch, from the center | `IDC_SIZEWE` at once; the pointer landed at x 319 inside the gutter's 316 to 322 |
| The window's own frame | `IDC_SIZEWE` at the left edge, `IDC_SIZENS` at the bottom edge, arrow on the caption |
| A second process's dash window, topmost, its center over this window's Left gutter; `Alt+R` twice to this window | the arrow throughout the other window's zone changes; after the second window closes, the gutter under the pointer shows `IDC_SIZEWE` at the next motion |
| 80 hover moves across a gutter against 80 drag moves | 0.0 ms against 1375 ms of process CPU (`GetProcessTimes`): hover enters no frame |
| Dash widths 1000, 642, 600, 512, 450, 332, 252, 200 and back | the design's table exactly, as on Linux, with 68 of Right's 120 visible at 200; no stored size printed. The dash loses 17 then 34 pixels of height from 512 down, where the status line wraps |
| Dash heights 442, 372, 252 and back | 200/80/150, 200/80/80, 80/80/80, then 200/347/150 |
| Reversal at dash width 600, from 300 and 250 | 290/80/218, then 300/80/208; stored sizes 290 and back to 300 |
| Settled window | 0.0 ms of CPU over 3 s |
| `Ctrl+Q`; `WM_CLOSE` | exit 0, empty stderr, each |

**Two dash windows in one process** (`two.result.json`, the diagnostic build, the optional check of the handoff). With B beside A and A in the foreground, a press on A's Left gutter was dragged until the pointer stood over B's center. All five cursor samples over two seconds were `IDC_SIZEWE` while B's right panel toggled three times, each toggle replacing B's zones; A's Left grew to its allowance, 826. Right after the release, with no motion, the desktop already showed the arrow: Windows re-asks the window under the pointer when capture ends, which is sooner than the model's "at the next pointer movement". A 1 px move kept the arrow, and B's own Left gutter then showed `IDC_SIZEWE`. `Ctrl+Q` closed both and the process exited 0.

**Regressions.** Press, capture and the window procedure changed, so both Windows drivers ran again on clean builds:
- **The stage 4 actions driver** ([`actions-regression/`](windows/stage-5-dash/actions-regression/)) on `dfx2_example_actions` `f44a5d2a…`: `main` 37 of 37, `f4` 2 of 2, `region-only` 7 of 7, without the trace diagnostics. No screen copy came back black.
- **The mixer controls regression** ([`mixer-controls/`](windows/stage-5-dash/mixer-controls/)) on the mixer `efc6fb22…`: 17 of 17 cases, 112 edits, commands conserved, clean drain, exit 0; `text-small` and `text-default` pass.

**Driver findings, not product findings.**
- **The stage 4 "Remote Desktop black copies" were `GetDIBits` writing no lines into a Go heap slice.** The dash's 1200×800 client needs 3.84 MB and every copy came back black, through `BitBlt` and `PrintWindow` alike, while a `VirtualAlloc` buffer and a DIB section both read the same bitmap correctly. The mixer controls driver has used `VirtualAlloc` for this since stage 2 and says why in `capture.go`; the actions driver did not know and attributed its intermittent black copies to the session. Both the dash and actions drivers now draw into a DIB section and read GDI's own bits. The stage 4 results stand; only their explanation changes.
- **The first full run** ([`stage-5-dash-attempt-1/`](windows/stage-5-dash-attempt-1/), 84 of 85) failed only the other-window check: the driver passed `WindowFromPoint`'s by-value `POINT` as two arguments instead of one packed 64-bit value, so it never found B under the pointer. The product's cursors were the arrow throughout in that run too. The run is kept as it was.
- The status line's anti-aliased text has up to 18 pixels in a row of exactly the panel color, so the dash's bounds need 40 such pixels per row or column, not the Linux driver's 12.

**Outside the scripted Windows run.** Physical mouse and keyboard, other DPIs and display scales, touchpad scrolling, the Alt chords with more than one keyboard layout installed (Windows' own Left Alt+Shift layout hotkey may claim `Shift+Alt+D` there), and movement reported on release alone. The native run delivered motion before release. Keyboard resizing and reduced motion are absent by design.

**Findings.** None against the implementation: every scripted native result matches the modeled behavior and the Linux audition, and the Windows cursor paths that were modeled only (press without hover, capture across windows, zone changes under another window) behaved as modeled or better.

### Windows hands-on checklist (completed by Michael, 2026-12-15)

Michael worked through this list by hand on the Windows host the same day and reported that everything worked fine: an operator report, with no further measurement.

With the clean build (`C:\Cygwin64\tmp\dfx2-dash.exe`, SHA-256 `34771d01…`) and a physical mouse and keyboard:

1. The README's eight hands-on steps.
2. Cursors (step 5), by eye: left–right arrows over the two upright gutters, up–down over the two flat ones, the arrow back off them; the shape held through a drag that leaves the gutter; hold Left's gutter still and press `Alt+L`: the arrow should return before you move or release.
3. `Alt+L`, `Alt+R`, `Alt+T`, `Alt+B` and `Alt+P`: no menu mode (the wheel and Tab still work right after) and no beep. If you have more than one keyboard layout installed, say whether `Shift+Alt+D` switched layouts instead.
4. Feel: whether the 6-unit gutter is easy to hit and the tenth-of-a-second slide looks right (step 3).
5. Narrowing by the window frame (steps 6 and 7): the center gives way first, then Right, then Left, and every panel returns.

Report what differed, if anything; no logs are needed.

## Review status

Terminus `f901c257058a` (project rubric, 11 qualities, all 125 starting-point files covered) was **not clean**: four blocking findings and one advisory, each confirmed against the code. On 2026-12-15 Michael approved fixing the four and deferring the advisory, with no further Terminus round. The fixes are in the corrected candidate.

- **`dash-drag-retargets-replaced-panel` (blocking, fixed).** A drag was matched by path only, so swapping the `*Dash` in a slot let the next motion write to the replacement, below its minimum. The drag now remembers the panel that was pressed and is canceled when the slot holds another. The stable edge identity still serves layout and focus. The regression test fails without the check.
- **`win32-cursor-refresh-overrides-capture` (blocking, fixed, verified in the model and the Windows two-window diagnostic).** New zones in one window could change the cursor during another window's drag. No window refreshes the cursor while any of them has capture, and new zones are still stored. The two-window model test fails without the check.
- **`linux-cursor-audition-does-not-test-capture-boundaries` (blocking, fixed).** The gutter followed the pointer, so the driver never sampled the cursor away from it, and it moved before sampling the arrow. It now drags past each panel's minimum, checks from the capture that the pointer is clear of every gutter, and samples before and after the release at one point.
- **`dash-transition-captures-can-be-stale` (blocking, fixed).** The driver could read captures left by an earlier run in the same directory. It now needs a fresh directory and every capture to succeed. The earlier archived runs used emptied directories, so their captures are their own.
- **`implemented-dash-design-remains-in-future` (advisory, deferred to acceptance).** At closeout the design and work order became historical records. [Current UI behavior](../../docs/current/ui.md#dash) governs future work.
