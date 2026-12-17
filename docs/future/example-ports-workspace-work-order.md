# Example ports stage 7 — named view switching

**Stage 7.1 passed [Mercurius review](#review-evidence-and-handoff) on 2026-12-16 (`ready_to_build`, round 5).** This first increment of [stage 7 workspace](example-ports-extended.md#stage-7-workspace) covers the [twelve decisions](example-ports-extended.md#decision-1-workspace-ownership) and [proposed details](#draft-details-for-review). It is built; the [stage 7 record](../../evidence/example-ports/stage-7.md) holds the results and what is pending.

## Outcome and scope

A user can switch among Editor, Viewer and Settings by name or shortcut, change each view independently and come back to the values they left. After switching to Viewer, `Ctrl+R` immediately resets Viewer alone. The workspace selector and Viewer's zoom control use the same reusable combo.

Build in this order once authorized.

1. `Frame.Combo`, its private dropdown and Escape delivery.
2. `Workspace` and `Frame.Workspace`, including focus and local shortcuts.
3. `examples/dfx2_example_workspace` and the integrated audition.

Keep text entry, type-to-search, horizontal sliders, application drawing and menus for later increments. Leave out a public popup API, hover tracking beyond open combo rows, per-item customization, removing or enumerating views, and per-view focus history. Keep the existing Win32 input-order and XWayland first-notch limits separate.

Read [AGENTS.md](../../AGENTS.md), the latest journal, [current UI behavior](../current/ui.md) and [runtime](../current/runtime.md). Follow `../dfx` at `92848de`, especially `controls.go`, `workspace.go` and `examples/dfx_example_workspace/main.go`. For a workspace inside a dash and restoring a saved ID, see `../baab/studio/shell.go` and `shellExtension.go` at `b48e769`. Keep production builds cgo-free, native callbacks fixed process-wide and platform packages independent of `ui`.

## Public surface

In `ui`, with private state omitted.

```go
func (f *Frame) Combo(key, label string, current int, items []string) (int, bool)

type Workspace struct {
    ShowSelector  bool
    SelectorLabel string
    SelectorWidth float64
    OnSwitch      func(oldID, newID string)
}

func NewWorkspace() *Workspace
func (w *Workspace) Add(id, name string, draw func(*Frame))
func (w *Workspace) Switch(id string) bool
func (w *Workspace) Current() string
func (w *Workspace) GetName(id string) string
func (w *Workspace) SetName(id, name string) bool
func (w *Workspace) Actions(id string) *ActionRegistry
func (f *Frame) Workspace(key string, layout Layout, w *Workspace)
```

Keep declarations in setup. The application owns the manager, each view's values and the effects of its commands. Use it on the UI thread. A typical setup registers draw methods and actions once.

```go
ws := ui.NewWorkspace()
ws.Add("editor", "Editor", d.drawEditor)
ws.Add("viewer", "Viewer", d.drawViewer)
ws.Add("settings", "Settings", d.drawSettings)
ws.OnSwitch = d.onSwitch
ws.Actions("editor").MustRegister("reset", "Ctrl+R", d.resetEditor)
ws.Actions("viewer").MustRegister("reset", "Ctrl+R", d.resetViewer)
ws.Actions("settings").MustRegister("reset", "Ctrl+R", d.resetSettings)
d.workspace = ws
```

The window's view just calls `f.Workspace("main", ui.Layout{Flex: 1}, d.workspace)`. Register switching and quit on the window with `Window.SetActions`. Dfx's `ws.Actions()` delegates to whichever component is current at registration. Explicit view IDs keep a binding attached to its intended view.

## Combo

### Value and identity

```go
if i, changed := f.Combo("zoom", "Zoom", d.zoom, zoomLabels); changed {
    d.zoom = i
}
```

Use the usual scoped frame key. An empty label hides the caption. Item identity is the index, so duplicate labels work. Applications map their own IDs to indices. The workspace performs that translation internally.

- Preview the selected item. An out-of-range index, including `-1`, leaves the field blank. An empty list leaves it inactive.
- Start with the current item highlighted, or the first item if there is no selection. Keep this provisional index and dropdown scrolling in the window.
- Keep a snapshot of the open list's strings through delivery of any pending selection. Compare it with the items supplied to `Frame.Combo`, including on the call that would report the edit. A fresh slice with equal contents is fine. If the strings or their order differ, close the list, discard any pending choice and return `(current, false)`. Release the snapshot on delivery, cancellation or removal of the combo.
- After the snapshot check passes, compare the chosen index with `current` supplied to `Frame.Combo` on that call. Return `(newIndex, true)` once if they differ. Otherwise, or with no pending choice, return `(current, false)` unchanged, including invalid indices. This avoids showing a replacement device as selected after a disconnect.

### Interaction

A combo with choices is one Tab stop. A click focuses and opens it. Enter or Space opens a focused combo. A closed combo leaves the wheel to the enclosing [scroll area](../current/ui.md#scroll-areas). When a focused combo has scrolled out of sight, the first opening key brings it back and the next press opens it.

Consume the event that opens the dropdown and stop processing input for that frame, even though opening reports no edit. Leave the rest of the batch in the existing queue. Draw the open list and publish its hit areas before handling the next event.

Use the same frame boundary for every explicit commit. Queue the chosen index even when it matches the selection in the last layout. Consume the event and leave subsequent input queued until `Frame.Combo` has accepted or discarded the pending choice and the frame has published the resulting layout.

Only one dropdown can be open per window. While open it owns keyboard and wheel input. Application shortcuts and controls underneath stay inactive, including when the list reaches a scroll limit. Keep native window operations intact.

| While open | Result |
| --- | --- |
| Up / Down | Move the highlight within the list and keep it visible |
| Home / End | Highlight the first / last item and bring it into view |
| Wheel or scrollbar | Scroll the list without committing a choice |
| Enter, Space or click an item | Commit once, close and retain combo focus |
| Escape | Cancel and close |
| Tab / Shift+Tab | Cancel, close and traverse from the combo in the usual direction |
| Click outside the list | Cancel and consume the click, including over another control |
| Window loses focus | Cancel and close |

Require a fresh Enter or Space press to open the list or commit a choice. Ignore repeats from that hold across the frame boundary, including after the list closes. Keep rows out of Tab traversal. Consume the dismissal gesture so the release cannot activate an underlying button.

Use the existing `platform.KeyEscape` in the widget key maps in `internal/platform/gtk/backend_linux_amd64.go` and `internal/platform/win32/input_amd64.go`. Like Enter, Escape must reach a control without any action registry. When no dropdown handles Escape, preserve normal shortcut dispatch.

### Placement and drawing

Use the existing button's single-line height, control colors and focus ring. The field is 200 logical units wide by default. Put the arrow at its right edge and the optional caption after the field. Keep the closed control in normal layout and clipping.

Place the list from the laid-out field. Align it below the field unless it will not fit there and there is more room above. Give it at least the field width, growing to fit longer labels within the window. Constrain it to the client area. Use 22-unit rows, at most eight visible at once, and the existing vertical scrolling and scrollbar behavior when fewer rows fit than the list contains. Show the highlighted row on opening.

Draw the list last, above the region outline, within the same rendered window. It can cross the edges of the containing dash panel or scroll area without displacing siblings. Use the same final geometry for drawing and input, giving the popup first refusal over anything it covers. Keep this private to the combo.

**After the Linux hands-on, 2026-12-17.** Mark the committed item while it is visible. Keep the keyboard highlight for the row Enter or Space would choose. Give the row a click would choose a separate, subtle hover highlight. Hover alone changes neither selection nor keyboard position. Use the same row bounds as a press. Clear hover off the rows, including over the scrollbar and outside the window. When the list scrolls under a stationary pointer, update the highlight to match the new row beneath it.

On GTK and Win32, request a frame for unpressed pointer motion only when the hovered row changes, including entry and exit. Keep this private to the window with the open list. Preserve ordinary idle behavior, scrollbar drags and dash cursor handling.

Check the field's visible hit area after layout, before drawing the popup. Partial clipping keeps the list open. If the hit area is empty, cancel without an edit and release the dropdown's input ownership in that frame, even if the view still records the combo. Restoring space leaves it closed.

While the dropdown is open, return no dash resize zones in that window's `FrameResult.CursorZones`. A click on any gutter would only dismiss the list. On the frame that closes it, publish the current layout's live gutter zones again. Use the existing backend cursor handling.

## Workspace

### Registration and switching

- `NewWorkspace` shows the selector with caption `"Workspace"` and width 200 logical units. An empty workspace draws nothing and `Current()` returns `""`.
- `Add` appends in registration order. The first view becomes current without notification. Reusing an ID replaces its display name and draw function in place. Empty IDs and nil draw functions in `Add` panic.
- `Actions(id)` creates that view's registry on first use and returns it on subsequent calls. `GetName` reads the display name. `SetName` updates it and returns true for a registered ID. A rename leaves the ID, registry and control identity intact.
- `Switch(id)` returns false for an unknown ID and leaves the selection alone. It returns true for a registered ID. On a change of ID, call `OnSwitch` once if set, with the old and new IDs. `Current()` already returns the new ID inside the callback.

### Frame ordering

Record the optional selector above the active body. Use the same combo as `Frame.Combo`, with the workspace's caption and width. Process its result first, translating the chosen index to `Switch(id)`. Use the resulting ID for **both** the registry attached to the workspace region and the draw method called in this frame. This matters because [ordinary action regions](../current/ui.md#actions) record their registry before their body runs. Avoid capturing the old registry on selector changes.

The body fills the remaining room, or the entire workspace with `ShowSelector` off. Pass the current frame once, scope control keys under the workspace key and stable view ID, and keep the selector's identity independent of the current view. Never retain the frame. Only the current view draws. Application values survive absence. Controls that leave follow the usual removal rules.

`OnSwitch` runs synchronously on the UI thread wherever `Switch` is called, including inside the view.

| Source | What the user sees |
| --- | --- |
| Shortcut, selector or code before `Frame.Workspace` | New view in the same frame |
| Inside the active draw method or after recording the workspace | Application calls `Invalidate` for the next frame |
| Background work | Application posts the switch and invalidation with `Window.Post` |

Keep the manager independent of the window. Never replay the view. The combo's frame boundary ensures that Tab traversal and shortcut routing after a selector change use the new view's layout.

**Switch after recording.** Compare the view ID in the last completed layout with `Current()` before offering a key to a focused control in the workspace body. If they differ, bypass that control and pass the same key to shortcut routing.

Apply the same check whenever a shortcut's route includes a workspace. On a mismatch, skip the workspace and all regions inside the departing view. Continue through the enclosing regions and the window as usual. Process the shortcut once. The new view's local actions become eligible when its layout is published.

Before an open dropdown in a workspace body claims input, apply the same view-ID check. On a mismatch, cancel the dropdown without an edit and let the same event continue through normal dispatch. A shortcut then follows the enclosing and window route above. The workspace selector is independent of the body and exempt from this check.

### Focus and local actions

Treat the selector and active body as one region. The [existing routing order](../current/ui.md#actions) applies. Controls keep their own keys. Try the innermost focused child region, the active view, enclosing regions and finally window actions. Disabled bindings fall through. A focused region elsewhere takes priority and never falls through to the workspace.

With no focused region, default to the standalone workspace. When the workspace is in the [default dash center](../current/ui.md#dash), try its active view before the center's own registry, then follow the center's ordinary route. A focused edge panel keeps its own route. Use the same route for the outline and dispatch. Fully clipped or absent regions stay ineligible.

The default route gives no control focus and leaves initial Tab order alone. A switch discards focus in the departing body, retains selector focus after a choice and leaves outside focus alone. Returning to a view does not restore its old control focus.

## Example

Install `dfx2_example_workspace` with the existing `make` build. Add it to `make clean` and the root README's list. Open one 800 × 600 window. Start in Editor and register these IDs in order.

| Window shortcut | ID and caption | Body | Local `Ctrl+R` |
| --- | --- | --- | --- |
| `Ctrl+1` | `editor` · Editor | Read-only Go sample with a line-number checkbox | Restore the line-number setting |
| `Ctrl+2` | `viewer` · Viewer | Zoom combo and four square `SizeDebugger` boxes in a row | Restore 100% zoom |
| `Ctrl+3` | `settings` · Settings | Dark mode checkbox, volume fader with percentage and Reset button | Same operation as Reset |

Use eleven zoom choices from 50% to 300% in steps of 25 percentage points. Size the boxes from the chosen zoom in the same evaluation. Follow dfx's 50-unit side at 100% and gap of 10. Keep Dark mode as a displayed application preference, as in dfx. If Reset follows the controls it changes, call `Invalidate` so their new values appear without further input. Bind `Ctrl+Q` on the window. Print one line with both IDs for each `OnSwitch` call.

The example README gives the run command, bindings, hands-on checklist and differences from dfx. Call out the read-only sample, debug boxes and settings controls. The editor, custom drawing and menu portions of stage 7 remain open.

## Draft details for review

These choices fill gaps in the decisions and can be adjusted before implementation.

- Follow dfx for name lookups. `GetName` returns `""` and `SetName` returns false for an unknown ID. `Actions` on an unknown ID panics so a mistyped binding is caught at setup. Replacing a registered view by ID keeps its registry.
- Use `float64` logical units for `SelectorWidth`, with zero meaning the default 200. Apply the usual layout checks for negative or non-finite sizes. Use the normal frame key and layout checks and reject a nil workspace.
- Where several workspaces could own the same default route, use the first recorded in that scope, following the first-dash convention. Preserve the first dash center's existing priority. A workspace in a side panel gains no window default.
- Start with line numbers off, zoom at 100%, Dark mode on and volume at 50%. Show the zoom percentage in the combo. These starting values give the reset checks visible outcomes.

## Validation

### Focused tests

Use the existing frame and backend tests. Check frame boundaries and callback counts here, where they can be observed directly.

- **Combo value.** Empty and invalid choices, duplicate labels by index, unchanged choice, changed list while open, and a fresh equal slice. Highlight alone yields no edit. A commit reports the changed index once.
- **Pending selection.** Start with `current = -1` and items Headphones, Speakers. Queue a click on Speakers, then reverse the same slice before the view calls `Frame.Combo`. Verify it returns `(-1, false)` and the next frame has no pending edit. With the original order unchanged, the same click returns `(1, true)` once.
- **Input.** Cover keyboard and pointer selection, Tab in both directions, cancellation on Escape and focus loss, outside click over a button, suppressed shortcuts, and wheel isolation over a fader. Check that a closed combo in a scrolling parent leaves the parent its wheel.
- **Hover.** With one item selected, move the keyboard highlight to a second and hover a third. Verify no edit until Enter chooses the second or a click chooses the third. Check hover after scrolling and leaving the rows. Verify that motion within one row or with the list closed requests no extra frames.
- **Held keys.** Test Enter and Space separately. Open by click, highlight a different item and hold the key to commit. Deliver repeats after the commit frame. Verify one edit and a closed list. Release and press again to reopen. Further repeats must leave the list open without committing.
  - Focus a closed combo and scroll it out of sight. Hold Enter. Verify that the field returns to view and the list stays closed through repeats. Release Enter and press it again to open the list.
- **Opening and scrolling.** Put an eleven-item combo in a scrollable parent with room for both to scroll down. Deliver the opening click and a downward wheel event over the future list in one batch. Verify the opening frame leaves the wheel queued. The next frame scrolls only the dropdown.
- **Selection and traversal.** With Editor active and Viewer highlighted in the open workspace selector, deliver Enter followed by Tab in one batch. Verify that Enter switches to Viewer and leaves Tab queued. The next frame moves focus from the selector to Viewer's zoom combo.
- **Backend keys.** Exercise GTK and Win32 Escape with actions off and on. Check cancellation with no registry and a bound Escape when the dropdown is closed. The example always has window actions.
- **Geometry.** Place a combo near the bottom inside a clipped panel or scroll area. Open above it, scroll a long list, and select a row beyond the parent's clip. Include a scaled layout. Check that the list never changes sibling positions. Reopen it and shrink the panel until the field is partly, then fully clipped. Verify it stays open until the field disappears, then closes without an edit and stops taking input. Restore the panel and check that the list stays closed.
- **Dash cursors and resizing.** Start with live gutters and open a dropdown over one of them. Check that the window publishes no resize zones, including for uncovered gutters. Press an uncovered gutter and verify the list closes and the live zones return in that frame. Drag and release without pressing again. The panel size must stay unchanged. Verify that a fresh drag on the same gutter resizes the panel.
- **Manager.** First add, replacement, rename, unknown and repeated switches, callback arguments and timing. Use two views with the same child key. Verify only the active draw function runs, including with the selector hidden.
- **Routing.** Queue `Ctrl+R` behind a selector change and separately behind `Ctrl+2`. Verify Viewer alone receives it. Check a nested region, outside focus, initial Tab and a switch away from a focused control. In a dash center, verify default dispatch through the workspace and center. Focus an edge and verify even an unbound chord skips both.
- **Switch after recording.** Put the workspace in the default dash center and focus a nested Editor region. Bind `Ctrl+R` in that region, both views, the center and the window. Call `Switch("viewer")` and `Invalidate` inside Editor's draw method. Deliver `Ctrl+R` as the first input of the next frame. Verify that only the center binding runs, or the window binding if the center binding is absent. After Viewer draws, a fresh `Ctrl+R` reaches Viewer alone.
  - Repeat the switch to Viewer from Settings with the volume fader focused. Bind `Ctrl+Up` in the center and deliver it as the first key after the switch. Verify the center handler runs exactly once and volume stays unchanged.
- **Open dropdown during a switch.** Repeat the switch-after-recording check from Viewer to Settings with Viewer's zoom list open. Verify the list closes without changing zoom and the first `Ctrl+R` reaches the enclosing or window binding exactly once. With the workspace selector open instead, verify it still owns input.
- **Reselecting the displayed view.** Open the selector on Editor. After recording the workspace, call `Switch("viewer")` and `Invalidate` once. Before the updated layout appears, click Editor in the open selector. Verify the choice switches back to Editor, calls `OnSwitch("viewer", "editor")` exactly once and draws Editor in that frame.

Run `make test` on Linux, then `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...` and `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./examples/...`. Run the cgo-free suite, vet and build natively on Windows too.

### Native runs

Use the [Linux actions driver](../../evidence/example-ports/linux/actions_drive.py) pattern in the nested GNOME Shell on Wayland and XWayland. On Windows use the existing [SendInput approach](../../evidence/example-ports/windows/actions/main.go). Keep the workspace checks small and use the example's switch lines and captured pixels. Switch lines establish which IDs changed. Use visible values to verify resets and persistence.

1. With no initial click, switch Editor → Viewer → Settings → Editor by keyboard. Check one notification per change and none for reselecting Editor.
2. Change a value in each view, including zoom in Viewer. Revisit each view with the selector and verify all three values survived. From Editor, press `Ctrl+2` to switch to Viewer, then press `Ctrl+R` without clicking. Verify zoom returns to 100% and that Editor and Settings retain their changed values.
3. Reach the last zoom item by scrolling and choose it. Verify the zoom and box sizes. Reopen with that item visible. Move the highlight and cancel with Escape. Confirm zoom stayed at 300%.
4. With non-default settings, open the workspace selector. Press `Ctrl+2` while open. Check that Settings and the dropdown stay visible. Click Reset outside the list. Verify that the list closes and both settings stay changed. Click Reset again and verify that both defaults return.
5. Check idle after settling and clean exit. Rerun the existing actions and dash regressions on both hosts because they share routing. Keep the workspace-in-dash case in the focused tests.

### Hands-on checklist for both hosts

Launch the built example. On Linux you can also run `CGO_ENABLED=0 go run ./examples/dfx2_example_workspace` from the repository root.

1. Toggle line numbers. Use `Ctrl+2`, choose 300% zoom, then use `Ctrl+3` and change Dark mode and volume. Revisit all three views with the selector. Each remembers its values.
2. Switch to Viewer by shortcut and press `Ctrl+R` without clicking. Verify 100% zoom. Choose Settings with the selector and press `Ctrl+R`. Verify its defaults and that Editor still shows line numbers.
3. Tab to a combo. Try Enter and Space, arrows, Home and End. Check the highlight, scrolling, commit, Escape and Tab away. Switch windows with the list open and check that it closes without a change.
4. Check that the dropdown is easy to read, stays inside the resized window and covers the content behind it. In Zoom, start at 100%, press Down and hover 150%. You should be able to distinguish all three rows. Enter should choose 125%. Reopen and try the scrollbar and wheel. Click outside over a control and check that it takes another click to operate it.
5. Leave the window idle, then quit with `Ctrl+Q`. Check ordinary window close on another run.

## Review, evidence and handoff

**Plan review.** Mercurius session `s_kfd6LPL0lceE`, round 1 (2026-12-16), returned `needs_changes`. Michael accepted C1 with ordinary enclosing and window fallback during a switch after recording, C2 with a frame boundary after opening a dropdown, C3 with the same item snapshot checked through selection delivery, and C4 with cancellation when the field is fully clipped. For advisory A1 he chose to suppress the window's dash resize zones while a dropdown is open. All five dispositions are reflected in this order.

Round 2 (2026-12-16) returned `needs_changes`. Michael accepted C1 with a frame boundary when a combo queues a change of selection and C2 with cancellation of a departing view's dropdown before it takes input. He accepted advisory A1 with a fresh-press rule and focused checks for held Enter and Space across both opening and committing.

Round 3 (2026-12-16) returned `needs_changes`. Michael accepted C1 with a frame boundary on every explicit commit and comparison against `current` at delivery. He accepted advisory A1 with a scripted `Ctrl+2` then `Ctrl+R` check that only Viewer resets.

Round 4 (2026-12-16) returned `needs_changes`. Michael accepted C1 with the view-ID check applied before a focused control takes a key. He accepted advisory A1 with a check that dismissing the dropdown on an uncovered gutter leaves the panel size unchanged until a fresh drag.

Round 5 (2026-12-16) returned `ready_to_build` with no concerns or questions. Michael accepted advisory A1 by extending the held-key test to cover a focused combo scrolled out of sight.

During implementation, update [current UI behavior](../current/ui.md) for what is built. Start `evidence/example-ports/stage-7.md` with a section for this increment. Record revision, binary hashes, host details, checks, limits, review dispositions and Windows handoff. Distinguish modeled checks, automated native observations and Michael's reports. Keep fresh run directories and identify any missing coverage.

Run one integrated Terminus review after the Linux checks. Present material findings one at a time. Recheck affected behavior after fixes. Michael tries the Linux candidate and commits it for Windows validation. Return the Windows results and Michael's hands-on report for acceptance of this increment. Leave commits, canon changes and the remaining stage 7 work to separate decisions.
