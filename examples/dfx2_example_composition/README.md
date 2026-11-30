# Composition example

A sidebar and a row of counter panels, composed from ordinary Go functions over application-owned state. It ports the behavior of dfx's `dfx_example_composition`, `dfx_example_layout` and `dfx_example_custom_component` without their component hierarchy: `view`, `sidebar` and `panelView` in `main.go` are plain functions that take a `*ui.Frame` and the state they draw.

From the repository root, `make` installs `dfx2_example_composition` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_composition
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs.

## What it shows

- **Stable identity.** Each panel is drawn inside `Scope` with its model ID, so its checkbox and buttons keep focus and gestures when the panels are reordered. The sidebar's select buttons use the same IDs under their own `sidebar` scope.
- **Application state stays the application's.** Counts, description visibility and the selection live in the model. A removed panel keeps its count and can stay selected; Restore brings it back with both. The framework forgets a removed panel's interaction state, so focus is not restored with it.
- **Record controls before what they change.** dfx2 calls the view once per frame. The sidebar comes before the panels, so selection and structural actions apply before the panels are recorded. Inside a panel, the checkbox comes before the description it shows or hides, and the buttons before the count. The checkbox is independent of Add: the example does not require chronological delivery across different control kinds within one evaluation.
- **One follow-up frame when that order cannot hold.** Up, Down, Remove and Restore change the sidebar's own list, which is already recorded above them. When one of them acts, the view reports it and the draw function calls `Invalidate` once, so the change appears completely without further input.
- **Measured rows and columns.** The sidebar has a fixed width. The panels share the rest as flexible columns with a minimum width; their text wraps as the window narrows, and below the minimum the row clips at the window edge.

## Differences from dfx

The dfx examples' text field, combo box, color picker and menu bar are not ported; they would introduce capabilities this stage does not have. ImGui's cursor placement, `SameLine` and `SetNextItemWidth` have no counterpart: rows, columns, `Width`, `MinWidth` and `Flex` express the layout instead. Keyboard actions registered on components become focused button activation: Tab and Shift+Tab traverse the controls, and Space activates the focused one.

## Hands-on

1. Click Add 1 in two panels and confirm each count changes on its own. Toggle "Show description": only that panel's description changes; Add 1 still adds one.
2. Select Beta in the sidebar, then press Up: Beta moves first in both the sidebar list and the panel row, with no further input. Press Down to move it back.
3. Remove Beta: its select button and panel disappear at once, and the sidebar reads "Selected: Beta (removed)". Press Restore: Beta returns at the end with its count and still selected.
4. Tab through the controls: sidebar buttons, then each panel's checkbox, Add and Reset, in recorded order. Space activates the focused button.
5. Hold Space on a focused button, press Tab while holding, and release: nothing activates. A fresh Space press then activates the newly focused button once.
6. Narrow the window: the panel text wraps, and when the panels reach their minimum width the row clips at the right edge. Widen it again.
7. Close the window; the process exits 0.
