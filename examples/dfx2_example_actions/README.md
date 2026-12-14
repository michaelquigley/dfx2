# Actions

Keyboard shortcuts registered once, at setup, and routed through the focused part of the view. This ports dfx's `dfx_example_actions`. Two regions each own a counter and the same local shortcuts. The window owns Quit and a fallback reset. Buttons call the same operations as the keys, and every operation also prints a line to stdout.

From the repository root, `make` installs `dfx2_example_actions` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_actions
CGO_ENABLED=0 go run ./examples/dfx2_example_actions -region-only
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. Ctrl+Q or closing the window ends the program; Ctrl+C or SIGTERM cancels and drains, then exits 0.

`-region-only` attaches no window actions. Hiding both regions then leaves the window with no registry, and its keys go back to native handling. On Windows this is the self-hiding Alt check.

## Bindings

| Keys | Where | Does |
|---|---|---|
| `Ctrl+=`, `Ctrl+-` | each region | add or subtract one; repeats while held |
| `Ctrl+E` | each region | show or hide the region's extra button; once per press |
| `Alt+H` | each region | hide the region |
| `Ctrl+R` | each region, only while "Local Ctrl+R" is checked | reset this counter |
| `Ctrl+R` | window | reset both counters |
| `Alt+S` | window | show both regions |
| `Ctrl+Q` | window | quit |

Click a region's background, or Tab to one of its controls, to send shortcuts there; the region's outline shows which one has them. A press on a fader's track also selects the region, without moving the fader. With no region selected, only the window's shortcuts work. A disabled region action falls through to the window's: with "Local Ctrl+R" unchecked, `Ctrl+R` resets both.

## Keyboard layouts

Shortcut labels name symbols, not key positions. On a standard German keyboard, press `Ctrl+Shift+0` for `Ctrl+=`. Shift that is needed to type a digit or punctuation mark is absorbed; on a US keyboard, `Ctrl+Shift` on the `=` key types `+`, so it is not `Ctrl+=`. Letters keep Shift: `Ctrl+Shift+E` is not `Ctrl+E`. Caps Lock and Num Lock are ignored.

Shortcuts cover the main keyboard only. The numeric keypad has no shortcuts in this stage; its keys keep their existing fader behavior. On Windows, a symbol is found where the layout reports it, which is one key and Shift state per symbol. Where two main-keyboard positions produce the same symbol, the other may not trigger it. Recognized AltGr gestures, dead keys and anything held with Super or the Windows key are never shortcuts. On layouts with AltGr, Windows can't distinguish AltGr from `Ctrl+Alt` on the right Alt key; dfx2 treats it as AltGr. Windows recognizes AltGr on layouts where it types ASCII, `€` or Latin accented letters, including US-International and UK. A layout whose AltGr types only other scripts, such as Greek or Cyrillic, is not recognized, and its AltGr gestures act as `Ctrl+Alt`.

## Differences from dfx

- **Regions instead of components.** dfx attaches actions to a component, and its focus follows the component tree. dfx2 has no components. An `ActionRegion` is a keyed column in the view with a registry made at setup. Registration stays out of the view, as in dfx.
- **Repeat is opt-in.** dfx followed ImGui's repeat. Here a held key runs an action again only when the action asks for it, so `Ctrl+E` toggles once per press.
- **Enablement.** An action may have an `Enabled` predicate; when it reports false, the chord falls through to enclosing regions and then the window.
- **Window fallback.** dfx's application actions become the registry attached with `Window.SetActions`.
- **Visible focus.** The active region is outlined so the routing can be seen without logs.

## Hands-on

1. Start the example. Press `Ctrl+R`: "window: reset both". Press `Ctrl+=`: nothing, since no region is selected.
2. Click region A's background. Its outline lights up. `Ctrl+=` and `Ctrl+-` change A's count only. Click B's background and check that the same keys now change B.
3. Hold `Ctrl+=`: the count climbs at the system's repeat rate. Hold `Ctrl+E`: the extra button toggles once.
4. Leave "Local Ctrl+R" unchecked and press `Ctrl+R`: both reset. Check it and press `Ctrl+R` again: only this counter resets.
5. Press Tab from a selected region's background: focus enters its first button. Shift+Tab enters its last control. Space on a focused button does what its click does; Space and the arrow keys on a focused fader and checkbox behave as before.
6. Check that each button has the same effect as its key. Click **Hide** and leave the pointer still. A **Show** button should replace the region. Click it and check that the region returns without further input.
7. Press `Alt+H` in a region: it hides. Scroll a fader and press Tab: both still work, with no menu mode. `Alt+S` shows both again.
8. On a German layout, `Ctrl+Shift+0` acts as `Ctrl+=`.
9. Resize the window narrower and wider: the regions share the width.
10. Leave the window alone: it is idle. Switch to another window and back: the outline dims and returns.
11. `Ctrl+Q` exits 0. Start again and check that `Alt+F4` closes the window and `Alt+Space` opens the window menu where the desktop provides one.
12. With `-region-only`, hide both regions with `Alt+H`: each hides once per press, then every shortcut stops and keys go back to native handling.
