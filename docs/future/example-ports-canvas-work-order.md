# Example ports stage 7.4 — custom drawing

Completed. Michael accepted [stage 7.4](../../evidence/example-ports/stage-7.md#stage-74-custom-drawing) on 2026-12-28 with the recorded limits and [review dispositions](../../evidence/example-ports/stage-7.md#review-status-74). This order preserves the [eight decisions](example-ports-extended.md#stage-74-custom-drawing) and the Mercurius verdict of `ready_to_build` (round 1, session `s_jDEHbFBnlsvq`). The focused checks include both advisory suggestions. See [Canvas](../current/ui.md#canvas) for the implemented behavior.

## Outcome and scope

Open Viewer in the [workspace example](../../examples/dfx2_example_workspace/README.md). Four colored squares grow and shrink as you drag Zoom. At 300%, narrow the window and scroll across the drawing. The controls stay in place. Switch away and back to find the same part of the drawing. Ctrl+R restores the opening view.

Give application code a passive drawing surface in an ordinary layout. Read [AGENTS.md](../../AGENTS.md), the latest journal and the [current UI contracts](../current/ui.md). Compare Viewer with `../dfx/examples/dfx_example_workspace/main.go` at `92848de`. The [drawing references](example-ports-extended.md#drawing-references) explain why the callback needs the space allocated by layout.

Use the existing cgo-free layout, CPU renderer and text system. Keep native input and presentation unchanged. Leave menus, interactive drawing, transforms, additional shapes and font controls for later increments.

## Public surface

Add `Canvas` and the following API in `ui`. The framework supplies the canvas to the callback. Use `image/color` for the alias and keep renderer types private.

```go
type Color = color.NRGBA

func RGB(r, g, b uint8) Color
func RGBA(r, g, b, a uint8) Color

func (f *Frame) Canvas(layout Layout, draw func(*Canvas))
func (c *Canvas) Size() (width, height float64)
func (c *Canvas) FillRect(x, y, width, height float64, color Color)
func (c *Canvas) StrokeRect(x, y, width, height, thickness float64, color Color)
func (c *Canvas) FillRoundRect(x, y, width, height, radius float64, color Color)
func (c *Canvas) Line(x1, y1, x2, y2, thickness float64, color Color)
func (c *Canvas) Text(x, y float64, text string, color Color)
func (c *Canvas) TextSize(text string) (width, height float64)
```

## One frame

1. The view records a keyless layout item and its drawing callback. Use the usual layout and callback checks. A canvas adds no hit target, focus, retained application state or animation request.
2. Measure the item without running application code. Apply [decision 3](example-ports-extended.md#decision-3-canvas-sizing). An empty layout fills the available room. Follow `Scroll` for default main-axis flex and fill the offered cross axis unless sized explicitly. Respect explicit dimensions and bounds. Use the 120 × 80 fallback on axes needing an intrinsic size. Padding insets the drawing area. Ignore Gap.
3. After layout and scroll placement, invoke the callback on the UI thread as drawing commands are emitted at the item's place in the scene. Call it once if the inner area intersects the enclosing clip with positive area. Otherwise skip it. The view's `Frame` has expired. The callback can measure text and issue drawing commands through its `Canvas` only for the duration of that call.
4. Clip the commands to the inner area and the enclosing clip. Leave subsequent items under their usual clips and the open combo list above the drawing. Keep callback panics and text errors on the [existing frame failure path](../current/ui.md#frames-and-scheduling). Release borrowed text with the other commands and keep the callback out of the retained scene.

## Drawing

Use logical units for positions, dimensions, radii, thicknesses and text measurements. The origin is the inner area's top left. `Size` reports its full allocated dimensions. Scrolling moves the origin with the content. A partial clip changes only what is visible. Apply the surface scale once when converting to physical pixels.

- Start with the existing background. Composite commands in call order. Use straight alpha, with `RGB` opaque and `RGBA` ranging from 0 for transparent to 255 for opaque.
- Rectangles start at their top left. Keep a stroke inside the bounds and blend its corners once. The four strips in the existing `stroke` helper overlap at the corners. Use the renderer's existing rounded fills and antialiased lines.
- Use the same UI font, shaping, metrics and cache for `TextSize` and `Text`. Both take only the first line, without wrapping. Measure the line box and place its top left at the supplied position. Retain the [text system's](../current/ui.md#text) fallback and color glyph support.

## Viewer

Follow the [composition sketch](example-ports-extended.md#decision-7-viewer-composition) in [drawViewer](../../examples/dfx2_example_workspace/main.go). Keep the selector, Preset, Zoom, shortcut bindings and [stage 7.3 edit order](example-ports-slider-work-order.md#workspace). Use the factor after both controls have reported edits, so the drawing updates in the same evaluation.

Replace the four debug boxes with one canvas in a `ScrollXY` area below the controls. For `side := 50 * d.zoom`, request width `4*side + 30` and height `side`. Draw the red, green, blue and yellow squares using the sketch's exact colors. Leave 10 units between squares. Put the ordinary `Viewing at %.2f%%` label 10 units below, inside the same scroll area, using `100 * d.zoom`.

Keep the scroll position with Viewer's zoom in the application. Preserve both across view switches. Reset both in `resetViewer`. Keep Editor and Settings unchanged.

## Checks

**Focused tests.** Use the existing UI tests and rendered pixels to exercise the whole canvas API, including operations Viewer doesn't use.

- Check fill, explicit size, padding and the unbounded fallback. Check callback timing and count for visible, partially clipped and fully clipped canvases. In a scroll area, verify the full size and local origin survive clipping and nothing spills onto a neighbor.
- Exercise logical geometry at 100%, 125% and 200% display scale. Check all four shapes, overlapping colors in call order and a translucent border with even corners.
- Center a measured first line over a colored fill. Check its placement and translucent text color. At zero alpha the fill must remain unchanged. Include a color glyph if the fixture already supplies one.
- Replace the debug box in the [queued preset and wheel test](../../ui/slider_test.go) with a canvas. Record the side passed to `FillRect` on each edit's evaluation, before pixel rounding. Choosing 150% draws a side of 75 and the queued notch draws 76.25 in the next evaluation. Checking only at idle could hide an extra frame of lag. Keep the final check for 1.525× with Preset blank.

**Portable checks.** Format changed Go files. Run `make test`, the race check on `./ui` where supported, Windows vet and cgo-free Windows builds of the examples and workspace driver. Keep the race run separate from the cgo-free product checks.

**Native checks.** Extend the [Linux workspace driver](../../evidence/example-ports/linux/workspace_drive.py) on Wayland and XWayland and the [Windows workspace driver](../../evidence/example-ports/windows/workspace/main.go) on Windows. Keep the workspace, editing, slider, idle and close checks.

- Replace both drivers' debug-outline measurements, including the four-unit inset. With the list closed and all squares visible, measure the actual fills against [decision 8](example-ports-extended.md#decision-8-validation). Check the colors, order, sides and gaps. Allow for pixel rounding at fractional sizes. Keep the checks while Preset is open using the portion still visible beside the list.
- Check continuous changes between presets. Four Right presses from 100% give 1.1×, a blank Preset and 55-unit squares.
- At 300%, narrow the window so the drawing overflows at 300% but fits at 100%. Scroll toward yellow, verify that the controls stay fixed, and switch away and back. Check the same offset returns. Press Ctrl+R and verify 100%. Zoom back to 300% in the narrow window and verify the red square starts at the left edge again. This catches a stored offset that only disappeared because the drawing fit at 100%.

Rerun other examples only where shared behavior changes. Use the existing tools and evidence conventions.

## Hands-on, evidence and handoff

Update the [workspace README](../../examples/dfx2_example_workspace/README.md) and [current UI documentation](../current/ui.md) with the implemented behavior. Include these steps for both hosts.

1. Compare the squares, spacing and caption with dfx's Viewer. Drag Zoom through its range and judge whether the drawing follows smoothly.
2. At 300%, narrow the window, scroll the drawing and switch away and back. Check that the controls stayed put and the drawing kept its place.
3. Press Ctrl+R. Verify that Viewer returns to 100% at the scroll origin and that Editor and Settings keep their values.

Append stage 7.4 to the [workspace record](../../evidence/example-ports/stage-7.md), preserving earlier evidence. Separate model results, native checks and Michael's observations. Record the builds, hashes, commands, host details, limits and untested cases.

After Linux validation, review the integrated candidate once with Terminus. Verify the findings, bring material decisions to Michael and record dispositions and affected reruns. Michael tries the Linux build and commits the candidate for native Windows validation. Hand off that revision with the commands and checklist. Review the Windows return and both hands-on passes with Michael before acceptance. Leave canon changes and subsequent increments for separate decisions.
