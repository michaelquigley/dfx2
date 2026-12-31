# Example ports stage 8.1 — navigate and move nodes

Michael approved the [thirteen design decisions](example-ports-extended.md#stage-8-node-canvas) on 2026-12-30. Mercurius returned `ready_to_build` on 2026-12-31 (round 10, session `s_vKKJnEbxNiE5`). The focused checks include the round's advisory on an unchanged selection. Michael then authorized the implementation. The [stage 8 record](../../evidence/example-ports/stage-8.md) includes the Linux checks and Michael's hands-on pass. Native Windows checks, the Windows hands-on pass and acceptance are pending.

## Outcome and scope

Open `dfx2_example_nodecanvas`. Select the sidechain link, then drag Gain across Filter and over Source. Gain comes to the front and its three connections follow. Release to make one move. Pan with the middle button, zoom toward a pin with Ctrl+wheel and press Ctrl+0. The original view returns with Gain where you left it.

Read [AGENTS.md](../../AGENTS.md), the latest journal and the [current UI contracts](../current/ui.md). Compare `../dfx/examples/dfx_example_nodecanvas/main.go` and `../dfx/nodeCanvas{,Geometry,Input,Style}.go` at `92848de`. Keep dfx's split between declaring the graph and applying the results. Baab and patchbay already use that split to put a whole move through one application command.

Build one interactive layout item in `ui` using the existing cgo-free input, text and CPU rendering paths. Keep [Frame.Canvas](../current/ui.md#canvas) passive. Leave embedded controls and creating connections for 8.2. Defer group editing, undo, fit, centering, locked mode, the mini-map, saved views and reduced detail to the [later design](example-ports-extended.md#decision-1-scope-and-ownership). No device integration, general scene API or public styling system.

## Public surface and ownership

Use the [declaration example](example-ports-extended.md#decision-2-declaring-the-graph), [edit types](example-ports-extended.md#decision-4-returning-graph-edits) and [view state](example-ports-extended.md#decision-9-canvas-state-and-persistence) as written. Complete the surface in `ui` with these declarations.

```go
type NodeFlags struct {
    Selected bool
    Accent   Color
}

type LinkFlags struct {
    Selected bool
    Color    Color
}

func (f *Frame) NodeCanvas(key string, layout Layout, canvas *NodeCanvas, declare func(*Graph)) GraphEdits
func (g *Graph) Node(id any, pos Point, flags NodeFlags, body func(*Node))
func (g *Graph) Link(id, from, to any, flags LinkFlags)
func (n *Node) Title(text string)
func (n *Node) Label(text string)
func (n *Node) Input(id any, label string)
func (n *Node) Output(id any, label string)
```

The application keeps a `NodeCanvas` for each graph view. Its zero value needs no constructor. It holds navigation across frames and absences. The application supplies the graph, positions, stacking and selection each evaluation. It can replace any of them without generating user edits. Use the existing `ui.Color`. As in dfx, a zero color in either flag means use the default.

Use ordinary scoped control keys for the canvas. Within it, check [graph IDs](example-ports-extended.md#decision-3-graph-identity) across nodes, pins and links in one namespace. Compare Go values directly. Only the first argument of `Link` declares an ID. The other two IDs reference pins that may be absent this frame. Follow the usual UI caller-error convention for nil state or callbacks, invalid IDs, duplicate declarations and a repeated or late title.

## One evaluation

1. [Process queued input](../../ui/input.go) against the last completed layout. Stop after a request to raise, select, clear or move, even if the view later resolves it to no change. One press may request both raising and selection.
2. During the view, call `declare` and each node body once, even if later layout clips the canvas. The supplied `Graph` and `Node` are valid only in their respective callbacks. Record nodes back to front, then links. Return the edits to the caller of `Frame.NodeCanvas`. Drop results whose target has gone. Layout and rendering use the recorded declarations.
3. The caller applies, adjusts or declines the result. For any nonempty result, request **one** input-free follow-up using [FrameResult.Reread](../../internal/appcore/content.go). Show the graph the application kept before applying more queued input. Keep the earlier stop in `content.advance` too. A reread alone cannot hold back input already lent to this evaluation.
4. When reporting a move, draw the node and attached link ends at the final preview position for that frame. Retire the preview before the reread, which draws the application's answer. Keep the last completed geometry for input and release borrowed text with the scene's other commands. Preview motion, pan and zoom need no reread of their own. A settled canvas requests no frames.

As with [dash drags](../../ui/dash.go), match both the scoped key and the `*NodeCanvas` instance for gestures and pending results. Changing either ends the old interaction even if both graphs use the same IDs. Within that canvas, follow the target ID across stacking changes.

Use one rule before starting any canvas interaction, including a left press, middle pan or Ctrl+wheel zoom. Let the view receive any earlier pending widget edit or activation using [awaitingView](../../ui/region.go). The last completed layout must show the current pan and zoom with any canceled or finished preview cleared. Until then leave the event queued. Hit-test against the resulting layout. This wait uses ordinary frames. Only a nonempty graph edit requests a reread from the canvas.

For example, a Reset button below the canvas can call `SetView` after the canvas declaration. A queued press or zoom waits for the button activation and the frame showing the reset view, then acts on that view.

## Geometry and presentation

Use the [passive canvas sizing rules](../../ui/canvas.go), including fill, bounds, padding and the unbounded fallback. The graph never determines the viewport size. Clip drawing and new hits to the intersection of the inner rectangle and the enclosing clip. Partial clipping leaves the origin at the full inner rectangle's top left. Preserve ordinary menu and combo precedence.

Use one transform for drawing and targeting. On each axis, `screen = origin + (canvas + pan) × zoom`. Screen coordinates are logical client units, as in [platform.Input](../../internal/platform/platform.go). Apply display scale once for physical pixels. The six-unit drag threshold and link tolerance stay in logical screen units at every zoom.

- Follow [decision 12](example-ports-extended.md#decision-12-visual-presentation) for colors and dimensions. Draw the grid in canvas space, then links in declaration order, then nodes back to front, then the zoom percentage at ordinary UI size.
- Measure the [node rows](example-ports-extended.md#decision-6-node-contents) with the existing text engine. Use the effective font size for zoom and display scale. Keep the outer top left at the declared position or its drag preview. Lay out the optional title first, then single-line labels and pin rows in order. Put each marker at its row's vertical center on the corresponding edge.
- Resolve links from output to input using the current pin centers, including the preview. Omit a link from both drawing and hit testing while a pin is absent. Keep curves private. Start with dfx's cubic control points 50 canvas units right of the output and left of the input. For painting and distance checks, try the same 24 segments dfx uses for hit testing.

## Selection and movement

The first left or middle press on the canvas owns the pointer until its matching release or cancellation, including a press on a pin or link. Ignore the other button during that time. It cannot take focus, change the graph or replace the gesture.

Use the [existing action route](../current/ui.md#actions). A fresh left press anywhere in the visible canvas clears control focus and activates its innermost enclosing region if present. Tab skips the canvas. Changing focus preserves selection. Right clicks have no graph action.

Hit-test nodes front to back. Check each node's pins before its body so a covered pin cannot win through a nearer node. Only after every node misses, choose the nearest link within six logical screen units of the part of its curve inside the clip. Break exact ties in favor of the later declaration.

| Left target | Result |
| --- | --- |
| Title or body | On press request `NodeRaised`, select that node and arm a drag. |
| Visible pin circle | Raise its node only, as on a pin click in dfx. Leave the larger connection target for 8.2. |
| Link | On press select that link alone. |
| Empty space | Clear selection on release of a click. Dragging empty space does nothing in 8.1. |

Hit testing supplies the requested ID. As with [Combo](../../ui/combo.go), compare the request with the application's value at declaration time. Return a replacement selection only if it differs from the current `Selected` flags. A nil `SelectionChanged` means unchanged. A non-nil empty selection means clear. Raising is independent of selection.

Keep the initial pointer and node position. Use the positions delivered to `ui` after [ordinary motion coalescing](../current/ui.md#controls-and-input), including the release position. A brief excursion coalesced away does not count. A press stays a click until a delivered position is more than six logical screen units from the press. Once crossed, the drag stays active even if the pointer comes back inside the threshold.

Preview the full displacement from the press divided by zoom. Capture continues outside the canvas and window. On release of a node drag return one `NodeMove` if the destination differs from the start. Returning to the start produces none. Leave snapping to the application.

The grab stays under the pointer while the canvas origin stays put. If the application shifts the canvas during a drag, keep using pointer travel. The node shifts on screen with the canvas. A layout shift alone never adds to the reported move.

Escape during a gesture, Tab traversal, lost focus or capture, input overflow, removal of the dragged node or disappearance of the canvas cancel the preview. Clear capture through the existing path. A later release reports nothing. Earlier selection and stacking changes stand.

Keep native input method filtering. If Escape reaches the UI during a canvas gesture, consume it to cancel the gesture. For example, Escape during a middle pan leaves a focused text field editing. A fresh Escape after cancellation follows ordinary routing.

## Navigation and native input

Middle-drag anywhere on the canvas to pan, including over nodes and links. Add pointer travel divided by zoom to the starting pan. On cancellation keep the pan already shown. Pan and zoom preserve focus and selection and return no graph edits.

Keep the [wheel routing rules](../current/ui.md#scroll-areas), including axis choice, capture and the scroll area's hold. If scrolling brings the canvas under a resting pointer, Ctrl+wheel does nothing until the hold ends. With no hold, Ctrl+vertical wheel over the visible canvas zooms. Plain wheel keeps its ordinary scroll behavior.

Use the [approved zoom levels](example-ports-extended.md#decision-8-pan-and-zoom). Move one level per notch, up to zoom in. Accumulate fractions per canvas. Follow dfx in dropping a partial step on direction reversal. Stop at the ends. Keep the canvas point under the pointer fixed by setting `newPan = (pointer - origin) / newZoom - point`.

`View()` starts at zero pan and zoom 1. `SetView` snaps to the nearest level, taking the larger on a tie as in dfx. Read it back immediately. Use one view throughout a declaration. A later application change appears on the next evaluation. Treat `SetView` as explicit navigation. It cancels an active gesture even when the supplied view matches the current one. Ctrl+0 during a drag leaves the reset in effect on release.

Apply these rules in delivery order. Keep the [Win32 input-order issue](roadmap/preserve-win32-click-and-key-order-in-the-pre-dispatch-pass.md) deferred. With a wake pending, a quick Ctrl+0 can arrive ahead of an earlier button-up and cancel a move the application has yet to receive. Record this limit in the Windows handoff. A move already reported survives reset.

Both backends already send middle presses and releases. Extend the existing drawn-window drag path.

- In [GTK](../../internal/platform/gtk/backend_linux_amd64.go) include button 2 in both the motion mask and event-state check. Use the implicit grab.
- In [Win32](../../internal/platform/win32/input_amd64.go) include middle presses in native capture and matching releases, including the second press of a double-click. Preserve capture loss handling. Releasing the other button must not end a drag.
- Extend the [core's capture-release check](../../internal/appcore/content.go) to protect a newer queued middle press as it already protects a left press. Canceling a drag must leave the next pan's native capture intact.
- Keep left-button control behavior, idle motion filtering and cursor zones working. The platform layer has no knowledge of graphs. Update the internal input and reread comments with their widened uses.

## Example

Add `examples/dfx2_example_nodecanvas` with the [approved composition](example-ports-extended.md#decision-13-example-and-validation). Use a 1280 × 800 window. Put a short hint above the canvas for middle-drag, Ctrl+wheel, Ctrl+0 and Ctrl+Q. Let the canvas fill the rest.

| ID | Initial position | Contents |
| --- | --- | --- |
| `source` | 60, 120 | Sine 440 Hz and output |
| `filter` | 320, 80 | Blue accent, cutoff 1200, resonance 0.30, input and output |
| `gain` | 620, 140 | Level 0.80, input, sidechain input and output |
| `meter` | 880, 180 | −12.4 dB and input |
| `notes` | 320, 340 | Untitled card with “patch: warm pad” and “bpm: 96” |

Start with Filter, Gain, Meter, Notes, Source from back to front. Connect Source → Filter in blue, Filter → Gain, Source → Gain's sidechain and Gain → Meter. Use labels for values at all zoom levels. Apply edits in the application. Print selection changes and completed moves to stdout so a driver can tell a preview from a committed move.

Register the window actions once. Ctrl+0 calls `SetView(ui.CanvasView{Zoom: 1})`, leaving the graph untouched. Ctrl+Q quits. Update the [Makefile](../../Makefile) clean list, [root README](../../README.md), example README and [UI documentation](../current/ui.md), including the existing left-only motion and text-only reread descriptions.

## Checks

**Focused tests**

- At 100% and a fractional display scale, exercise a padded, partially clipped canvas at several zoom levels. Check the same pin and curve in pixels and hit testing. Check that hidden segments near the edge never win, for fully and partly clipped links. Cover overlap, link tolerance and ties, a missing endpoint, and a node moving in front of another. Include a comparable struct and a pointer as IDs.
- Check a press followed by queued motion and release. Observe raising and selection, the unchanged application position during preview, moving link ends and exactly one completed move. Inspect the release frame as well as the reread. Cover threshold, return to start, cancellation, node removal and replacement by another canvas using the same IDs.
- Accept, adjust and decline a move. Queue a click that distinguishes the proposed position from the one kept. Check one input-free reread, correct targeting and no additional idle work. With Gain previewed over Filter, queue Escape and a click there together. The click should select Filter.
- With Filter selected, activate a Copy Selected button drawn below the canvas and queue a press on Gain. Check that the button sees Filter before Gain is selected.
- Click the already selected sidechain link with a press on Gain queued behind it. The link ends that evaluation without an edit or reread. Gain's press reaches the next ordinary evaluation and its raise and selection share one reread.
- Check pan over a node, fractional wheel steps, pointer anchoring, scroll hold, bounds, view readback and persistence across absence. Queue a press immediately behind navigation where the target changes. Try a reset during both pan and node drag. Check Escape during a pan with an editor focused.
- In the backend models, start a left drag, press and release middle, then move and release left outside the window. Repeat with the buttons reversed. Check in `ui` that only the original gesture affects focus and the graph, including a left press on a link followed by middle-down and left-up.

**Portable and native runs**

Format changed Go files. Run `make test`, the race check on `./ui` where supported, Windows vet and cgo-free Windows builds of the examples and driver. Keep race checks separate from the cgo-free product builds.

Use the [nested Linux shell](../../evidence/synthetic-mixer/linux/controls_drive.py) on Wayland and XWayland and the existing [Windows SendInput approach](../../evidence/example-ports/windows/workspace/main.go). Add focused node canvas drivers under `evidence/example-ports/`. Use actual middle-button input. Check the picture alongside the example's reports.

- Select a link and a node. Drag a node that started behind another across it. Inspect a held frame for stacking and link positions, with no move reported yet. Verify one move after release. Exercise release outside the window and Escape cancellation.
- Pan from a node without editing it. Continue outside the window, release there and check that returning unpressed leaves the view still. Zoom around an off-center point, check a landmark stays anchored, then reset. Check the moved node stayed moved. Verify idle and clean exit.
- Repeat the affected capture and wheel checks using the dash and fader gallery drivers. Keep the known XWayland first-notch limit separate. Record anything that needs a hands-on check.

## Hands-on, evidence and handoff

Include these steps in the example README for both hosts.

1. Compare the opening graph with dfx. Try selecting the sidechain and shorter links without hover cues. Click empty space to clear.
2. Grab Gain off-center. Drag it over Source, which starts in front of Gain. Check the grab, stacking and all three links. Try Escape during a drag, then complete a move.
3. Pan from a node and from the background. Zoom toward a pin. Judge sensitivity, text readability at 25% and the drawing at 150%. Try a touchpad if available.
4. Press Ctrl+0. Check the view resets and the completed move remains. Leave the window idle and quit with Ctrl+Q.

Start `evidence/example-ports/stage-8.md` with the 8.1 results. Record commands, hosts, revision, binary hashes, limits and untried cases. Separate modeled checks, native runs and Michael's observations.

After Linux validation run one Terminus review of the integrated candidate. Verify findings and bring material decisions to Michael. Record dispositions and affected reruns. Michael tries the Linux build and commits the candidate for native Windows validation. Hand off that revision with commands and the checklist. Review the Windows return and both hands-on passes with Michael before acceptance. Leave canon changes and 8.2 for separate decisions.
