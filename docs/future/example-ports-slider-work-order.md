# Example ports stage 7.3 — horizontal sliders and continuous zoom

Completed. Michael accepted [stage 7.3](../../evidence/example-ports/stage-7.md#stage-73-horizontal-sliders-and-continuous-zoom) on 2026-12-18 with the recorded limits and [review dispositions](../../evidence/example-ports/stage-7.md#review-status-73). This order preserves the [five decisions](example-ports-extended.md#stage-73-horizontal-sliders-and-continuous-zoom) and the Mercurius verdict of `ready_to_build` (round 2, session `s_xcbrn3DKa6NV`). See [Controls and input](../current/ui.md#controls-and-input) for the implemented behavior.

## Outcome and scope

In the [workspace](../../examples/dfx2_example_workspace/README.md), choose 150% in Viewer, then drag Zoom to a value between presets. The four boxes follow the slider and the preset field goes blank. Switch to Settings and adjust Volume in percent. Return to Viewer and find the same zoom. Ctrl+R restores 100% there and leaves Settings alone.

Build one horizontal slider and use it in both views. Read [AGENTS.md](../../AGENTS.md), the latest journal and the [current UI contracts](../current/ui.md). Compare `Slider` and `WheelSlider` in `../dfx/controls.go` and the [workspace reference](example-ports-extended.md#stage-73-horizontal-sliders-and-continuous-zoom) at `92848de`. Use the existing dfx2 input, layout and rendering paths. Both hosts already deliver the necessary input. Keep the framework cgo-free.

Leave vertical sliders, integer variants, formatting and sensitivity options, Ctrl+click numeric entry, custom drawing and menus for later. Preserve the existing normalized, thumb-only `Fader` used for gain.

## Public surface

Add one method in `ui`.

```go
func (f *Frame) Slider(key, label string, value, min, max float64) (float64, bool)
```

Use the usual scoped control key. The label is an optional caption. The application owns the value and accepts an edit by storing the result. Map the range linearly from minimum at the left to maximum at the right. With bounds of 0 and 1 the result is normalized. Return values in application units throughout, including an unchanged supplied value when idle. A reset or other application update never reports a user edit.

Follow `Fader` for invalid arguments. Require finite bounds with `min < max` and a finite value in the inclusive range. Panic on a caller mistake. Clamp user input to the endpoints.

## Field and input

Use [decision 4](example-ports-extended.md#decision-4-appearance-and-sizing) for the field, thumb, focus ring, caption and centered readout. At normal width the field is 200 logical units wide and the thumb is 14. Reduce the field to fit narrower layouts. Use the same geometry for drawing and input. Only the visible field accepts presses and wheel edits. Keep precision through the edit and round only the displayed number to at most four decimal places, trimming trailing zeros.

Follow the existing [control rules](../current/ui.md#controls-and-input) for focus, capture, ordered edits and cancellation.

- A left press focuses and captures. On the track, position the thumb center at the press, limited to its travel, and report the change immediately. On the thumb, preserve where it was grabbed. Pressing and releasing the thumb without moving makes no edit.
- Drag continuously from the grab, including outside the field. Follow the fader's ownership during capture. On release include any final movement once. Cancellation keeps edits already reported. Ignore wheel and keyboard adjustments during the drag.
- A track press can itself edit. Respect one edit per control per evaluation even when a press and subsequent drag arrive together. Keep a waiting edit with the slider it targeted. Follow the existing rules for removal, cancellation and input waiting for the view.
- Apply the [keyboard and wheel table](example-ports-extended.md#decision-3-keyboard-and-wheel) to the full range. Step from the current value, including between steps. A focused slider takes the fader's adjustment keys before shortcuts. Vertical wheel input edits under the pointer without moving focus. Keep proportional movement and the Ctrl and Alt factors.
- Preserve [scroll routing](../current/ui.md#scroll-areas), including its wheel hold, sideways scrolling with Shift and the first key revealing a scrolled-away control. At a slider limit, a further notch in that direction edits nothing and stays consumed. An open [combo](../current/ui.md#combo) still owns input, including the outside press that closes it.

## Workspace

In the [example](../../examples/dfx2_example_workspace/main.go), keep the existing selector, named views and local resets.

**Viewer.** Store one `float64` zoom factor initially equal to 1. Record the controls in this order.

1. Derive the current index of the eleven presets (50%, 75%, …, 300%) from zoom. Use `-1` between presets, leaving the field blank. Never round to the nearest preset or match on the formatted readout. Draw the existing combo with its own key and the caption `Preset`. Apply a choice immediately.
2. Draw `Slider("zoom", "Zoom (×)", d.zoom, 0.5, 3)` with the resulting factor. This gives the next wheel event the correct starting value. Store any slider edit. If its preset index differs from the one the combo just showed, call `Invalidate` once to refresh the combo.
3. Draw four `SizeDebugger(false)` boxes using the resulting `50 * d.zoom` for both dimensions. Keep the 10-unit gap. A change from either control sizes the boxes in this evaluation.

Ctrl+R restores 1×. The combo then reads 100%. Switching away and back preserves intermediate zoom values too.

**Settings.** Replace the fader and separate volume readout with `Slider("volume", "Volume (%)", d.volume, 0, 100)`. Store percent directly. Start and reset at 50. Keep Dark mode, Reset, Username and its submitted value working as before, including the existing redraw after Reset. Keep Editor unchanged.

## Checks

**Focused tests.** Cover the two application ranges and a normalized range. Exercise an off-center thumb grab, clamping, cancellation and a supplied reset. Check keyboard steps, wheel modifiers and fractions, scroll routing, caption exclusion and fader track presses still doing nothing.

- Check formatting and preset matching with 1× and 1.000025×. Both display `1`, but only the first selects 100%. Check fine movement numerically. An Alt notch from 1× gives 1.0025× and changes the requested box side by only 0.125 logical units.
- Queue a track press, motion and release together. The press value comes first, motion stays with that slider and release reports only any remaining movement, once.
- From 1×, commit 150% and queue one plain upward notch over Zoom immediately behind the choice. Expect 1.525×. The boxes follow the edit and Preset clears without more input.

**Portable checks.** Format changed Go files. Run `make test`, the race check on `./ui` where supported, Windows vet and cgo-free Windows builds of the examples and workspace driver. Keep race builds separate from the cgo-free product checks.

**Native checks.** Extend the [Linux workspace driver](../../evidence/example-ports/linux/workspace_drive.py) on Wayland and XWayland and the [Windows workspace driver](../../evidence/example-ports/windows/workspace/main.go) on Windows. Update both drivers' field locations and replace the vertical Volume fill check. Retain the longer dropdown, scrollbar, hover, keyboard, switching and text editing checks. Preserve idle and clean exit checks.

- From 1×, four Right presses give 1.1×, a blank Preset and 55-unit boxes. Choosing 150% gives 1.5× and 75-unit boxes. Check the slider updates without another action. Ctrl+R restores 1×, 100% and 50-unit boxes.
- Exercise dragging, wheel modifiers, keyboard adjustment and independent resets. Use the control tests for precise deltas that a screenshot cannot distinguish. Keep the existing XWayland first-notch and Win32 input timing limits explicit.
- If shared fader input paths change, rerun the affected fader gallery and mixer controls auditions on both hosts.

## Hands-on, evidence and handoff

Update the [workspace README](../../examples/dfx2_example_workspace/README.md) and [current UI documentation](../current/ui.md) with the implemented behavior. Include these steps for Linux and Windows.

1. In Viewer, click the track, grab the thumb off-center and drag through several presets. Check the number stays legible and the boxes follow. Pick a preset, move off it, switch views and come back.
2. Use arrows, Page Up/Down, Home and End. Open Preset and scroll the list. Click outside it on the workspace selector. Only the list should close.
3. From each default try plain, Ctrl, Alt and Ctrl+Alt wheel movement. One Alt notch up shows `1.0025` or `50.1`. Check that scrolling leaves keyboard focus alone.
4. In Settings, edit Volume and Username. Try Reset and the view-local Ctrl+R outside text editing. Revisit Viewer, resize the window, then leave it idle and close it.

Append stage 7.3 to the [workspace record](../../evidence/example-ports/stage-7.md). Keep earlier evidence intact. Separate modeled checks, native runs and Michael's observations. Record the builds, commands, limits and missing coverage.

After the Linux runs, review the integrated result once with Terminus. Verify findings and bring material decisions to Michael. Record dispositions and affected reruns. Michael tries the Linux candidate and commits it for native Windows validation. Hand off that revision with commands and the checklist. Review the Windows return and both hands-on passes with Michael before acceptance. Leave canon changes and later increments for separate decisions.
