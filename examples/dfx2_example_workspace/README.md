# Workspace

An editor, a viewer and a settings view in one window, shown one at a time. This ports the view switching of dfx's `dfx_example_workspace`. You choose a view by name, by shortcut or from the menu. Each one keeps its values while another shows, because the values belong to the application.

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
| `F10` | Enter or leave the menu bar |

`Ctrl+R` needs no click first. All of these wait while you edit text: press Escape first, or Enter in Username. Each change of view prints a line with both IDs to stdout.

## Menus

| Menu | Rows |
| --- | --- |
| File | Exit, the same action as `Ctrl+Q` |
| Workspace | Editor, Viewer and Settings, with the current one checked; the current view's own row; and Reset, the same action as `Ctrl+R` |
| Help | About, which prints the current view's ID and name to stdout |

The current view's own row is Show statistics in Editor, a Zoom submenu with Preset's eleven choices in Viewer, and Dark mode in Settings. Each shows and changes the same value as the control, however the view was chosen. Zoom checks a preset only when the zoom is exactly that.

Click a heading and then a row, or press the heading, drag to a row and release. With the keyboard, F10 enters at File, the arrows, Home and End move, Enter or Space chooses and Escape backs out one level. An open menu takes all of the window's input, and a click outside only closes it. Reset leaves the editor's text alone here too. The [menu documentation](../../docs/current/ui.md#menus) has the full rules.

## Views

| View | Shows | `Ctrl+R` restores |
| --- | --- | --- |
| Editor | A Go sample to edit, and a line and byte count under it that a checkbox hides | The count, never the text |
| Viewer | dfx's four colored squares, drawn by the application and sized by one zoom factor that the Preset combo and the Zoom slider share | 1×, which Preset shows as 100%, and the drawing scrolled back to its start |
| Settings | Dark mode, a Volume slider in percent, a Reset button that does the same, and a username | Dark mode on, volume 50, both names `user` |

Dark mode is only a value here, as in dfx. It changes no colors. Username is a draft: "Signed in as" follows it only when you press Enter.

## Editing text

Click in a field or Tab to it. The usual keys work in both: arrows, Home and End, with Ctrl for words and the whole text and Shift to select; Ctrl+A, C, X and V; Ctrl+Z, and Ctrl+Shift+Z or Ctrl+Y. Drag to select, and double-click for a word.

| Key | Username | Editor |
| --- | --- | --- |
| Tab into it | Selects the name | Keeps the caret where it was |
| Enter | Applies the name and leaves the field | Starts a new line |
| Tab, Shift+Tab | Moves to another control | The same; it types no tab |
| Escape | Leaves the field and keeps the draft | The same |

The editor does not wrap lines. It scrolls both ways, and typing brings the caret back into view. Switching views keeps the text and resets the editor's scroll position, caret, selection and undo history.

## Zoom

The squares are 50 units a side at 1×, from 0.5× to 3×, always 10 apart. Red, green, blue and yellow run left to right on one [canvas](../../docs/current/ui.md#canvas), with a caption under them that gives the zoom in percent. Both scroll together, sideways too, under the controls: narrow the window at 300% and the scrollbar appears. Viewer keeps where you scrolled while you visit another view. Preset lists 50% to 300% in steps of 25 points; the Zoom slider moves through everything between. Both edit the same factor, and each follows the other at once. Between presets Preset is blank: 1.000025× shows as `1` on the slider but is not 100%. A value stays exact as you leave the view and come back.

## Sliders

Zoom and Volume are the same control: a field with a thumb and the value over it, to at most four decimal places.

| Input | Does |
| --- | --- |
| A click on the track | Puts the thumb's center there at once, and drags from there |
| Dragging the thumb | Moves it from where you grabbed it; a click without moving changes nothing |
| Wheel over the field | 1% of the range a notch, without moving focus |
| Ctrl+wheel, Alt+wheel, Ctrl+Alt+wheel | 10%, 0.1% and 1% |
| Left and Right, Up and Down | 1% of the range |
| Page Up, Page Down | 10% |
| Home, End | The minimum and the maximum |

So one notch moves Zoom by 0.025× and Volume by 1, and one Alt notch from the defaults shows `1.0025` and `50.1`. The drag keeps going outside the field and the window, and the keys and the wheel do nothing during it.

## Combos

The workspace selector and Preset are the same control. Click one, or Tab to it and press Enter or Space. While its list is open:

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
- **The squares scroll under Preset and Zoom,** as in dfx, which draws them in a child window. Here the caption gives the zoom as a percentage with two decimals rather than dfx's `1.0x`, so the value between presets is visible.
- **Zoom keeps a preset list** beside dfx's continuous slider, so the example still has a list long enough to scroll.
- **There is no Ctrl+click to type a slider's value,** and no vertical slider yet.
- **The Workspace menu also has the view's own row and Reset,** where dfx's has only the three views. The rows run the registered actions, so each command and its shortcut are written once.
- **`Ctrl+1` to `Ctrl+3` always work.** dfx registers them on whichever view is current at setup, so they stop after the first switch.

## Hands-on

1. Turn the statistics off. Press `Ctrl+2` and choose 300% in Preset, then press `Ctrl+3` and change Dark mode and the volume. Visit all three again with the selector. Each remembers its values.
2. Press `Ctrl+2`, then `Ctrl+R` without clicking: zoom returns to 1× and Preset to 100%. Choose Settings with the selector and press `Ctrl+R`: its defaults return. Editor's statistics are still off.
3. In Settings, Tab into Username and type over the selected name. Leave by Tab, then by Escape: the draft stays and "Signed in as" does not change. Type another name and press Enter: it does. Click Reset, go back to Username and press `Ctrl+Z`: both names stay `user`.
4. In Editor, click between letters, double-click a word, extend the selection with Shift and type over it. Undo and redo. Check the I-beam and the steady caret, and that the selection turns gray when you switch to another window.
5. Cut a word with an accent in it, paste it into another program, then come back and undo the cut. Paste several lines of indented code from elsewhere. Narrow the window and scroll both ways. Drag a selection past an edge and hold it there. Scroll away and type.
6. While editing, press `Ctrl+2`, `Ctrl+R` and `Ctrl+Q`: nothing happens. Press Escape, switch away and back, and press `Ctrl+R`: the text is all there.
7. If you have them, try dead keys, AltGr and an input method with candidates. Confirming with Enter must not submit the username or add a line. Cancel a composition with Escape, and click another field in the middle of one.
8. Tab to a combo. Try Enter and Space, the arrows, Home and End, then Escape and Tab. Check hover, the scrollbar and the wheel in Preset. Switch to another window with the list open: it closes and nothing changes.
9. In Viewer, click Zoom's track, then grab the thumb off-center and drag through several presets: the number stays legible and the squares follow. Pick a preset, move off it, switch views and come back: the same zoom.
10. On Zoom, use the arrows, Page Up and Page Down, Home and End. Open Preset, scroll its list and click the workspace selector: only Preset's list closes.
11. From each default try plain, Ctrl, Alt and Ctrl+Alt wheel movement over Zoom and Volume. One Alt notch up shows `1.0025` or `50.1`. Scrolling leaves keyboard focus where it was.
12. In Settings, edit Volume and Username. Try Reset, and `Ctrl+R` when not editing text. Revisit Viewer, resize the window, then leave it idle and close it.
13. Leave the window alone, once with the caret in a field: it stays idle. Quit with `Ctrl+Q`. On another run, close the window.
14. Compare the squares, their spacing and the caption under them with dfx's Viewer. Drag Zoom through its whole range: the drawing follows smoothly, the squares stay square and the gaps stay even.
15. In Viewer at 300%, narrow the window until the drawing no longer fits. Scroll it sideways with the scrollbar and with Shift and the wheel: Preset and Zoom stay put. Switch to another view and back: the drawing is where you left it.
16. Press `Ctrl+R` in Viewer: 100%, with the drawing back at its start. Editor and Settings keep their values.
17. In the menus, choose rows by clicking and by dragging from the heading. Sweep across the headings with a list open. In Viewer, travel diagonally from Zoom across Reset into one of the lower presets. Is the submenu easy to reach and keep open?
18. Shorten and narrow the window. Open Zoom and use its scrollbar, the wheel and the keyboard. Check where the lists go, that they read well, the checkmarks, and that nothing is checked with the slider between presets.
19. Change each view's option from its control and from the menu: both always agree. Switch views by menu, selector and shortcut. Choose Reset in each view.
20. Enter with `F10`, go through the menus by keyboard and back out with Escape. Switch to another window with a menu open: it closes and nothing runs.
21. Click in the editor, then click Workspace and go down to Show statistics. Hold Space long enough to repeat, release it and type. The statistics change once, the hold adds no spaces and typing works.
22. In Settings, type another Username without pressing Enter. Click Workspace and choose Dark mode with Enter. Dark mode changes, the draft stays and "Signed in as" keeps the old name. If you have an input method, repeat with an unfinished composition: clicking Workspace cancels it, Enter changes Dark mode once and typing goes on in Username.
