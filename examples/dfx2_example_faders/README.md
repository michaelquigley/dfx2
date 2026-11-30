# Fader gallery

Four faders over four kinds of application value, ported from the fader bank in dfx's `dfx_example_mixer`. The application keeps each value in its own units; only the call to `Frame.Fader` sees a normalized position. The conversions are small functions in `main.go`, tested in `conversions_test.go`:

| Strip | Value | Position |
| --- | --- | --- |
| Normalized | 0 to 1 | the value itself |
| Integer | 0 to 32767 | value / 32767; an edit rounds to the nearest step |
| Decibels | −60 to +12 dB | linear in dB |
| Amplitude | linear, 0 to 1 | cube taper: amplitude = position³, so half travel is 0.125 (about −18 dB) and a tenth is 0.001 (−60 dB) |

From the repository root, `make` installs `dfx2_example_faders` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_faders
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs.

## Input

- **Drag** the thumb (the handle). It moves with the pointer from where you grabbed it, with no jump; clicking the track or anywhere else on the fader does nothing.
- **Scroll** over a fader: 0.01 of travel a notch, up to raise it. Ctrl moves ten times as far and Alt a tenth; holding both cancels them. Smooth scrolling moves in proportion. Scrolling edits the fader under the pointer, leaves focus where it is, and does nothing during a drag or over anything else.
- **Keys** on the focused fader: Tab and Shift+Tab focus one, the arrows step 0.01, Page Up and Page Down 0.1, and Home and End go to the ends.

Wheel and keyboard steps move the position, before the strip's conversion, as in the dfx gallery. One notch on the integer strip is therefore about 328 steps, and on the decibel strip 0.72 dB.

## Differences from dfx

The default dfx2 fader now takes dfx's shape: a narrow filled track and a beveled pill handle with a marker line. The gallery does not port dfx's tick scales, value tooltips, right-click reset, accent-color cycling, per-fader sizes, public taper types or `FaderI`/`FaderF`. Its strips use ordinary labels, and the conversions stay in the example.

## Hands-on

1. Drag each fader by its thumb; its readout follows. The integer strip shows whole numbers, the amplitude strip its dB equivalent.
2. Click the track above and below a thumb, and beside it: nothing moves and focus stays put. Press the thumb off-center and release without moving: nothing changes. Drag from an off-center grab: the thumb does not jump to the pointer.
3. Scroll one notch over a fader: the readout moves by one step (0.010, about 328, 0.72 dB). Repeat with Ctrl and with Alt held.
4. Focus one fader with Tab, then scroll over a different fader: the scrolled one moves and the focus ring stays put. Press an arrow key: the focused one moves.
5. Drag a fader and scroll during the drag: the scroll does nothing.
6. Scroll a fader past its end: it stops at the end.
7. If a touchpad is available, scroll on it over a fader: the movement is smooth and proportional to the gesture.
8. Leave the window alone; it stays idle. Close it; the process exits 0.
