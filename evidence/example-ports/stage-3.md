# Example ports stage 3: meter gallery

Stage 3 of the [work order](../../docs/future/example-ports-work-order.md) is committed as `c9932e2`, built from `d048366`, where stage 2 is accepted. It adds `examples/dfx2_example_meters` and no framework change. Terminus `0c3c5d3a8f0f` is clean; Michael reported both the Linux and Windows hands-on auditions looked good. Stage 3 is accepted on that evidence, with return record `58c17fa`; no Windows-host automated test results were supplied.

Host: Linux 7.0.0-44-generic amd64, Go 1.27.4, GTK 3.24.52, Cairo 1.18.4, GNOME Shell 50.1 (nested, headless). Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

## What was added

- **`feed.go`:** the application's synthetic level source.
  - It samples dfx's `dfx_example_vumeter` signals from monotonic elapsed time at 30 Hz: sums of sines per channel, with occasional full-scale peaks.
  - Each sample is an immutable snapshot published under a mutex, then the window's `Invalidate`.
  - Paused, the task stops its ticker and blocks on a one-slot control channel or cancellation. Resuming samples once at once, for the current elapsed time.
  - Drop scales newly sampled levels to 12%.
- **`main.go`:**
  - The window owns the feed task, through `ui.Window.Go`.
  - The view reads one snapshot per frame and draws Pause and Drop checkboxes, then a status line, then Mono, Stereo and Eight-channel groups. Each meter sits in a flexible column beside a fixed label column, keyed by group and channel scopes.
  - The cancellation-only exit check is the same local copy the other new examples use.
- **Build:** the README and `make clean` entry; the default `make` installs the command. The root README's clean inventory names it.

## Decisions made while building

- **The pause blocks instead of filtering ticks.** The synthetic mixer's sampler keeps its ticker running while paused; this feed may not wake while paused, per the work order. The pause test fails against that mixer-style loop (90 ticks during a 100 ms pause).
- **Drop is a checkbox, not a timed button.** It holds the drop for as long as you want to watch the peaks fall. It changes only levels sampled from then on, so while paused it waits for resume; Pause freezes the snapshot.
- **The levels are dfx's formulas,** including their clamping. Several bank channels can sit at zero together, as in dfx. "Distinct" therefore means each channel follows its own course, which the test checks over a minute of samples.
- **No framework change and no meter test.** The existing `ui` meter tests cover the retained peak, its 0.5-per-second linear fall and its animation requests, and the audition showed nothing the example needed beyond them.

## Automated checks

- **Gates:** `go test ./... -count=1`, `go vet ./...`, Windows vet, and Windows cross-builds of all seven examples pass.
- **`feed_test.go`:**
  - **Pause and resume:** on a controllable clock with a 1 ms tick, pausing stops both publication and ticker deliveries. Resuming after ten paused seconds publishes exactly one snapshot, for the new elapsed time, then ticks again.
  - **Close:** cancellation ends the task within the guard both while running and while paused, and nothing is published afterwards.
  - **Levels:** over 600 sample times every level is in [0, 1], every dropped level is at most 12%, and no two of the eleven channels follow the same series.
  - **Shutdown:** `shutdown_test.go` is shared with the other new examples.
- **Race check:** `CGO_ENABLED=1 go test -race ./examples/dfx2_example_meters -count=3` passes. That covers the snapshot, controls and wake channel shared between the feed task and the test goroutine standing in for the view. It is a targeted run, not a stress campaign.

## Native Linux audition

[`linux/meters_drive.py`](linux/meters_drive.py) runs inside the nested GNOME Shell from `synthetic-mixer/linux/controls_drive.py --exec`, on Wayland at scale 1. The gallery binary is `9b99a08d…`, reproduced from the final tree. Input is the shell's virtual keyboard, not a physical device. The example has no hooks: the driver finds each meter band by its track and zone colors and reads its level and peak from the band's middle row. [`linux/stage-3`](linux/stage-3/) holds `summary.json` and screenshots. All 12 checks pass.

| Check | Result |
| --- | --- |
| Eleven meters drawn, in six samples | 11 each time |
| Channels move independently | all 11 moved; no two identical series |
| Drop lowers every level at once | all at most 0.13 of the width |
| Raised peaks fall at the meter's rate | three peaks still above their levels, each at 0.51 per second, over 0.64 s between shot starts |
| Pause freezes the levels | within one pixel; a peak line crossing a fill edge shades a pixel |
| Peaks finish falling while paused | one peak fell from 0.46 to 0.17 after the pause |
| Paused window settles | after 2.5 s, zero CPU ticks over 3 s and identical screenshots |
| Resume | levels move again |
| Undrop | levels above 0.4 return |
| Running is not idle | more than one CPU tick in 1 s, so the idle check can fail |
| Resize | meter width 320, 520 and 860 px at window widths 360, 560 and 900 |
| Close | exit 0, empty stderr |

The checkboxes were toggled by keyboard only: Tab, Shift+Tab and Space. No pointer click was exercised.

**From the screenshots:** the first frame catches both stereo channels at full scale together, as dfx's formulas produce near the start. The meter bar sits at the top of its row while the channel label is taller, so the two are not centered on each other. `Row` has no cross-axis alignment; this is an observed layout gap, not something this stage changes.

## Not covered

- **Windows automated checks:** no Windows-host suite or vet results were supplied. Michael reported that everything looked reasonable in the native Windows hands-on audition on 2026-11-30; no instrumented measurements or device details accompanied the report.
- **Manual measurements:** Michael reported the Linux hands-on checklist looked good on 2026-11-30, with no issue raised. This is an operator report, not an instrumented run; device details and timing were not recorded.
- **Linux configurations:** X11, scaled displays and device-specific coverage were not established by the recorded runs or the manual report.
- **Long runs:** none; the feed's elapsed-time sines are not checked over hours.

## Review status

Terminus `0c3c5d3a8f0f`, using the project rubric over all 26 changed paths with ten qualities selected, is **clean**: no findings, and coverage found no uncovered files. The text-data/cache quality was not selected; this stage changes no text code. Michael reported both the Linux and Windows hands-on auditions looked good. Stage 3 is accepted on that evidence, with return record `58c17fa`; no Windows-host automated test results were supplied.
