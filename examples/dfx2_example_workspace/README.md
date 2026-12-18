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

`Ctrl+R` needs no click first. All of these wait while you edit text: press Escape first, or Enter in Username. Each change of view prints a line with both IDs to stdout.

## Views

| View | Shows | `Ctrl+R` restores |
| --- | --- | --- |
| Editor | A Go sample to edit, and a line and byte count under it that a checkbox hides | The count, never the text |
| Viewer | Four boxes, sized by the Zoom combo | 100% zoom |
| Settings | Dark mode, a volume fader, a Reset button that does the same, and a username | Dark mode on, volume 50%, both names `user` |

Dark mode is only a value here, as in dfx. It changes no colors. Username is a draft: "Signed in as" follows it only when you press Enter.

## Editing text

Click in a field or Tab to it. The usual keys work in both: arrows, Home and End, with Ctrl for words and the whole text and Shift to select; Ctrl+A, C, X and V; Ctrl+Z, and Ctrl+Shift+Z or Ctrl+Y. Drag to select, and double-click for a word.

| Key | Username | Editor |
| --- | --- | --- |
| Tab into it | Selects the name | Keeps the caret where it was |
| Enter | Applies the name and leaves the field | Starts a new line |
| Tab, Shift+Tab | Moves to another control | The same; it types no tab |
| Escape | Leaves the field and keeps the draft | The same |

The editor does not wrap lines. It scrolls both ways, and typing brings the caret back into view. Switching views keeps the text but not the caret or the undo history.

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

- **Escape keeps the text.** In dfx it restores what the field held when editing began. Here it is also the way back to the shortcuts.
- **The username has a draft and a submitted value,** where dfx has one.
- **A checkbox hides the statistics,** so that Editor has something of its own for `Ctrl+R` to restore.
- **The viewer draws debug boxes** instead of colored rectangles, and zooms in steps of 25 points instead of continuously. Application drawing and sliders come later.
- **The volume is a vertical fader.**
- **No menu bar yet.** The shortcuts and the selector do the switching.
- **`Ctrl+1` to `Ctrl+3` always work.** dfx registers them on whichever view is current at setup, so they stop after the first switch.

## Hands-on

1. Turn the statistics off. Press `Ctrl+2` and choose 300% zoom, then press `Ctrl+3` and change Dark mode and the volume. Visit all three again with the selector. Each remembers its values.
2. Press `Ctrl+2`, then `Ctrl+R` without clicking: zoom returns to 100%. Choose Settings with the selector and press `Ctrl+R`: its defaults return. Editor's statistics are still off.
3. In Settings, Tab into Username and type over the selected name. Leave by Tab, then by Escape: the draft stays and "Signed in as" does not change. Type another name and press Enter: it does. Click Reset, go back to Username and press `Ctrl+Z`: both names stay `user`.
4. In Editor, click between letters, double-click a word, extend the selection with Shift and type over it. Undo and redo. Check the I-beam and the steady caret, and that the selection turns gray when you switch to another window.
5. Cut a word with an accent in it, paste it into another program, then come back and undo the cut. Paste several lines of indented code from elsewhere. Narrow the window and scroll both ways. Drag a selection past an edge and hold it there. Scroll away and type.
6. While editing, press `Ctrl+2`, `Ctrl+R` and `Ctrl+Q`: nothing happens. Press Escape, switch away and back, and press `Ctrl+R`: the text is all there.
7. If you have them, try dead keys, AltGr and an input method with candidates. Confirming with Enter must not submit the username or add a line. Cancel a composition with Escape, and click another field in the middle of one.
8. Tab to a combo. Try Enter and Space, the arrows, Home and End, then Escape and Tab. Check hover, the scrollbar and the wheel in Zoom. Switch to another window with the list open: it closes and nothing changes.
9. Leave the window alone, once with the caret in a field: it stays idle. Quit with `Ctrl+Q`. On another run, close the window.
