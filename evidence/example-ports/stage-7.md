# Example ports stage 7: workspace

## Stage 7.1: named view switching

Built on 2026-12-16 from `3abe30e` following the [work order](../../docs/future/example-ports-workspace-work-order.md) for [`Frame.Combo`](../../docs/current/ui.md#combo), [`Workspace`](../../docs/current/ui.md#workspace) and [`dfx2_example_workspace`](../../examples/dfx2_example_workspace/README.md). The candidate with [hover feedback](#hover-in-the-open-list) and the [review fix](#review-status) passed Michael's [Linux hands-on](#hands-on) on 2026-12-17. The [Linux runs](#native-linux-runs) record one intermittent XWayland file tree check. Next are Michael's candidate commit, native Windows validation and acceptance. Text editing, custom drawing, sliders and menus remain open in stage 7.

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

**Windows, cross-built only:** `go vet ./...` and `go build ./examples/...` for `windows/amd64` pass, and the modeled Win32 tests pass on Linux. None of this is native Windows validation.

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
- The scripted Linux runs used synthetic input at scale 1. Focus loss with the list open, dragging its scrollbar and a workspace inside a dash have focused tests only in the automated checks.

### Review status

Terminus `8a663c8c55b5` (project rubric, 11 qualities, all 30 starting-point files covered) was **not clean**: two blocking findings and one advisory. Both blocking findings reproduced in throwaway tests. On 2026-12-17 Michael took the dispositions below, reviewed the choices and limits above, and asked for no further Terminus round.

- **`workspace-switch-drops-next-shortcut` (blocking, fixed).** Without window actions, a view that has no registry turned native shortcut delivery off, so a shortcut pressed before the next view's first frame was lost in the backend. Delivery now stays on while any view of a recorded workspace has a registry. Routing is unchanged.
- **`departed-workspace-tree-pointer-callback` (blocking, accepted as a limit).** Pointer input keeps targeting the last layout drawn, with no special case for workspaces. The [current documentation](../../docs/current/ui.md#workspace) states it.
- **`realized-workspace-design-still-in-future` (advisory, deferred).** The planning documents stay in place until acceptance.

### Hands-on

**Linux, 2026-12-17.** Michael identified the missing hover highlight in open combo lists as the main issue on his first pass. After trying the revised [workspace example](../../examples/dfx2_example_workspace/README.md#hands-on), he reported that the interaction felt right and the hover feedback worked well.

### Windows handoff

1. Start from Michael's candidate commit with a clean tree. Run `go test ./... -count=1`, `go vet ./...` and `make` with cgo disabled.
2. Write a `SendInput` driver in `windows/workspace/`, following [`linux/workspace_drive.py`](linux/workspace_drive.py) and the capture code in [`windows/filetree/`](windows/filetree/). Cover the same checks.
3. Check hover natively, since every part of it is new on Windows and only modeled so far. Cover the three rows with a screenshot, Enter against a click, the wheel and Home under a still pointer, the scrollbar, and leaving the window (`WM_MOUSELEAVE`), both from a row and after a press that ends outside. Confirm that moving within a row costs no frames and that the dash's resize cursors still behave. Use 175% scaling if the host offers it.
4. Add two native checks: Escape reaches the list, and activating another window closes it without a change. The example always has window actions, so no native run covers the opt-in from a workspace's views alone. That path has portable tests only.
5. Rerun the actions and dash drivers, and the file tree's.
6. Walk the README's hands-on steps.
7. Return the results here with the revision, hashes and host details, and say what was not covered.
