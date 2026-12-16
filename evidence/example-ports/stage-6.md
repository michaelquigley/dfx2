# Example ports stage 6: scrolling and the file tree

Stage 6 adds [scroll areas](../../docs/current/ui.md#scroll-areas), the [tree](../../docs/current/ui.md#tree), sideways wheel movement, native double-clicks and Enter for widgets, and `examples/dfx2_example_filetree`. It also restores sideways scrolling to the fader gallery. The [work order](../../docs/future/example-ports-filetree-work-order.md) sets the scope. The [review findings](#review-status) are settled. Candidate `a376377` completed automated and [hands-on checks](#hands-on) on Linux and Windows. The [Windows results](#windows-results) landed in `ff5a20c`. Stage acceptance is pending.

Host: Linux 7.0.0-48-generic amd64, Go 1.27.4, GTK 3.24.52, Cairo 1.18.4, GNOME Shell 50.1 (nested, headless). The Linux runs used the tree later committed as `a376377`. Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

## Where things are

- **`ui/scroll.go`:** `Scroll`, `Frame.Scroll`, `Frame.ScrollXY`, the bars, wheel routing with its hold, and revealing.
- **`ui/tree.go`:** `TreeNode`, `Tree` and `Frame.Tree`.
- **`ui/input.go`, `content.go`, `layout.go`, `region.go`:** the changes those need in input, emission and focus.
- **`internal/platform`:** `Input.ScrollX`, `DoubleClick`, and Enter as a widget key, in GTK and Win32. The core's input queue did not change.

## Choices within the order

- **Up, Down, Home and End at either end of the tree still bring the selected row back** if it is scrolled away. The selection stays and nothing is called. The order's "At either end nothing happens" would otherwise leave Home doing nothing visible when the first row is selected and out of view.
- **A double-click outside a tree is ignored without waiting** for a pending edit, so rapid clicks on other controls keep their timing.
- **An Opened entry prints nothing.** The order prints each selection, but its `show` sets `Selected` itself, and that is not a selection callback.

## Automated checks

**Gates:** `go test ./... -count=1`, `go vet ./...`, Windows vet, gofmt and Windows cross-builds of all the examples pass. `go test -race` over `./ui`, `./internal/platform` and both backends passes once.

- **Phase 1:** `ui/scroll_test.go`, with `wheel_test.go`'s Shift case changed as ordered. They cover the order's list: layout, position, bars, the wheel table, the hold and the keyboard. Disabling the hold in a throwaway copy made its two tests and the native pause checks fail.
- **Phase 2:** `ui/tree_test.go` covers the order's list. Eleven rules were then broken one at a time in a throwaway copy. Two changes passed unnoticed: keys waiting for an unseen edit, and `Reveal` winning over a key. Each now has a test that fails without it.
- **Backends, modeled:** wheel directions and fractions; a double-click's order in GTK; Win32's double-click messages for all three buttons, capture included; both Enter keys with and without actions.
- **The example:** `readTree` over a folder with every case in the order, and the Opened list.

## Native Linux runs

All of these ran on the candidate with the [review fixes](#review-status).

Both drivers run inside the nested GNOME Shell from `synthetic-mixer/linux/controls_drive.py --exec`, at scale 1, once on Wayland and once on XWayland. Input comes from the shell's virtual devices. Neither example has hooks: the drivers read stdout and the compositor's pixels.

| Run | Binary | Wayland | XWayland |
| --- | --- | --- | --- |
| [File tree](linux/filetree_drive.py) | `cd84eb4609411cf6…` | [63/63](linux/stage-6/filetree-wayland/filetree-wayland.json) | [63/63](linux/stage-6/filetree-x11/filetree-x11.json) |
| [Fader gallery](linux/wheel_drive.py) (`--gallery`) | `ed082c98d7bac415…` | [25/25](linux/stage-6/gallery-wayland/gallery-wayland.json) | [25/25](linux/stage-6/gallery-x11/gallery-x11.json) |

- **File tree:** every press in the table, both Enter keys, held keys, paging, rows scrolled away down and to the side, Opened entries for files in closed folders, Reload after adding, renaming and removing files, a missing directory, and exit 0.
- **Gallery:** each bar appearing and going, thumb drags off the bar and back, paging, sideways movement from Shift, discrete steps and continuous scrolling, pausing with a fader under the pointer, and keys for a fader scrolled away.
- **Idle:** a settled window used at most one processor tick over three seconds in all four runs.
- **Scale 2:** [captures](linux/stage-6/scale-2/) of both examples on XWayland, judged by eye.

**Regressions,** on the same candidate, with their [summaries](linux/stage-6/regressions/):

| Driver | Wayland | XWayland |
| --- | --- | --- |
| Mixer controls (`--no-text`) | 17/17 | 17/17 |
| Dash | 77/77 | 77/77 |
| Actions | 29/29 | 29/29 |
| Mixer wheel | 8/8 | 5/8 |

The three XWayland wheel failures are stage 2's accepted limit: GDK reports the first scroll after pointer motion as zero. The gallery and file tree drivers send one extra notch there.

## Frame times

Observations only, on an Intel i9-9900K: a portable benchmark over the CPU renderer, without presentation, in a 400 × 600 view at scale 1. Medians of 200 frames, with the range over three runs.

| Rows shown | First frame after expanding | Settled | Scrolling | Stepping with Down |
| --- | --- | --- | --- | --- |
| 100 | 1.8–3.0 ms | 0.5–0.8 ms | 0.5–0.8 ms | 0.5–0.9 ms |
| 500 | 7.0–7.9 ms | 0.6–0.9 ms | 0.6–1.0 ms | 0.9–1.1 ms |
| 1,500 | 15.8–18.1 ms | 0.7–1.0 ms | 1.1–1.2 ms | 1.3–1.5 ms |

## Known limits

- No key scrolls an area that has no controls.
- The system's lines-per-notch setting is ignored.
- Scroll bodies are measured in full, and the expanded tree is walked every frame.
- An area cut off by a smaller container may keep a revealed control hidden.
- A click queued behind a handler that moves rows selects by the new layout.
- The native runs used synthetic input. Physical touchpads and other scales have no native run.

## Review status

Terminus `1a8b6bca2710` (project rubric, 11 qualities, all 97 starting-point files covered) was **not clean**: three blocking findings and one advisory. Each blocking finding reproduced in a throwaway test. On 2026-12-15 Michael took all three, with no further Terminus round. The fixes are in the candidate above, and each regression fails without its fix.

- **`tree-edits-batch-without-callbacks` (blocking, fixed).** Without callbacks, two queued presses could change the selection or a folder twice before the view ran. Every change the user makes to a tree now ends the input batch, as a callback already did. Input that changes nothing still costs no frame.
- **`tree-key-uses-unshown-selection` (blocking, fixed).** If the application changed the selection while a key was queued, the key acted on the new one. Keys now act on the rows and selection last drawn, then look the node up in the current data, and do nothing if it has gone. Enter leaves the application's newer selection alone.
- **`clipped-area-keeps-wheel-hold` (blocking, fixed differently).** A nested area scrolled out of sight could still be scrolled sideways. It no longer moves. The review suggested ending the hold there instead, but that let the next notch edit a fader under the resting pointer, so the hold stays.
- **`built-stage-still-listed-as-future` (advisory).** The stale status sentence is corrected. The design and work order stay under `docs/future` until acceptance, as at stage 5.

## Hands-on

Michael completed the [fader gallery and file tree checklists](../../docs/future/example-ports-filetree-work-order.md#hands-on-checklist) on Linux and reported that both felt reasonable. He walked the Windows checklist below on 2026-12-16 and reported that all seemed reasonable: an operator report, with no further measurement.

## Windows handoff

Everything Win32 was modeled and cross-built only until the [Windows results](#windows-results) below. On the Windows host:

1. Run `go test ./... -count=1` and `go vet ./...` with cgo disabled.
2. Extend the `SendInput` drivers for the operations above.
3. Check the direction of `WM_MOUSEHWHEEL`, that two quick clicks on a button count twice now that `CS_DBLCLKS` is set, and that a double press on a fader's thumb which becomes a drag keeps its capture outside the window.
4. Rerun the mixer controls (`--no-text`), dash and `altwheel` drivers.
5. Walk the hands-on checklists.

### Windows results

Run on the Windows host at **`a376377ae2820b4be54677c16a33aee7a689b0dc`** (the committed candidate), clean tree before the runs, `CGO_ENABLED=0` throughout, no production code changed. Host: Windows 10 Pro 10.0.19045.6466, Go 1.27.4, Remote Desktop session `rdp-tcp#12` `Active`, one display at 3440×1440 and 96 DPI, `en-US` the only layout, the system double-click at 500 ms within 4 pixels, three lines a notch (ignored by design) and inactive-window scrolling on. Input is **synthetic `SendInput` in the interactive session** from a new driver, [`windows/filetree/`](windows/filetree/), adapted from the stage 5 dash driver and following [`linux/filetree_drive.py`](linux/filetree_drive.py) and [`linux/wheel_drive.py`](linux/wheel_drive.py) operation for operation, with the same check names; no physical mouse, wheel or keyboard. Held keys are re-sent every 33 ms, since injected input gets no hardware repeat. Screen copies come through a DIB section; positions are read from the examples' colors in client pixels and operations from their stdout. Michael's hands-on pass, below, is reported reasonable. Evidence: [`windows/stage-6-filetree/`](windows/stage-6-filetree/), with the binaries' SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** From the clean tree, all stamped `vcs.modified=false`: `dfx2_example_filetree` `b34cba4c…`, `dfx2_example_faders` `3ac1a3ec…`, `dfx2_example_counter` `f8bfef12…`, and the regression binaries. The driver itself (`5d75685d…`) was built once its own source existed untracked, so it alone reads modified.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 20 packages, `go vet ./...` and `gofmt -l` are clean, before the driver work.

**The file tree, scripted** (`filetree.result.json`, **63 of 63**, one operation untested). The folder is generated beside the results and removed afterwards; it is the Linux fixture with two differences of this host, below. IDs print with backslashes here. Every check of the Linux audition passed with the same operations: the filtered rows in order; every cell of the press table, including a double-click on an arrow toggling twice, a double-click opening an empty and a full folder, Shift and Control changing nothing and the right button doing nothing; Home, Up, Down, Right and Left walking in and out; both Enter keys, a held Enter acting once, and modified keys and Space left to shortcuts; Page Down by 21 rows in a 528-pixel view; End shown in full; the wheel scrolling the selection away and a held Enter only bringing it back; Shift+wheel moving the labels away with the highlight left; a nested file opened by keys; three Opened entries, one revealing its file in gray and two quick presses ending on the second; Shift+Tab and Tab turning the row blue and gray; Reload after adding two files, renaming one and removing one, with the selected row moving down by the row added above it, the selection surviving and the renamed file last; a settled window at 0.0 ms of CPU over 3 s; and `WM_CLOSE` exiting 0. A missing directory exits 1 with Windows' own "cannot find" error and no stdout.

- **Unreadable folder.** This host has no mode bits, so the driver denies this user the right to list `d-closed` with `icacls` and resets it afterwards. The example marked the folder, printed exactly two `Access is denied` lines on stderr, one for each read, and nothing else.
- **Links.** Symbolic links need a privilege this session does not hold (Developer Mode is off), so the broken `.go` link is **untested** here and the row list has nine entries. The two folder links are NTFS junctions instead (`mklink /J`), which Go reports as irregular files: `readTree` left both out, as it leaves folder links out on Linux, and the junction loop was not followed (`a-deep` showed its one child).

**The fader gallery, scripted** (`gallery.result.json`, **27 of 27**). The Windows driver covers the Linux audition's 25 checks, using `WM_MOUSEHWHEEL` for the discrete sideways steps. Two additional checks cover a lone Alt tap and dragging outside the window after a double press.

| Check | Result |
| --- | --- |
| Start, 620 × 400 | no bar, four tracks |
| 420 × 440 | only the sideways bar; its thumb follows a 30-pixel drag and is blue, keeps following 10 pixels off the bar, and the return to the press point restores the start exactly; a press at either end of the lane pages to the end and back |
| Shift+wheel down and up over a fader | the bank moves 70 right and back; no readout changes |
| **`WM_MOUSEHWHEEL`**, one notch each way | **a positive notch moves the bank 70 to the right**, a negative one back: Windows' "rotated to the right" is the framework's positive `ScrollX`, with no sign change |
| A third of a notch sideways, each way | 23 pixels and back |
| Shift+wheel bringing the second fader under the resting pointer, 2 s pause, three plain notches | the hold keeps the wheel: no readout changes; after a 10-unit move the next notch edits that fader |
| Tab four times, Shift+wheel back, Up, Up | the fourth fader scrolls into view; the first Up only brings it back, unchanged; the second moves it |
| 620 × 260 | only the vertical bar; thumb drag 200 off the bar by 30 and back, paging, as above |
| A notch on a strip's name, 3 s pause, more notches | the bank scrolls to its end with the fader passing under the pointer unchanged; after a 10-unit move the first fader takes the wheel |
| A lone Alt tap, then a notch | the bank scrolls: the stage 2 Alt fix holds in a window without actions |
| 420 × 260, then 620 × 400 | both bars with an empty corner; none again |
| **Press, release and press on the first fader's handle, then a drag to 120 pixels below the window** | the second press arrived as the system's double-click message; the handle followed to the bottom of its travel with the accent border of a held press while the pointer was outside, and the release there let it go, in place: capture survived the double-click message |
| Settled | 0.0 ms of CPU over 3 s; `WM_CLOSE` exits 0 |

**Two quick clicks on a button** (`clicks.result.json`, **5 of 5**, `dfx2_example_counter`). The label after four clicks spaced past the double-click time gives four references; on a fresh window a double-click produced exactly the two-click label and another the four-click label, so the press supplied for `WM_LBUTTONDBLCLK` counts.

**Regressions,** on clean builds, Windows drivers unchanged:
- **Mixer controls** ([`mixer-controls/`](windows/stage-6-filetree/mixer-controls/), `-text=false`): 17 of 17 cases, 112 edits, commands conserved, exit 0.
- **Dash** ([`dash-regression/`](windows/stage-6-filetree/dash-regression/)): `main` 85 of 85, including the cursors, the other-window check and the idle gap; `close` 2 of 2.
- **`altwheel`** ([`altwheel/`](windows/stage-6-filetree/altwheel/)): on the mixer every plain notch edits, the two right after Alt release and the one after the first Tab among them, and the Alt notch edits a tenth, exit 0 by console quit; on the gallery the sequence runs and the example exits 0 with nothing printed, as without diagnostics.

**Driver notes, not product findings.** Two trial runs under the scratchpad, not kept as evidence, failed only on the driver: the off-bar thumb check moved relative to the thumb's position before the drag, the restore check counted a focused fader's ring as two more tracks, and the double-press check counted the held handle's accent border as fill. Each was corrected to read what the Linux driver reads.

**After the run.** The file tree driver now refuses an existing `files` directory under `-out` so it only removes a fixture it created. The recorded driver hash refers to the version used on Windows, before this change.

**Not covered here.** Physical mouse, keyboard and touchpad (continuous sideways movement is sent as 40-unit fractions, not a touchpad's stream), symbolic links, other DPIs and display scales (no scale-2 captures were taken here), another double-click time, other keyboard layouts, and the Alt chords, which these examples have none of. Modeled coverage stands as recorded above.

**Findings.** None against the implementation: every scripted native result matches the modeled behavior and the Linux audition, and the three Win32 changes behaved as modeled: the double-click message supplies its press and keeps capture, `WM_MOUSEHWHEEL` is positive to the right, and Enter works without a registry.

### Windows hands-on checklist (completed by Michael, 2026-12-16)

Michael worked through this list by hand on the Windows host the same day and reported that all seemed reasonable: an operator report, with no further measurement.

With the clean builds (`C:\Cygwin64\tmp\dfx2-faders.exe`, SHA-256 `3ac1a3ec…`; `C:\Cygwin64\tmp\dfx2-filetree.exe`, `b34cba4c…`) and a physical mouse and keyboard, the [work order's two lists](../../docs/future/example-ports-filetree-work-order.md#hands-on-checklist). On this host also:

1. **Gallery:** if you have a touchpad or a tilting wheel, scroll sideways with it instead of Shift+wheel in item 1, and say which way the bank went. Tap Alt alone, then scroll: it should still scroll.
2. **Gallery:** double-click a fader's handle and keep the second press, dragging out of the window: the handle should follow until you release, wherever that is.
3. **File tree,** run on the dfx2 repository: item 4 with each Enter key; in item 1 also double-click twice quickly on a button elsewhere (Reload counts: a second read starts only after the first finishes, so expect one `reloaded` line or two).
4. **File tree:** symbolic links were not exercised here. If you have Developer Mode on, a link to a `.go` file that points nowhere should still list as a file, and a link to a folder should not appear.

Report what differed, if anything; no logs are needed.
