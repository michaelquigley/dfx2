# Dash

Four resizable edge panels around a center. This ports dfx's `dfx_example_dash`. Each part shows how much room it has, with a size label its own shortcut toggles. The application owns the panels' visibility, sizes and precedence. Every operation prints a line to stdout, and so does a change to the stored sizes.

From the repository root, `make` installs `dfx2_example_dash` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_dash
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. Ctrl+Q or closing the window ends the program; Ctrl+C or SIGTERM cancels and drains, then exits 0.

## Bindings

| Keys | Where | Does |
|---|---|---|
| `Shift+Alt+D` | each part | show or hide its size label |
| `Alt+L`, `Alt+R`, `Alt+T`, `Alt+B` | window | show or hide the left, right, top or bottom panel |
| `Alt+P` | window | swap precedence: which panels own the corners |
| `Ctrl+Q` | window | quit |

`Shift+Alt+D` goes to the focused part: click its background, or Tab to its checkbox. With no part focused it goes to the center, which is outlined while it holds that default. Focus on the toolbar counts as no part focused. Showing a panel doesn't focus it, and hiding the focused one returns the default to the center.

## Resizing

Drag the gutter beside a panel. The pointer becomes a resize cursor over it, and the grip mark lights up during the drag. A panel can grow only into room the center can spare.

When the window is too small, the center gives way first, down to 80. Then the right or bottom panel shrinks to its minimum, then the left or top one, then the rest of the center. After that the dash is cut off at its right or bottom edge. A panel never loses its stored size this way. Only a drag changes it. With the dash 450 wide, the left panel still stores 300 but shows 238. Widening the window brings back 300. If you first drag the panel smaller and then back to 238, 238 becomes its stored size.

A size debugger's resized dimension is the panel's stored size whenever there is room. The other dimension is what the checkbox leaves.

## Differences from dfx

- **Layout instead of overlap.** dfx draws child windows over each other. Here the parts share the space, with the defined shrink order above.
- **Gutters instead of corner grips.** The whole edge is the handle, and the panel no longer reserves a row for a grip.
- **Motion by elapsed time.** Panels slide for a tenth of a second whatever the frame rate. As in dfx, a moving panel is an empty face.
- **Region focus.** A panel is an action region. The center takes shortcuts only while no region is focused, as dfx's inner component did.
- **The application owns the label flag.** `Frame.SizeDebugger` has no state or shortcut; this example supplies both.
- **No `TopMargin`.** The toolbar is an ordinary row above the dash.

## Hands-on

1. Start the example. All five size labels show. Press `Shift+Alt+D`: the center's label toggles, and the center is outlined.
2. Click the left panel's background, then press `Shift+Alt+D`: only its label toggles. Repeat for right, top and bottom. Focus the left panel and click the toolbar's Right checkbox. The left panel stays, and the shortcut now toggles only the center's label.
3. `Alt+L`, `Alt+R`, `Alt+T`, `Alt+B` and the toolbar checkboxes hide and show the panels with a short slide and no content while moving. Hide the focused panel: the next `Shift+Alt+D` goes to the center.
4. Focus the left panel and press `Alt+P`. Check that the corners swap and `Shift+Alt+D` still toggles the left label. Swap back with the toolbar button and check the corners and labels. The click itself focuses the button.
5. Hover each gutter: the pointer becomes the matching resize cursor, and the arrow returns off it. Drag each gutter: the panel follows, the grip mark lights, the cursor holds outside the gutter, and the status line updates. A click without movement changes nothing. To check cancellation, hold the left gutter still and press `Alt+L`. The arrow should return before you move or release the pointer. Show the left panel again.
6. Narrow the window slowly: the center gives way, then right, then left. The center then vanishes, and the right panel is cut off. Widen it again: every panel returns to its size on the status line.
7. In a narrowed window, drag a panel in and back to its start: the other panel recovers and then returns.
8. Leave the window alone, and hover a gutter without clicking: the window stays idle. `Ctrl+Q` exits 0. Closing the window also exits 0.
