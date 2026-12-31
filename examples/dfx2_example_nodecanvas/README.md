# Node canvas

A small signal graph to navigate and rearrange. This ports the first part of dfx's `dfx_example_nodecanvas`: the same five nodes and four links, with selection, dragging, pan and zoom. The application owns the graph and applies the edits the canvas returns. Each selection, completed move and reset prints a line to stdout.

From the repository root, `make` installs `dfx2_example_nodecanvas` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_nodecanvas
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. Ctrl+Q or closing the window ends the program; Ctrl+C or SIGTERM cancels and drains, then exits 0.

## Bindings

| Input | Does |
|---|---|
| Left press on a node | bring it to the front and select it; drag to move it |
| Left press on a pin | bring its node to the front |
| Left press on a link, or close to it | select it |
| Click on empty space | clear the selection |
| Middle-drag, anywhere on the canvas | pan |
| Ctrl+wheel | zoom around the pointer, 25% to 150% |
| `Escape` | cancel a drag or stop a pan |
| `Ctrl+0` | reset pan and zoom; the nodes stay where they are |
| `Ctrl+Q` | quit |

A `moved:` line appears only on release. While you drag, the canvas is only previewing.

## Differences from dfx

- **Declared in functions.** `Frame.NodeCanvas` takes one function for the graph and one for each node, in place of dfx's `Begin` and `End` calls.
- **Settings are labels.** Cutoff, resonance and level only show their values. Controls inside nodes, and drawing links between pins, come in stage 8.2.
- **One node or link at a time.** Box selection, group moves, undo, fit, locked mode and the mini-map come later.
- **No hover highlight** on nodes, pins or links.
- **One notch per zoom level,** dfx's default. dfx's example asks for two.
- **Ctrl+0 resets the view,** which dfx's example does not have.

## Hands-on

1. Compare the opening graph with dfx's. Select the sidechain link, then the shorter links, without a hover cue. Is it easy to hit them? Click empty space to clear.
2. Grab Gain off-center and drag it over Source, which starts in front of Gain. Check that the grab holds, Gain comes to the front and all three of its links follow. Press Escape during a drag: Gain goes back. Then complete a move.
3. Pan from over a node and from the background. Zoom toward a pin. Judge the sensitivity, whether text is readable at 25%, and the drawing at 150%. Try a touchpad if you have one.
4. Press Ctrl+0: the view resets and the node you moved stays put. Leave the window idle, then quit with Ctrl+Q.
