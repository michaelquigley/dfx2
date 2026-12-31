# Example ports stage 8: node canvas

## Stage 8.1: navigate and move nodes

**Michael accepted stage 8.1 on 2026-12-31** at `c442fa0` after reviewing the [Linux runs](#native-linux-runs-81), the [Windows return](#windows-results-81) in `e4880f3` and his [hands-on passes on both hosts](#hands-on-81). Acceptance covers navigation, selection and moving nodes, with the [known limits](#known-limits-81) and [review dispositions](#review-status-81). Terminus `4798bd7d27b1` returned `not_clean`. All three findings have dispositions.

The [8.1 work order](../../docs/future/example-ports-nodecanvas-work-order.md) was implemented on top of `4b193ae`. It added [`Frame.NodeCanvas`](../../docs/current/ui.md#node-canvas) and the first part of [`dfx2_example_nodecanvas`](../../examples/dfx2_example_nodecanvas/README.md). The Windows run used the committed candidate without changes to the framework, example or driver.

Host, on 2026-12-31: Linux 7.0.0-48-generic amd64, Go 1.27.4, the nested headless GNOME Shell 50.1, Xwayland 24.1.10 and GTK 3.24.52, at 100% display scale. Builds, tests and vet use `CGO_ENABLED=0`. Only the race check enables cgo.

![Gain held over Source during a drag, with its three links](linux/stage-8/nodecanvas-wayland/nodecanvas-07-held-over-source.png)

### Where the code is, 8.1

- **`ui/nodecanvas.go`:** the public types, the declaration checks, and turning a request into edits.
- **`ui/nodecanvasinput.go`:** gestures, waiting for the current layout, pan and zoom.
- **`ui/nodecanvasdraw.go`:** geometry, hit testing and drawing, which share one set of physical-pixel positions.
- **`ui/input.go`, `ui/content.go`:** the first of two buttons owning the pointer, and the canvas's place in input and layout.
- **`internal/render/canvas.go`:** `Curve`, one antialiased stroke along a line of points.
- **`internal/platform/gtk`, `internal/platform/win32`, `internal/appcore`:** motion, capture and the capture-release check for the middle button.

### Choices within the order, 8.1

- **The core lets one frame consume nothing.** The order asks a queued press or zoom to wait, on ordinary frames, until a view set after the canvas was recorded has been shown. The core failed any frame that was lent input and consumed none, since it would repeat forever. `FrameResult.Waiting` now permits that, and `ui` sets it only for this wait, which ends with the frame that shows the view. This is the one change to a shared contract that the order did not name.
- **`SetView` after the canvas in the same evaluation asks for one more frame by itself.** A Reset button below the canvas works without `Invalidate`.
- **`SetView` is counted, not compared.** That is how it ends a gesture even when it sets the view already shown.
- **Win32 capture follows GTK's grab.** It lasts until neither drag button is held, so a middle click during a left drag, on any control, does not end the drag.
- **Typing while the middle button pans** reaches the focused text field and does not end the pan.
- **A link is drawn as one stroke** over the same 24 segments that hit testing uses. Separate lines would overlap at their ends, which shows when the color is translucent.
- **Output labels sit against their pins,** at the right edge.
- **A selected link with no color of its own turns the accent color.** One with a color, and an accented node's border, is mixed 30% toward white.

### Automated checks, 8.1

**Gates:** `make test`, gofmt, and `go test -race -count=1` over `./ui`, `./internal/appcore` and both backends pass. **Windows, cross-built only:** `go vet ./...` and builds of every example and the new driver for `windows/amd64` pass, and the modeled Win32 tests pass on Linux. That is not native validation.

- **`ui/nodecanvas_test.go`** covers the order's focused list. The same pins and curves are found in the pixels and by hit testing at display scales 1, 1.5 and 1.75 and several zooms, inside a padded, partly clipped canvas. One test runs the wait for a reset through the real core.
- **Backends, modeled:** the drag buttons in both orders with releases outside the window, the second press of a middle double-click, a late release after a canceled gesture, and the right button still taking no capture. The GTK tests also cover the event mask and the state check.
- **Core, modeled:** a queued middle press keeps its capture when the gesture before it is canceled, and a waiting frame may consume nothing.

### Native Linux runs, 8.1

[`linux/nodecanvas_drive.py`](linux/nodecanvas_drive.py) runs inside the nested shell from `synthetic-mixer/linux/controls_drive.py --exec`. Its pointer, both buttons and keyboard are the shell's virtual devices. It finds pins by color in the compositor's pixels, computes dfx's cubic itself to check the links, and reads selections and moves from stdout. [Binary hashes](linux/stage-8/binaries.sha256).

| Run | Wayland | XWayland |
| --- | --- | --- |
| [Node canvas](linux/nodecanvas_drive.py) | [39/39](linux/stage-8/nodecanvas-wayland/summary.json) | [39/39](linux/stage-8/nodecanvas-x11/summary.json) |
| Dash regression | [77/77](linux/stage-8/regressions/dash-wayland.json) | [77/77](linux/stage-8/regressions/dash-x11.json) |
| Fader gallery regression | [25/25](linux/stage-8/regressions/gallery-wayland.json) | [25/25](linux/stage-8/regressions/gallery-x11.json) |
| Workspace regression | [171/171](linux/stage-8/regressions/workspace-wayland.json) | [170/171](linux/stage-8/regressions/workspace-x11.json), the known failure |

```sh
python3 evidence/synthetic-mixer/linux/controls_drive.py BIN --out DIR --base SHORT_DIR --no-text \
    --exec python3 evidence/example-ports/linux/nodecanvas_drive.py BIN --out DIR --gdk-backend wayland  # or x11
```

- **Selection and dragging:** the sidechain link from 3 units away, a node, empty space on release, and a pin that selects nothing. Gain, which starts behind Source, was held over Filter and then over Source. It was in front, on its grab, with its links following and no move reported. The release reported one, and the picture did not change. A drag back to its start, Escape, and a release past the window's left edge behaved as documented.
- **Two buttons:** a middle click during a node drag, and a left click during a pan, changed nothing.
- **Navigation:** a pan from over Filter, past the window's edge, released there; Escape during a pan; all thirteen zoom levels down and up with Filter's corner staying within a pixel of the pointer, ending at the identical picture; a drag at 50%; and Ctrl+0 at rest and during a drag.
- **Idle and exit:** no processor ticks in 3 s, then exit 0 with nothing on stderr by Ctrl+Q and by closing the window.
- **XWayland lost its first notch after pointer motion,** the [accepted limit](../../docs/current/ui.md#linux-presentation). The driver counts that notch separately.
- **The workspace failure is the known one,** "leaving the window clears it", filed as a [roadmap defect](../../docs/future/roadmap/clear-an-open-lists-hover-when-the-pointer-leaves-under-xwayland.md) in stage 7.5. The order did not ask for this run. It was added because holding the cursor's shape during a drag changed in both backends.

### Known limits, 8.1

- **Pins drift a little as you zoom.** Text width does not scale exactly, so a node's right edge moves against its corner. In the recorded runs Filter's right edge, with its output pin, lay up to about 6 pixels from its exact scaled place, while the point under the pointer stayed fixed.
- **Win32 input order.** With a wake pending, a quick Ctrl+0 can arrive before the button-up that preceded it and cancel a move the application has not been told about. A move already reported survives. This is the [deferred defect](../../docs/future/roadmap/preserve-win32-click-and-key-order-in-the-pre-dispatch-pass.md).
- **A left click during a middle pan ends an unfinished composition** in the focused text field, and that text is lost. Deferred as a [roadmap defect](../../docs/future/roadmap/keep-a-composition-through-a-left-click-during-a-middle-pan.md); see [review status](#review-status-81).
- **Scripted Linux coverage.** The runs used virtual devices at 100% scale. Fractional wheel steps, other display scales, focus loss during a gesture and an input method composing during a pan remain unverified natively. The `ui` tests cover fractional steps, scales and focus loss.

### Review status, 8.1

Terminus `4798bd7d27b1` (project rubric, 11 qualities, all 78 starting-point files covered) was **not clean**: two blocking findings and one advisory, all confirmed. **Michael took the recommendation for each on 2026-12-31 and asked for no further Terminus round.** The framework and both backends are unchanged since the review, so the Linux runs above stand. Windows vet and the driver's cross-build were repeated.

- **`pan-secondary-click-cancels-composition` (blocking, deferred).** With a text field focused and a middle pan held, a left click is ignored by the canvas but still ends an input method's unfinished composition. Both backends end composition on every left press before the UI sees it, and `content.apply` advances the text target before it looks at who owns the pointer. In a throwaway `ui` probe, a composed result sent for the field during a pan was inserted without the click and dropped with it. The field kept its focus and committed text. It needs an unfinished composition, a held pan and a left click at once, and a fix has to carry pan ownership to both backends. It is filed as a [roadmap defect](../../docs/future/roadmap/keep-a-composition-through-a-left-click-during-a-middle-pan.md).
- **`windows-idle-check-can-false-pass` (blocking, fixed in this driver).** The Windows driver judged idle from process CPU time alone, and two failed readings passed as zero. In the synthetic mixer's stage 4 Windows run the same counter stood still while windows were drawing. In stage 5's dash run on Windows it did move, by 1375 ms over 80 rendered moves. The driver now checks what `OpenProcess` and `GetProcessTimes` return, and a failed reading fails the check. It first measures a pan that it has seen draw. If the counter does not rise well past the idle limit during that pan, idle is reported as unverified, apart from the passed and failed counts. The earlier example drivers share the old check and were left alone.
- **`node-canvas-orientation-stale` (advisory, fixed).** `AGENTS.md`, the extended plan and the work order said the work order awaited a go-ahead.

### Hands-on, 8.1

**Linux, 2026-12-31.** Michael found link selection without hover cues, dragging nodes with their connections, one notch per zoom level and the graph overview at 25% reasonable. The slight pin drift during zoom did not bother him. He did not specify the input device or whether he compared the two examples side by side.

**Windows, 2026-12-31.** Michael reported that the build worked great in his testing, after the [Windows results](#windows-results-81) and the [Windows checklist](#windows-hands-on-checklist-81) below. He did not list the individual steps, and did not say whether a touchpad or a display scale other than 100% was tried; both stay uncovered for this stage, as on Linux.

### Linux hands-on checklist, 8.1

Run `CGO_ENABLED=0 go run ./examples/dfx2_example_nodecanvas`, with dfx's `dfx_example_nodecanvas` beside it. The steps are the [README's](../../examples/dfx2_example_nodecanvas/README.md#hands-on).

1. **Opening graph and links.** Compare with dfx. Is the sidechain link easy to select without a hover cue? Are the shorter ones? Click empty space to clear.
2. **Moving Gain.** Grab it off-center and drag it over Source. Judge the grab, the stacking and the three links. Press Escape during one drag, then complete another.
3. **Navigation.** Pan from a node and from the background. Zoom toward a pin, and say whether its small drift bothers you. Judge one notch per level against dfx's example, which takes two. Judge the text at 25% and the drawing at 150%. Try a touchpad if you have one.
4. **Reset, idle and exit.** Ctrl+0 keeps the moved node. Leave the window alone, then quit with Ctrl+Q.

### Windows handoff, 8.1

1. Start from Michael's candidate commit with a clean tree and `CGO_ENABLED=0`. Run `go test ./... -count=1`, `go vet ./...` and `go build ./...`. Build the example and the driver, `./evidence/example-ports/windows/nodecanvas`.
2. Into a new directory `windows/stage-8.1-nodecanvas/`, run the driver with `-exe`, `-out` and `-case main`, then again with `-case close`.
3. **The driver has never run, so expect to correct it.** Its pixel code found the right pins and band on the Linux screenshots, and its input code has only been compiled. Fonts differ on Windows, so it derives node positions from Filter's band and the declared positions, and pin rows from the pixels.
4. Watch the capture checks: a middle click during a left drag that then leaves the window, a pan released outside it, and the second press of a middle double-click.
5. Read the driver's last line for its passed, failed and **unverified** counts. Idle is unverified if the CPU counter did not show the pan that precedes it. Record it as such, not as a pass.
6. Rerun the dash and actions drivers, whose captures and cursors share the changed code, and the workspace driver's `slider` case for the wheel and its drag.
7. Keep the input-order and composition limits above separate from new findings.
8. Walk the README's four hands-on steps with a physical mouse and keyboard. Say whether a touchpad or a display scale other than 100% was tried.
9. Return the results here with the revision, hashes and host details, and say what was not covered.

### Windows results, 8.1

Run on the Windows host on 2026-12-31 at **`c442fa00d4f95194095ca3769700b1bb8d7b5ae8`** (the candidate), clean tree, `CGO_ENABLED=0` throughout, no production code and no driver source changed. Host: Windows 10 Pro 10.0.19045, Go 1.27.4, Remote Desktop session `rdp-tcp#20` `Active`, one display at 3440×1440 and 96 DPI, `en-US` the only layout, the system double-click at 500 ms and three wheel lines. Input is **synthetic `SendInput` in the interactive session**, the middle button included, from the new driver [`windows/nodecanvas/`](windows/nodecanvas/), following [`linux/nodecanvas_drive.py`](linux/nodecanvas_drive.py) with the same check names; no physical mouse, wheel or keyboard. Pins are found by color in screen copies of the client area, node positions come from Filter's band and the declared positions, links are checked against dfx's cubic computed in the driver, and selections, moves and resets are read from stdout. Evidence: [`windows/stage-8.1-nodecanvas/`](windows/stage-8.1-nodecanvas/), with SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** From the clean tree, every one stamped `vcs.revision=c442fa0…` and `vcs.modified=false`: `dfx2_example_nodecanvas` `ec59e955…` and its driver `77499e2b…`; the regression examples `dfx2_example_dash` `7805bd13…`, `dfx2_example_actions` `69270d7b…` and `dfx2_example_workspace` `b1349181…`, with their unchanged drivers `ed22d88b…`, `3ff20dce…` and `466f983b…`.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 21 packages, `go vet ./...` and `gofmt -l` are clean, and `go build ./...` builds every package. `make` is not installed on this host; its targets are those commands.

| Run | Passed | Failed | Unverified |
| --- | --- | --- | --- |
| Node canvas `main` (`main.result.json`) | **39** | 0 | **0** |
| Node canvas `close` (`close.result.json`) | **2** | 0 | 0 |
| Dash regression ([`dash-regression/`](windows/stage-8.1-nodecanvas/dash-regression/)), `main` and `close` | **85, 2** | 0 | |
| Actions regression ([`actions-regression/`](windows/stage-8.1-nodecanvas/actions-regression/)), `main`, `region-only` and `f4` | **37, 7, 2** | 0 | |
| Workspace `slider` regression ([`workspace-regression/`](windows/stage-8.1-nodecanvas/workspace-regression/)) | **34** | 0 | |

The `main` run passed a scratch trial first, 39 passed, 0 failed, 0 unverified, and then this run, with no driver change. The handoff expected corrections to the font-dependent geometry and the screenshot reading; the Windows text metrics put the canvas origin at (16, 44), Filter's band 134 wide, and every pin, band and link where the driver's reads expected them.

**The main run.** The four links lay on their computed curves (shares 0.94, 1, 1, 1). A press 3 pixels from the sidechain link selected it alone and turned it the accent color; a click on Notes selected it; a press on empty space cleared on release and not before; a click on a pin selected nothing and left the opening picture. A press on Gain selected it, travel within six left it in place, and held over Filter it was in front with its grab kept; held over Source it covered Source's pin with all three links following ([shot](windows/stage-8.1-nodecanvas/main-05-held-over-source.png)); nothing was reported until the release, which reported one move and changed no pixel. A drag back to its start reported no move; Escape during a drag put Meter back, and its later motion and release did nothing. Notes dragged past the window's left edge and released there reported one move to (−61, 460), and the unpressed pointer coming back moved nothing. **A middle click during a left drag of Meter, which then left the window above its top edge and came back, neither ended nor changed the drag**, which released with one move. A middle drag from over Filter panned (90, 70) and edited nothing; a left click during it did nothing, **the pan went on outside the window and its release there kept the view**; Escape ended a pan keeping what it showed, with the late release ignored; **the second press of a middle double-click panned** (−40, −30). Ctrl+0 restored the view with the moved nodes kept. Zooming toward Filter's corner through all thirteen levels up to 150% and down to 25% and back gave one level a notch, the corner within a pixel of the pointer at every level, the identical picture at the end, nothing past either end and nothing from the plain wheel ([150%](windows/stage-8.1-nodecanvas/main-14-zoom-150.png), [25%](windows/stage-8.1-nodecanvas/main-15-zoom-25.png)). At 50% Meter moved twice the pointer's travel. Ctrl+0 during a held drag cancelled it with the view reset. The calibrated idle check saw the counter rise 640.6 ms over 80 panning moves that drew and returned to the settled picture, then 0.0 ms over 3 s at rest: **verified, not unverified**; the trial read 1234.4 ms panning. Ctrl+Q printed `window: quit` and exited 0 with nothing on stderr, as did closing the window.

**Pin drift, the accepted limit.** Filter's band read 198 wide at 150% against 201 scaled exactly, and 36 at 25% against 33.5, so its right edge lay up to about 3 pixels from its exact place while the corner stayed put, within the driver's 5% and the Linux runs' 6 pixels.

**The known limits stayed apart.** The Win32 input-order limit was not met: the driver sends Ctrl+0 before the release it then sends, and the moves it reads were all reported. The composition case needs an input method and was not exercised. Neither is a new finding.

**Not covered here.** A physical mouse, wheel and keyboard, and a touchpad, so fractional wheel steps and a touchpad's pan or zoom have only the `ui` tests' coverage. Display scales other than 100%: the Remote Desktop session runs at 96 DPI and a change needs a sign-out, as before; the tests cover 1.5 and 1.75. Focus loss during a gesture, modeled only. An input method composing during a pan, the deferred defect. How easy the links are to hit, the text at 25%, the drawing at 150% and the comparison with dfx's example, all for the eye. The fader gallery and mixer were not rerun natively; the handoff asked for dash, actions and the workspace slider.

**Findings.** None against the implementation: every scripted native result matches the modeled behavior and the Linux runs, including middle-button capture through a pan released outside the window, a middle click during a left drag that leaves the window, the second press of a middle double-click, zoom anchoring, selection, stacking and both cancellations.

### Windows hands-on checklist, 8.1

With the clean build (`C:\Cygwin64\tmp\dfx2-nodecanvas.exe`, SHA-256 `ec59e955…`), a physical mouse, wheel and keyboard, and dfx's `dfx_example_nodecanvas` beside it if convenient, the [README's four hands-on steps](../../examples/dfx2_example_nodecanvas/README.md#hands-on). The scripted run above establishes selection, stacking, the links following, the captures, the zoom levels, the resets, idle and both exits; what it cannot is below.

1. **Opening graph and links.** Scripted: the four links on their curves, the sidechain link selected from 3 pixels away, a node, a pin and empty space. For you: compare with dfx, and say whether the sidechain link and the shorter ones are easy to hit without a hover cue.
2. **Moving Gain.** Scripted: the off-center grab, Gain in front of Source with its three links, Escape, and the completed move. For you: whether the grab and the stacking feel right with a real mouse.
3. **Navigation.** Scripted: pans from a node and from the background, one level a notch through all thirteen, the corner fixed under the pointer. For you: the sensitivity, whether the small pin drift bothers you, the text at 25% and the drawing at 150%, and a touchpad if you have one, saying whether you tried it.
4. **Reset, idle and exit.** Fully scripted, including the calibrated idle. Confirm by hand only if you like.

Report what differed, if anything, and whether a touchpad or a display scale other than 100% was tried; no logs are needed.
