# Example ports stage 7.5 — workspace menus

Completed. Michael accepted [stage 7.5](../../evidence/example-ports/stage-7.md#stage-75-menus) and the workspace port on 2026-12-29 with the [recorded limits](../../evidence/example-ports/stage-7.md#known-limits-75) and [review disposition](../../evidence/example-ports/stage-7.md#review-status-75). This order preserves the [seven design decisions](example-ports-extended.md#stage-75-menus) and the Mercurius verdict of `ready_to_build` (round 4, session `s_KkSSPa2HrFZ9`). The hands-on checklist includes the round's optional input method check. See [Menus](../current/ui.md#menus) for the implemented behavior.

## Outcome and scope

In the [workspace example](../../examples/dfx2_example_workspace/README.md), choose Workspace → Viewer, then Workspace → Zoom → 150%. The preset, slider and four squares agree. Switch to Editor with Ctrl+1. Show statistics takes Zoom's place in the menu. Reset acts on Editor alone. All three ways of switching views keep working.

Read [AGENTS.md](../../AGENTS.md), the latest journal and the [menu references](example-ports-extended.md#menu-references). Compare the workspace with `../dfx/examples/dfx_example_workspace/main.go` at `92848de`. For shared commands see dfx's separate menu example and baab's studio shell.

Use dfx2's existing cgo-free UI, input queue, text system and renderer. Keep menus inside drawn windows. Leave native menus, context menus, bare Alt activation, mnemonics, icons, custom rows, section headings and dialogs outside this increment.

## Public surface and ownership

Add the types from [decision 3](example-ports-extended.md#decision-3-menu-items) to `ui` and one method.

```go
func (w *Window) SetMenuBar(bar *MenuBar) error
```

Follow [SetActions](../../ui/ui.go) for UI-thread and window-lifetime checks and requesting a frame. Attach after `ui.Open`. One window has at most one bar. Replacing or detaching it with `nil` dismisses any open menu. An empty bar takes no space. Windows without a bar keep their existing input and layout.

The application owns the bar, menus and items. Keep the supplied pointer. The application can replace a submenu's `Items` on the UI thread and call `Invalidate` when it needs a frame. Read the structure as it stands when drawing. Keep the open path, highlight and scroll position per window. Avoid requiring per-frame registration, menu IDs or a callback to rebuild the bar.

For structural changes while a list may be open, including rebinding a direct handler, the application replaces its `Items` with a fresh slice using new backing storage. A replacement cancels the pending choice and dismisses the affected list and its children, even for identical labels. Check the open path before dispatch against an earlier layout and when drawing. The menu pointer, slice length and first element address suffice for a nonempty list under this convention. Predicate results can change without a rebuild.

Each item is one of a separator, a submenu labelled by its referenced `Menu`, a labelled action ID or a labelled direct handler. Follow the usual UI caller-error convention for conflicting kinds. Use a finite menu hierarchy. A command's optional `Checked` reports the application's value. Only the handler changes that value. Like `Action.Enabled`, predicates run on the UI thread and should only read state.

## Command delivery

Use the existing [action route](../current/ui.md#actions) and [dispatch order](../../ui/region.go). A menu choice names a command. Never synthesize its keystroke.

- For `Action`, look up the ID from the active region outward, then at the window. Preserve the default route and disabled-action fallthrough. Use the first enabled match's handler and show its registered key string as the hint, even if a nearer region binds the chord to a different ID. An unavailable ID is disabled. A direct `Handler` has no shortcut hint and is enabled unless its own `Enabled` says otherwise.
- Keep the underlying focus and route while the menu takes input. In particular, Reset resolves in the active workspace. Ignore regions that have left the route. Use the current route and enablement when invoking, after earlier edits have reached the view.
- Consume input in order against the last completed layout. Opening a list gives layout a chance to place its rows before later input hits them. Dismiss a removed list and cancel any pending choice.
- Close the menus before invoking one handler on the UI thread. Let the view see the result before later input. Use the shortcut path's handling of a panic, window close or application quit. Keep application handlers outside drawing and core locks.

## Layout and scrolling

Follow [decision 6](example-ports-extended.md#decision-6-appearance-and-constrained-space). Reserve the bar's height across the client above the padded root. Use the remaining rectangle for both placement and clipping of the view. Keep the same scaled geometry for painting, hit testing and hover. Headings stay on one line. A heading clipped at the right remains reachable by keyboard and its list opens within the window.

Draw lists over the view in opening order. Place the first below its heading and submenus alongside their parent rows. Prefer the right, flip left when needed, then fit to the window. Give the deepest list priority where lists overlap. Use the [combo](../../ui/combo.go) palette and 22-unit rows. Align checkmarks, single-line labels, shortcut hints and submenu arrows in columns. Clip long labels and mute disabled commands.

Size each list using the full height below the bar. Align a submenu with its parent row when it fits, otherwise shift it upward to keep that height available. Add the existing vertical scrollbar only if the list exceeds the space below the bar. The combo's eight-row limit belongs to combos. Scroll the list under the pointer with the wheel. A scrollbar drag never selects a command. Nothing underneath scrolls or edits while the menu is active.

Bring the target into view when navigating by keyboard. Manual scrolling can hide it. With the highlighted command fully out of view, Enter or Space only reveals it. Keep the menu open and consume the hold. A fresh press can then choose it.

## Input

The [pointer rules](example-ports-extended.md#decision-4-pointer-interaction) and [keyboard table](example-ports-extended.md#decision-5-focus-and-keyboard-navigation) apply together. Keep one menu navigation target. Entering an enabled row highlights it. After keyboard navigation, use the existing hover granularity. Scrolling a new row under a stationary pointer leaves the keyboard target alone. Crossing into another row takes over again. Motion within one row needs no report. A click always uses its own coordinates.

**Pointer.** Left press opens a heading. A release there leaves it open. Press the open heading again to dismiss. While open, hovering across headings switches lists. Hover opens submenus. Keep a child open across ordinary parent rows and replace it on entering a sibling submenu. Start without timers or trajectory checks.

Choose on release over an enabled command after a menu press. Support both an ordinary click and dragging from the heading. If a submenu opens over the drag pointer, a release at the opening position leaves the submenu open without invoking a command. A drag farther onto a command or a fresh click chooses normally.

Hover alone, release after cancellation, disabled rows and separators invoke nothing. A press outside consumes the click and dismisses the menus. An already open combo similarly consumes the first outside press on the bar. Keep only one of these interactions active at a time.

Use the existing hover zones over the open menus and headings. Suppress underlying resize and text cursors while the menu owns the pointer. Keep idle behavior with a stationary pointer. Native focus loss dismisses the menus. Capture loss or input overflow cancels an armed gesture.

**Keyboard.** A fresh plain F10 enters at the first heading or leaves the menu entirely. An open combo takes precedence, consuming F10 and staying open. Dismiss it first and use a fresh F10. F10 arrives through shortcut delivery on both hosts, so include a nonempty bar in the existing opt-in even without a registry. On Win32 this also turns on the existing Alt claims. Preserve the reserved system gestures. Keep normal F10 bindings in windows without a bar.

Left and Right move among headings. With a list open they switch lists, except that Right enters a highlighted submenu and Left in a child returns to its parent. Down or Enter opens a heading. Highlight the first enabled item on keyboard entry. Up and Down wrap and skip disabled rows and separators. Home and End go to the first and last enabled items. Enter or Space chooses a command once per press. Escape backs out one level at a time. Other keys stay consumed while the menu is active.

**Editing.** A focused [text field](../current/ui.md#text-fields) keeps its current key precedence. Escape leaves the field before F10 can enter the bar. Clicking a heading works directly, ends unfinished composition as any press does and never submits a field. While the menu owns input, typing and menu navigation cannot edit the field or run application shortcuts. On dismissal resume the existing focus if it still belongs to the view. Preserve ordinary removal when a command changes views.

Enter or Space used to choose stays consumed through release, including repeats and text produced by that hold. Space text can precede the key event on GTK and follow it on Win32. Preserve unrelated typing and a fresh press after release. Follow the existing continuous-focus limit for held keys.

## Workspace

Implement [decision 7](example-ports-extended.md#decision-7-workspace-example) in the [example](../../examples/dfx2_example_workspace/main.go). Configure the bar once. Keep the current selector, action registrations and switch reports. Set up Editor's items immediately because the first view is already current when `OnSwitch` is installed.

| Heading | Rows in order |
| --- | --- |
| File | Exit (`quit`) |
| Workspace | Editor, Viewer, Settings, separator, current view's item, Reset (`reset`) |
| Help | About prints the current workspace ID and name to stdout |

Use the existing view IDs for the first three Workspace actions and check the current one. Replace the view-specific item from `OnSwitch`. Bind Show statistics and Dark mode directly to the values their checkboxes use. Populate Zoom from `zoomLabels` and `zoomPresets`. Use `presetIndex` for the checkmark, leaving all entries unchecked between exact presets. A choice sets the same zoom factor as the combo. Keep the three existing reset operations, including preserving Editor's text.

## Checks

Use focused UI tests for behavior the workspace would otherwise need artificial commands to show.

- Attach, replace and detach a bar. Check root space, overlay order, clipping and input at 100% and a fractional scale. Exercise a long list, a left-opening submenu and keyboard access to a clipped heading.
- In a small window make Zoom open over the drag pointer. Release there, check no preset was chosen, then click one. Use Home, wheel the first preset out of sight and verify Enter reveals it and a second press chooses it.
- Resolve an ID in two views, through a disabled local match to an enabled fallback, and with no match. Check a nearer binding of the same chord to another ID. Verify direct enablement, disabled and checked rows, one invocation after an earlier edit and a handler which closes the window and skips the view.
- Replace a pressed Open Recent list with a fresh slice containing the same label and a different handler. Releasing invokes neither handler. Reopening uses the new one.
- Exercise heading drag and release, crossing ordinary rows and a sibling submenu, outside dismissal over a control, cancellation and focus loss. Exercise F10 with no action registry and one-level Escape. Navigate far enough to scroll under a stationary pointer, then cross a row boundary. Verify when the highlight changes.
- Open a menu over a focused editor and choose with held Enter and Space, including repeats and both hosts' Space text order. Check one command, unchanged text and normal editing on a fresh press. Preserve combo dismissal, shortcut and idle behavior.

Format changed Go files. Run `make test`, the race check on `./ui` where supported, Windows vet and cgo-free Windows builds of the examples and workspace driver. Keep the race run separate.

Extend the [Linux workspace driver](../../evidence/example-ports/linux/workspace_drive.py) for Wayland and XWayland and the [Windows driver](../../evidence/example-ports/windows/workspace/main.go) for Windows. Keep the workspace, editing, slider, canvas, idle and close checks. Account for the bar when locating controls. Linux currently crops the client using the background beside the workspace. Check that the crop includes the bar. Both drivers should distinguish menu rows from combo fields.

- Switch through the menu and verify one switch report, the selector and current checkmark. Use selector and shortcut changes to verify the view-specific row changes too.
- Choose 150% through Zoom and check the preset, slider and 75-unit squares. Check a value between presets. Use the menu to reset Viewer and verify the drawing and scroll position. Confirm that Editor retains its text.
- Exercise a heading drag and an outside click. With Preset open, verify that F10 leaves it open, then dismiss it and enter the bar with a fresh F10. In a short window open Zoom near the bottom and drag its scrollbar to reach the last preset. Verify About's output and clean exit through File. Retain the existing close path on another run.

Repeat other regressions where shared behavior changes. Use the existing drivers and record any cases that need hands-on verification.

## Hands-on, evidence and handoff

Update the [workspace README](../../examples/dfx2_example_workspace/README.md) and [current UI documentation](../current/ui.md) for the implemented behavior. Include these checks for both hosts.

1. Try both click and drag selection. Sweep across headings. Travel diagonally from Zoom across Reset into a lower preset. Judge whether the submenu stays easy to reach.
2. Shorten and narrow the window. Try the Zoom scrollbar, wheel and keyboard. Check positioning, legibility, checkmarks and the slider between presets.
3. Toggle each view's option from its control and menu. Switch by all three routes. Check Reset in each view.
4. Enter with F10, navigate by keyboard and back out with Escape. Switch windows with a menu open and check that it closes without a command.
5. Focus the editor, click Workspace and navigate to Show statistics. Hold Space long enough to repeat, then release and type. Check one toggle, no spaces inserted by the hold and normal editing on the next press.
6. In Settings, type a different Username without submitting it. Click Workspace and choose Dark mode with Enter. Check that Dark mode changes and the draft stays in the field while “Signed in as” keeps the submitted name. If an input method is available, repeat with unfinished composition in Username. Clicking Workspace should cancel the composition. Check that Enter toggles Dark mode once and typing resumes in Username.

Append stage 7.5 to the [workspace record](../../evidence/example-ports/stage-7.md), preserving previous evidence. Record revision, commands, builds, hashes, hosts, limitations and uncovered cases. Distinguish modeled checks, native runs and Michael's observations.

After Linux validation, review the integrated candidate once with Terminus. Verify findings and bring material choices to Michael. Record dispositions and affected reruns. Michael tries the Linux build and commits the candidate for native Windows validation. Hand off that revision with commands and checklist. Review the Windows return and both hands-on passes with Michael before acceptance. Leave canon changes and stage 8 for separate decisions.
