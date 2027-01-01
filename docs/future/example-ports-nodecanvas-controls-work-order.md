# Example ports stage 8.2 — controls and connections

Michael approved the [six design decisions](example-ports-extended.md#stage-82-controls-and-connections) on 2026-12-31. Mercurius returned `ready_to_build` on 2026-12-31 (round 6, session `s_Z0jDwXEf2QF6`). The focused tests include the final advisory on resetting an unchanged view. The [implementation](../../evidence/example-ports/stage-8.md#stage-82-controls-and-connections) passed its Linux audition and awaits Windows validation and Michael's acceptance.

## Outcome and scope

In [`dfx2_example_nodecanvas`](../../examples/dfx2_example_nodecanvas/README.md), adjust Gain without moving the node. Zoom out until Level becomes a label, then zoom back in over that label. The slider reappears with the value you left it at. Drag from Gain's Sidechain input to Filter's output. Both Source and Filter now feed Sidechain. Move Gain and watch the new link follow.

Extend the [accepted 8.1 implementation](../../evidence/example-ports/stage-8.md) in place. Read [AGENTS.md](../../AGENTS.md), the latest journal, the [current node canvas contract](../current/ui.md#node-canvas) and the [reference applications](example-ports-extended.md#references-for-82). In `../dfx` at `92848de`, compare the example, `nodeCanvasWidgets.go`, `nodeCanvasInput.go` and `nodeCanvasGeometry.go`. Preserve 8.1 navigation, selection, movement, capture and idle behavior except where these decisions extend them.

Use the existing cgo-free layout, rendering and input paths. Both backends already deliver the required events. Keep graph gestures in `ui` and connection policy in the application. Leave complex nested containers, idle pin hover, graph execution and device integration out of this increment. Deletion, group edits, graph undo and additional view commands belong to [8.3](example-ports-extended.md#decision-1-scope-and-ownership).

## Public surface

Extend [`ui.Node` and `ui.GraphEdits`](../../ui/nodecanvas.go). Keep the other graph declarations unchanged.

```go
func (n *Node) Controls(body func(*Frame))
func (n *Node) Zoom() float64

type GraphEdits struct {
    NodeRaised       any
    SelectionChanged *GraphSelection
    NodesMoved       []NodeMove
    LinkCreated      *LinkCreate
}

type LinkCreate struct {
    FromPin any // output
    ToPin   any // input
}
```

Follow the [Gain example](example-ports-extended.md#decision-1-embedded-controls). `Zoom` reads the zoom captured for this graph declaration, with 1 meaning 100%. Applications choose their own detail thresholds. `Controls` runs its body once, synchronously at the point of declaration, even if later layout clips the node. Keep the usual caller errors for a nil body, duplicate keys or use of a node outside its callback.

Ordinary controls return their edits through their existing methods. The application can apply an edit, declare the node's resulting pins, then declare links after all nodes in the same evaluation. Keep graph gestures in `GraphEdits`. The application owns parameter values, graph membership, stacking, selection and connection policy.

## Contents and layout

Record the controls as a column in the node's vertical flow, between the rows declared before and after the call. Use the existing node spacing and outer padding. Allow ordinary rows and columns inside the body. Measure at intrinsic size, respecting explicit layout dimensions and including captions. Let the widest row set the node width. Place pins and link ends from that layout. Measuring and rendering never call application code again.

Scope control keys by the canvas's scoped key, the `*NodeCanvas` instance and the node ID. Two nodes may each have a control named `"level"`. Raising, moving or relabeling a node preserves its control identity. Respect [Go identity](example-ports-extended.md#decision-3-graph-identity) for comparable IDs, including pointers whose contents change. Declaration indexes and formatted object contents are unsuitable keys.

Replacing the canvas instance at the same key removes its old controls even if the new graph reuses every ID. As when zooming omits a control, apply ordinary removal rules to focus, capture and pending input. The application keeps its values.

Use [the graph transform](../../ui/nodecanvasdraw.go) for the whole block, including a moving node's preview. Layout dimensions are in canvas units. Apply zoom and display scale once each. Use the drawn field and thumb geometry for input, including drag travel. Keep the viewport clip, origin and unscaled zoom readout from 8.1. Draw each node with its controls in stacking order. Open lists retain their ordinary window overlay behavior.

## Input ownership

Use the [last completed layout](../../ui/input.go) for input. Preserve the [8.1 evaluation order](example-ports-nodecanvas-work-order.md#one-evaluation) for new targets inside the canvas. If an earlier edit, navigation or ended preview needs a frame before hit testing, let it have that frame. When a wheel event changes the zoom level, stop processing the queue for that evaluation. The ordinary frame then gives queued presses, Tab traversal and keyboard edits the controls at the new zoom. Zoom alone needs no input-free reread.

Apply [decision 3](example-ports-extended.md#decision-3-input-ownership) after the usual menu and combo routing. For a fresh left press, search nodes front to back. Test each node's controls, then its pins' press radii, then its background. Stop at the first hit. A slider field therefore wins over its own node's pin, but a front node's pin wins over a rear slider even outside the front node's face. The caption is outside the slider's hit area. A nearer node blocks fresh presses and wheel movement through its face.

- A left press on a control requests `NodeRaised` and gives that same press to the control. Leave graph selection alone. Raising must preserve a slider grab or an armed button through the reorder. The node never starts moving from that press.
- An armed button or checkbox consumes its release and activates only on the uncovered part of its clipped hit area. This matters when the application declines the raise. Slider and fader drags keep tracking outside their fields.
- A left press on the title or unused body keeps the 8.1 raise, select and drag behavior. Pins use the connection rules below. Middle-drag can begin over a control and pans without editing it. The first gesture owns capture through release or cancellation, including outside the node and window. Ignore wheel input during capture.
- Apply the [existing `SetView` cancellation rule](../current/ui.md#node-canvas) to pointer gestures on controls in that canvas, even when the view stays the same. Keep edits already reported. Further dragging requires a fresh press.
- Full coverage of a control's clipped hit rectangle by nearer node faces counts as full clipping for the pointer. Preserve focus identity, and close an open [combo](../current/ui.md#combo) without an edit on that redraw. Partial coverage leaves the control eligible and its list open.
- Keyboard traversal follows the [ordinary focus rules](../current/ui.md#controls-and-input), using what scrolling can reveal of a control less the parts nearer nodes cover. With nothing left, skip the control in Tab traversal and ignore keyboard edits. Otherwise Tab or the first key reveals it. Michael approved this refinement on 2026-12-31, [after the review](../../evidence/example-ports/stage-8.md#review-status-82).
- The canvas itself and pins stay out of Tab order. A graph background press keeps the existing [action region](../current/ui.md#actions) behavior.

### Wheel and zoom

Keep one consumer per event. Preserve the [scroll area's hold](../current/ui.md#scroll-areas), axis choice and modifier rules. With no hold, a vertical wheel event over a slider or fader uses the [ordinary control steps](../current/ui.md#controls-and-input), including Ctrl, Alt and both together. A control at a bound still consumes the event. Elsewhere on the canvas, Ctrl+vertical wheel zooms around the pointer. Plain and sideways scrolls keep their existing routes.

Once Ctrl+wheel starts zooming, the same canvas keeps continued Ctrl+wheel even if a slider appears under the pointer. Measure movement from the start of the hold. Route afresh after more than six logical screen units of pointer travel or a button press. Clear the hold on focus loss or removal of the canvas. Use the wheel event's position. No timer or hover motion is needed. Keep the existing zoom levels, fractional steps and bounds.

## Drawing a connection

Use the [8.1 pointer and cancellation paths](../../ui/nodecanvasinput.go). Keep the pin's drawn radius at five canvas units. The following distances are in logical screen units at every zoom.

1. **Press.** A pin's press radius extends 10 units from its center, including outside its node. When a visible pin wins the [press search](#input-ownership), raise its node and keep its ID and direction for the gesture. Cancel if a later declaration removes it or changes its direction. Keep selection unchanged. A click alone ends here.
2. **Drag.** Once travel exceeds six units, draw a bright preview using the existing link curve. Its fixed end follows the starting pin. Its free end follows the pointer until it snaps. Keep the curve oriented from output to input even on a drag from an input.
3. **Snap.** On each redraw, use the latest pointer position and the layout being drawn. While the pointer is inside the visible canvas, snap to the nearest visible pin of the opposite direction within 24 units and highlight it. Unsnap when no target qualifies, even if only the graph moved. Outside the visible canvas, keep capture and draw the clipped preview without a snap or highlight. Snapping resumes on reentry. No pin highlight is needed at rest.
4. **Release.** Apply the same snap rule at the release position against the last completed layout, including travel first reported on release. A drag ending on a snapped target requests one connection. Release outside the canvas or away from a target discards the preview. Escape or ordinary graph cancellation also ends it without a request.

For both pressing and snapping, use pin centers inside the visible canvas and skip centers covered by a nearer node. A front node blocks presses through its body. When several pins on a node are in press range, take the nearest. Break equal-distance ties by later declaration, as in dfx. Only direction matters for snapping, including for pins already connected.

### Returning the request

On release, retain the two IDs from the hit test. Resolve them against the graph the application declares, under the same canvas key and instance. Drop the request if either pin is gone or has changed sides. Return [`LinkCreated`](example-ports-extended.md#decision-5-connection-requests) once, output first. Otherwise the field is nil.

Stop processing queued input at the request as for a completed node move. Include `LinkCreated` in the nonempty edit check. When the call returns a request, one input-free reread shows the graph the application kept before further input runs. Only the application's declared links persist. An application may refuse a request or wait for an external graph update. Preview motion alone asks for no reread.

## Example

Keep the [five nodes, initial positions, stacking and four links](example-ports-nodecanvas-work-order.md#example) in [the existing example](../../examples/dfx2_example_nodecanvas/main.go). Use the [approved parameter table](example-ports-extended.md#decision-6-example-and-validation) for the three ordinary sliders at 100% and above. Below 100% show their current values as labels. Keep all pins at every zoom. Leave Source, Meter and Notes unchanged.

Keep the initial links easy to select. The ordinary slider field is 200 units wide before its caption. If that crowds the next node, try dfx's 140-unit field using a width-bounded column and a separate label beside it in a row. This needs no new slider option.

Accept additional outputs on an input. Reject an existing output/input pair, even when dragged in reverse. Assign a fresh, stable link ID on acceptance and append the link to the ordinary declarations. Keep selection and movement handling common to all links. Log accepted and rejected requests with both pin IDs to stdout alongside the existing reports. Ctrl+0 resets only pan and zoom. Ctrl+Q still quits.

Update the [example README](../../examples/dfx2_example_nodecanvas/README.md), [current UI contracts](../current/ui.md#node-canvas) and affected public comments. Explain the two uses of Ctrl+wheel and how to give the slider the wheel after zooming.

## Checks

### Focused tests

Extend the [node canvas tests](../../ui/nodecanvas_test.go). Use ordinary frames and queued input. Cover the decisions with these representative cases.

- Reuse a control key in two nodes. Give one a pointer ID, raise it during a grab and change the label in the pointed-to object. Verify the edit stays with that node. Replace the canvas with another using the same IDs and verify the grab ends.
- Press the exposed track of a rear slider. Use the edit to change pins declared later in that evaluation. Check the new pins and `NodeRaised` together, then aim a queued press at the updated layout. During a slider grab, reset from 110% to 100%. Repeat with pan and zoom already at their defaults. In both cases later motion and release leave the last reported value alone.
- Decline a button or checkbox raise and release over the covered part. Neither node acts on the release. Cover an open combo's field partly, then fully. Only full coverage closes the list.
- At a fractional display scale with a zoom above 100%, clip part of the slider track. Check presses against the visible field and the value change for a known drag against the full drawn thumb travel. Check Tab and keys under full and partial coverage, capture beyond the node, and returning to a label and back with the stored value.
- At 25%, keep a slider and press where its field overlaps its own node's pin radius. The slider wins. At 100%, press on a rear slider eight units from a front pin, outside the front face and drawn pin. The front pin wins.
- Queue zoom across the detail threshold followed by a press on the new slider. Repeat from the preceding Tab stop with Tab and Right queued instead. Only the new slider should change. Check zoom hold, a fresh coarse slider notch after moving, the slider at a bound and an enclosing scroll area's hold.
- Check pin reach at two zoom levels, nearest opposite pin, same-side and hidden pins, plain click and cancellation. Changing the starting pin's direction under the same ID cancels the drag. A control edit that removes a pin must leave no connection to it.
- Confirm preview and release agree in both directions. Drop the request if an endpoint disappears in the release evaluation. Check two ways to lose a snap before release. Move the target out of reach on redraw with the pointer still, or move the pointer just outside the viewport within 24 units of the pin. In both cases the preview detaches and release requests nothing.
- Accept and decline a connection with another press queued. In one case release on the target more than six units from the press without an intervening motion event. Verify the normalized IDs, one report, one reread of the application's answer and a settled window. In the decline case, declare the link later and check it becomes selectable without a second request. Check the example's additional connection and duplicate paths.

### Native and portable validation

Format changed Go files. Run `make test`, the race check on `./ui` where supported, Windows vet and Windows cross-builds of the examples and driver. Keep product builds cgo-free and the race check separate.

Extend the [Linux driver](../../evidence/example-ports/linux/nodecanvas_drive.py) and [Windows driver](../../evidence/example-ports/windows/nodecanvas/graph.go). Preserve the 8.1 checks, including capture, idle calibration on Windows and both exits. Revisit positions derived from the old label heights. Locate controls and pins from the rendered graph and grab a node by its title. Use screenshots alongside the example's reports.

- Edit Level by drag, keyboard and wheel. Show that an exposed control raises its node without selecting or moving it, and a covered slider stays unchanged.
- Start at 80% on Gain's value label. Without moving the pointer, Ctrl+wheel to 100%. Verify the pointer now lies inside the slider field. Pause and continue to 110%. Check both the zoom and unchanged value. Move more than six units within the slider field and verify a coarse edit with no zoom.
- Start a link from each side. Inspect a snapped preview before release. Verify Escape cancels, a new connection appears once and repeating the pair in reverse is rejected. Select the new link, then move a connected node and check both ends.

Run on Wayland and XWayland in the nested Linux shell, then on native Windows at Michael's candidate commit. Rerun the workspace slider and fader gallery regressions on both hosts. On Linux use the [workspace driver](../../evidence/example-ports/linux/workspace_drive.py) and [wheel driver](../../evidence/example-ports/linux/wheel_drive.py) with `--gallery` for the latter. On Windows use [workspace](../../evidence/example-ports/windows/workspace/main.go) with `-case slider` and [filetree](../../evidence/example-ports/windows/filetree/main.go) with `-case gallery`.

## Hands-on and handoff

Include these steps in the example README for both hosts.

1. Select a link and adjust Filter's sliders. Try Tab, arrows, wheel modifiers and a drag outside the node. Check that the link stays selected. Overlap two nodes and try the exposed and covered controls.
2. Pan from a slider. Zoom out over empty space to 80%. Point at Level and Ctrl+wheel up to 110% without moving the pointer. Check that Level stays put. Nudge the pointer along the slider and try Ctrl+wheel again. Judge how easily you can resume editing.
3. Drag from Gain's Sidechain input to Filter's output. Try Escape, then complete the connection. Repeat in reverse. Judge how easily you can pick a pin and see the intended destination, including below 100%. Decide whether you miss a hover cue.
4. Select the new link and move Gain. Reset with Ctrl+0. Check values, connections and node positions survive. Leave the window idle and quit.

Append 8.2 to the [stage 8 record](../../evidence/example-ports/stage-8.md). Keep 8.1 evidence intact. Use fresh output directories and record commands, revisions, hashes, host and scale, results, unverified checks and anything untried. Separate model tests, scripted runs and Michael's observations. Keep the [existing limits](../../evidence/example-ports/stage-8.md#known-limits-81) distinct from new findings.

After Linux validation run one integrated Terminus review. Verify findings and bring material decisions to Michael. Record dispositions and affected reruns. Michael tries the Linux candidate and commits it for Windows validation. Hand off that revision with the build and driver commands, regression cases and hands-on steps. Review the return and both auditions with Michael before acceptance. Leave canon changes and 8.3 for separate decisions.
