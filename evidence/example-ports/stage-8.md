# Example ports stage 8: node canvas

## Stage 8.1: navigate and move nodes

Stage 8.1 adds [`Frame.NodeCanvas`](../../docs/current/ui.md#node-canvas) and ports the first part of dfx's node canvas example as [`dfx2_example_nodecanvas`](../../examples/dfx2_example_nodecanvas/README.md). The [work order](../../docs/future/example-ports-nodecanvas-work-order.md) was implemented on top of `4b193ae`. The [scripted Linux runs](#native-linux-runs-81) and [Linux hands-on pass](#hands-on-81) are complete. [Windows](#windows-handoff-81) has only been cross-built. Native Windows checks, the Windows hands-on pass and stage acceptance are pending.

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
