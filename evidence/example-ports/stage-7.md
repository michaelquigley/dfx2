# Example ports stage 7: workspace

**Michael accepted the workspace port on 2026-12-29.** The five increments cover [named view switching and combos](#stage-71-named-view-switching), [text editing](#stage-72-text-entry-and-editing), [horizontal sliders](#stage-73-horizontal-sliders-and-continuous-zoom), [custom drawing](#stage-74-custom-drawing) and [menus](#stage-75-menus). Each retains its own validation scope, limits and review dispositions. See the [workspace example](../../examples/dfx2_example_workspace/README.md) for the finished interaction and [UI documentation](../../docs/current/ui.md) for the framework contracts.

## Stage 7.1: named view switching

Built on 2026-12-16 from `3abe30e` following the [work order](../../docs/future/example-ports-workspace-work-order.md) for [`Frame.Combo`](../../docs/current/ui.md#combo), [`Workspace`](../../docs/current/ui.md#workspace) and [`dfx2_example_workspace`](../../examples/dfx2_example_workspace/README.md). The candidate with [hover feedback](#hover-in-the-open-list) and the [review fix](#review-status) passed Michael's [Linux hands-on](#hands-on) on 2026-12-17. The [Linux runs](#native-linux-runs) record one intermittent XWayland file tree check. The [Windows return](#windows-results) in `7c774d8` tested `55e973a` with no production changes. Michael reported that everything he could try on the [Windows checklist](#windows-hands-on-checklist) seemed reasonable. **Michael accepted stage 7.1 on 2026-12-17** with the recorded limits and [review dispositions](#review-status).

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
- **`realized-workspace-design-still-in-future` (advisory, closed at acceptance).** The [completed work order](../../docs/future/example-ports-workspace-work-order.md) preserves the design and review history and points to [current UI behavior](../../docs/current/ui.md#workspace).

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

## Stage 7.2: text entry and editing

Built on 2026-12-17 from `db894ea` following the [work order](../../docs/future/example-ports-editing-work-order.md): [text fields](../../docs/current/ui.md#text-fields), native text input and the clipboard on both backends, and the [workspace example](../../examples/dfx2_example_workspace/README.md)'s editable Settings and Editor. Michael tried the [workspace example](../../examples/dfx2_example_workspace/README.md#hands-on) on Linux on 2026-12-17 and reported that everything he tried worked well. The native [Windows results](#windows-results-72) on the committed candidate match the model and Linux, with a slow clipboard owner added, and his [Windows hands-on pass](#hands-on-72) on 2026-12-18 found nothing wrong, with dead keys, AltGr and display scaling untried by hand. **Michael accepted stage 7.2 on 2026-12-18** with the recorded [limits](#known-limits-72) and [review dispositions](#review-status-72).

Host: as for stage 7.1 above, Linux 7.0.0-48-generic amd64, Go 1.27.4 and the nested headless GNOME Shell, with IBus as its input method. The runs used the uncommitted working tree on `db894ea`. Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

### Where the text code is

- **`ui/textedit.go`:** the editor without layout or input: selection, movement, undo.
- **`ui/textfield.go`:** the three `Frame` functions, keys, pointer, paste, layout and drawing.
- **`internal/appcore/content.go`:** the input that waits behind a paste.
- **`internal/text`, `internal/text/gotext/boundaries.go`:** caret positions in a shaped line, graphemes and words.
- **`internal/platform/gtk/text_linux_amd64.go`, `win32/text_amd64.go`:** input methods and the clipboard.

### Choices within the order

- **The Reset button comes before Username** in Settings, so the field and the label show the restored name in the same frame.
- **The statistics come after the text** and count what it holds in that frame.
- **A composition is canceled without asking whether there is one.** IBus under X11 does not say.
- **The Windows clipboard is read on another thread.** Its owner can take its time to produce the text, and the window keeps drawing meanwhile.
- **The editor's lines are measured once and kept by content,** so an edit measures only the lines it changed.

### Automated checks, 7.2

**Gates:** `make test`, gofmt, and `go test -race` over `./ui`, `./internal/appcore`, `./internal/text/...` and `./internal/platform/...` pass.

**Windows, cross-built only:** `go vet ./...` and builds of the examples, the fields window and the driver for `windows/amd64` pass, and the modeled Win32 tests pass on Linux.

- **`ui/textfield_test.go`:** typing, submission, replaced drafts, keys, undo, clipboard, pointer, scrolling, history limits and caret positions.
- **`ui/textfield_core_test.go`:** the same fields over the real core and the fake backend: a paste's answer, Escape and focus loss in either order, removal, and typing into a view not yet drawn.
- **Backends, modeled:** commits inside and outside a key press, late results, dead keys, AltGr, surrogate pairs, the last letter before Enter in both Win32 pump paths, and the clipboard.

### Native Linux runs, 7.2

[`linux/fields_drive.py`](linux/fields_drive.py) drives the [temporary window](fields/main.go) of two plain `Input` fields without an action registry. [`linux/workspace_drive.py`](linux/workspace_drive.py) keeps the stage 7.1 checks, adapted to Show statistics, and adds an editing run. A burst of keys is one script in the shell, so nothing comes between them, and the shell is the other application for the clipboard. All runs below used the candidate with the [review fixes](#review-status-72), on 2026-12-17; the counts matched the runs before them. [Binary hashes](linux/stage-7.2/binaries.sha256).

| Run | Wayland | XWayland |
| --- | --- | --- |
| Two fields | [19/19](linux/stage-7.2/fields-wayland/summary.json) | [19/19](linux/stage-7.2/fields-x11/summary.json) |
| [Workspace](linux/workspace_drive.py) | [72/72](linux/stage-7.2/workspace-wayland/summary.json) | [72/72](linux/stage-7.2/workspace-x11/summary.json) |
| Actions regression | [29/29](linux/stage-7.2/regressions/actions-wayland.json) | [29/29](linux/stage-7.2/regressions/actions-x11.json) |
| Dash regression | [77/77](linux/stage-7.2/regressions/dash-wayland.json) | [77/77](linux/stage-7.2/regressions/dash-x11.json) |
| File tree regression | [63/63](linux/stage-7.2/regressions/filetree-wayland.json) | [63/63](linux/stage-7.2/regressions/filetree-x11.json) |

![Several pasted lines in the editor](linux/stage-7.2/workspace-wayland/workspace-pasted.png)

Text is compared exactly, through the fields window's stdout or the clipboard. The submitted name shows only in the window, so [a screenshot](linux/stage-7.2/workspace-wayland/workspace-submitted.png) is its evidence. The runs cover the order's native items: Tab then a burst, Ctrl+A, a letter and Ctrl+Z, the click during a composition, the round trip of a tab and a final newline, shortcuts that wait and return, local resets, idle with a focused caret and both exits. They add Ctrl+Shift+U composition confirmed with Enter and canceled with Escape, a dead key on `us+intl`, AltGr on `de`, a held letter and a drag past the edge.

**What earlier runs found.** Two defects that the modeled tests had missed, both fixed before the runs above:

- **IBus kept composing after a click** and took the keys meant for the next field, because a reset alone does not stop it.
- **A held shortcut or Enter acted again on each repeat under Wayland.** To recognize a key that IBus hands back, the first version compared event times, but there a held key's repeats carry the time of the first press. The actions and file tree drivers caught it.

Other failures were the drivers' own and stayed in `/tmp`.

### Known limits, 7.2

The [current documentation](../../docs/current/ui.md#text-fields) lists them. The ones to expect in use are a dead key or composition begun in the same instant as Tab, `fmt.Println` selecting as one word, and caret movement in the text's own order where directions mix. Under X11, IBus's GTK module prints [a one-line warning](linux/stage-7.2/fields-x11/fields.stderr) about surrounding text. The stage 7.1 limits stand.

**Outside the scripted runs on either host:** an input method with a candidate list, such as Japanese or Chinese (on Windows the host's own could not be switched on by injected input, [below](#windows-results-72)); layouts without Latin letters, where Ctrl with a letter does nothing on GTK; a real X11 session; scales other than 1; a physical keyboard and mouse; a clipboard owner that delays its answer on Linux, which the fake backend's tests and the Windows paste run cover.

### Review status, 7.2

Terminus `ea5c20892c4a` (project rubric, 11 qualities, all 121 starting-point files covered) was **not clean**: four blocking findings. Each was checked against the code; the first two were reproduced in tests. On 2026-12-17 Michael took the dispositions below and asked for no further Terminus round.

- **`text-field-collapses-queued-edits` (blocking, resolved by a rule).** Several keys in one batch reach the application as one draft. The suggested fix, holding each further edit for a frame, made rewriting worse: typing `abcd` in a burst into a field the application uppercases kept `AC`. Trying it also exposed a gap the review missed. At ordinary typing speed the next key met the draft before the view had supplied its rewrite, and was discarded as stale, so the uppercasing field kept `AC` from `abcd` one key at a time. Michael kept the batching. After a reported draft the core now runs one frame that lends no input, so the next key meets the text the application kept. A field reports one proposed draft per evaluation, accepted, transformed or rejected whole. Regressions cover transforming, rejecting, a key queued before the follow-up frame, and a settled window.
- **`win32-canceled-composition-commits` (blocking, fixed).** A result an input method delivered during cancellation carried the old target and edited the field being left. The backend now forgets the composition's target before asking for cancellation, and drops such a result. The modeled test had expected the wrong order and now checks that it edits nothing and never reaches `DefWindowProc`.
- **`win32-clipboard-read-outlives-owner` (blocking, accepted as a limit).** The work order says shutdown never waits for the clipboard. The read can outlive its window and `Run`, which is [documented](../../docs/current/ui.md#text-fields); its answer is now dropped when the window is gone or the backend has closed. Michael's follow-up found that the worker read the window's `closing` and `destroyed` flags under the backend's mutex while the UI thread wrote them without it, and the old test masked that by setting the flag under the mutex itself. The writes in the close path, `Destroy` and `WM_NCDESTROY` now take the mutex, and a regression drives the actual `WM_CLOSE` path under `testing/synctest`. It reports a data race under `-race` without the fix. The Win32 modeled race suite and the Windows cross-build pass; the Linux native runs were not repeated for this change.
- **`win32-clipboard-final-wake-not-retried` (blocking, deferred).** It needs Windows to refuse a post to our own window. Recorded as a [roadmap item](../../docs/future/roadmap/retry-the-win32-clipboard-answers-failed-wake.md).

### Windows handoff, 7.2

1. Start from Michael's candidate commit with a clean tree. Run `go test ./... -count=1`, `go vet ./...` and `make` with cgo disabled. Build the fields window (`evidence/example-ports/fields`) and the driver (`evidence/example-ports/windows/workspace`).
2. Run the driver's four cases, each from a fresh name, into a new directory such as `windows/stage-7.2-editing/`: `fields` with `-exe` naming the fields window, then `workspace`, `editing` and `close` with the example. They replace the clipboard's contents, and `fields` loads the US-International and German layouts for the session. The text cases have never run, so expect to correct the driver.
3. Check by eye what the driver cannot: the candidate window at the caret, a composition confirmed with Enter in Username and in Editor, one canceled with Escape, and a click into another field in the middle of one. Use any input method the host has, and say which.
4. If the host has a program that is slow to render its clipboard, check that Escape and closing the window work during the wait.
5. Rerun the actions, dash and file tree drivers.
6. Walk the README's [hands-on steps](../../examples/dfx2_example_workspace/README.md#hands-on). Use 125% or 175% scaling if the host offers it, where the caret and the input method's window should agree.
7. Return the results here with the revision, hashes and host details, and say what was not covered.

### Windows results, 7.2

Run on the Windows host on 2026-12-17 at **`4ce00fdc74ae667292344b71b929fbc2f16c4e1c`** (the committed candidate), clean tree before the runs, `CGO_ENABLED=0` throughout, no production code changed. Host: Windows 10 Pro 10.0.19045, Go 1.27.4, Remote Desktop session `rdp-tcp#14` `Active`, one display at 3840×1600 and 96 DPI, `en-US` the only language, the system double-click at 500 ms. Input is **synthetic `SendInput` in the interactive session** from the stage 7.1 driver extended for text, [`windows/workspace/`](windows/workspace/) (`editing.go` for the fields and editing cases, `clipboard.go` for a slow clipboard owner), following [`linux/fields_drive.py`](linux/fields_drive.py) and the editing run of [`linux/workspace_drive.py`](linux/workspace_drive.py) with the same check names; no physical mouse or keyboard. A burst is one `SendInput` call, so nothing comes between its keys; the driver is the other application for the clipboard. Text is compared exactly, through the fields window's stdout or the clipboard. Evidence: [`windows/stage-7.2-editing/`](windows/stage-7.2-editing/), with SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** From the clean tree, stamped `vcs.modified=false`: `dfx2_example_workspace` `5ee7402a…`, the fields window `f272180b…`, and the regression examples `dfx2_example_actions` `8a86f302…`, `dfx2_example_dash` `c8952fa8…` and `dfx2_example_filetree` `1d3b455f…` with their unchanged Windows drivers. The workspace driver (`8beddc03…`) reads modified, since its sources changed here.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 20 packages, `go vet ./...` and `gofmt -l` are clean, before the driver work.

| Run | Checks | Notes |
| --- | --- | --- |
| Two fields (`fields.result.json`) | **15 of 15** | the Linux run's 19 less GTK's own Ctrl+Shift+U composition, which Windows has no equivalent of |
| Workspace (`workspace.result.json`) | **62 of 62** | stage 7.1's checks with Show statistics, which starts on |
| Editing (`editing.result.json`) | **18 of 18** | Settings and Editor |
| Paste from a slow owner (`paste.result.json`) | **13 of 13** | Windows only, new here |
| Close (`close.result.json`) | **1 of 1** | |

**The two fields.** Tab and `go now` in one burst reached the second field whole with the first unchanged; Ctrl+A and a letter replaced it and Ctrl+Z brought `go now` back selected, so Ctrl+C copied it all; a paste of `café 日本`, a CRLF and a tab landed before the `q` that waited for it, as `go now café 日本  endq`, with the line break and the tab as spaces; two Ctrl+Z took the paste back whole; a cut emptied the field and filled the clipboard. With the United States-International layout, `'` then `e` composed `é`, and a pending dead key did not follow a click into the first field (`onee`); with the German layout AltGr+Q typed `@`. A held letter repeated (31 in 1.2 s at the driver's rate), a focused caret was idle at 0.0 ms of CPU over 3 s, and `WM_CLOSE` exited 0. One observation: each key of an injected burst reached the application as its own draft, one stdout line per letter, since the pump dispatches a key and its character and a turn follows; the word still arrived whole and in order.

**Editing.** Five Tabs reached Username holding `user`; `z`, `o`, Ctrl+2, Ctrl+R, Ctrl+Q and `e` in one burst switched nothing and left `zoe`; a pasted `Noëlle`, CRLF, `日本`, then `x`, Enter and Ctrl+2 in one burst gave the submitted name `Noëlle 日本x` ([shot](windows/stage-7.2-editing/editing-02-submitted.png)) and the switch after it; Reset, Tab and Ctrl+Z left `user` with nothing to undo; Escape then Ctrl+1 switched. In Editor the sample copied with CRLF; a CRLF sample with a tab and a final newline replaced it; Ctrl+Home, Ctrl+Right, Ctrl+Shift+Right and `tea ` edited one word; Escape, Ctrl+2, Ctrl+1 and Ctrl+R changed no byte, tab and final newline included; 80 pasted lines, six notches down and a letter brought the caret back into view; Ctrl+Z, Ctrl+End and `q` landed after the last newline; a drag past the bottom edge, held 5 s, selected to the end (80 lines and the `q` copied), and the selection was idle at 0.0 ms over 3 s; a double-click selected a word and `y` replaced it; Escape then Ctrl+Q exited 0.

![A pasted sample with a tab and a long line, on Windows](windows/stage-7.2-editing/editing-04-pasted.png)

**Paste from a slow owner,** Windows only. The driver run again as a clipboard owner (`-owner`) offers delayed-rendered Unicode text and sleeps in `WM_RENDERFORMAT`, so the example's clipboard thread waits in `GetClipboardData` as it would on a slow application.

| Check | Result |
| --- | --- |
| Ctrl+V then `z`, the owner answering after 5 s | a second in, the client area was unchanged from before Ctrl+V ([shot](windows/stage-7.2-editing/paste-02-waiting.png)); 0.0 ms of CPU over 1.5 s of the wait; the owner had been asked and had not answered; when it did, the text became `slow one`, a newline and `z`: the paste, then the letter |
| Escape during a 6 s wait, then Ctrl+2 | Escape canceled the paste at once and Ctrl+2 switched to Viewer before the answer; the late answer changed nothing, Editor still holding the text above |
| `WM_CLOSE` during an 8 s wait | exit 0 after 23 ms with nothing on stderr; the owner answered 8 s later to no one and lost the clipboard to the driver |

All three owners exited on losing the clipboard (`paste.owner-*.stdout`).

**Regressions,** on clean builds, Windows drivers unchanged:
- **Actions** ([`actions-regression/`](windows/stage-7.2-editing/actions-regression/)): `main` 37 of 37, `region-only` 7 of 7, `f4` 2 of 2.
- **Dash** ([`dash-regression/`](windows/stage-7.2-editing/dash-regression/)): `main` 85 of 85, `close` 2 of 2.
- **File tree** ([`filetree-regression/`](windows/stage-7.2-editing/filetree-regression/)): 63 of 63, symbolic links untested on this host as before; the generated fixture was removed afterwards.

**Driver notes, not product findings.** One trial run under the scratchpad, not kept as evidence, failed the double-click check with `liyne 0`: the `y` had been sent in the same instant as the two clicks, and the pre-dispatch pass peeks the keyboard range before the mouse range, so the letter was typed between the two presses and the double-click then selected `liyne`. That is the open [roadmap item on click and key order](../../docs/future/roadmap/preserve-win32-click-and-key-order-in-the-pre-dispatch-pass.md), seen natively: a probe reproduced it four times of four with no gap and never with 300 ms. The driver now waits 300 ms after the double-click, as its clicks already do; a hand cannot click and type within a millisecond, and the limit stands as recorded. The fields case loads the United States-International and German layouts into the session; they were unloaded afterwards.

**An input method with candidates, attempted.** The host has the Microsoft Japanese IME registered but disabled. A scratch probe, not kept, installed it for the user with `InstallLayoutOrTip`, and the fields window's thread reached its layout both by `WM_INPUTLANGCHANGEREQUEST` and by the system's Win+Space (`GetKeyboardLayout` reported `0x04110411`, and the thread's default IME window reported a Japanese conversion mode). But nothing turned its Japanese mode on: not Alt+`, the Kanji key by virtual key or by scan code, Ctrl+Space, nor `IMC_SETOPENSTATUS`, which read back open for a moment and then closed again; typing stayed plain letters, and Notepad behaved the same under the same injection. This session shows no input indicator in its tray. So composition with a candidate list is **untested** here, in our window and in Notepad alike; the IME was uninstalled and the language list is `en-US` only again, with four Japanese layout handles left in the session's list until sign-out.

**Not covered here.** Composition confirmed with Enter in Username and in Editor, and one canceled with Escape, which this host's input method could not supply (dead keys and AltGr are covered, and GTK's Ctrl+Shift+U has no Windows counterpart). Caret placement and the input method's window at 125%, 150% or 175%: the Remote Desktop session runs at 96 DPI and a display scale change needs a sign-out, as at stage 7.1. Alt+F4 and Alt+Space while editing, which the driver does not send. A physical keyboard and mouse; layouts without Latin letters; another double-click time; a clipboard owner that refuses, which the fake backend covers.

**Findings.** None against the implementation: every scripted native result matches the modeled behavior and the Linux runs, and the Win32 text paths behaved as modeled: the character posted after a key reaches the field before the next key or Enter, dead keys and AltGr compose through `WM_DEADCHAR` and `WM_CHAR`, and the clipboard read on its own thread leaves the window idle and unchanged, yields to Escape and to closing, and drops its late answer.

### Windows hands-on checklist, 7.2

With the clean build (`C:\Cygwin64\tmp\dfx2-workspace.exe`, SHA-256 `5ee7402a…`) and a physical mouse and keyboard, the [README's hands-on steps 3 to 7 and 9](../../examples/dfx2_example_workspace/README.md#hands-on). What the scripted run cannot establish on this host:

1. **An input method with candidates,** if you have one on a console session (Japanese or Chinese Microsoft IME): in Username, compose, pick a candidate and confirm with Enter. The field should stay open with the name not yet submitted, and the candidate window should sit at the caret. In Editor, confirming must add no line. Cancel one with Escape, and click into the other field in the middle of one: the text should go nowhere. Also start a dead key or composition right after Tab and say whether its start was lost; that is an accepted limit, recorded separately.
2. **Display scale** at 125%, 150% or 175%, if you can spare a sign-out: click between letters in both fields and check the caret lands where you clicked; the input method's window, if any, should follow the caret.
3. **System commands while editing:** with the caret in Editor, press Alt+Space (the system menu should open) and then Alt+F4 (the window should close, exit 0). Shortcuts such as Ctrl+Q stay suppressed while editing, by design.
4. **A real slow clipboard:** copy a large selection from a browser or Excel and paste it into Editor; the window should stay responsive and the paste should land whole.

Report what differed, if anything; no logs are needed.

### Hands-on, 7.2

**Windows, 2026-12-18.** Michael reported that everything he was able to test worked fine. He did not test dead keys, AltGr or display scaling; the scripted run covers dead keys and AltGr through the United States-International and German layouts, and display scaling remains untested on Windows for this stage. He did not list the individual checks he completed.

## Stage 7.3: horizontal sliders and continuous zoom

Stage 7.3 adds [`Frame.Slider`](../../docs/current/ui.md#controls-and-input) to the [workspace example](../../examples/dfx2_example_workspace/README.md). Viewer's Preset and Zoom share one factor, and Settings' Volume is in percent. The [work order](../../docs/future/example-ports-slider-work-order.md) was implemented on `683eaf1` and committed as `244243e`. The [Windows results](#windows-results-73) in `41b7d65` match the model and Linux. Michael completed [both hands-on passes](#hands-on-73) on 2026-12-18. **Michael accepted stage 7.3 on 2026-12-18** with the [known limits](#known-limits-73) and [review dispositions](#review-status-73).

Host: as for stage 7.1 and 7.2 above, Linux 7.0.0-48-generic amd64, Go 1.27.4 and the nested headless GNOME Shell. The runs used the uncommitted working tree on `683eaf1`. Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

### Where the slider code is

- **`ui/frame.go`:** `Frame.Slider`, its argument checks and the readout's formatting.
- **`ui/input.go`:** the slider shares the fader's paths (`role.slides`): press, drag, release, wheel and keys. `pressSlider`, `trackGrab` and `sliderGeometry` are its own. Fader and slider controls carry their range (`lo`, `hi`) and step on one decimal grid (`onGrid`).
- **`ui/content.go`, `ui/combo.go`, `ui/layout.go`:** drawing, and the field-with-caption layout and hit rectangle it shares with the combo (`comboNode`).

### Choices within the order

- **The fader's arithmetic is unchanged.** Its range is [0, 1], so the shared grid (a millionth of the range's decade) is the fader's 1e-6 and every fader test passes unmodified.
- **Keys and the wheel round to that grid; drags do not.** Without it, four Right presses from 1 give 1.0999999999999996, and a path through the presets can miss one by a bit. With it, steps land exactly on decimal values. A drag keeps full precision, so a track press near 2.5 shows `2.5` with Preset blank.
- **A track press past either end of the travel anchors the drag at that end,** so the thumb follows the pointer once it comes back instead of lagging by the distance pressed past the end.
- **A track press that has to wait keeps its slider and value** (`slidePress`), like a deferred wheel notch, and edits nothing if its slider has left the view.
- **An application that narrows the range under a pending edit or drag gets the value clamped,** not a panic, since the caller did nothing wrong.
- **The combo's key in Viewer is now `preset`,** and the slider's is `zoom`.

### Automated checks, 7.3

**Gates:** `make test`, gofmt and `go test -race ./ui` pass. **Windows, cross-built only:** `go vet ./...`, builds of all examples and of the workspace driver for `windows/amd64` pass. That is not native validation.

- **`ui/slider_test.go`:** geometry and narrowing; a track press, then a drag held by the slider over another; a press, motion and release queued together, in order and once, with and without remaining movement; a track press waiting behind a wheel notch that keeps its slider across a reorder, and one whose slider leaves; an off-center thumb grab without and with motion, and clamping; a press past the travel; cancellation by focus loss, external values during a drag and a supplied reset; keys on Zoom and Volume, exact landing on 1.1 and back on 1.5, keys ignored during a drag; the wheel over Zoom and Volume with every modifier, fractions and clamping, focus left alone, Alt giving exactly 1.0025 (a box side 0.125 larger) and 50.1; the caption taking no input; a scroll area's consumed limit notch, Shift, the hold and the reveal; readout formatting; invalid arguments.
- **The work order's queued case** runs through the real core and the fake backend: from 1×, choose 150% with the keyboard and queue a plain notch over Zoom behind Enter. The result is 1.525×, the box side follows in that evaluation, and Preset is blank after the invalidated frame, with no further input.
- **`examples/dfx2_example_workspace/main_test.go`:** preset matching is exact, so 1.000025 matches nothing while `readout` shows it as `1`.
- **The existing fader tests pass unchanged,** including a track press doing nothing.

### Native Linux runs, 7.3

[`linux/workspace_drive.py`](linux/workspace_drive.py) keeps the stage 7.1 and 7.2 runs, with Volume read from its thumb's position instead of the fader's fill and the Settings field numbers moved down one. It finds fields by the thumb's colors too, since a thumb can cover the column it reads. Its new `slider` run follows the work order's native list: four Right presses to 1.1× with Preset blank and 55-unit boxes, 150% with Zoom following, Ctrl+R, a track press, a drag through the presets, on below the window while still short of the limit and then past it, released outside, each wheel modifier, the wheel leaving focus on Preset, the keys, Preset's open list closed by a press on the selector, and each view's own reset. Thumb positions are read to a pixel; the exact deltas are the tests'. [Binary hashes](linux/stage-7.3/binaries.sha256).

| Run | Wayland | XWayland |
| --- | --- | --- |
| [Workspace](linux/workspace_drive.py), all four runs | [106/106](linux/stage-7.3/workspace-wayland/summary.json) | [106/106](linux/stage-7.3/workspace-x11/summary.json) |
| Mixer controls regression | [17/17](linux/stage-7.3/regressions/mixer-controls-wayland.json) | [17/17](linux/stage-7.3/regressions/mixer-controls-x11.json) |
| Mixer wheel regression | [8/8](linux/stage-7.3/regressions/mixer-wheel-wayland.json) | [5/8](linux/stage-7.3/regressions/mixer-wheel-x11.json), as at stage 2 |
| Fader gallery regression | [25/25](linux/stage-7.3/regressions/gallery-wayland.json) | [25/25](linux/stage-7.3/regressions/gallery-x11.json) |
| Actions regression | [29/29](linux/stage-7.3/regressions/actions-wayland.json) | [29/29](linux/stage-7.3/regressions/actions-x11.json) |
| Dash regression | [77/77](linux/stage-7.3/regressions/dash-wayland.json) | [77/77](linux/stage-7.3/regressions/dash-x11.json) |
| File tree regression | [63/63](linux/stage-7.3/regressions/filetree-wayland.json) | [63/63](linux/stage-7.3/regressions/filetree-x11.json) |

![Zoom between presets, with Preset blank](linux/stage-7.3/workspace-wayland/workspace-slider-between.png)

- **The workspace runs above are of the candidate with the [review fixes](#review-status-73).** Before them, the same driver without the outside-the-window check passed 105/105 on both backends with the earlier binary. The regressions ran on that earlier build: the fix changes only results at a bound that is off the decimal grid, and a fader's 0 and 1 are on it, so they were not repeated.
- **The fader regressions ran because the fader's press, drag, wheel and key paths are now shared.** The XWayland mixer wheel run fails the same three cases, with the same edits, as the [stage 2 run](linux/stage-2/wheel-x11/wheel-x11.json): the accepted first-notch loss after pointer motion. The one difference is the Shift notch in `modifiers`, which edited before stage 6 and is sideways since.
- **The driver's slider run sends one extra notch under XWayland after the pointer moves,** to be lost, as its list scrolling does. The result matched the plain-notch expectations, so the loss still applies to a slider as to a list.
- **One scratch run, not kept, failed one stage 7.2 editing check on Wayland:** "a pasted name, the letter after it and Enter are in order, and Ctrl+2 follows" saw no switch line within the driver's 0.4 s wait. The checks after it found the pasted name, the letter and the submission in place. The other slider-candidate runs passed it, and the code it exercises did not change; the most likely cause is the shell's paste answer arriving late. It is recorded as unexplained; Michael asked that it stay uninvestigated for now.
- **The same scratch run's slider failure was the driver's,** pressing Volume from a look taken in Viewer. It was fixed before the runs above.

### Known limits, 7.3

- **XWayland's first wheel notch after pointer motion** is still lost, for a slider as for a fader ([stage 2](stage-2.md)). The Win32 pre-dispatch order limit stands: a notch over a slider can arrive after a later key.
- **A release without motion can report a new value after a mid-drag range or width change** (`slider-stationary-release-edit`, accepted by Michael; see [review status](#review-status-73)).
- **Only the horizontal slider exists.** No vertical slider, integer variant, formatting or sensitivity options, or Ctrl+click entry.
- **The readout is plain decimal.** Values that need more than four places show rounded, and very large ones show every digit.
- **Outside the scripted runs:** scales other than 1 (the geometry is tested at scale 1 only; layout uses the shared pixel rounding), a physical mouse, wheel and keyboard, a touchpad's continuous scrolling over a slider (fractions are tested in the model), and a slider in a scroll area natively.

### Review status, 7.3

Terminus `f6d084c69d19` (project rubric, 11 qualities, all 101 starting-point files covered) was **not clean**: three blocking findings and one advisory. Each was checked against the code; the first two were reproduced in a probe test.

- **`slider-endpoint-rounding` (blocking, fixed).** With bounds off the decimal grid, such as [0.1234567, 2.1234563], Home reported 0.123457 and End 2.123456, so Home at the minimum moved the value up. A result at or past a bound is now that bound exactly. `TestOffGridBoundsAreExact` covers Home, End and outward notches.
- **`slider-stationary-release-edit` (blocking, accepted limit).** If the application narrows a slider's range during a drag, or the layout narrows its field, a release without further motion reports a new value: a drag to 75 on [0, 100] that the application changes to [0, 80] releases as 70. The drag maps the pointer's travel from the grab through the range and travel it finds at each event. Proposed fix, about fifteen lines and two tests: keep the range, travel and last pointer position in the grab, and rebase the grab on the value shown when either changes. Nothing in the workspace example changes a range, and a hand cannot resize the window while dragging. **Michael accepted it as a limit on 2026-12-18,** for range and width changes alike, documented in [`ui.md`](../../docs/current/ui.md#controls-and-input); revisit when an application needs ranges or layouts that change during a drag. He accepted the other three dispositions and asked for no further Terminus round or native reruns.
- **`slider-outside-window-evidence` (blocking, fixed).** The driver's last drag point was still inside the window, so the runs could not show that motion outside it still edits. Both drivers now leave the window below it while the value is short of the limit, check the value and the drag color there, then go past the limit and release outside. The Linux runs above include it.
- **`slider-orientation-docs-stale` (advisory, fixed).** The work order, the extended plan's opening and the root README now say what is built and what is pending.

### Hands-on, 7.3

**Linux, 2026-12-18.** Michael reported that the workspace felt reasonable and raised no issues. He gave an overall assessment without listing individual checks or devices.

**Windows, 2026-12-18.** Michael ran the [hands-on checks](#windows-hands-on-checklist-73) and reported that the sliders felt the same as on Linux. He raised no issues and did not specify whether he tried a touchpad.

### Windows handoff, 7.3

1. Start from Michael's candidate commit with a clean tree. Run `go test ./... -count=1`, `go vet ./...` and `make` with cgo disabled. Build the driver (`evidence/example-ports/windows/workspace`).
2. Into a new directory such as `windows/stage-7.3-slider/`, run the driver's `workspace`, `editing`, `slider` and `close` cases with the example. `slider` has never run, so expect to correct the driver; its Alt notches hold Alt 200 ms either side, as the stage 2 Alt-wheel driver did.
3. The fader's input paths are now shared with the slider, so rerun the mixer controls matrix (`synthetic-mixer/windows/stage-3/controls.ps1`, as its README describes), the stage 2 `windows/altwheel` driver's `main` sequence against the gallery and the mixer without the trace build, and the actions, dash and file tree drivers.
4. Walk the README's [hands-on steps](../../examples/dfx2_example_workspace/README.md#hands-on) 9 to 12 with a physical mouse and wheel, and say whether a touchpad was tried.
5. Return the results here with the revision, hashes and host details, and say what was not covered.

### Windows results, 7.3

Run on the Windows host on 2026-12-18 at **`244243e2acb90263309d1ce5d01a3a5f098ab784`** (the candidate), clean tree, `CGO_ENABLED=0` throughout, no production code and no driver source changed. Host: Windows 10 Pro 10.0.19045, Go 1.27.4, Remote Desktop session `rdp-tcp#16` `Active`, one display at 3440×1440 and 96 DPI, `en-US` the only layout, the system double-click at 500 ms and three wheel lines. Input is **synthetic `SendInput` in the interactive session** from the stage 7.1 driver [`windows/workspace/`](windows/workspace/) with the committed `slider.go`, following the slider run of [`linux/workspace_drive.py`](linux/workspace_drive.py) with the same check names; no physical mouse, wheel or keyboard. Thumb positions are read to a pixel and the boxes' side exactly; the precise deltas are the `ui` tests'. Evidence: [`windows/stage-7.3-slider/`](windows/stage-7.3-slider/), with SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** From the clean tree, stamped `vcs.modified=false`: `dfx2_example_workspace` `dd98c760…` and its driver `128a744c…`; the regression examples `dfx2_example_actions` `622a49df…`, `dfx2_example_dash` `082bcf78…`, `dfx2_example_filetree` `f166a25c…` and `dfx2_example_faders` `464b0dba…`, with their unchanged drivers and the stage 2 Alt-wheel driver `16cdacc4…`. The mixer `1f490752…` and the stage 4 controls driver `7f03bfac…` were built after the first evidence files existed, so their stamps read modified with no tracked change in the tree.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 21 packages, `go vet ./...` and `gofmt -l` are clean, and `go build ./...` builds every package. `make` is not installed on this host; its targets are those commands.

| Run | Checks | Notes |
| --- | --- | --- |
| Workspace (`workspace.result.json`) | **62 of 62** | stage 7.1's checks, Volume read from its thumb and the Settings fields moved down one |
| Editing (`editing.result.json`) | **18 of 18** | stage 7.2's checks with the renumbered fields |
| Slider (`slider.result.json`) | **34 of 34** | new; it passed a scratch trial first and then this run, with no driver change |
| Close (`close.result.json`) | **1 of 1** | |

**The slider run.** Viewer opened at 1× with 100% and 50-unit boxes; a press 4 px off the thumb's center changed nothing; four Right presses gave 1.1× with Preset blank and 55-unit boxes ([shot](windows/stage-7.3-slider/slider-02-slider-between.png)); 150% from the list gave 1.5× with Zoom following; Ctrl+R restored 1×. A press on the track at 0.8 of the travel jumped there at once, in the grabbed color, with 125-unit boxes; a drag back through the presets gave boxes of 100, 75 and 50; below the window, as a stream of moves, the drag went on to 2× still grabbed ([shot](windows/stage-7.3-slider/slider-05-slider-outside.png), readout `1.9973`); past the field's end, still outside, it stopped at 3× and the release there kept it, the thumb muted again. From 1× with focus on Preset, a notch up gave 1.025×, one down returned to 100% exactly, Ctrl gave 125%, Alt moved a tenth of a notch with the readout changed and the thumb in place, Ctrl+Alt was a plain notch to 1.2775×, Shift edited nothing, and Enter then opened Preset's list, so the wheel left focus alone. On the focused slider Page Up added a tenth of the range, End was 3×, Home 0.5× with Page Down doing nothing there, and one Right 0.525×. With Preset's list open, a notch over it and a press on the selector only closed the list, and nothing switched. In Settings a track press gave Volume 25, an Alt notch changed its readout with the thumb in place, Ctrl+R restored 50 while Viewer kept 0.525×, and Ctrl+R in Viewer restored 1× while Volume kept 25; each shortcut was one switch, the settled window used 0.0 ms of CPU over 3 s, and Ctrl+Q exited 0 with nothing on stderr.

**Regressions,** on clean builds, Windows drivers unchanged. The fader shares the slider's press, drag, wheel and key paths now, so the fader runs are the point:
- **Mixer controls** ([`mixer-controls/`](windows/stage-7.3-slider/mixer-controls/), the stage 4 `controlsdrive` with `-text=false`, as stages 4 to 6 ran it): **17 of 17** cases, 112 edits, commands conserved, clean drain, exit 0. `drag_outside_window` holds that a press at the current value edits nothing and that motion edits follow the pointer with capture outside the window.
- **Alt-wheel `main`** ([`altwheel-regression/`](windows/stage-7.3-slider/altwheel-regression/), no trace build): on the mixer every plain notch edits (0.51, then 0.521, 0.511, 0.521, 0.531), the two right after Alt release and the one after the first Tab among them, and the Alt notch edits a tenth (0.511); exit 0 by console quit. On the gallery the sequence runs and the example exits 0 printing nothing, as without diagnostics.
- **Actions** ([`actions-regression/`](windows/stage-7.3-slider/actions-regression/)): `main` 37 of 37, `region-only` 7 of 7, `f4` 2 of 2.
- **Dash** ([`dash-regression/`](windows/stage-7.3-slider/dash-regression/)): `main` 85 of 85, `close` 2 of 2.
- **File tree** ([`filetree-regression/`](windows/stage-7.3-slider/filetree-regression/)): 63 of 63, symbolic links untested on this host as before; the generated fixture was removed afterwards.

**The handoff's matrix pointer, not a product finding.** The handoff named `synthetic-mixer/windows/stage-3/controls.ps1`. It ran twice, into [`mixer-controls-stage3-script/`](windows/stage-7.3-slider/mixer-controls-stage3-script/) and a scratch rerun, and both times its fourth case `independent_focus` saw no edits where it wanted `B/c A/a B/c`: that driver clicks a fader's track at an assumed value and relied on the click jumping the value, which stage 2's thumb-only dragging removed, and channel a sat at 1 from the keyboard case's End, so Up edited nothing. The [stage 4 record](stage-4.md#windows-results) found and corrected exactly this in the stage 4 `controlsdrive`, which is what stages 4 to 6 and the table above ran; the stage 3 script was never updated, and its README now says so. The failed run is kept as evidence that a fader still ignores a track press.

**Driver notes.** No change to the workspace driver. A thumb position read to a pixel gives a zoom within 0.005 of the value (0.995 for 1×), inside the driver's 0.015. The Alt notch is checked as the readout's pixels changing with the thumb in place; the digits `1.0025` and `50.1` are the `ui` tests' and the hands-on's.

**Not covered here.** A physical mouse, wheel and keyboard, and a touchpad's continuous scrolling (fractions are modeled only). Display scales other than 100%: the Remote Desktop session runs at 96 DPI and a change needs a sign-out, as before. Whether the readout stays legible while the thumb crosses it, a judgment for the eye (the [outside shot](windows/stage-7.3-slider/slider-05-slider-outside.png) shows the overlap). A slider inside a scroll area natively, which no example has. Alt+Space and Alt+F4 with a slider focused. A range or layout that changes during a drag, the accepted limit.

**Findings.** None against the implementation: every scripted native result matches the modeled behavior and the Linux runs, including capture outside the window, the release outside it, the wheel's modifiers and the fader's unchanged thumb-only behavior.

### Windows hands-on checklist, 7.3

With the clean build (`C:\Cygwin64\tmp\dfx2-workspace.exe`, SHA-256 `dd98c760…`) and a physical mouse, wheel and keyboard, the [README's hands-on steps 9 to 12](../../examples/dfx2_example_workspace/README.md#hands-on). The scripted run above establishes the positions, values, capture and resets; what it cannot is below.

1. **Step 9, the drag.** Scripted: the track click jumps, the off-center grab keeps the value, the boxes follow, the drag goes on below the window and the release outside keeps 3×, and a zoom off a preset survives a view switch. For you: whether the number stays legible as the thumb crosses it, and whether the drag feels right with a real mouse.
2. **Step 10, the keys and the list.** Fully scripted (arrows, Page Up and Page Down, Home and End; Preset's list scrolled and closed by the selector). Confirm by hand only if you like.
3. **Step 11, the wheel.** Scripted: the step sizes for plain, Ctrl, Alt and Ctrl+Alt over Zoom and Volume, Shift editing nothing, and focus staying put. For you: read `1.0025` and `50.1` after one Alt notch up from each default, and try a touchpad if you have one, saying whether you did; continuous scrolling over a slider has only modeled coverage.
4. **Step 12, Settings and the end.** Scripted: Volume by track, wheel and reset, Username editing, Reset and Ctrl+R, a small window, idle and the two exits. For you: resize the window with Viewer showing and check the slider and boxes redraw cleanly, then leave it idle and close it.

Report what differed, if anything, and whether a touchpad was tried; no logs are needed.

## Stage 7.4: custom drawing

Stage 7.4 adds [`Frame.Canvas`](../../docs/current/ui.md#canvas), a passive drawing surface in an ordinary layout item, with `Color`, `RGB` and `RGBA`. In the [workspace example](../../examples/dfx2_example_workspace/README.md), Viewer's four debug boxes became dfx's red, green, blue and yellow squares on one canvas, with the caption below, in a `ScrollXY` area whose position Viewer keeps and Ctrl+R resets. The [work order](../../docs/future/example-ports-canvas-work-order.md) was implemented on `fd7d427` after Michael's go-ahead on 2026-12-18. The corrected candidate `14a8c20` passed the [Linux runs](#native-linux-runs-74) and the [Windows checks](#windows-results-74) recorded in `63d4d43`. **Michael accepted stage 7.4 on 2026-12-28** after [both hands-on passes](#hands-on-74), with the [known limits](#known-limits-74) and [review dispositions](#review-status-74).

Host: as for stages 7.1 to 7.3, Linux 7.0.0-48-generic amd64, Go 1.27.4 and the nested headless GNOME Shell. The runs used the uncommitted working tree on `fd7d427`. Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

### Where the canvas code is

- **`ui/canvas.go`:** `Frame.Canvas`, its sizing (`solveCanvas`), the callback at emission (`emitCanvas`), the drawing methods and the colors.
- **`ui/content.go`, `ui/layout.go`, `ui/frame.go`:** the canvas's leaf, role and place in emission. `stroke`'s side strips now run between the top and bottom ones, so no pixel is drawn twice, and a border too wide for its rectangle fills it.
- **`internal/render/canvas.go`:** `Bitmap` takes an opacity, which `drawText` passes from the text color's alpha. `Line` cuts its segment to the clip's reach before rasterizing (`reach`), a [review fix](#review-status-74).

### Choices within the order, 7.4

- **The fallback size is the drawing area.** On an axis with no bound, padding is added around 120 by 80, as a container's padding is added to what it measures.
- **Rectangle edges round independently** to physical pixels, so squares that share an edge in logical units share it on screen and gaps stay exact; at a fractional side two squares can differ by a pixel. Lines and rounded corners keep their exact positions.
- **`StrokeRect` is at least one pixel thick** when its thickness is positive; zero draws nothing.
- **Drawing arguments are checked as programmer mistakes:** a non-finite value, or a negative size, thickness or radius, panics, as a bad `Layout` does. Positions may be negative. Lengths are held within the renderer's range before conversion.
- **`TextSize` reports the line box in whole physical pixels,** converted back to logical units, the same box `Text` places and labels measure. Empty text measures zero and draws nothing. Only the first line is used: the text is cut at its first UAX #14 mandatory break (LF, CR, NEL, VT, FF, LS or PS) before the label path's paragraph cache sees it, a [review fix](#review-status-74).
- **Color glyphs follow the text color's alpha,** so text at zero alpha leaves the canvas untouched, as the work order requires. Labels and other text are opaque, so nothing else changes.
- **Changing `stroke` and `Bitmap` changes no existing pixel.** Every existing stroke and text color is opaque, and an opaque fill writes the same pixel whether once or twice; an opacity of 255 is the old path. So no other example's native run was repeated.
- **Text failures in a draw function fail the frame** through the solver's error, after the callback returns; `TextSize` reports zero meanwhile.

### Automated checks, 7.4

**Gates:** `make test` (which runs `go test ./... -count=1` and `go vet ./...`), gofmt and `go test -race -count=1 ./ui` pass. **Windows, cross-built only:** `go vet ./...` and builds of every example and of the workspace driver for `windows/amd64` pass. That is not native validation.

- **`ui/canvas_test.go`:** filling the root column's remaining height and its width; explicit size; padding in `Size`, the origin and the clip; a maximum across; a row sharing its width with the canvas while its height falls back to 80; both fallbacks with padding in an unbounded `ScrollXY`. Callback order after the view, the expired `Frame`, and the count for visible, partly clipped and fully clipped canvases, scrolled both ways and cut by the window's edge, with the full size reported throughout. A scrolled canvas keeping its local origin and drawing nothing outside its viewport. All four shapes at 100%, 125% and 200%, edges in physical pixels. Translucent fills in both orders, a transparent fill, and a translucent border whose corners match its edges. Text centered by `TextSize` over a fill at alpha 255, 128 and 0: the command's box, the ink inside it, the brightest ink matching the blend, nothing at 0, and only the first line measured. A draw-function panic and a shaping failure failing the frame. Misuse panics and extreme values. The fixture font has no color glyph, so color-glyph fading is tested in `internal/render` only.
- **`ui/slider_test.go`'s queued case** now draws with a canvas and records the side passed to `FillRect` in each edit's evaluation: 75 for the 150% choice and 76.25 for the queued notch in the next, before the final 1.525× with Preset blank.
- **`internal/render`:** `Bitmap` at opacity 255, 128 and 0.
- **Review fixes.** `TestCanvasLineDeepInAScrollArea`: a 1-unit line moving 100 sideways over 10,000 rows, viewed at row 9,010 through a scrolled 60 by 40 area, inks only columns 35 and 36 around its center at 36.1. `TestLineIsCutToTheClipsReach`: a line inside the clip is untouched, a ±2³⁰ vertical line is cut to the clip widened by half its width and a pixel, a line just beyond that is dropped and one at its edge kept, and a line reaching 10⁶ rows either way draws what the same line drawn short does, within one unit of coverage. `TestCanvasTextIgnoresWhatFollowsTheFirstBreak`: after each of the seven breaks (and CR LF), 128 KB of hidden text leaves the size, the shaping count and the paragraph cache as for the first line alone, with no scratch. Each fails without its fix: the line at 33–34, the far line not drawn where the short one is, and the text shaped whole. Timing is not tested; a probe, not kept, drew one frame with a vertical line from 10³, 10⁵, 10⁷ and 10⁹ rows above a 50-unit canvas in about 14 µs each, against 52 µs, 296 µs and 11 ms for the first three before.

### Native Linux runs, 7.4

[`linux/workspace_drive.py`](linux/workspace_drive.py) measures the squares' fills instead of the debug outlines: the bounding box of each exact color and whether it is solid. The side is the squares' height, which an open Preset list never hides, so the checks with the list open keep reading it beside the list. With the list closed, every check of the side also requires all four squares solid, in order, level, as wide as high within a pixel and 10 apart within a pixel. A new `canvas` run chooses 50%, 100%, 150% and 300% and checks decision 8's sides and total widths exactly, from the left edge; narrows the window to 500 by 600 so the drawing overflows at 300% but would fit at 100%; scrolls two sideways notches (Shift and the wheel) to an offset of 140 with Preset, Zoom and Zoom's thumb unmoved; switches away and back to the same place; resets to 100% at the origin with Ctrl+R; then returns to 300% in the narrow window with red at the left edge again. The stage 7.3 slider run's four Right presses still give 1.1× with a blank Preset and 55-unit squares. Check names now say squares where they said boxes. [Binary hash](linux/stage-7.4/binaries.sha256).

| Run | Wayland | XWayland |
| --- | --- | --- |
| [Workspace](linux/workspace_drive.py), all five runs, with the review fixes | [125/125](linux/stage-7.4/workspace-wayland/summary.json) | [125/125](linux/stage-7.4/workspace-x11/summary.json) |

![300% in a narrow window, scrolled 140 toward yellow](linux/stage-7.4/workspace-wayland/workspace-canvas-scrolled.png)

- **The caption scrolls with the drawing,** and at that offset it has left the view on the left, as the screenshot shows.
- **Before the review fixes,** a scratch run and a recorded run of the earlier build (`d47871b5…`) each passed 125/125 on both backends. The table is the corrected build.
- **No other example was rerun,** for the reason under [choices](#choices-within-the-order-74). The line fix changes no line that lies within its clip's reach, which is every line the other examples draw unscrolled; a partly clipped one gets different vertices, within a unit of coverage.

### Known limits, 7.4

- **Passive only:** no circles, curves, paths, gradients, images or transforms, no font selection, size, alignment or multiline text, and no input on a canvas.
- **Fractional sides round per edge,** so squares at 1.25× can differ by a pixel in width.
- **Combo items, captions and tree rows still shape their whole text** before keeping the first line, the review's text finding outside the canvas, left alone by Michael's choice; their strings are short in practice.
- **Color-glyph fading** is tested in the renderer only; the `ui` fixture has no color font.
- **Scripted coverage.** The Linux and [Windows](#windows-results-74) drivers ran at 100% display scale with synthetic input. They scrolled horizontally with Shift+wheel. Dragging the horizontal scrollbar and using physical devices remain hands-on checks. The UI tests cover 125% and 200% display scale.

### Review status, 7.4

Terminus `22920e9d9ab0` (project rubric, 11 qualities, all 112 starting-point files covered) was **not clean**: two blocking findings and one advisory. Both blocking findings were reproduced in probe tests, not kept. **Michael took both fixes on 2026-12-19, left the advisory until close-out and asked for no further Terminus round.** The portable checks and both Linux workspace runs were repeated on the corrected build.

- **`canvas-line-offscreen-rasterization` (blocking, confirmed).** `render.Line` clips its mask to the visible bounds but gives the rasterizer the whole quad, and `x/image/vector` walks every row above the mask. A vertical line reaching 10⁷ rows above a 50-unit canvas took 11 ms a frame, growing linearly; the canvas allows coordinates up to 2³⁰ pixels, so about a second. Small masks use fixed-point math, which drifts over those rows: a 1-unit line moving 100 sideways over 10,000 rows, viewed at row 9,010 through a scrolled area, drew at 33–34 instead of about 36. **Fixed:** `Line` cuts the segment (Liang–Barsky) to the clip widened by half the thickness and a pixel, so the rasterizer sees only vertices near the mask; a cut end lies far enough outside that its flat end shows nowhere, and a line already inside is passed on untouched.
- **`canvas-text-processes-discarded-lines` (blocking, confirmed).** `Text` and `TextSize` shape and wrap the whole string through the label path, then keep the first line. A 5-character first line with a 54 KB suffix took 456 KB of the 1 MiB paragraph cache instead of 783 bytes; a longer suffix goes to frame scratch and can fail the frame. **Fixed** in the canvas's shared helper for `Text` and `TextSize`, by cutting at the first mandatory break; combos and trees are unchanged, by Michael's choice.
- **`canvas-realized-design-in-future` (advisory, addressed at acceptance).** The [work order](../../docs/future/example-ports-canvas-work-order.md) and [design](../../docs/future/example-ports-extended.md#stage-74-custom-drawing) now mark the increment complete and preserve the original decisions. [Canvas](../../docs/current/ui.md#canvas) describes the implemented API.

### Hands-on, 7.4

**Linux, 2026-12-28.** Michael reported that the corrected candidate looked good after clarifying which scroll position survives a view switch. Viewer keeps the drawing's position. Editor keeps the text and resets its internal scroll position, as described under [Text fields](../../docs/current/ui.md#text-fields).

**Windows, 2026-12-28.** Michael reported that the hands-on checks looked reasonable, after the [Windows results](#windows-results-74) and the [Windows checklist](#windows-hands-on-checklist-74) below. He did not list the individual checks, and did not say whether a touchpad or a display scale other than 100% was tried; both stay uncovered for this stage.

### Windows handoff, 7.4

1. Start from Michael's candidate commit with a clean tree. Run `go test ./... -count=1`, `go vet ./...` and `go build ./...` with cgo disabled, and build the example and the driver (`evidence/example-ports/windows/workspace`).
2. Into a new directory such as `windows/stage-7.4-canvas/`, run the driver's `workspace`, `editing`, `slider`, `canvas` and `close` cases with the example. `canvas` has never run, and `look` now reads the squares' exact fill colors over the whole client area instead of the debug outlines in the band below Zoom, so expect to correct the driver. Its narrow window is a 480 by 560 client, which must cut the 630-unit drawing and leave at least 140 to scroll.
3. No other example needs a rerun: the shared rendering changes leave every opaque pixel as it was, and the line fix touches only lines that reach outside their clip.
4. Walk the README's [hands-on steps](../../examples/dfx2_example_workspace/README.md#hands-on) 14 to 16, and 9 for the drag, with a physical mouse and wheel; say whether a touchpad or a display scale other than 100% was tried.
5. Return the results here with the revision, hashes and host details, and say what was not covered.

### Windows results, 7.4

Run on the Windows host on 2026-12-28 at **`14a8c20d6b7ad08dbd90ab19175e35cfd8d771af`** (the candidate), clean tree, `CGO_ENABLED=0` throughout, no production code and no driver source changed. Host: Windows 10 Pro 10.0.19045, Go 1.27.4, Remote Desktop session `rdp-tcp#18` `Active`, one display at 3440×1440 and 96 DPI, `en-US` the only layout, the system double-click at 500 ms and three wheel lines. Input is **synthetic `SendInput` in the interactive session** from the stage 7.1 driver [`windows/workspace/`](windows/workspace/) with the committed `canvas.go`, following the canvas run of [`linux/workspace_drive.py`](linux/workspace_drive.py) with the same check names; no physical mouse, wheel or keyboard. The squares are read from their exact fill colors over the whole client area, as on Linux. Evidence: [`windows/stage-7.4-canvas/`](windows/stage-7.4-canvas/), with SHA-256 in `binaries.sha256`.

**Executables.** From the clean tree, stamped `vcs.revision=14a8c20…` and `vcs.modified=false`: `dfx2_example_workspace` `78469428…` and its driver `f2603896…`.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 21 packages, `go vet ./...` and `gofmt -l` are clean, and `go build ./...` builds every package. `make` is not installed on this host; its targets are those commands.

| Run | Checks | Notes |
| --- | --- | --- |
| Workspace (`workspace.result.json`) | **62 of 62** | stage 7.1's checks, the zoom read from the squares' fills |
| Editing (`editing.result.json`) | **18 of 18** | stage 7.2's checks |
| Slider (`slider.result.json`) | **34 of 34** | stage 7.3's checks, each side now with all four squares solid, in order, level, square and 10 apart |
| Canvas (`canvas.result.json`) | **19 of 19** | new; it passed a scratch trial first and then this run, with no driver change |
| Close (`close.result.json`) | **1 of 1** | |

**The canvas run.** At 50%, 100%, 150% and 300% the squares measured 25, 50, 75 and 150 a side with the drawing 130, 230, 330 and 630 wide from the left edge, every square solid in its exact color, level and 10 apart ([300%](windows/stage-7.4-canvas/canvas-04-canvas-300.png), with `Viewing at 300.00%` below). The client resized to 480 by 560 at 300% cuts the drawing after blue, with a horizontal scrollbar under it and red still at the left edge ([shot](windows/stage-7.4-canvas/canvas-05-canvas-narrow.png)); two Shift notches over the drawing scrolled it 140 toward yellow with Preset, Zoom and Zoom's thumb unmoved and the side 150 ([shot](windows/stage-7.4-canvas/canvas-06-canvas-scrolled.png): red cut to 10 px at the edge, the caption gone to the left but its last glyph). Ctrl+1 and Ctrl+2 brought back the same green edge; Ctrl+R gave 100% at the origin with all four squares 230 wide; End and Enter in Preset gave 300% in the narrow window with red at the left edge and green at 160 again. Each shortcut was one switch, the settled window used 0.0 ms of CPU over 3 s after resizing back to 800 by 600, and Ctrl+Q exited 0 with nothing on stderr.

**Fractional sides on screen.** With the edges rounded independently, the workspace run's 125% drew squares 63, 62, 63 and 62 wide and 63 high, and 175% drew 88, 87, 88 and 87 by 88: the [known limit](#known-limits-74), within the driver's pixel. The slider run's four Right presses gave 1.1× with Preset blank and 55-unit squares, as on Linux.

**Driver notes.** No change. The handoff expected corrections for reading fills over the whole client area; none were needed, because the only pixels of the squares' exact colors are the squares, including beside an open Preset list, where the hidden squares are simply absent and the list check reads the side from yellow.

**Not covered here.** A physical mouse, wheel and keyboard, and a touchpad's continuous scrolling. Display scales other than 100%: the Remote Desktop session runs at 96 DPI and a change needs a sign-out, as before; the `ui` tests cover 1.25 and 2. Dragging the horizontal scrollbar natively, only the Shift wheel is scripted. Whether a Zoom drag's drawing follows smoothly, which the slider run samples at three points, and how the squares compare with dfx's Viewer, both for the eye. Other examples were not rerun, as the [handoff](#windows-handoff-74) says.

**Findings.** None against the implementation: every scripted native result matches the modeled behavior and the Linux runs, including the overflow, the sideways scroll under fixed controls, the kept place across a view switch, and the reset to the origin.

### Windows hands-on checklist, 7.4

With the clean build (`C:\Cygwin64\tmp\dfx2-workspace.exe`, SHA-256 `78469428…`) and a physical mouse and wheel, the [README's hands-on steps](../../examples/dfx2_example_workspace/README.md#hands-on) 14 to 16, with 9 for the drag. The scripted run above establishes the sizes, the gaps, the overflow, the scroll offset, the kept place and the resets; what it cannot is below.

1. **Step 14, the squares and the caption.** The driver checks sides, gaps and colors. Visual review of the four Windows screenshots confirmed the captions at 50%, 100%, 150% and 300% zoom. Compare them with dfx's Viewer by eye and drag Zoom through its whole range to judge whether the drawing follows smoothly with the squares square and the gaps even.
2. **Step 15, the narrow window.** Scripted: the overflow at 300%, the Shift wheel, the controls staying put, and the place kept across a view switch. For you: drag the horizontal scrollbar itself, and try a touchpad's sideways scroll if you have one, saying whether you did.
3. **Step 16, Ctrl+R.** Fully scripted: 100% at the start, Editor and Settings keeping their values. Confirm by hand only if you like.
4. **Step 9, the drag.** Scripted at 7.3. For you: the number staying legible as the thumb crosses it, and the feel of the drag with the drawing following.

Report what differed, if anything, and whether a touchpad or a display scale other than 100% was tried; no logs are needed.

## Stage 7.5: menus

Stage 7.5 adds [`Window.SetMenuBar`](../../docs/current/ui.md#menus) with `MenuBar`, `Menu` and `MenuItem`. The [workspace example](../../examples/dfx2_example_workspace/README.md#menus) uses the framework-drawn bar for File, Workspace and Help. The [work order](../../docs/future/example-ports-menus-work-order.md) was implemented on `564e8c0`. The corrected candidate `ff8aea5` ran on [Linux](#native-linux-runs-75) and [Windows](#windows-results-75), with the Windows return in `42e4b2d`. **Michael accepted stage 7.5 on 2026-12-29** after [both hands-on passes](#hands-on-75), with the [known limits](#known-limits-75) and [review disposition](#review-status-75). The [XWayland combo hover defect](../../docs/future/roadmap/clear-an-open-lists-hover-when-the-pointer-leaves-under-xwayland.md) also reproduced on the pre-menu build and remains deferred.

Host: as for the earlier stages, Linux 7.0.0-48-generic amd64 and the nested headless GNOME Shell, now with Mutter 50.1-0ubuntu2.6 and Xwayland 24.1.10-1ubuntu0.1, both upgraded on 2026-12-21, after stage 7.4's Linux runs. The runs used the uncommitted working tree on `564e8c0`. Builds, tests and vet use `CGO_ENABLED=0`. Only the race check enables cgo.

### Where the menu code is

- **`ui/menu.go`:** the public types, the menu's state, pointer and key handling, action lookup by ID, layout and drawing.
- **`ui/ui.go`, `ui/action.go`:** `SetMenuBar`, and lookup in a registry by ID.
- **`ui/content.go`, `ui/input.go`:** the view's rectangle below the bar, and the active menu taking input first.
- **`ui/combo.go`, `ui/scroll.go`:** a menu list shares the combo list's scroll area.
- **`ui/textfield.go`:** a field gets no composition target while a menu is active, and no text from the hold that chose a command.
- **`internal/platform`, both backends:** `Input.Refreshed`, described next.

### Choices within the order, 7.5

- **Backends mark motion they found by looking.** When rows scroll or appear, a backend looks the pointer up and reports it if it is over another row. Without a mark, the core could not tell that from the user moving, and scrolling by keys a part of a row could hand the highlight to a still pointer. The new internal `Input.Refreshed` is that mark. The menu ignores such a report only while a key placed the highlight.
- **A row that a submenu opened under a held press is not chosen until the drag has entered another row.** The rule goes by row rather than by distance, so a slightly moving hand does not choose.
- **Every event that changes the menu ends that frame's input,** so the next event meets the lists on screen.
- **Replacing a heading's own rows closes the menus.** Replacing a submenu's rows closes that submenu and returns to its row.
- **Up and Down in a parent list close its open submenu.** Left and Right wrap around the bar. Space on a heading does nothing, following the approved table. Enter with nothing highlighted does nothing.
- **Headings respond to hover only while the bar is active.** With no list open yet, hovering moves the highlight and opens nothing.
- **Conflicting items panic when their list opens,** including `Enabled` beside `Action`, which would otherwise be ignored without a word.
- **Separators are 9 units high,** and the bar 24.
- **Wheel scrolling keeps the highlight on its row** until the pointer enters another.

### Automated checks, 7.5

**Gates:** `make test`, gofmt and `go test -race -count=1 ./ui` pass. **Windows, cross-built only:** `go vet ./...` and builds of every example, the fields window and the drivers for `windows/amd64` pass, and the modeled Win32 tests pass on Linux. That is not native validation.

- **`ui/menu_test.go`:** the bar's room and overlay at 100% and 125%; `SetMenuBar` over the real core and the fake backend, with the shortcut opt-in, a handler that closes the window and a closed window; every kind of conflicting item; a long list, a left-opening submenu and a clipped heading at 100% and 150%; a submenu that opens under the drag, and a scrolled-away row that Enter first reveals; action IDs in two views, through a disabled local match, with no match and with a nearer binding of the same keys; one run after an earlier edit; replaced rows during a press, and just before one, with and without motion ahead of it, on a submenu that covers its parent; heading drags, ordinary rows and a sibling submenu, outside presses, cancellation, focus loss and overflow; the keyboard table; F10 with no registry, and bound without a bar; a still pointer after scrolling by keys; held Enter and Space over an editor with both hosts' Space text order; a combo and a menu taking turns; and the hover zones.
- **Backends, modeled:** the existing hover tests on both backends now also check that `Refreshed` marks looked-up motion and nothing else.

### Native Linux runs, 7.5

[`linux/workspace_drive.py`](linux/workspace_drive.py) now includes the menu bar in its crop, checks that it is there, and counts every position from its top. The earlier five runs keep their checks. A new `menus` run follows the work order's list, and finds menu lists by their borders away from the fields' left edge, so a combo's list is never taken for one. [Binary hashes](linux/stage-7.5/binaries.sha256).

| Run | Wayland | XWayland |
| --- | --- | --- |
| [Workspace](linux/workspace_drive.py), all six runs | [171/171](linux/stage-7.5/workspace-wayland/summary.json) | [170/171](linux/stage-7.5/workspace-x11/summary.json), one failure that `564e8c0` shares |
| Its new `menus` run alone | 46/46 | 46/46 |
| Actions regression | [29/29](linux/stage-7.5/regressions/actions-wayland.json) | [29/29](linux/stage-7.5/regressions/actions-x11.json) |
| Dash regression | [77/77](linux/stage-7.5/regressions/dash-wayland.json) | [77/77](linux/stage-7.5/regressions/dash-x11.json) |
| File tree regression | [63/63](linux/stage-7.5/regressions/filetree-wayland.json) | [63/63](linux/stage-7.5/regressions/filetree-x11.json) |
| Two fields regression | [19/19](linux/stage-7.5/regressions/fields-wayland.json) | [19/19](linux/stage-7.5/regressions/fields-x11.json) |
| Fader gallery regression | [25/25](linux/stage-7.5/regressions/gallery-wayland.json) | [25/25](linux/stage-7.5/regressions/gallery-x11.json) |
| Mixer controls regression | [17/17](linux/stage-7.5/regressions/mixer-controls-wayland.json) | [17/17](linux/stage-7.5/regressions/mixer-controls-x11.json) |

![Zoom beside its row, with 150% checked](linux/stage-7.5/workspace-wayland/workspace-menu-zoom-150.png)

- **The XWayland failure is older than this stage.** "Leaving the window clears it" moves the pointer out of the window with Preset's list open, and the gray row under it stays lit. It has failed in every XWayland run of this stage, with the same reading. A [clean build of `564e8c0`](linux/stage-7.5/regressions/workspace-x11-564e8c0.json) with that revision's own driver failed the same check with the same reading, 52/53 in its `workspace` run. Stage 7.4 passed it on this host on 2026-12-19, before the Mutter and Xwayland upgrades. The upgrades are the suspected cause, which nothing has confirmed. Michael asked not to investigate it in this stage, and it is filed as a [roadmap defect](../../docs/future/roadmap/clear-an-open-lists-hover-when-the-pointer-leaves-under-xwayland.md). The menus do not depend on it, because a menu's highlight stays when the pointer leaves.
- **An earlier Wayland run failed one timing check.** "Motion within a row draws nothing, and costs nothing with the list closed" compares processor ticks of 10 ms. It read 8 within a row, 4 with the list closed and 24 across rows, and wants the first two under a third of the last. The recorded run read 9, 9 and 58. Counts this small vary between runs, which probably explains it. The same first run also stopped on an indexing error in the new driver code, since fixed. It was not kept.
- **The workspace runs above are of the build with the [review fix](#review-status-75).** The runs before it, and with its first version, gave the same counts, with the same XWayland failure. The regressions ran on the earlier build and were left standing by Michael's choice: the fix is reached only while a menu is active, and none of those examples has one.
- **Not rerun:** the counter, composition and meter examples and the mixer's wheel run. None of them has a bar, and the wheel and fader paths did not change. The gallery run covers the wheel natively.

### Known limits, 7.5

- **Submenu travel has no delay and no allowance for moving diagonally past a sibling submenu.** The example has only one submenu, so the hands-on pass judged travel across ordinary rows only.
- **The menu's rows are not noticed when edited in place,** as the [documentation](../../docs/current/ui.md#menus) says. Applications assign a fresh slice.
- **On Win32 a menu bar turns on the Alt claims** that come with shortcut delivery, even without a registry.
- **XWayland's lit row after the pointer leaves,** above, applies to combos.
- **Scripted coverage.** The runs were at 100% display scale with synthetic input. Closing a menu by switching windows is tested in the model, and scripted for Windows only. A composition under way when a heading is clicked is a hands-on check. The [stage 7.2 limits](#known-limits-72) on input methods, layouts and physical devices stand.

### Review status, 7.5

Terminus `69c49ea4cde0` (project rubric, 11 qualities, all 165 starting-point files covered) was **not clean**: one blocking finding, reproduced in a probe test. **Michael took the fix on 2026-12-29 and asked for no further Terminus round.** The portable checks and both Linux workspace runs were repeated on the corrected build.

- **`menu-replacement-retargets-click` (blocking, confirmed, fixed).** In a window narrow enough for a submenu to cover its parent, the application replaces the submenu's rows and a press on the submenu still on screen is handled before the next frame. `checkMenu` closed the submenu and kept the parent, so the press landed on the parent row underneath, and its release ran that command. In the probe a click on the submenu's fourth row ran `Quit` from the parent. The existing test replaced the rows after the press. **Fixed** in `content.advance` and `content.apply`: once a frame's input has dropped a list, the rest of that frame's motion and presses are consumed without arming a choice, and the parent stays open. The first version looked only at the event that dropped the list. In review, Michael's planning session reproduced the bug again with motion just before the press: the motion dropped the submenu and the press then met the parent. The number of open lists is now taken once, before the frame's input. `TestAPressOnAReplacedSubmenuStopsThere` covers both orders. Both fail without the guard, and both check that a second, deliberate click runs `Quit`. A press is consumed wherever it lands, so one outside the menus in that same instant leaves the parent open too.

### Hands-on, 7.5

**Linux, 2026-12-29.** Michael tried the corrected candidate and reported that it looked reasonable and seemed like a normal menu in normal operation. Asked about two checks in particular, he said both were fine: moving diagonally from Zoom across Reset into a lower preset, and switching windows with a menu open. He did not list the other steps. An input method's unfinished composition when a heading is clicked, and a touchpad over a menu list, were not easy for him to test and stay uncovered.

**Windows, 2026-12-29.** Michael reported that the parts he was able to test worked fine, after the [Windows results](#windows-results-75) and the [Windows checklist](#windows-hands-on-checklist-75) below. He did not list which steps he completed or left out, and did not say whether an input method, a touchpad or a display scale other than 100% was tried; those stay uncovered for this stage, as on Linux.

### Windows handoff, 7.5

1. Start from Michael's candidate commit with a clean tree. Run `go test ./... -count=1`, `go vet ./...` and `go build ./...` with cgo disabled, and build the example and the driver (`evidence/example-ports/windows/workspace`).
2. Into a new directory such as `windows/stage-7.5-menus/`, run the driver once for each of the `workspace`, `editing`, `slider`, `canvas`, `menus` and `close` cases, with `-exe` naming the example, `-out` the directory and `-case` the case.
3. `menus` has never run, so expect to correct the driver. Its code that reads headings, lists and rows from pixels was tried on the Linux screenshots, and its input was not. It follows the Linux run and adds one Windows case: activating another window closes an open menu and runs nothing. Its short window is a 480 by 210 client, which must be lower than Zoom's 244-unit list.
4. The bar turns on the backend's F10 and Alt claims, and Windows gives Space's text after its key, so watch the held Space and F10 checks. The cursor and hover code changed too: rerun the actions driver, whose Alt and F10 cases have no bar, and the dash driver, whose cursors share that code.
5. Walk the README's steps 17 to 22 with a physical mouse and keyboard. Say whether an input method, a touchpad or a display scale other than 100% was tried.
6. Return the results here with the revision, hashes and host details, and say what was not covered.

### Windows results, 7.5

Run on the Windows host on 2026-12-29 at **`ff8aea5705e40bc823c7516f0a9704960906787b`** (the candidate), clean tree, `CGO_ENABLED=0` throughout, no production code and no driver source changed. Host: Windows 10 Pro 10.0.19045, Go 1.27.4, Remote Desktop session `rdp-tcp#19` `Active`, one display at 3440×1440 and 96 DPI, `en-US` the only layout, the system double-click at 500 ms and three wheel lines. Input is **synthetic `SendInput` in the interactive session** from the stage 7.1 driver [`windows/workspace/`](windows/workspace/) with the committed `menus.go`, following the menus run of [`linux/workspace_drive.py`](linux/workspace_drive.py) with the same check names and one Windows addition; no physical mouse, wheel or keyboard. Held keys are re-sent every 33 ms. Menu lists are read from their borders away from the fields' left edge, rows from their checkmarks, highlight and arrows, and headings from the bar's ink. Evidence: [`windows/stage-7.5-menus/`](windows/stage-7.5-menus/), with SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** From the clean tree, every one stamped `vcs.revision=ff8aea5…` and `vcs.modified=false`: `dfx2_example_workspace` `f8847ce3…` and its driver `dca1c0dd…`; the regression examples `dfx2_example_actions` `272b709f…` and `dfx2_example_dash` `7208a804…`, with their unchanged drivers `532e9f9a…` and `7d27e585…`.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 21 packages, `go vet ./...` and `gofmt -l` are clean, and `go build ./...` builds every package. `make` is not installed on this host; its targets are those commands.

| Run | Checks | Notes |
| --- | --- | --- |
| Workspace (`workspace.result.json`) | **62 of 62** | stage 7.1's checks, every position now 24 lower under the bar |
| Editing (`editing.result.json`) | **18 of 18** | stage 7.2's checks |
| Slider (`slider.result.json`) | **34 of 34** | stage 7.3's checks |
| Canvas (`canvas.result.json`) | **19 of 19** | stage 7.4's checks |
| Menus (`menus.result.json`) | **50 of 50** | new; Linux's 46 and the other-window case; it passed a scratch trial first and then this run, with no driver change |
| Close (`close.result.json`) | **1 of 1** | |
| Actions regression ([`actions-regression/`](windows/stage-7.5-menus/actions-regression/)) | **37 of 37, 7 of 7, 2 of 2** | `main`, `region-only` and `f4`; Alt and F10 with no bar, the cursors and hover |
| Dash regression ([`dash-regression/`](windows/stage-7.5-menus/dash-regression/)) | **85 of 85, 2 of 2** | `main` and `close`; the cursors |

**The menus run.** The bar's three headings read at 26, 96 and 170. Editor's Workspace menu checked Editor and Show statistics; its Viewer row switched once, and the menu then checked Viewer with Zoom's arrow; Ctrl+1, Ctrl+2 and the selector gave the same checkmarks, selector pixels and own rows as the menu, with each view's own row distinct; Dark mode's row cleared the checkbox and its checkmark. Zoom's 150% gave 1.5×, 150% and 75-unit squares, and the submenu opened beside its row with 150% checked alone ([shot](windows/stage-7.5-menus/menus-06-menu-zoom-150.png)); a press on the open heading closed both; one Right on the slider gave 1.525× with Preset blank and nothing checked. In a 480 by 560 client at 300% the drawing scrolled, and the menu's Reset restored 1× at the origin without a switch. Under Editor's text, Reset kept `kept` with the field focused; Down four times from Workspace reached Show statistics past the separator; **a Space held 1.2 s turned the statistics off once and typed nothing**, the next Space typed, and **a held Enter turned them on once and broke no line**. A press on Workspace held and dragged lit the row under it and released on Settings with one switch; a press on Dark mode with the menu open only closed it. With Preset's list open, F10 left it open; a fresh F10 lit File alone with no list; Right and Enter opened Workspace at Editor; Up twice wrapped past Reset to Zoom and Right opened it at 50% ([shot](windows/stage-7.5-menus/menus-13-menu-keys.png)); Ctrl+1 waited through Escape, Escape, Escape and switched once after. In a 480 by 210 client Zoom's list took the whole height under the bar, from 24 to 210; a drag of its scrollbar out of the window chose nothing ([shot](windows/stage-7.5-menus/menus-15-menu-short-end.png), scrolled to 300%), and a click on its last row gave 3× back in the full window. With Workspace open and the pointer on Editor, a second instance's window activating closed the menu with no switch and no command, and the other window exited 0. About printed `current workspace: 'viewer' (Viewer)`; an open menu under a still pointer used 0.0 ms of CPU over 3 s, as did the settled window; File, Exit exited 0 with nothing on stderr.

**Driver notes.** No change. The handoff's expected corrections were not needed: the borders, checkmark, highlight and arrow reads from the Linux screenshots held on the native output, and the Windows Space order (text after the key) is absorbed by the example, as the held-Space checks show.

**Not covered here.** A physical mouse, wheel and keyboard, a touchpad over a menu list, and an input method's unfinished composition when a heading is clicked. Display scales other than 100%: the Remote Desktop session runs at 96 DPI and a change needs a sign-out, as before; the `ui` tests cover 1.25 and 1.5. Diagonal travel from Zoom across Reset into a lower preset, which the scripted pointer never does; it moves straight. Sweeping across the headings with a list open, and a Username draft surviving a menu command (README step 22), which neither host's run scripts. The file tree, fields, gallery and mixer regressions were not rerun natively, as the handoff asked for actions and dash only.

**Findings.** None against the implementation: every scripted native result matches the modeled behavior and the Linux runs, including F10 with and without a combo's list open, the Alt claims leaving the actions example as it was, one command for a held Space or Enter with no text, keyboard navigation with a still pointer, the submenu's placement and scrolling in the short window, and the menu closing without a command when another window activates.

### Windows hands-on checklist, 7.5

With the clean build (`C:\Cygwin64\tmp\dfx2-workspace.exe`, SHA-256 `f8847ce3…`) and a physical mouse, wheel and keyboard, the [README's hands-on steps](../../examples/dfx2_example_workspace/README.md#hands-on) 17 to 22. The scripted run above establishes the routing, the checkmarks, the keyboard table, the held keys and the short window; what it cannot is below.

1. **Step 17, pointer travel.** Scripted: choosing by click and by a drag from the heading. For you: sweep across the headings with a list open, and travel diagonally from Zoom across Reset into one of the lower presets. Say whether the submenu is easy to reach and keep open.
2. **Step 18, the short, narrow window.** Scripted: Zoom's list taking the whole height, its scrollbar, and the last row chosen. For you: the wheel and the keyboard in that list, whether the lists read well where they land, the checkmarks, and nothing checked with the slider between presets.
3. **Step 19, the three routes.** Fully scripted. Confirm by hand only if you like.
4. **Step 20, F10 and another window.** Scripted, including the other window. Confirm by hand only if you like.
5. **Step 21, a held Space over the editor.** Scripted at 1.2 s with keys re-sent every 33 ms. For you: hold the physical key through its repeat, release and type; the statistics change once, no spaces appear and typing works.
6. **Step 22, the Username draft.** Not scripted on either host; the `ui` tests cover a field keeping its text under a menu command. For you: type a name without Enter, choose Dark mode by the menu with Enter, and confirm Dark mode changes, the draft stays and "Signed in as" keeps the old name. With an input method, repeat with an unfinished composition.

Report what differed, if anything, and whether an input method, a touchpad or a display scale other than 100% was tried; no logs are needed.
