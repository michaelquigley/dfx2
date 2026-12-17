# Workspace

An editor, a viewer and a settings view in one window, shown one at a time. This ports the view switching of dfx's `dfx_example_workspace`. You choose a view by name or by shortcut. Each one keeps its values while another shows, because the values belong to the application.

From the repository root, `make` installs `dfx2_example_workspace` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_workspace
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. Ctrl+Q or closing the window exits 0; Ctrl+C or SIGTERM cancels and drains, then does the same.

## Bindings

| Keys | Does |
| --- | --- |
| `Ctrl+1`, `Ctrl+2`, `Ctrl+3` | Show Editor, Viewer or Settings |
| `Ctrl+R` | Reset the view that shows, and no other |
| `Ctrl+Q` | Quit |

`Ctrl+R` needs no click first. Each change of view prints a line with both IDs to stdout.

## Views

| View | Shows | `Ctrl+R` restores |
| --- | --- | --- |
| Editor | A Go sample to read, with a checkbox for line numbers | Line numbers off |
| Viewer | Four boxes, sized by the Zoom combo | 100% zoom |
| Settings | Dark mode, a volume fader and a Reset button that does the same | Dark mode on, volume 50% |

Dark mode is only a value here, as in dfx. It changes no colors.

## Combos

The workspace selector and Zoom are the same control. Click one, or Tab to it and press Enter or Space. While its list is open:

| Input | Does |
| --- | --- |
| Up, Down, Home, End | Moves the blue highlight |
| Pointing at a row | Lights it gray and changes nothing |
| Wheel or scrollbar | Scrolls the list |
| Enter or Space | Chooses the blue row |
| A click on a row | Chooses that row |
| Escape, Tab, or a click anywhere else | Closes the list and changes nothing |

A bar at the left edge marks the current choice. The open list takes all of the window's input, so shortcuts wait and a click outside only closes it.

## Differences from dfx

- **The editor is read-only.** Text editing is a later increment.
- **The viewer draws debug boxes** instead of colored rectangles, and zooms in steps of 25 points instead of continuously. Application drawing and sliders come later.
- **Settings has no username field,** and its volume is a vertical fader.
- **No menu bar yet.** The shortcuts and the selector do the switching.
- **`Ctrl+1` to `Ctrl+3` always work.** dfx registers them on whichever view is current at setup, so they stop after the first switch.

## Hands-on

1. Toggle the line numbers. Press `Ctrl+2` and choose 300% zoom, then press `Ctrl+3` and change Dark mode and the volume. Visit all three again with the selector. Each remembers its values.
2. Press `Ctrl+2`, then `Ctrl+R` without clicking: zoom returns to 100%. Choose Settings with the selector and press `Ctrl+R`: its defaults return. Editor still shows line numbers.
3. Tab to a combo. Try Enter and Space, the arrows, Home and End. Check the highlight, scrolling and choosing, then Escape and Tab. Switch to another window with the list open: it closes and nothing changes.
4. Check that the list is easy to read, stays inside a resized window and covers what is behind it. In Zoom, start at 100%, press Down and point at 150%. All three rows are easy to tell apart, and Enter chooses 125%. Open it again and try the scrollbar and the wheel: the gray row is always the one under the pointer. Click outside over a control: it takes another click to operate it.
5. Leave the window alone: it stays idle. Quit with `Ctrl+Q`. On another run, close the window.
