# Meter gallery

Mono, stereo and eight-channel groups of the framework's horizontal level meter, ported from the behavior of dfx's `dfx_example_vumeter`. An application-owned synthetic feed drives them; Pause stops it and Drop lowers its levels so the peaks can be seen falling.

From the repository root, `make` installs `dfx2_example_meters` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_meters
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. Closing the window ends the program; Ctrl+C or SIGTERM cancels and drains, then exits 0.

## How it works

- **The feed is the application's.** `feed.go` samples dfx's gallery signals, sums of sines at different rates and phases with occasional full-scale peaks, from monotonic elapsed time at 30 Hz. Each sample becomes an immutable snapshot published under a mutex, followed by the window's `Invalidate`. The window owns the feed's task, so closing it cancels the feed.
- **Pause stops the feed, not just its output.** The task stops its ticker and blocks until Resume or cancellation, so a paused window gets no wakeups from it. Each meter's retained peak then finishes falling at the framework's 0.5 per second, and the window goes idle. Resume samples at once for the current elapsed time; ticks missed while paused are never replayed.
- **Drop scales new levels to 12%.** Levels fall at once, and each meter's peak line falls back to them at 0.5 per second. While paused, Drop takes effect on resume.
- **The view only reads.** It takes one snapshot per frame. The controls come before the status line, so a change shows in the same frame. Each meter is keyed by its group and channel, so its peak belongs to that channel.

The levels are synthetic normalized values in [0, 1], not audio, and the peak behavior is the framework meter's existing linear fall. Neither is Sessionmixer's production metering or ballistics.

## Differences from dfx

dfx's gallery draws vertical, segmented meters with selectable display modes, adjustable size, peak hold and decay, clip indicators, collapsible panels and two waterfall histories. dfx2 has one horizontal meter with a fixed linear peak fall, so this port keeps the groups, the independent channels, the occasional peaks and Pause. It adds Drop to make the peak fall visible. Meter width follows the window instead of a size slider.

## Hands-on

1. Watch the meters: every channel moves on its own, with occasional full-scale peaks marked by the peak line.
2. Check Drop levels: every level falls at once, and each peak line falls back to it over a second or two. Uncheck it: the levels return.
3. Check Pause: the levels freeze. Any peak above its level finishes falling, then nothing moves and the window is idle. Uncheck it: the levels continue from the current moment, with no fast-forward.
4. Tab to the checkboxes and toggle them with Space.
5. Resize the window: the meters stretch and shrink with it, and the status line wraps.
6. Close the window; the process exits 0.
