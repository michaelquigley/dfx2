# Example ports stage 7: workspace

## Stage 7.1: named view switching

Built on 2026-12-16 from `3abe30e` following the [work order](../../docs/future/example-ports-workspace-work-order.md) for [`Frame.Combo`](../../docs/current/ui.md#combo), [`Workspace`](../../docs/current/ui.md#workspace) and [`dfx2_example_workspace`](../../examples/dfx2_example_workspace/README.md). The candidate with [hover feedback](#hover-in-the-open-list) and the [review fix](#review-status) passed Michael's [Linux hands-on](#hands-on) on 2026-12-17. The [Linux runs](#native-linux-runs) record one intermittent XWayland file tree check. The [Windows return](#windows-results) in `7c774d8` tested `55e973a` with no production changes. Michael reported that everything he could try on the [Windows checklist](#windows-hands-on-checklist) seemed reasonable. **Michael accepted stage 7.1 on 2026-12-17** with the recorded limits and [review dispositions](#review-status). Text editing, custom drawing, sliders and menus remain open in stage 7.

Host: Linux 7.0.0-48-generic amd64, Go 1.27.4, the nested headless GNOME Shell that earlier stages used. The runs used the uncommitted working tree on `3abe30e`. Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

### Where things are

- **`ui/combo.go`:** `Frame.Combo`, the open list, its input, placement and drawing.
- **`ui/workspace.go`:** `Workspace`, `Frame.Workspace` and the check for a view that has been switched away from.
- **`ui/input.go`, `region.go`, `dash.go`, `scroll.go`, `content.go`, `layout.go`:** what those need in input, routing, scrollbars and emission.
- **`internal/platform/gtk`, `win32`:** Escape as a widget key.
- **`internal/platform/cursor.go` and each backend's `cursor_*.go`:** hover for the open list's rows.

### Choices within the order

- **The list acts on the press,** as tree rows do, for opening, choosing and dismissing.
- **The wheel scrolls the open list wherever the pointer is.** After a click the pointer rests on the field, so requiring the list would make the first notch do nothing.
- **Enter and Space count only without modifiers,** as the tree's keys do. Other combinations go to shortcuts while the list is closed and do nothing while it is open.
- **Only the field takes presses,** not the caption, because the clipping rule is about the field.
- **The workspace fills the room offered on both axes,** with a gap of 10 that `Layout.Gap` does not change, following `Dash`.
- **A dash anywhere in the view takes the default shortcut route from a workspace outside it,** whichever is recorded first.

### Hover in the open list

![100% selected, 125% highlighted, 150% hovered](linux/stage-7/workspace-wayland/workspace-zoom-three-rows.png)

100% is selected, 125% is the keyboard's and 150% is under the pointer. Wayland is shown; [XWayland](linux/stage-7/workspace-x11/workspace-zoom-three-rows.png) matches. The pointer [on the highlighted row](linux/stage-7/workspace-wayland/workspace-zoom-shared-row.png) lightens the blue.

- **Looks.** The selection is an accent bar at the row's left edge, so it can share a row with either fill. The keyboard keeps the blue highlight. The pointer's gray is fainter, because it is the passing one.
- **Cursor zones carry it.** While a list is open, each visible row is a zone that asks for hover. The backend reports motion only when the row differs from the one at the position it last reported. There is no public API, and nothing else asks for hover.
- **A stationary pointer is looked up again when the rows move.** A wheel notch scrolls 70 pixels over 22-pixel rows, and the last reported position can be anywhere in its row. A list opening under the pointer lights that row too.
- **The shape of `SetCursorZones` changed slightly:** for that lookup it may deliver one `PointerMove`.

### Automated checks

**Gates:** `make test`, gofmt, and `go test -race` over `./ui`, `./internal/platform` and both backends pass.

**Windows, cross-built only:** `go vet ./...` and `go build ./examples/...` for `windows/amd64` pass, and the modeled Win32 tests pass on Linux. None of this is native Windows validation, which came later on the committed candidate ([Windows results](#windows-results)).

- **`ui/combo_test.go` and `ui/workspace_test.go`** cover the order's focused tests, with geometry at scales 1 and 1.5.
- **Backends, modeled:** Escape on GTK and Win32 with actions off and on.
- **Hover:** `ui/combo_test.go` checks the three rows, that only Enter or a click edits, scrolling under a still pointer, the scrollbar, a thumb drag and leaving. The modeled GTK and Win32 tests check that motion is reported on entering, changing and leaving rows, and not within a row or with the list closed. The Win32 tests also cover 175%, where some pixels do not survive the trip through logical units. Nine deliberate breakages of these rules were each caught.
- **Review fix:** one test batches Enter in the selector with `Ctrl+R` before the next frame, delivering chords only while the window has opted in, as both backends do. It has no window actions and no registry on the departing view. Another checks that a workspace without registries leaves delivery off. Both fail without the fix.
- **Broken rules:** before the review, eight rules were disabled one at a time, and the tests caught seven: both frame boundaries, the list's snapshot, the cursor zones, and the departed-view check for control keys, routes and an open list. The eighth, ignoring a held key once focus has left the combo, passed unnoticed and has no test, because the combo also ignores repeats itself.

### Native Linux runs

[`linux/workspace_drive.py`](linux/workspace_drive.py) runs inside the nested shell from `synthetic-mixer/linux/controls_drive.py --exec`, at scale 1. Input comes from the shell's virtual devices. The example has no hooks: the driver reads its switch lines and the compositor's pixels. [Binary hashes](linux/stage-7/binaries.sha256).

| Run | Wayland | XWayland |
| --- | --- | --- |
| [Workspace](linux/workspace_drive.py) | [53/53](linux/stage-7/workspace-wayland/summary.json) | [53/53](linux/stage-7/workspace-x11/summary.json) |
| Actions regression | [29/29](linux/stage-7/regressions/actions-wayland.json) | [29/29](linux/stage-7/regressions/actions-x11.json) |
| Dash regression | [77/77](linux/stage-7/regressions/dash-wayland.json) | [77/77](linux/stage-7/regressions/dash-x11.json) |
| File tree regression | [63/63](linux/stage-7/regressions/filetree-wayland.json) | [62/63](linux/stage-7/regressions/filetree-x11-first.json), then [63/63](linux/stage-7/regressions/filetree-x11.json) |

All runs used the candidate with hover, on 2026-12-17. The dash driver's count depends on how many screenshots catch a moving panel, so 76 and 77 are both complete runs.

**One file tree check failed once.** On XWayland, "Shift+Tab returns to the tree" did not see the active highlight. The driver takes that screenshot straight after three key chords, without waiting. The next check passed: Enter activated the tree's selected file, so focus was there. Four more runs of the same binary passed 63/63. This points to the driver's timing. The cause was not investigated further, and the driver is unchanged.

The workspace run covers the order's five native items: the shortcut round with no click, values kept through the selector, `Ctrl+2` then `Ctrl+R`, the last zoom item by wheel, Escape, an open selector over Settings, a small window, idle and both exits. It also covers the three rows together, Enter against a click, the shared row, the scrollbar, leaving and re-entering the window, and wheel and Home scrolling under a still pointer. The file tree was added because the scrollbar code it uses was rearranged.

**Frames while hovering.** A throwaway build that printed each present and each pointer event was driven over the zoom list, once per backend. It is not the candidate, and differs only in those prints. Both backends gave the same frame counts:

| Pointer | Moves | Frames |
| --- | --- | --- |
| Within one row | 60 | 0 |
| Back and forth between two rows | 60 | 59 |
| Onto the scrollbar, then along it | 30 | 1 |
| From outside the window onto a row | 1 | 1 |
| Out of the window from a row | 10 | 1 |
| Over the same place with the list closed | 60 | 0 |

This run also found that Wayland sends no motion when the pointer enters the window directly onto a row, so GTK's enter event now counts. In the candidate runs the driver compares processor time instead, which includes GDK delivering the motion.

Earlier trial runs of the driver failed on its own pixel measurements, key timing and an idle threshold too tight for GTK's own motion handling. They stayed in `/tmp` and are not evidence.

### Known limits

- If another program takes the pointer without moving it, the gray row can stay until the pointer moves.
- A press or double-click queued on a tree in a view that has just been switched away from still acts there and calls the tree's callbacks, after `OnSwitch`. A tree the application stops recording does the same.
- While any view of a workspace has a registry, unbound shortcut keys request frames in every view, and on Win32 Alt gestures and F10 are claimed as they are in any window with actions.
- Tab pressed between a late switch and the next frame still moves through the departing view.
- If `OnSwitch` switches again after a choice in the selector, the field shows the first choice until the next frame.
- The scripted Linux runs used synthetic input at scale 1, and so did the [Windows run](#windows-results), which added focus loss with the list open and a scrollbar drag that ends outside the window. A workspace inside a dash has focused tests only in the automated checks.

### Review status

Terminus `8a663c8c55b5` (project rubric, 11 qualities, all 30 starting-point files covered) was **not clean**: two blocking findings and one advisory. Both blocking findings reproduced in throwaway tests. On 2026-12-17 Michael took the dispositions below, reviewed the choices and limits above, and asked for no further Terminus round.

- **`workspace-switch-drops-next-shortcut` (blocking, fixed).** Without window actions, a view that has no registry turned native shortcut delivery off, so a shortcut pressed before the next view's first frame was lost in the backend. Delivery now stays on while any view of a recorded workspace has a registry. Routing is unchanged.
- **`departed-workspace-tree-pointer-callback` (blocking, accepted as a limit).** Pointer input keeps targeting the last layout drawn, with no special case for workspaces. The [current documentation](../../docs/current/ui.md#workspace) states it.
- **`realized-workspace-design-still-in-future` (advisory, closed at acceptance).** The [completed work order](../../docs/future/example-ports-workspace-work-order.md) preserves the design and review history and points to [current UI behavior](../../docs/current/ui.md#workspace). The extended plan stays open for the remaining increments.

### Hands-on

**Linux, 2026-12-17.** Michael identified the missing hover highlight in open combo lists as the main issue on his first pass. After trying the revised [workspace example](../../examples/dfx2_example_workspace/README.md#hands-on), he reported that the interaction felt right and the hover feedback worked well.

**Windows, 2026-12-17.** Michael reported that everything he could try on the [checklist](#windows-hands-on-checklist) seemed reasonable. He did not specify which individual checks he completed.

### Windows handoff

1. Start from Michael's candidate commit with a clean tree. Run `go test ./... -count=1`, `go vet ./...` and `make` with cgo disabled.
2. Write a `SendInput` driver in `windows/workspace/`, following [`linux/workspace_drive.py`](linux/workspace_drive.py) and the capture code in [`windows/filetree/`](windows/filetree/). Cover the same checks.
3. Check hover natively, since every part of it is new on Windows and only modeled so far. Cover the three rows with a screenshot, Enter against a click, the wheel and Home under a still pointer, the scrollbar, and leaving the window (`WM_MOUSELEAVE`), both from a row and after a press that ends outside. Confirm that moving within a row costs no frames and that the dash's resize cursors still behave. Use 175% scaling if the host offers it.
4. Add two native checks: Escape reaches the list, and activating another window closes it without a change. The example always has window actions, so no native run covers the opt-in from a workspace's views alone. That path has portable tests only.
5. Rerun the actions and dash drivers, and the file tree's.
6. Walk the README's hands-on steps.
7. Return the results here with the revision, hashes and host details, and say what was not covered.

### Windows results

Run on the Windows host on 2026-12-17 at **`55e973a9c519ffa81ae8041287a698ba8342a05c`** (the committed candidate), clean tree before the runs, `CGO_ENABLED=0` throughout, no production code changed. Host: Windows 10 Pro 10.0.19045.6466, Go 1.27.4, Remote Desktop session `rdp-tcp#13` `Active`, one display at 3440×1440 and 96 DPI, `en-US` the only layout, the system double-click at 500 ms, three lines a notch (ignored by design) and inactive-window scrolling on. Input is **synthetic `SendInput` in the interactive session** from a new driver, [`windows/workspace/`](windows/workspace/), following [`linux/workspace_drive.py`](linux/workspace_drive.py) operation for operation with the same check names, and the stage 6 driver's screen copies; no physical mouse, wheel or keyboard. Held keys are re-sent every 33 ms. Positions are read from the example's colors in client pixels, switches from its stdout. Evidence: [`windows/stage-7-workspace/`](windows/stage-7-workspace/), with SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** From the clean tree, stamped `vcs.modified=false`: `dfx2_example_workspace` `d070d010…`, and the regression examples `dfx2_example_actions` `22dbc13a…`, `dfx2_example_dash` `c8d824a8…` and `dfx2_example_filetree` `d33c1306…`, with their unchanged Windows drivers. The workspace driver (`1a850862…`) was built once its own source existed untracked, so it alone reads modified.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 20 packages, `go vet ./...` and `gofmt -l` are clean, before the driver work.

**The workspace, scripted** (`workspace.result.json`, **61 of 61**; `close.result.json`, **1 of 1**). Every check of the Linux audition passed with the same operations and the same readings: the client at 800 × 600; `Ctrl+1` on the view that shows saying nothing; the shortcuts going round with three switch lines and no click; line numbers, 150% and Dark mode off with the volume up (fill 60 to 74 pixels) kept through three choices in the selector, each one switch, and the view that shows chosen again being none; `Ctrl+2` then `Ctrl+R` resetting Viewer and neither other view; two notches scrolling the open list with the pointer resting on it; 300% as the last row; a held Enter opening the list once at that row and Up moving the highlight two rows; Escape, Space, Home, Enter, Space and Tab; the list opening on 100% with the mark and the highlight on one row; 125% chosen by Enter against 150% under the pointer, 63-pixel boxes; the highlight and the pointer sharing a row; the scrollbar, leaving the window and entering straight onto a row; two notches each leaving the row under the still pointer lit, Home bringing row 6 back under it, and a click choosing the pointer's 175%; `Ctrl+2` behind the open selector over Settings doing nothing, a click on Reset only closing the list and the next one resetting; the list fitting and scrolling in a 420 × 260 client; a settled window at 0.0 ms of CPU over 3 s; `Ctrl+Q` and `WM_CLOSE` both exiting 0 with nothing on stderr.

![100% selected, 125% highlighted, 150% hovered, on Windows](windows/stage-7-workspace/workspace-10-zoom-three-rows.png)

**Hover on Windows.** The scripted run exercised the following interactions at 96 DPI.

| Check | Result |
| --- | --- |
| The three rows | the accent bar, the blue highlight and the gray row show together, above; the pointer on the highlighted row gives the lighter blue ([shot](windows/stage-7-workspace/workspace-11-zoom-shared-row.png)) |
| Enter against a click | Enter chose the highlighted 125%, a click the hovered 175% |
| Scrolling under a still pointer | after each of two notches, and after Home, the row under the pointer is the lit one; a list opening under the resting pointer lit that row too |
| The scrollbar | no row lit with the pointer over the lane |
| Leaving the window | `WM_MOUSELEAVE` cleared the row; coming back straight onto a row lit it |
| **A captured drag of the thumb that ends outside** | the thumb followed 20 pixels with no row lit while held, the release 60 pixels right of the window left none lit ([held](windows/stage-7-workspace/workspace-12-thumb-held-outside.png), [released](windows/stage-7-workspace/workspace-13-thumb-released-outside.png)), and the next pointer motion onto a row lit it; Escape then closed the list with 175% kept |
| The cost of motion | For 120 moves, the example used 130 million CPU cycles within one row, 123 million with the list closed and 779 million crossing rows. The driver compared CPU cycles. It did not count frames. |
| **Activating another window** | with the list open on 100% and 125% highlighted, a second instance of the example activated by a click on its caption closed the list; the boxes kept 100% and nothing was switched; the second instance closed with exit 0 and the first took the foreground back |
| After the list closes | the settled window used 0.0 ms over 3 s; the dash regression below shows the resize cursors unchanged |

Escape reached the list natively (`Escape keeps 300%`, and after the thumb drag). The example always has window actions, so the opt-in from a workspace's views alone has portable tests only, as the handoff says.

**Regressions,** on clean builds, Windows drivers unchanged:
- **Actions** ([`actions-regression/`](windows/stage-7-workspace/actions-regression/)): `main` 37 of 37, `region-only` 7 of 7, `f4` 2 of 2.
- **Dash** ([`dash-regression/`](windows/stage-7-workspace/dash-regression/)): `main` 85 of 85, including the resize cursors from `GetCursorInfo`, the other-window check and the idle gap; `close` 2 of 2.
- **File tree** ([`filetree-regression/`](windows/stage-7-workspace/filetree-regression/)): 63 of 63, symbolic links untested on this host as at stage 6 (junctions stand in for the folder links); the generated fixture was removed afterwards.

**Driver notes, not product findings.** One trial run under the scratchpad, not kept as evidence, failed a single check on its own reading: with the window inactive, the focused combo's idle focus ring and the ring around the workspace region are the same color as the viewer's debug boxes (`idleFocus` is `debuggerLine`), so the box side was read from the ring. The driver now reads the boxes in their own band. Two more Windows-only notes: the thumb is read at the lane's center column, and the second instance is placed to the right of the first before its caption is clicked, so neither window's screen copy includes the other.

**Not covered here.** 175% display scaling and every scale but 1: this host's Remote Desktop session runs at 96 DPI, and changing the display scale needs a sign-out, so the coordinate rounding the journal describes has modeled coverage only (`cursor_amd64_test.go`). Physical mouse, keyboard and touchpad; another double-click time; other keyboard layouts; a workspace inside a dash, and a dash with a combo, since no example has either (the dash regression covers the resize cursors without a list, the workspace run the list without a dash); the opt-in from a workspace's views alone; another program taking the pointer without moving it.

**Return review.** All 258 recorded checks passed across eight result files, including 61 workspace checks and the separate close check. The file tree driver also reported the symlink case as untested. No product issue surfaced. The Windows motion check's name overstates its measurement. The Win32 model checks that movement within one row queues no additional hover event. Only the instrumented Linux run counted frames directly.

### Windows hands-on checklist

With the clean build (`C:\Cygwin64\tmp\dfx2-workspace.exe`, SHA-256 `d070d010…`) and a physical mouse and keyboard, the [README's five hands-on steps](../../examples/dfx2_example_workspace/README.md#hands-on). On this host also:

1. **Hover with a real mouse:** in Zoom, drag the scrollbar's thumb and let go outside the window, then come back in: no row should be gray until the pointer is on one, and the one it lands on should light at once.
2. **Another window:** with a list open, Alt+Tab away and back. The list should be closed and the selection unchanged. Then click the window's caption with the list open: same.
3. **Display scale,** if you can spare a sign-out or have a 125% or 175% display at hand: open Zoom and move slowly down the rows. The gray row should always be the one under the pointer, with no row lighting late or staying dark at a row boundary.
4. **A dash and a combo together** have no example; nothing to do unless you have one.

See the [hands-on report](#hands-on) for Michael's observations.
