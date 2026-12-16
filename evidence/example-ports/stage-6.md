# Example ports stage 6: scrolling and the file tree

Stage 6 adds [scroll areas](../../docs/current/ui.md#scroll-areas), the [tree](../../docs/current/ui.md#tree), sideways wheel movement, native double-clicks and Enter for widgets, and `examples/dfx2_example_filetree`. It also restores sideways scrolling to the fader gallery. The [work order](../../docs/future/example-ports-filetree-work-order.md) sets the scope. The [review findings](#review-status) are settled. Linux automated checks and Michael's [hands-on pass](#hands-on) are complete. [Windows validation](#windows-handoff) is pending.

Host: Linux 7.0.0-48-generic amd64, Go 1.27.4, GTK 3.24.52, Cairo 1.18.4, GNOME Shell 50.1 (nested, headless). The candidate is the uncommitted tree over `9b007a8`. Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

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

Michael completed the [fader gallery and file tree checklists](../../docs/future/example-ports-filetree-work-order.md#hands-on-checklist) on Linux and reported that both felt reasonable. The Windows hands-on pass is pending.

## Windows handoff

Everything Win32 is modeled and cross-built only. On the Windows host:

1. Run `go test ./... -count=1` and `go vet ./...` with cgo disabled.
2. Extend the `SendInput` drivers for the operations above.
3. Check the direction of `WM_MOUSEHWHEEL`, that two quick clicks on a button count twice now that `CS_DBLCLKS` is set, and that a double press on a fader's thumb which becomes a drag keeps its capture outside the window.
4. Rerun the mixer controls (`--no-text`), dash and `altwheel` drivers.
5. Walk the hands-on checklists.

### Windows results

None yet.
