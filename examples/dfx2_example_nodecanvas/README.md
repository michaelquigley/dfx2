# Node canvas

A small signal graph to navigate, rearrange, adjust and connect. This ports most of dfx's `dfx_example_nodecanvas`: the same five nodes and four links, with selection, dragging, pan and zoom, sliders inside Filter and Gain, and links drawn between pins. The application owns the graph and applies the edits the canvas returns. Each selection, completed move, connection and reset prints a line to stdout.

From the repository root, `make` installs `dfx2_example_nodecanvas` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_nodecanvas
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. Ctrl+Q or closing the window ends the program; Ctrl+C or SIGTERM cancels and drains, then exits 0.

## Bindings

| Input | Does |
|---|---|
| Left press on a node | bring it to the front and select it; drag to move it |
| Left press on a slider | bring its node to the front and set the value there; drag to adjust it, inside or outside the node |
| `Tab`, then arrows, `Page Up`/`Page Down`, `Home`/`End` | move between sliders and adjust one |
| Drag from a pin | draw a connection to a pin of the other kind; the end snaps to the nearest one within reach |
| Left press on a link, or close to it | select it |
| Click on empty space | clear the selection |
| Middle-drag, anywhere on the canvas | pan |
| Wheel over a slider | adjust it by 1%; with Ctrl by 10%, with Alt by 0.1% |
| Ctrl+wheel elsewhere | zoom around the pointer, 25% to 150% |
| `Escape` | cancel a drag or a connection, or stop a pan |
| `Ctrl+0` | reset pan and zoom; the nodes stay where they are |
| `Ctrl+Q` | quit |

A `moved:`, `connected:` or `rejected:` line appears only on release. While you drag, the canvas is only previewing. An input takes any number of outputs, each once: drawing a connection that exists prints `rejected:`, whichever end you start from.

**Ctrl+wheel does two things.** Below 100% Filter and Gain show their values as labels, so Ctrl+wheel zooms wherever you point. At 100% the sliders appear, and over a slider Ctrl+wheel is its coarse step. Zooming that has begun goes on even if a slider comes up under the pointer. Move the pointer a little, more than six units, or click, and the slider under it takes the wheel.

## Differences from dfx

- **Declared in functions.** `Frame.NodeCanvas` takes one function for the graph and one for each node, in place of dfx's `Begin` and `End` calls.
- **The slider's caption is a label beside it.** dfx's 140-wide field keeps the links between Filter and Gain in the open. Here that takes a 140-wide column around the slider, since a slider has no width of its own to set.
- **The first zoom onto a slider keeps zooming.** dfx gives the wheel to whatever is under the pointer.
- **One node or link at a time.** Deletion, box selection, group moves, undo, fit, locked mode and the mini-map come later.
- **No hover highlight** on nodes, pins or links.
- **One notch per zoom level,** dfx's default. dfx's example asks for two.
- **Ctrl+0 resets the view,** which dfx's example does not have.

## Hands-on

1. Select a link and adjust Filter's sliders. Try Tab, the arrows, the wheel with Ctrl and Alt, and a drag that leaves the node. Check that the link stays selected. Drag Notes over part of Gain's Level slider, then try the exposed part and the covered part.
2. Pan from a slider. Zoom out over empty space to 80%. Point at Level and Ctrl+wheel up to 110% without moving the pointer. Check that Level stays put. Nudge the pointer along the slider and Ctrl+wheel again. Judge how easily you can go back to adjusting.
3. Drag from Gain's Sidechain input to Filter's output. Try Escape, then complete the connection. Repeat it in reverse: it is rejected. Judge how easily you can pick a pin and see where the connection will land, below 100% too, and whether you miss a hover cue on the pins.
4. Select the new link and move Gain. Press Ctrl+0. Check that the values, the connection and the node positions survive. Leave the window idle, then quit with Ctrl+Q.
