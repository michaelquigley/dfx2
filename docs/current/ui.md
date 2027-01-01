# UI content

The accepted [synthetic-mixer arc](../../evidence/synthetic-mixer/stage-4.md) provides windows whose content is an immediate-mode view drawn by the framework, with measured rows and columns, labels, keyed animated meters, faders and checkboxes, CPU rendering and pure-Go text. Linux/amd64 presents it through GTK and has passed native auditions, including real pointer and keyboard input. Windows/amd64 presents it through GDI and passed [native automated and manual auditions](../../evidence/synthetic-mixer/windows/results.md) of stage 2's presentation on Windows 10 over Remote Desktop, including progress during size/move loops, large images, lock and disconnect/reconnect. Windows input and controls passed the [stage 3 native matrix](../../evidence/synthetic-mixer/windows/stage-3/results.md), 10/10, and Michael reported no problems in the testable manual steps. After correcting two test-barrier defects, the [return audition](../../evidence/synthetic-mixer/windows/stage-3/return-results.md) passed the original regression runners with all test gates enabled: 17 mixer and 9 foundation cases. Michael also confirmed the Linux controls manual audition looked fine. The [paragraph-key return](../../evidence/synthetic-mixer/windows/stage-3/paragraph-key-results.md) validates the shared text-cache correction with the original gates and controls matrix passing. Stage 3 was accepted at `27e0c4e`. Stage 4, accepted at `d6b94f9`, builds the [synthetic mixer](#the-synthetic-mixer) on this surface; it adds no public API. Its Linux automated audition has passed, and Michael reported that the Linux hands-on checklist worked well. Windows automated and manual validation also passed; its CPU timing figures are unusable on the tested host. The two input-deferral corrections made after that return have portable regression and cross-build coverage, without repeated native auditions. Linux scale-2 CPU variance remains unexplained and establishes neither a regression nor its absence. Actual Windows DPI transitions remain untested; native cleanup-failure handling is exercised with injected calls only. The [stage 1](../../evidence/synthetic-mixer/stage-1.md), [stage 2](../../evidence/synthetic-mixer/stage-2.md), [stage 3](../../evidence/synthetic-mixer/stage-3.md) and [stage 4](../../evidence/synthetic-mixer/stage-4.md) records hold the commands, native coverage and limits.

`Frame.Button` and the [counter](../../examples/dfx2_example_counter/README.md) and [composition](../../examples/dfx2_example_composition/README.md) examples are stage 1 of the representative example-ports arc. Stage 1 is accepted with its recorded limits after portable tests, a [Linux native audition](../../evidence/example-ports/stage-1.md), and Michael’s Linux and Windows hands-on passes. No Windows-host automated test results were supplied.

Stage 2 adds wheel editing, dfx's fader appearance and the [fader gallery](../../examples/dfx2_example_faders/README.md). It has portable tests and a [Linux native audition](../../evidence/example-ports/stage-2.md); Michael’s Linux hands-on recheck of thumb-only dragging passed, and confirmatory Terminus `bc230c99554c` is clean. The Windows return validated the Alt/menu stoppage fix with native before/after traces in the gallery and mixer, a clean mixer run, and Michael’s reported hands-on recheck. Return Terminus `9cd33ee6872e` is clean. Automated Windows input was synthetic in a Windows 10 Remote Desktop session; optional device and display coverage is not implied. The [stage record](../../evidence/example-ports/stage-2.md) retains the validation limits and accepted deferrals. Michael accepted stage 2 on 2026-11-30, after the Linux and Windows auditions and the Alt/menu fix (`51333b3`, return records `d048366`), with those limits and deferrals.

Stage 3 adds the [meter gallery](../../examples/dfx2_example_meters/README.md), with no framework change: it composes the existing `Meter`, layout, labels and checkboxes over an application-owned synthetic feed. It has portable tests, a [Linux native audition](../../evidence/example-ports/stage-3.md) and a clean Terminus review; Michael reported that the Linux and Windows hands-on auditions looked good. Stage 3 is accepted with those coverage limits (`c9932e2`, return record `58c17fa`). No Windows-host automated results were supplied.

Stage 4 adds keyboard [actions](#actions) and the [actions example](../../examples/dfx2_example_actions/README.md). The [stage 4 record](../../evidence/example-ports/stage-4.md) covers portable tests, modeled key mapping, native runs on Wayland, XWayland and Windows, and hands-on checks on both hosts. Stage 4 is accepted with the recorded keyboard layout limits and review dispositions.

Stage 5 adds resizable [dash panels](#dash), `Frame.SizeDebugger`, backend-owned resize cursors and the [dash example](../../examples/dfx2_example_dash/README.md). The corrected candidate passed [native checks](../../evidence/example-ports/stage-5.md) on Wayland, XWayland and Windows, including a two-window cursor test on Windows. Michael reported no problems in either hands-on pass. Stage 5 is accepted with its recorded coverage limits and review dispositions.

Stage 6 adds [scroll areas](#scroll-areas), the [tree](#tree), sideways wheel movement, native double-clicks and the [file tree example](../../examples/dfx2_example_filetree/README.md), and restores sideways scrolling to the fader gallery. The [stage 6 record](../../evidence/example-ports/stage-6.md) covers portable tests, modeled backend tests and native runs on Wayland, XWayland and [Windows](../../evidence/example-ports/stage-6.md#windows-results). Michael completed both examples’ hands-on checklists on Linux and Windows. Stage 6 is accepted with its recorded coverage limits and review dispositions.

Stage 7.1 adds the [combo](#combo), the [workspace](#workspace) and the [workspace example](../../examples/dfx2_example_workspace/README.md). The [stage 7 record](../../evidence/example-ports/stage-7.md) covers portable tests, native runs on Wayland, XWayland and [Windows](../../evidence/example-ports/stage-7.md#windows-results), and Michael’s hands-on reports on both hosts. Michael accepted stage 7.1 on 2026-12-17 with its recorded limits and review dispositions.

Stage 7.2 adds [text fields](#text-fields), native text input and the clipboard, and makes the workspace example's Settings and Editor editable. The [stage 7 record](../../evidence/example-ports/stage-7.md#stage-72-text-entry-and-editing) covers portable tests, modeled backend tests, native runs on Wayland, XWayland and [Windows](../../evidence/example-ports/stage-7.md#windows-results-72), and Michael's hands-on reports on both hosts. Michael accepted stage 7.2 on 2026-12-18 with its recorded limits and review dispositions; display scaling on Windows stays untested for this stage.

Stage 7.3 adds the horizontal [slider](#controls-and-input). In the workspace example, Viewer's Zoom slider and Preset combo share one zoom factor. Settings shows Volume in percent. The [stage 7 record](../../evidence/example-ports/stage-7.md#stage-73-horizontal-sliders-and-continuous-zoom) covers portable tests, native runs on Wayland, XWayland and [Windows](../../evidence/example-ports/stage-7.md#windows-results-73), and Michael's [hands-on checks](../../evidence/example-ports/stage-7.md#hands-on-73) on both hosts. Michael accepted stage 7.3 on 2026-12-18 with the [recorded limits](../../evidence/example-ports/stage-7.md#known-limits-73) and [review dispositions](../../evidence/example-ports/stage-7.md#review-status-73).

Stage 7.4 adds the [canvas](#canvas), a passive surface for application drawing. In the workspace example, Viewer draws dfx's four colored squares on one canvas in a scroll area under Preset and Zoom. Michael accepted [stage 7.4](../../evidence/example-ports/stage-7.md#stage-74-custom-drawing) on 2026-12-28 after the portable checks, [Linux](../../evidence/example-ports/stage-7.md#native-linux-runs-74) and [Windows](../../evidence/example-ports/stage-7.md#windows-results-74) runs and [both hands-on passes](../../evidence/example-ports/stage-7.md#hands-on-74), with the [recorded limits](../../evidence/example-ports/stage-7.md#known-limits-74) and [review dispositions](../../evidence/example-ports/stage-7.md#review-status-74).

Stage 7.5 adds the framework-drawn [menu bar](#menus). File, Workspace and Help complete the [workspace example](../../examples/dfx2_example_workspace/README.md#menus). Michael accepted [stage 7.5](../../evidence/example-ports/stage-7.md#stage-75-menus) and the workspace port on 2026-12-29 after the portable checks, [Linux](../../evidence/example-ports/stage-7.md#native-linux-runs-75) and [Windows](../../evidence/example-ports/stage-7.md#windows-results-75) runs and [both hands-on passes](../../evidence/example-ports/stage-7.md#hands-on-75), with the [recorded limits](../../evidence/example-ports/stage-7.md#known-limits-75) and [review disposition](../../evidence/example-ports/stage-7.md#review-status-75).

Michael accepted [stage 8.1](../../evidence/example-ports/stage-8.md) on 2026-12-31, covering [node canvas](#node-canvas) navigation, selection and dragging in the [example](../../examples/dfx2_example_nodecanvas/README.md). The record includes native runs on Wayland, XWayland and Windows, [both hands-on passes](../../evidence/example-ports/stage-8.md#hands-on-81) and the [review dispositions](../../evidence/example-ports/stage-8.md#review-status-81). [Stage 8.2](../../evidence/example-ports/stage-8.md#stage-82-controls-and-connections) adds controls inside nodes and drawing connections. Michael completed his Linux hands-on pass. Windows validation and acceptance remain open.

The [runtime contract](runtime.md) still governs lifetime, threads, posting, failure and shutdown. This document covers only what UI content adds.

## Programming model

```go
err := dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
	w, err := ui.Open(app, dfx2.WindowOptions{Title: "Levels", Width: 560, Height: 260}, func(f *ui.Frame) {
		s := source.Snapshot() // application-owned, synchronized state
		f.Label(fmt.Sprintf("Level %.1f dB", s.DB))
		f.Meter("level", s.Level) // normalized [0, 1]
	})
	if err != nil {
		return err
	}
	// A worker publishes new samples, then requests a frame from any goroutine.
	return app.Go("sampler", func(ctx context.Context) error { return source.Run(ctx, w.Invalidate) })
})
```

`ui.Open(app, options, draw)` creates a window on the UI thread under `App.NewWindow`'s rules: creation failures are returned and latched as application failures. `ui.Window` forwards `Close`, `Context`, `Done`, `SetTitle`, `Post` and `Go` with their documented thread rules and adds `Invalidate`, [`SetActions`](#actions) and [`SetMenuBar`](#menus). It exposes no native handles.

A view with controls nests containers and scopes around them:

```go
func (m *Mixer) Draw(f *ui.Frame) {
	f.Row(ui.Layout{Gap: 12}, func(f *ui.Frame) {
		for _, ch := range m.Snapshot() {
			f.Scope(ch.ID, func(f *ui.Frame) {
				f.Column(ui.Layout{Width: 120, Gap: 8}, func(f *ui.Frame) {
					f.Label(ch.Name)
					f.Meter("level", ch.Level)
					if gain, changed := f.Fader("gain", ch.Gain); changed {
						m.SubmitGain(ch.ID, gain)
					}
					if muted, changed := f.Checkbox("mute", "Mute", ch.Muted); changed {
						m.SubmitMute(ch.ID, muted)
					}
				})
			})
		}
	})
}
```

The application owns its domain values and composes the view with ordinary Go functions; there is no component base type or framework state container. A `*ui.Frame` is valid only during the draw call.

- `Row(layout, body)` and `Column(layout, body)` place their body's widgets along one axis.
- `ActionRegion(key, layout, actions, body)` is a keyed column that also scopes its body's identities and routes keyboard shortcuts through a registry made at setup; see [Actions](#actions).
- `Scope(key, body)` names its body's widgets and adds no layout. A widget's identity is the path of its enclosing scope keys and its own, so a key containing `/` cannot pass for a nested path. Sibling scopes and widgets share one key space, and rows and columns are transparent to it.
- `Label(text)` records stateless text.
- `Meter(key, level)` records a display-only meter; it reports no changes.
- `Fader(key, value)` and `Checkbox(key, label, value)` return the value to use from now on and whether the user changed it.
- `Slider(key, label, value, min, max)` does the same in the application's own units, mapped linearly from `min` at the left to `max` at the right.
- `Button(key, label)` reports whether the user activated it. It holds no application value.
- `Scroll(key, layout, position, body)` and `ScrollXY` record a [scroll area](#scroll-areas) over an application-owned position.
- `Tree(key, layout, tree)` records an application-owned [tree](#tree).
- `Combo(key, label, current, items)` returns the index to use from now on and whether the user chose another; see [Combo](#combo).
- `Input(key, label, value)` and `InputMultiline(key, layout, value)` return the text to use from now on and whether the user changed it, and `InputWithSubmit` also reports Enter; see [Text fields](#text-fields).
- `Workspace(key, layout, workspace)` records the current view of an application-owned [workspace](#workspace).
- `Canvas(layout, draw)` records a keyless [drawing surface](#canvas) whose function draws after layout.
- `NodeCanvas(key, layout, canvas, declare)` records a graph of nodes and links and returns the user's edits to it; see [Node canvas](#node-canvas).

The framework calls the view once per frame and never replays it. A view that handles an activation or edit before recording what it changes shows the result in the same frame. When an action changes something already recorded, such as a list above the button that reorders it, the application calls `Invalidate` once from the view to get a follow-up frame; the [composition example](../../examples/dfx2_example_composition/README.md) does this for its sidebar.

Programmer mistakes panic: a duplicate or empty key, a value outside [0, 1] or NaN, slider bounds that are not finite with `min` below `max` or a slider value outside them, a negative or non-finite `Layout` value, a minimum above its maximum, a nil body or canvas function, use of a frame after its draw call returned, and the [menu item](#menus), [canvas](#canvas) and [node canvas](#node-canvas) misuses their sections list. The panic becomes an application failure with its stack and the window/frame in the error, and the runtime's cancel-and-drain path follows. It never unwinds through a native callback.

The meter's displayed peak attacks immediately and falls linearly at 0.5 units per second of monotonic time; it requests animation only while the peak is above the latest level. Removing a key from the view discards its state; reintroducing the key starts fresh.

Linux and Windows both host content, and other targets fail earlier, in `Run`. The core still honors a backend that refuses content before native work: `ui.Open` returns an error matching `errors.Is(err, ui.ErrUnsupportedContent)`, nothing is latched and ordinary `dfx2` windows keep working. The refused window still counts for last-window shutdown: while its creation was pending it was a live starting window, so if every other window closed meanwhile, a window application shuts down once the refusal returns. A resident application stays alive. No shipping backend refuses today; the path is exercised with the fake backend.

## The synthetic mixer

[`examples/mixer -controls`](../../examples/mixer/README.md) is the application this surface was built for: six channels in two windows over one model, a 30 Hz level producer and an ordered command worker standing in for a device. The framework supplies frames, layout, widgets and invalidation; everything about the model, devices and acknowledgments is the example's own code. Its shape, reduced:

```go
// Application state: a mutex and an owned snapshot, replaced on every change.
func (m *model) publish(change func()) {
	m.mu.Lock()
	change()
	m.current = m.copyLocked() // never mutated after this
	windows := slices.Collect(maps.Keys(m.subscribers))
	m.mu.Unlock()
	for _, w := range windows {
		_ = w.Invalidate() // dfx2.ErrClosed from a window closing meanwhile is expected
	}
}

func (m *mixer) view(window string) func(*ui.Frame) {
	return func(f *ui.Frame) {
		s := m.model.Snapshot()
		f.Row(ui.Layout{Gap: 12}, func(f *ui.Frame) {
			for _, ch := range s.Channels {
				f.Scope(ch.ID, func(f *ui.Frame) {
					f.Column(ui.Layout{Width: 110, Gap: 8}, func(f *ui.Frame) {
						// Show the pending edit while its command is outstanding.
						if gain, changed := f.Fader("gain", ch.ShownGain()); changed {
							m.commands.Submit(Command{Channel: ch.ID, Control: "gain", Gain: gain}) // never waits
						}
						if muted, changed := f.Checkbox("mute", "Mute", ch.ShownMute()); changed {
							m.commands.Submit(Command{Channel: ch.ID, Control: "mute", Mute: muted})
						}
						f.Meter("level", ch.Level)
						f.Label(ch.Name)
					})
				})
			}
		})
		f.Label(s.LastError) // refusals and device rejections are visible
	}
}

// In setup: the producer and the worker belong to the application, not a window.
app.Go("sampler", m.model.run)
app.Go("commands", m.commands.run)
```

What the example shows about using `ui`:

- **Views only read.** A view takes one snapshot and submits only when a control reports `changed`. External changes, acknowledgments and samples arrive as new snapshots and never become commands.
- **Producers invalidate; they never draw.** Publication copies state under the application's own lock and invalidates outside it, so a window closing concurrently costs one refused `Invalidate`. Invalidation never uses a post slot, so a 30 Hz producer cannot crowd out posted callbacks.
- **Pending values belong to the application.** The widgets start keyboard and toggle edits from the value last shown, but across frames they show what the view supplies. Supplying the pending value until its command resolves is what keeps a delayed device from reverting a fader, or making the next Up start from a stale value. The example clears a pending value only on its own command's resolution, and returns to the device's value when the device rejects the latest edit, showing the error.
- **Submission never blocks the UI thread.** The example's queue holds 64 commands and refuses the rest at once, visibly. Order is preserved and nothing is merged.
- **Shutdown is the runtime's.** Application tasks are canceled when the last window closes or the app quits; the worker cancels its held and queued commands and reports them as never applied.

The [stage 4 record](../../evidence/synthetic-mixer/stage-4.md) holds the deterministic fixtures and native auditions of these behaviors.

## Layout

The view's root is a column filling the window, or the space below its [menu bar](#menus), with 16 logical units of padding and 10 between its children. `Layout` holds logical units: `Width` and `Height` (zero is intrinsic), `Padding`, `Gap`, `MinWidth`, `MinHeight`, `MaxWidth`, `MaxHeight` (zero maximum is unbounded) and a `Flex` weight. Physical pixels are the units rounded at the surface's scale.

- **Measuring.** Each node is solved exactly once per frame, bottom-up, with the room on offer passed down. Nothing replays the view.
- **Sizes.** Nonflex children keep what they request or measure, along both axes; nothing stretches implicitly.
- **Flex.** Flex children share the main-axis space left after their siblings and gaps, by weight and within their own bounds. A share outside a child's bounds freezes it at the bound and the rest is shared again. Only proportions matter, for any finite weights: each pass scales the weights still sharing by their largest, so `1e308` alone lays out like `1`, and two of them split evenly. Rounding loses no pixel. If the arithmetic still came out non-finite or stopped converging, the frame would fail with an error rather than loop or publish a bogus length. Validated layouts cannot reach that, and only a direct test exercises it. Flex takes precedence over a child's own main-axis `Width` or `Height`. A container with a flex child fills the room offered along its main axis; one offered no bound gives flex children their intrinsic size.
- **Overflow.** If minimum sizes exceed the space available, the minima hold. Every container and widget clips to its own rectangle, and what a clip hides cannot be pressed. Only a [scroll area](#scroll-areas) lets the user reach what does not fit.

Leaf sizes are intrinsic:

| Widget | Logical size |
| --- | --- |
| `Label` | Wraps to the width on offer and takes the wrapped text's size. An unbreakable word is clipped to that width. In a row, nothing bounds the width, so it takes its natural one. |
| `Meter` | As wide as the room offered, or 120 inside a row, and 14 tall. Keeping the column's full width is what stage 1's placement did. |
| `Fader` | 36 wide and 160 tall, with no flexible height. Its handle is 18 tall and inset 2 from each side, and its travel keeps 2 at each end, so the handle's center travels 138 at scale 1. |
| `Checkbox` | A 16 box with 3 of inset for the focus ring and 6 before its wrapped label. |
| `Button` | Its label, wrapped to the width on offer less 12 on each side, plus 6 above and below. An unbreakable word is clipped. It does not stretch to fill a container. |
| `Combo` | A field 200 wide, or the room if that is less, as tall as a one-line button. Its caption follows after 6, on one line. |
| `Slider` | Laid out as a combo. Its thumb is 14 wide and inset 2 in the field, so at full width the thumb's center travels 182. |
| `SizeDebugger` | Fills its main axis as if it had `Flex: 1`, and the whole cross axis. On an axis with no bound it is 120 wide or 80 high. |
| `Canvas` | Takes its `Layout`: with no size along its container's main axis it fills it as `Flex: 1` would, and it fills the room offered across. On an axis with no bound its drawing area is 120 wide or 80 high, plus padding. |

`SizeDebugger(showLabel)` is a keyless, stateless placeholder: an inset outline, two diagonals and, with `showLabel`, its own size in whole logical units.

## Controls and input

The application's values stay the application's. Each window keeps only interaction state, under full scope paths: per-control base values and edits, the captured control, the focused control and the last completed layout's hit rectangles. A frame processes queued input against that last completed layout, calls the view once, solves layout and renders. A new control becomes interactive after its first completed layout. Each window has its own focus and capture, so neither crosses to another window over the same model.

**Reporting edits.** `changed` is true only for user input: a value the application supplies never reports a change, including during a drag. The output is what the view should use, so an edited value renders even when the caller supplies an older snapshot. The next frame without an edit shows the supplied value again, unless a drag holds it. Applications that need a pending value across a delayed acknowledgment keep it themselves. Keyboard and activation edits start from the value last shown, never from a stale snapshot.

**One edit per evaluation.** The value/changed API can report one edit per widget per view evaluation. Button activations are stricter: a window delivers at most one per evaluation across all of its buttons, pointer and keyboard alike, so the application observes them in input order whatever order the view records the buttons in. Select B followed by Remove Selected selects B and then removes it, even if the view records Remove first. A frame processes queued input up to, and not including, the event that would make a second edit to one control or a second button activation. That event and the rest wait for the next frame, which is scheduled at once. So two activations before a frame are two evaluations and two reported edits, in order. A consumed event is never replayed. A checkbox or button release already validated inside its target keeps that validation while deferred, so moving the same control in the intervening layout does not lose the activation, and another button moved under the pointer does not receive it. Gesture cancellation clears that validation. A fader press never edits, so it is never deferred; a deferred drag release keeps its fader by capture identity. A slider's track press does edit: behind an edit to the same slider it waits, keeping the slider and the value it chose, and edits nothing if the slider has left. A deferred wheel notch keeps the fader or slider it hit and its movement, which applies to that fader's latest value on retry, and removal or overflow discards it. An edit or activation whose target left the view in that frame is never reported. A [text field](#text-fields) reports one draft per evaluation, which can carry several keys.

**Fader.** It draws dfx's fader: a 4-wide track filled from the handle down in the accent color, and a beveled, pill-shaped handle the color of the track, with a slightly lighter border and a marker line at its position. Pressing outlines the handle in the accent color. Only a left press on the visible handle (the thumb), where the last completed layout drew it, starts a drag: it takes capture and focus and edits nothing. A press anywhere else on the fader, on the track or beside the thumb, is like a press on empty space: no edit, no capture and no focus change. Motion then moves the value by the pointer's travel since the press, high at the top, clamped to [0, 1], so an off-center grab never jumps, and a press and release without motion changes nothing. The drag builds on the latest value, including an edit not yet shown. This replaced an earlier click-to-jump contract after Michael's 2026-11-30 Linux audition. During the drag the gesture owns the displayed value despite external updates. A release reports a change only if its value differs from the last one reported; after it, frames follow the supplied value. Arrow keys step by 0.01 (Up and Right raise), Page Up and Page Down by 0.1, and Home and End select 0 and 1. Keyboard steps stay on a decimal grid and are ignored during a drag.

**Slider.** It draws dfx's horizontal slider: a field the color of a button, a slightly rounded 14-wide thumb in muted blue, brighter during a drag, and the value centered over both, rounded to at most four decimal places with trailing zeros trimmed. Only the value shown is rounded. The caption follows the field and takes no input. A left press on the field focuses it and takes capture. On the thumb, where the last completed layout drew it, the press keeps its grab and edits nothing, as a fader's does. Anywhere else on the track it puts the thumb's center under the pointer, limited to its travel, and reports that value at once; past either end of the travel the value stops at the bound, and the drag continues from that end. Motion then moves the value by the pointer's travel, right raising it, clamped to the range, inside or outside the field, and a release reports any remaining movement once. During the drag the gesture owns the value as for a fader. **Limit:** each motion maps the pointer's travel from the grab through the range and field width current at that event, so if the application changes the range, or the layout changes the field's width, during a drag, a release without further motion can report a new value: a drag to 75 on [0, 100] that the application narrows to [0, 80] releases as 70. This is accepted until an application needs ranges or layouts that change mid-drag. Keys and the wheel move by fractions of the range from the current value, between steps included: the arrow keys 1% (Up and Right raise), Page Up and Page Down 10%, Home and End the bounds. They round to a millionth of the range's decade, so steps land exactly on decimal values: on a range of 0.5 to 3, four Right presses from 1 give exactly 1.1. Drags are not rounded. A focused slider takes these keys before shortcuts, and they do nothing during a drag. The fader keeps its own thumb-only press, for gain, where a jump matters.

**Wheel.** Vertical scrolling edits the fader or slider whose visible rectangle is under the pointer, whichever control has focus; focus does not move. A [scroll area](#scroll-areas) that is already scrolling keeps the wheel instead. Movement is 0.01 per notch on a fader, or 1% of a slider's range, up raising it, from the value last shown, with Control ten times as far and Alt a tenth; with both, the factors cancel. Fractional deltas from smooth devices move in proportion, the result stays on the decimal grid and clamps to the range, and a notch at an end makes no edit but is still consumed. During any pointer gesture the wheel is ignored. Everything else the wheel does goes to scroll areas. Sideways movement never edits, and neither does Shift+wheel, which is sideways movement; until stage 6 Shift was ignored and such a notch edited the fader. Each native wheel event is one edit: separately queued events take one evaluation each, in order, while one event carrying several notches, such as a Win32 delta of 240, moves that far in a single edit.

**Checkbox.** A left press shows it pressed; a release inside its visible rectangle toggles it, and a release outside does nothing. Pressing Space with it focused shows it pressed, and releasing Space toggles it. A press never reports an edit.

**Button.** A left press shows it pressed and focuses it; a release inside its visible rectangle activates it, and a release outside does nothing. Pressing Space with it focused shows it pressed, and releasing Space activates it. Held Space does not repeat. Enter does not activate a button and goes on to shortcuts. There are no default buttons.

**Space.** Only a fresh Space press arms the focused checkbox or button. The window tracks the Space hold during continuous native focus, whether or not a control was focused when it began. Tab or Shift+Tab cancels an armed press, and repeats from that hold cannot arm the newly focused control: Space must be released and pressed again. Native focus loss ends the hold, because the release goes elsewhere. If Space remains held while the window loses and regains focus, a subsequent repeat can be treated as a fresh press, allowing release to activate the focused button or toggle the focused checkbox. A queue overflow leaves the hold as last seen, so a lost release can cost one press.

**Focus.** A press on a checkbox, a button, a combo's field, a [text field](#text-fields), a slider's field or a fader's thumb focuses it. Pressing empty space, or a fader away from its thumb, leaves focus alone, except inside an [action region](#actions), where it focuses the region and clears control focus. Tab and Shift+Tab move through the visible faders, sliders, checkboxes, buttons, trees, combos and text fields in recorded order, wrapping, starting from the first or last if no eligible control is focused. The shared input path uses the last completed layout's clipped rectangles: fully clipped controls are skipped and ignore keyboard edits; partially visible controls remain eligible. A control hidden only by [scrolling](#scroll-areas) stays in the order, and Tab brings it into view. Focus identity survives clipping, but an armed Space gesture is canceled when its control becomes fully clipped, even if it becomes visible again before release. A focus ring shows the control, dimmer while the window lacks native focus. Native focus loss keeps the control focused for when the window returns.

**Cancellation.** Native focus loss, capture loss, Tab, a queue overflow or the control's removal clears pressed state and any gesture, with no final edit. Edits already returned remain the application's. A removed control's native capture is released; reintroducing its key starts fresh, and removing the focused key clears focus. Only the left button operates controls; the middle one pans a [node canvas](#node-canvas). While either is held for a gesture, the other does nothing.

**Clipping limit.** If a completed Space release waits for the next evaluation and its button becomes fully clipped meanwhile, that activation can be dropped. Two queued taps can therefore produce one activation while narrowing the window. This is a deliberately deferred [follow-up](../future/roadmap/revisit-deferred-space-release-on-clipping.md), reproduced in a controlled portable probe but not observed in native use.

**The queue.** Native callbacks only copy normalized events: logical coordinates, button, key, modifiers and ordered edges. Each window queues up to 256 under the runtime's mutex. Adjacent pointer motion coalesces, never across an edge, and never into an event a frame in progress already holds. Input a frame read but did not consume returns to the queue as ordinary pending input once that frame finishes. A deferred trailing move can then coalesce with newer motion, and the next frame applies the newer position. That is safe because no deferred state is ever attached to motion: only edges keep it, such as a deferred wheel notch or a validated checkbox release, and edges never coalesce. Overflow discards pending input, cancels any gesture at the next frame, requests that frame, and logs one diagnostic through `Logf` from the supervisor. A hidden window keeps its queue until it is visible again. Closing drops queued input and refuses more.

Backends report motion to the runtime only while the left or middle button is held, and only the keys widgets use, plus shortcut keys while an action registry is attached and [text](#text-fields) while the window may have an editor. Hovering and other typing therefore request no frames, and other keys keep their native meaning. A settled window stays idle under them. The exceptions are an open [combo](#combo) list and an active [menu](#menus): the pointer moving to another row or heading, or on or off them, is reported once. Scrolling in either direction is reported wherever the pointer is, with its own position, because the target is whatever lies under it; scrolling over a window requests frames even where nothing responds. Wheel events are edges and never coalesce, with motion or with each other.

The Win32 pre-dispatch pass peeks keyboard messages before pointer messages. A click queued before a key can therefore arrive after it, potentially sending the key to the old focus. A wheel notch can likewise arrive after a later key: a notch up then Home on one fader at 0.5 can end at 0.01 instead of 0. This known defect is an accepted [input-order follow-up](../future/roadmap/preserve-win32-click-and-key-order-in-the-pre-dispatch-pass.md), not a claim that cross-kind native input order is preserved.

## Scroll areas

```go
type Scroll struct{ X, Y float64 } // logical units from the content's top left

f.Scroll("list", ui.Layout{}, &m.list, body)      // vertical
f.ScrollXY("bank", ui.Layout{}, &m.bank, body)    // both ways
```

The application owns the `Scroll`. Input writes it before the view runs. The area reads it when it is recorded, so a view that changes one afterward calls `Invalidate`. The body is a column whose controls are scoped by `key`. It is evaluated and measured in full every frame. An area is not an action region.

**Size.** `Padding` and `Gap` belong to the content, so padding scrolls. The other `Layout` fields size the area. One with no `Width` or `Height`, maximum or `Flex` along its container's main axis fills it as `Flex: 1` would; a minimum alone does not count as a size. Offered no bound, an area takes its content's size up to its maximum, so `MaxHeight` in a column grows and then scrolls. `Scroll` always reserves a 12-unit lane for its bar, so text does not rewrap when the content starts to overflow. `ScrollXY` offers unbounded width and shows each bar only when needed.

**Position.** What shows is the stored position limited to the content. The stored value is never rewritten for that, so a filtered list returns to its place when the filter clears. Input writes only the axis it moves, and nothing if that axis would not move. NaN panics; infinity shows the end.

**Bars.** A drag of the thumb keeps its grab offset, and returning to the press point restores the position exactly. Pressing the lane beside the thumb moves 90% of the view toward the pointer, once. Neither changes focus, and a bar is no Tab stop. A press tries controls, then bars, then dash gutters, then region backgrounds. The [cancellation](#controls-and-input) rules end a drag, as does the bar leaving; positions already written stay.

**Wheel.** Each event moves one axis: the larger movement, vertical on a tie, with Shift turning vertical movement sideways and down meaning right. It goes to the innermost area under the pointer that overflows on that axis, even at its end, unless it edits a fader or slider. A notch moves 70 units, or two thirds of the view if that is less. Control and Alt events scroll nothing. Control+wheel zooms a [node canvas](#node-canvas) under the pointer, except over a fader or slider inside a node.

Once an event has moved an area, that area **holds** the wheel: until the hold ends, every event starts from it and none reaches a fader or slider, so scrolling past them and pausing over one changes nothing. The hold ends when an event arrives more than 6 units from where it began, on a press, on native focus loss, or when the view stops drawing the area. There is no timeout. An area that is only scrolled out of sight keeps the hold, so faders stay protected, but it does not move: the wheel goes to the areas around it.

**Controls scrolled out of view** stay in Tab order and keep their focus and their action region, while the region itself shows. Tab scrolls every area around the new control by the least that shows it, or its start if it does not fit. A key meant for a focused control that is scrolled away only brings it back: the control acts on the next press, and the key's repeats do nothing. A key the control does not use goes to shortcuts as usual. Such a movement is applied after layout in the same frame, so the next key waits for that frame, and a press queued behind it cancels it. The pointer still needs a visible control, and scrolling an armed control away cancels it.

**Limits.** Content is measured in full, so thousands of controls cost what they would without the area. No key scrolls an area that has no controls. The system's lines-per-notch setting is ignored. An area cut off by a smaller container may leave a revealed control behind that edge.

## Combo

```go
if i, changed := f.Combo("zoom", "Zoom", m.zoom, zoomLabels); changed {
	m.zoom = i
}
```

A field shows `items[current]`, with `label` after it. Items are identified by index, so labels may repeat; applications map their own IDs to indexes. An index outside `items`, such as -1 for no selection, leaves the field blank and comes back unchanged. With no items the field is blank, takes no input and is no Tab stop. An empty label leaves the caption out.

A left press on the field focuses it and opens its list, and so does a fresh Enter or Space, without modifiers, while it has focus. A window has at most one list open, highlighting the current item, or the first if there is none. The open list takes all pointer, wheel and key input in the window:

| While open | Effect |
| --- | --- |
| Up, Down, Home, End | Moves the highlight and keeps it in view |
| Wheel, wherever the pointer is, or the scrollbar | Scrolls the list |
| Enter, Space or a left press on a row | Chooses it and closes the list; the combo keeps focus |
| Escape | Closes the list |
| Tab, Shift+Tab | Closes it and moves focus on from the combo |
| A left press anywhere else, the field included | Closes it, and does nothing to what lies there |
| Native focus loss | Closes it |
| Any other key, shortcuts included | Nothing |

Only choosing reports an edit, once, and only if the index differs from the `current` passed to the call that delivers it. Opening a list and choosing an item each end the frame's input, even when the choice changes nothing, so later input always meets the list or the view that resulted. Enter and Space act once per press: repeats from the same hold neither choose after opening nor reopen after choosing.

Three rows can stand out at once, and each means something different:

| Row | Drawn as | Moves with |
| --- | --- | --- |
| The current item | An accent bar at its left edge | The application's `current` |
| What Enter or Space would choose | A blue fill, the highlight | The arrow keys, Home and End |
| What a click would choose | A faint gray fill | The pointer, or the list scrolling under it |

The pointer's row changes neither of the others and reports nothing. Where it meets the highlight, the blue is lighter. No row has the gray fill while the pointer is off the rows, over the scrollbar, dragging the scrollbar or outside the window. The bar scrolls out of sight with its row, and there is none if `current` is outside `items`.

The list closes without an edit when the strings in `items` change, in content or order, which also discards a choice the view has not seen. A fresh slice with the same strings is fine. It also closes when the combo leaves the view or its field is clipped fully out of sight.

The list opens below the field, or above it if it does not fit below and there is more room above. It shows up to eight 22-unit rows, is at least as wide as the field, grows for longer labels and stays inside the window. It draws over everything else and moves nothing. While it is open the window has no resize cursors over [dash](#dash) gutters, since a press there only closes the list.

A closed combo leaves the wheel to the scroll area around it. A key for a focused combo that is [scrolled out of view](#scroll-areas) first brings it back.

**Limits.** There is no Page Up or Page Down, typing to find an item, disabled item or custom row.

## Text fields

```go
if text, changed := f.Input("name", "Name", m.name); changed {
	m.name = text
}
// Settings keeps the draft apart from the name that Enter applies.
name, changed, submitted := f.InputWithSubmit("username", "Username", d.draft)
if changed {
	d.draft = name
}
if submitted {
	d.username = name
}
if text, changed := f.InputMultiline("source", ui.Layout{Flex: 1}, d.source); changed {
	d.source = text
}
```

The application owns the text and stores each edit. `Input` and `InputWithSubmit` are one line, 200 wide, with the label after the field as in a [combo](#combo). `InputMultiline` is sized as a [scroll area](#scroll-areas) is, scrolls both ways and has no caption. Lines do not wrap, and a tab shows as four spaces. Single-line text must hold no line breaks, and multiline text uses `\n`.

The field keeps its caret, selection, scroll position and undo history under its key while the view records it, so a [workspace](#workspace) switch drops those and keeps the text.

**Editing.** A click, or Tab, starts editing. The controls edit alike:

| Input | Does |
| --- | --- |
| Typing, or a paste | Replaces the selection, or inserts at the caret |
| Left, Right | One character; with Ctrl, one word; with a selection, to its start or end |
| Home, End | The line's start or end; with Ctrl, the text's |
| Up, Down, Page Up, Page Down | Between lines, keeping the column aimed at (multiline) |
| Shift with any of those, or a Shift+click | Extends the selection |
| Backspace, Delete | One character; with Ctrl, to the word's edge |
| Ctrl+A, C, X, V | Select all, copy, cut, paste |
| Ctrl+Z; Ctrl+Shift+Z or Ctrl+Y | Undo; redo |
| A drag; a double-click | Selects; selects a word, and a drag then extends by words |
| Tab, Shift+Tab | Moves on. Tab into a single-line field selects its text; into a multiline one it keeps the caret |
| Enter | Leaves a single-line field, or starts a new line |
| Escape | Leaves the field and keeps the text |

A character is what a reader sees as one, so an accent stored apart goes with its letter, while `fi` stays two even when the font joins them. Arrows follow the text's own order, so in a line that mixes directions the caret can move the other way on screen. A drag past the edge scrolls for as long as it is held there. The caret does not blink. Without native focus there is no caret and the selection is gray.

**Shortcuts wait.** While a field is edited it takes every key but Tab, so no application shortcut runs, whoever registered it. Escape, or Enter in a single-line field, gives focus to the action region around the field, or to nothing, and the next shortcut works.

**One draft per evaluation.** A field reports at most one proposed draft per evaluation: its text after all the input that frame applied to it, which can be several keys typed together. The application accepts, transforms or rejects that draft as a whole by what it supplies next. After a reported draft the framework evaluates the view once more, taking no input, so the next key meets the text the application kept. A transformed draft keeps every key, and a rejected one loses only the keys it carried. That follow-up frame is internal, one per reported draft, and a settled field asks for none.

**Submitting.** `submitted` reports a fresh press of Enter once, changed or not, with the text returned. When both are reported, accept or transform the draft first, then commit what you kept. Tab, Escape and focus loss never submit, and neither does Enter used by an input method.

**Replacing the text.** Supplying anything other than the text last returned replaces the draft. The caret stays as near as it can, undo history goes, and whatever was under way for the old draft ends: a drag, a paste, a composition, an Enter the view had not seen. So a value the application clips or rewrites on each edit has no useful undo.

**Undo** belongs to the field. Typing joins into one step until a new word begins, the caret moves or the field is left; each paste, cut and replacement is a step. Undo restores the selection as well. A field keeps its last 200 steps and 1 MiB of their text. An empty history still takes the key.

**Clipboard.** Cut and copy write plain text, and cut removes nothing if the clipboard refuses it. A paste is answered later: the window's input, clicks included, waits for the answer in order, and Escape or losing native focus cancels the paste together with what waited. A single-line field turns each line break and tab into a space; a multiline one turns every kind of line break into `\n`. A copy on Windows uses CRLF. Nothing waits for a native read: closing the window or ending `Run` does not wait for the clipboard's owner, and a late answer is dropped.

**Composition** belongs to the host's input method, which shows its own feedback at the caret; unfinished text is not drawn in the field. The result arrives as one edit. It reaches only the field and draft it began in: a press, Tab, a replaced draft or losing native focus cancels it.

**Delivery.** A window asks its backend for text while its last layout holds a text field or a workspace with any view, because a switch, Tab and the first letter can all come before the new view draws. Typing in such a window requests frames even if nothing uses it.

**Limits.**

- A dead key or composition begun in the same instant as Tab, before the next frame, can lose its start. Ordinary typing is not affected.
- Word boundaries are Unicode's, which make `fmt.Println` one word.
- The whole text is compared, split into lines and measured once per edit, and only the lines shown are shaped each frame. There is no document model, so very large texts are out of scope.
- There is no soft wrapping, syntax highlighting, password field, context menu, middle-click paste or drag and drop, and no public access to the caret, clipboard or history.

## Tree

```go
type TreeNode struct {
	ID       string // unique within the tree, never displayed
	Label    string
	Children []*TreeNode
	Branch   bool // a branch even with no children
}

type Tree struct {
	Roots      []*TreeNode
	Selected   string          // node ID; empty means none
	Expanded   map[string]bool // by node ID; nil means none
	Scroll     Scroll
	OnSelect   func(*TreeNode)
	OnActivate func(*TreeNode)
}

f.Tree("files", ui.Layout{Flex: 1}, m.tree)
```

The application owns the nodes and the `Tree`, configures it once and may change either at any time on the UI thread. The framework writes only `Scroll`, `Selected` and `Expanded`. Those name nodes by ID, so they survive rebuilt nodes, and a node that returns is selected and open again. `Node(id)` finds a node anywhere, or nil. A nil node and an empty or duplicate ID panic anywhere in the expanded hierarchy, in rows out of view too; nodes under a closed branch go unchecked until it opens.

The tree is one control, one Tab stop and a scroll area in both directions. `Layout` sizes it as it would a scroll area; `Gap` does not apply. Rows are 22 units high and indented 16 a level, with labels on one line. Every shown label is measured once and its width kept, and only rows in view are shaped and drawn.

| Press | Once | Twice |
| --- | --- | --- |
| A branch's arrow | Opens or closes it | Does both |
| A leaf's row | Selects it | Calls `OnActivate` |
| The rest of a branch's row | Selects it | Opens or closes it, then calls `OnActivate` |
| Below the rows | Only focuses the tree | Nothing |

Everything happens on a left press, and modifiers change nothing. A double-click is the system's own, and counts only if its two presses hit the same node's row and not its arrow.

| Key | Effect |
| --- | --- |
| Up, Down | Selects the previous or next row |
| Page Up, Page Down | Moves by the whole rows in view, less one |
| Home, End | Selects the first or last row |
| Right | Opens a branch, or enters an open one |
| Left | Closes a branch, or goes to the parent |
| Enter, either one | What a double-click does, once however long it is held |

The focused tree takes these keys only without modifiers. All others go to shortcuts. A key that selects also shows the row.

- **Selected row out of view.** Left, Right and Enter first bring it back, and act on the next press. The same goes for a row whose highlight shows but whose label and arrow are scrolled off to the side.
- **Selected row inside a closed branch.** Any of these keys selects the nearest ancestor that shows. Home and End work normally.
- **No selection, or a missing one.** These keys select the first row, or End the last. Enter does nothing.

`OnSelect` runs when the user changes the selection, after `Selected` is set. `OnActivate` runs after a branch has toggled. Both are [handlers](#actions): they run on the UI thread outside the view, at most one a frame, and later input waits for the view to show the result. It waits the same way after every selection or folder the user changes, with a callback or without, so a view that reads `Selected` or `Expanded` sees each one. A press on a row, a double-click or a key waits while an edit or activation has not reached the view, keeping the row it hit, so a button acts on the selection the user saw. Keys act on the rows and the selection last drawn, even if the application has changed them since, and do nothing if their node has gone.

`Reveal(id)` opens the branches above a node and, the next time the tree is drawn, shows its row: where it is if its full height already shows, otherwise centered. It never selects, focuses or calls back. Sideways, only the first 48 units of a label have to show. Scroll areas around the tree move too.

The selected row's highlight is blue while the tree takes the keys and gray otherwise. A focus ring shows only when the tree has focus and no part of a selected row is in view.

**Limits.** The expanded hierarchy is walked and checked every frame; nothing is virtualized. There is no multiple selection, renaming, dragging or finding a row by typing. A click queued behind a handler that moves rows acts on the new layout.

## Actions

Keyboard shortcuts follow dfx: the application registers them once, during setup, and handlers stay attached to application operations. Views never declare actions.

```go
local := ui.NewActionRegistry()
local.MustRegister("toggle-extra", "Ctrl+E", model.ToggleExtra)
err := local.RegisterAction(ui.Action{ID: "increment", Keys: "Ctrl+=", Handler: model.Increment, Repeat: true})
// ...
err = w.SetActions(windowActions) // the window's fallback; nil detaches it
// in the view:
f.ActionRegion("a", ui.Layout{Flex: 1, Padding: 12}, local, func(f *ui.Frame) { /* controls */ })
```

**Registration.** `Register`, `MustRegister` and `RegisterAction` parse the chord once, and `RegisterAction` stores a copy. They return an error for an empty or duplicate id, a nil handler, keys that do not parse, or a chord another action in the same registry already uses, enabled or not. The same chord in another registry is an override, resolved by routing. Chords are dfx's strings: `Ctrl`, `Shift` and `Alt`, case-insensitive, joined by `+` to one key. Keys are letters, digits, the punctuation ``- = [ ] ; ' , . / \ ` ``, F1–F12, Space, Enter (Return), Esc (Escape), Tab, Backspace, Delete (Del), the arrows, Home, End, PageUp (PgUp) and PageDown (PgDn). Super, Cmd and Win are rejected, as are unknown names and repeated modifiers. `Enabled`, when set, is asked on the UI thread at dispatch; it should only read application state. `Repeat` is false by default. Registries are set up before use and are used only on the UI thread once attached; one registry may serve several windows and regions. There is no unregister.

**Regions and focus.** `ActionRegion` records a column, laid out like any other, with a faint panel. Its key scopes its body like `Scope`. A left press on its background, anywhere no control takes the press, including a fader's track away from its thumb, focuses the innermost visible region there and clears control focus, with no edit, UI capture or drag. Focusing a control inside a region also makes that region active. Regions are not Tab stops: Tab from a focused background enters the region's first eligible control, Shift+Tab its last; with none, ordinary traversal continues. The active region, or the [dash](#dash) center or [workspace](#workspace) holding the default route, is outlined in the accent color, dimmed while the window lacks native focus. Only an eligible focused control or a visible, pressed region background makes a region active. A region the view drops or clips fully out of sight is inactive. A focused control that is removed or fully clipped does not leave its region active, and focus identity survives clipping as before.

**Routing.** A shortcut tries the innermost active region, then each enclosing region, then the window's registry. Disabled actions fall through. The first enabled match decides: a repeated key-down runs it only if it has `Repeat`; otherwise the repeat is consumed and does not fall through. With no active region, only the window's registry applies, unless the view records a [dash](#dash) or a [workspace](#workspace), whose default route then comes first. Shortcuts run only in the window with native keyboard focus.

**Control precedence.** Keys the widget path admits keep their existing meaning first, modifiers included: Tab and Shift+Tab traverse, Space arms a focused button or checkbox, and the fader keys edit a focused fader. A focused [tree](#tree) takes its keys only without modifiers. A focused [combo](#combo) takes Enter and Space, also only without modifiers, and every key while its list is open. A focused [text field](#text-fields) takes every key but Tab. A key a control or traversal handles never also runs an action. Space with no focused button or checkbox, and any other chord, go to routing. Held Space still cannot arm a control, but it does repeat a `Repeat` Space action.

**Dispatch.** Shortcuts are processed in input order with the rest of the queue, before the view evaluates. A shortcut that follows an edit or activation the view has not yet seen waits in the queue: the frame draws first, then the shortcut is routed and its `Enabled` asked against current state. That includes a chord the current registries do not bind, since the view may attach others. A registry the view switches in response counts only if the region is recorded after the control that reported the change. A control inside the region reports too late for that frame's region, so a shortcut queued right behind its activation still routes through the old registry. At most one handler runs per frame; after it, later input waits for the next frame, so the view draws each handler's result. Handlers run on the UI thread outside the view, with no core lock held, and a panic is an application failure like a view panic. If a handler closes its window or quits, the frame skips the view. While a [text field](#text-fields) has focus no shortcut runs, the window's included, as in dfx.

**Keyboard mapping.** Backends compute a chord only for windows with a registry or a nonempty [menu bar](#menus) attached; detaching the last of them, from the window or by the view dropping every region, turns it off. A recorded [workspace](#workspace) counts as attached while any of its views has a registry, shown or not. While it is on, every chord-bearing key requests a frame, bound or not. Letters keep Shift, so `Ctrl+Shift+E` is not `Ctrl+E`. A digit or punctuation key names the symbol the active layout produces, and Shift needed to produce it is absorbed: on a German layout, `Ctrl+Shift+0` types `=` and matches `Ctrl+=`. Caps Lock and Num Lock are ignored. Recognized AltGr gestures, dead keys, Super/Win-modified gestures and the numeric keypad never produce a chord; keypad keys keep their fader meaning. The [actions example](../../examples/dfx2_example_actions/README.md) lists the user-visible consequences.

- **GTK** reads the event's hardware keycode and group and translates it with `gdk_keymap_translate_keyboard_state` with the lock bits stripped. GTK 3 exposes no group accessor, so the backend finds the group whose translation matches the event's own key value. A symbol at shift level 2 or above is AltGr's and gives no chord. Repeats are presses of a hardware keycode already held, cleared on native focus loss.
- **Win32** builds a reverse map of the active layout's characters with `VkKeyScanExW`, skipping letters, combinations needing Ctrl or Alt, and unshifted dead keys (checked with `MapVirtualKeyExW`); it is rebuilt when the layout changes. `VkKeyScanExW` reports one key per character, so a second main-keyboard position producing the same symbol may not match. Navigation keys without the extended bit, and an extended Return, are the keypad's. A layout has AltGr when some ASCII character needs Ctrl+Alt; failing that, the backend probes `€`, then Latin-1 Supplement and Latin Extended-A (U+00A1–U+017F), stopping at the first such character, once per layout. That recognizes US-International and UK, whose AltGr produces only non-ASCII text. On a layout with AltGr, right Alt with Ctrl is treated as AltGr, even when the user meant `Ctrl+Alt`; left Ctrl+Alt stays a shortcut, and on a layout without AltGr, right Alt is Alt. Repeats come from the message's previous-state bit.
- **Win32 system keys.** This follows the same opt-in, so a workspace with actions on any view turns it on while another view shows. While a registry or a menu bar is attached and the window has keyboard focus, the backend claims a fresh Alt gesture that produces a chord, bound or not, and a non-Alt F10. Alt+F4, Alt+Space, Alt+Tab, Alt+Esc and keypad gestures are never claimed, and no-focus system keys stay native. A claim is recorded by scan code, so its repeats, release and `WM_SYSCHAR` stay claimed even if the handler detaches the last registry; native focus loss ends it. Claimed keys skip `TranslateMessage` in both pump paths, so no system character reaches `DefWindowProc` to open a menu. Claimed keys are action candidates only: they never reach widgets, so `Alt+Home` does not reset a focused fader, and an unbound claimed gesture does nothing.

**Limits.** The Windows driver exercised key mapping, claims, repeat and US-International AltGr. A system hotkey intercepted German `Ctrl+Shift+0` on the test host. On that layout, `Ctrl+Shift+7` triggered the diagnostic build’s `Ctrl+/` binding. Linux native runs did not establish AltGr or dead-key exclusion. No keypad shortcuts are mapped. A Win32 layout whose AltGr produces only other scripts, such as Greek or Cyrillic, is not recognized, so its AltGr gestures read as Ctrl+Alt. The Win32 duplicate-position and right-Alt ambiguities are recorded deferrals.

## Dash

`Frame.Dash` arranges up to four edge panels around a center, after dfx's `DashManager`. The application owns the `DashManager` and its `Dash` values, configures them at setup and may change them at any time on the UI thread. The view supplies the draw functions:

```go
m := &ui.DashManager{Left: &ui.Dash{Visible: true, Size: 300, MinSize: 120, Actions: leftActions}, CenterActions: centerActions}
// in the view:
f.Dash("dash", ui.Layout{Flex: 1}, m, ui.DashViews{Left: model.drawLeft, Center: model.drawCenter})
```

An edge is absent, taking no space, when its slot or its draw function is nil. A nil `Center` leaves the center empty but still a region. An empty or duplicate key, a nil manager, an unknown precedence, negative or non-finite sizes and a `MinSize` above a nonzero `MaxSize` panic. The dash takes the container's ordinary `Layout`, except that `Gap` does not apply, and fills the room it is offered. On an axis with no bound it measures its panels' preferences, `MinCenter` and gutters.

**Space.** `HorizontalPrecedence`, the zero value, gives Top and Bottom the full width; `VerticalPrecedence` gives Left and Right the full height. Each shown panel has a 6-unit gutter. Widths and heights solve independently. When an axis runs short, the center shrinks to `MinCenter` (zero means 80), then the right or bottom panel to its `MinSize` (zero means 40, or a smaller `MaxSize`), then the left or top panel, then the center to nothing. After that the dash clips at its trailing edge. Growth reverses the order. A lack of room never changes a stored `Size`. Panels and the center are columns with a gap of 10 and no padding, clipped to their space. A panel clipped out of sight is still drawn by the view, so its control state and focus survive.

**Resizing.** Dragging a gutter writes the panel's `Size`, the only field the framework ever writes. A `Fixed` panel's gutter is plain spacing. The write happens while queued input is processed, before the view runs, so the whole view sees it. There is no callback; the application reads `Size` when it saves. A `DashManager` shown in several windows needs `Invalidate` on the others.

- The drag starts from the size shown, not the stored one. It is limited to the panel's bounds and to the room the center had at the press, so it can always be reversed and never takes space from the opposite panel.
- It writes only when the size it asks for changes on screen, or when the application changed `Size` since the gesture's last write. A click, or a push against a stop, therefore keeps a stored size that has no room.
- A gutter is not a control: pressing it leaves focus alone, and it is no Tab stop. The [cancellation](#controls-and-input) rules apply, and so does the panel hiding, becoming `Fixed`, leaving the view or being replaced by another `*Dash` in its slot. Sizes already written stay.

**Visibility.** A change of `Visible` slides the panel over 100 ms of elapsed time, starting at the frame that first sees the change. A reversal starts from where the panel is and takes another 100 ms. The moving panel is an empty face with a plain gutter: its draw function runs only while it is fully shown, so a hidden panel's control state is discarded. Panels start settled when first recorded, and precedence switches, slot changes and drags are immediate. A settled dash requests no frames.

**Regions and routing.** Each panel and the center is an action region, keyed `left`, `right`, `top`, `bottom` and `center` inside the dash's scope, so focus and control state survive a precedence switch. Panels use `Dash.Actions`, the center `CenterActions`. While no region is active, shortcuts try the center of the first dash recorded, then its enclosing regions and the window; that center is outlined. A [workspace](#workspace) inside it comes before it. This is a route, not focus: Tab still starts at the window's first control. It is also not a fallback: a focused panel's unbound chord goes to its enclosing regions and the window, never to the center. If that center is clipped out of sight, no other dash replaces it. For shortcuts over the whole dash, wrap it in an `ActionRegion`.

**Order.** The draw functions run, and Tab moves, in reading order: Top, Left, Center, Right, Bottom, or with vertical precedence Left, Top, Center, Bottom, Right.

**Limits.** There is no keyboard resizing, the transition's duration is fixed, and system reduced-motion settings are not consulted.

## Workspace

`Workspace` shows one of several named views, after dfx's. The application owns it and registers the views once, at setup:

```go
ws := ui.NewWorkspace()
ws.Add("editor", "Editor", d.drawEditor) // a stable ID, a display name, a draw function
ws.Add("viewer", "Viewer", d.drawViewer)
ws.OnSwitch = func(oldID, newID string) { /* leave one, enter the other */ }
ws.Actions("viewer").MustRegister("reset", "Ctrl+R", d.resetViewer)
// in the window's registry:
window.MustRegister("viewer", "Ctrl+2", func() { ws.Switch("viewer") })
// in the view:
f.Workspace("main", ui.Layout{Flex: 1}, ws)
```

The first view added is current. `Add` with a known ID replaces its name and draw function and keeps its place and actions. `Current` returns the current ID, or `""` with no views. `GetName` and `SetName` read and change a display name, which touches nothing else; an unknown ID gives `""` and false. `Actions(id)` is the view's own registry. An empty ID or nil function in `Add`, an unknown ID in `Actions`, a nil workspace and a negative or non-finite `SelectorWidth` panic. Views cannot be removed or listed.

**Switching.** The selector, shortcuts and application code all use `Switch(id)`. It returns false for an unknown ID. If the view changes, it calls `OnSwitch` once before returning, on the UI thread, with `Current` already reporting the new ID.

| Where | When the new view shows |
| --- | --- |
| A shortcut, the selector, or code before `Frame.Workspace` | The same frame |
| Inside the current view, or after the workspace is recorded | The next frame, which the application requests with `Invalidate` |
| Another goroutine | Switch and invalidate inside `Window.Post` |

**Layout.** The workspace fills the room it is offered. Above the view it records the selector, a [combo](#combo) captioned `SelectorLabel` with a field `SelectorWidth` wide (zero means 200), unless `ShowSelector` is off. The view gets the rest, as a column with a gap of 10. `Padding` applies and `Gap` does not. A workspace without views draws nothing.

Only the current view's function runs. Its controls are scoped by the workspace's key and the view's ID, so two views may use the same keys. The framework keeps no state for the others: leaving a view drops its focus and gestures, returning restores none of it, and what should survive belongs to the application. Focus on the selector or outside the workspace stays.

**Shortcuts.** The workspace is one [action region](#actions) around the selector and the view, with the current view's registry. While no region is active, shortcuts start at the first workspace the view records. If the view also records a [dash](#dash), they start at its default center instead, or first at a workspace inside that center. A workspace in a side panel, or beside a dash, gets no default. Input queued behind a switch by shortcut or selector meets the new view. For that, shortcut keys are [delivered](#actions) while any registered view has a registry, though only the current view's can run.

If the workspace switched after it was recorded, the view on screen is on its way out. Until the new one is drawn, keys pass over the old view's controls and actions and go to the regions around the workspace and the window. A combo's list open in the old view closes without an edit. The workspace's own selector is not part of the view and keeps working.

**Limits.** Pointer input keeps its usual target, the last layout drawn. A press or double-click on a tree in a view that has been switched away from, before the next frame, still selects or opens there and calls its callbacks, after `OnSwitch`. The same happens to a tree the application simply stops recording. Tab pressed in that same interval still moves through the old view's layout, and any focus it gives there is lost with the view. If `OnSwitch` itself switches again after a choice in the selector, the field shows the first choice until the next frame.

## Menus

A window can have one menu bar across its top. The framework draws the bar and its lists inside the window, the same on both platforms. The application owns the bar, its menus and their items, and attaches the bar once:

```go
work := &ui.Menu{Label: "Workspace", Items: []ui.MenuItem{
	{Label: "Viewer", Action: "viewer", Checked: func() bool { return ws.Current() == "viewer" }},
	{Separator: true},
	{Submenu: &ui.Menu{Label: "Zoom", Items: zoomItems}},
	{Label: "Reset", Action: "reset"},
}}
err := w.SetMenuBar(&ui.MenuBar{Menus: []*ui.Menu{
	work,
	{Label: "Help", Items: []ui.MenuItem{{Label: "About", Handler: d.about}}},
}})
```

`SetMenuBar` runs on the UI thread and returns `dfx2.ErrClosed` once the window starts closing. Replacing the bar, or detaching it with nil, closes any open menu. The bar takes 24 units above the view's padded root. An empty bar takes none, and a window without one behaves as before.

**Items.** Exactly one of these fields gives an item its kind. Any other combination panics when the list opens, and so does `Enabled` beside `Action`.

| Field | The row |
| --- | --- |
| `Action` | Runs a registered [action](#actions) by ID, looked up from the active region outward and then in the window's registry. The first enabled match supplies the handler and the shortcut shown. With no enabled match the row is disabled. |
| `Handler` | Runs a function of the menu's own. It shows no shortcut and is enabled unless `Enabled` says otherwise. |
| `Submenu` | Opens another menu beside the row, under that menu's `Label`. |
| `Separator` | Draws a line. |

The shortcut is a hint: choosing the row runs the action even where a nearer region binds the same keys to something else. `Checked` puts a checkmark beside a command. It reports the application's value and only the handler changes it. Both predicates run on the UI thread and should only read state.

**Changing the rows.** The framework reads labels and predicates each time it draws. To add, remove or rebind rows, assign `Items` a fresh slice with its own storage, and call `Invalidate` if nothing else asks for a frame. A list whose rows were replaced while it was open closes, with everything beyond it, and a press under way, or one that arrives before the change is drawn, chooses nothing, even if the labels match. Replacing a heading's own rows leaves the menu altogether. Rows edited in place are not noticed.

**Choosing.** The menu closes, then the handler runs once on the UI thread, outside the view, as a [shortcut's](#actions) does. Later input waits until the view has drawn the result. Focus and the action route stay where they were while a menu is open, so Reset resets the view that shows, and typing resumes in the field that had it.

**Pointer.**

| Input | Effect |
| --- | --- |
| A press on a heading | Opens its list, which stays open on release. A press on the open heading closes it |
| Moving to another heading while a list is open | Switches to that list |
| Moving onto an enabled command | Highlights it |
| Moving onto a submenu's row | Opens it. It stays open over ordinary rows of its parent, until another submenu's row |
| A release over an enabled command, after a press anywhere in the menus | Chooses it, by a click or by dragging from the heading |
| A press outside | Closes the menus and does nothing to what lies there |
| The wheel, or a list's scrollbar | Scrolls that list |

A submenu that opens under a held press does not choose the row it put there: that release leaves it open, until the pointer has moved to another row. There are no hover delays and no allowance for diagonal movement past another submenu's row.

**Keyboard.** F10 enters at the first heading, and again leaves from anywhere.

| Key | Effect |
| --- | --- |
| Left, Right | Move among headings, wrapping, and switch lists if one is open. Right on a submenu's row enters it, and Left inside one returns to its row |
| Down, Enter on a heading | Open its list at the first enabled row |
| Up, Down, Home, End | Move among enabled rows, wrapping, and keep them in view |
| Enter, Space | Choose the highlighted command, or enter the submenu |
| Escape | Closes one level |

Enter and Space act once per press, and the rest of that hold does nothing after the menu closes: neither its repeats nor its text reach a [text field](#text-fields). A highlighted row that was scrolled wholly out of sight is only brought back by the first press. While a menu is active nothing else gets input: other keys, shortcuts, the wheel and typing do nothing, and there are no resize or text cursors.

F10 needs a fresh press and does nothing during a drag. An open [combo](#combo) list and a focused text field keep it, so press Escape first. With a bar attached, F10 always means the bar, over any action bound to it. Without one, F10 is an ordinary shortcut. It arrives with the [shortcut keys](#actions), so a bar turns those on even with no registry, including Win32's claims on Alt gestures.

One row or heading at a time is the target of the pointer or the keys, whichever moved last. Scrolling a list under a still pointer after a key leaves the key's target alone, and the pointer takes over when it crosses into another row. Losing native focus closes the menus. A lost capture or an input overflow cancels a press under way.

**Appearance.** Rows are 22 units and separators 9, with checkmarks on the left and shortcuts and submenu arrows on the right. A list opens below its heading, and a submenu beside its row, on the left if only that side has room. Each moves as far as it must to stay in the window, can use the whole height below the bar and scrolls beyond that. Long labels are clipped. Headings that do not fit are clipped too; Left and Right still reach them.

**Limits.** There are no context menus, mnemonics, bare Alt activation, icons, custom rows or section headings. Menus must not contain themselves.

## Canvas

```go
side := 50 * d.zoom
f.ScrollXY("content", ui.Layout{Gap: 10}, &d.scroll, func(f *ui.Frame) {
	f.Canvas(ui.Layout{Width: 4*side + 30, Height: side}, func(c *ui.Canvas) {
		for i, color := range colors { // ui.RGB(204, 51, 51), ...
			c.FillRect(float64(i)*(side+10), 0, side, side, color)
		}
	})
	f.Label(fmt.Sprintf("Viewing at %.2f%%", d.zoom*100))
})
```

A canvas is one ordinary layout item whose contents the application draws. It is keyless and passive: no hit target, focus, retained state or animation of its own. Nothing about it survives the frame.

**Size.** Layout decides it before anything is drawn, and the drawing never affects it. An empty `Layout` fills the room left along its container's main axis, as a [scroll area](#scroll-areas) does, and the room offered across it. Explicit sizes, flex weights and bounds follow the usual [layout](#layout) rules. On an axis with no bound and no size, the drawing area is 120 wide or 80 high, with padding added around it. `Padding` insets the drawing area and `Gap` is unused. For a drawing larger than its place, put the canvas in a `Scroll` or `ScrollXY` area.

**When it draws.** After the view returns and layout is solved, the framework calls `draw` once, on the UI thread, as it builds the frame's drawing commands in place order. A canvas none of whose drawing area shows within its enclosing clips is not called. The view's `Frame` has expired by then, so a canvas records no controls. The `Canvas` is valid only during the call; using it afterwards, or a non-finite argument, or a negative size, thickness or radius, panics. A panic or a text failure in `draw` fails the frame as one in the view does.

**Coordinates.** Logical units, with the origin at the top left of the drawing area. `Size` reports the whole drawing area allocated in this frame, whatever is clipped, so a scrolled canvas draws as if unclipped and the area shows its visible part. The surface scale applies once. Rectangle edges round to whole physical pixels independently, so shapes that share an edge in logical units share it on screen, and sides at fractional sizes can differ by a pixel. Lines and rounded corners are antialiased at their exact positions.

**Drawing.** Commands composite in call order over what is already there, clipped to the drawing area and the layout around it. Later items draw over the canvas as usual, and an open combo list draws above it.

| Method | Draws |
| --- | --- |
| `FillRect(x, y, w, h, color)` | A rectangle from its top left |
| `StrokeRect(x, y, w, h, thickness, color)` | A border inside the rectangle, each pixel covered once, so a translucent border has even corners; at least one pixel thick |
| `FillRoundRect(x, y, w, h, radius, color)` | A rectangle with antialiased corners, the radius limited to half the shorter side |
| `Line(x1, y1, x2, y2, thickness, color)` | An antialiased segment, its ends cut flat at the endpoints. Only the part near the clip is rasterized, so a long line costs what its visible part does |
| `Text(x, y, text, color)` | The first line of text, unwrapped, in the UI font, with its line box's top left at `(x, y)`. Text after the first line break is never shaped or cached |
| `TextSize(text)` | That line box's width and height; empty text measures zero |

`Color` is `image/color.NRGBA`, straight alpha: `RGB(r, g, b)` is opaque, and `RGBA(r, g, b, a)` runs from 0, transparent, to 255. Text uses the window's [text system](#text): the same font, shaping, fallback and caches as labels. Color glyphs take the text color's alpha too, so transparent text draws nothing.

**Limits.** There are no circles, curves, paths, gradients, images or transforms, no font choice, size or alignment, and no multiline text. A canvas cannot be pressed or scrolled by itself: interaction is for the [node canvas](#node-canvas).

## Node canvas

```go
edits := f.NodeCanvas("graph", ui.Layout{Flex: 1}, &e.canvas, func(g *ui.Graph) {
	for _, n := range e.nodes { // back to front
		g.Node(n.id, n.pos, ui.NodeFlags{Selected: n.selected}, func(n *ui.Node) {
			n.Title("Gain")
			if n.Zoom() >= 1 {
				n.Controls(func(f *ui.Frame) { e.level, _ = f.Slider("level", "Level", e.level, 0, 1) })
			} else {
				n.Label(fmt.Sprintf("Level: %.2f", e.level))
			}
			n.Input("gain.in", "Input")
			n.Output("gain.out", "Output")
		})
	}
	for _, l := range e.links {
		g.Link(l.id, l.from, l.to, ui.LinkFlags{Selected: l.selected})
	}
})
e.apply(edits)
```

A node canvas shows a graph the user can navigate, rearrange, adjust and connect. The application owns the graph: IDs, positions, links, selection and stacking. It declares all of it in every evaluation and applies the edits the call returns. The application also keeps a `ui.NodeCanvas` for each view of a graph, whose zero value is ready to use. That holds the pan and zoom. The [node canvas example](../../examples/dfx2_example_nodecanvas/README.md) ports dfx's.

**Declaring.** `declare` and each node's body run once per evaluation, during the call, even while the canvas is clipped away. Nodes come back to front, then links. The `Graph` and `Node` are valid only in their own functions. IDs may be any comparable values, compared as Go values. Nodes, pins and links share one namespace within a canvas. A link whose pin is not declared in this evaluation is neither drawn nor hit. These panic: a nil state or function, a nil, incomparable or repeated ID, a non-finite position, a second title or one after another row, and nil or late `Controls`.

**Contents.** The declared position is the node's top left corner. A node grows right and down to fit its rows: an optional title in a band, then labels, pins and controls in the order declared. A label or a pin shows the first line of its text. A pin's circle sits on the node's left edge for an input and the right edge for an output. `NodeFlags.Accent` colors the band, the pins and the selected border, and `LinkFlags.Color` a link. A zero color means the default.

**Controls inside nodes.** `Node.Controls` calls its body once, where it stands among the rows, and lays the controls out as a column there, 4 units apart. Rows, columns, scopes, labels, meters and the usual controls work as they do elsewhere, and edits come back through their own return values. Layout values are canvas units, so the controls zoom with the graph, and their drawn size is what the pointer meets. The node's ID scopes the keys: two nodes can both have a `"level"`, and a control keeps its focus and its drag while the application raises, moves or relabels its node. Replacing the `ui.NodeCanvas` at a key removes the old controls. `Node.Zoom` is the zoom of this declaration, so a node can show value labels when it is small. Leaving the controls out removes them by the [usual rules](#controls-and-input): focus and any drag end, and the application keeps the values. Take care with an edit that changes a node's pins: apply it, declare the pins it leaves, then declare the links after all nodes.

A nearer node covers the controls behind it. The pointer reaches only what shows and is not covered. The keyboard goes by what [scrolling](#scroll-areas) could show of a control, less what nearer nodes cover. While part of that is left, the control stays in the Tab order, and if none of it shows, Tab or the first key scrolls it in. With nothing left, Tab skips the control and it ignores keys, though it keeps the focus if it had it. An open [combo](#combo) list closes without a choice once no part of its field shows. An open list lies over the whole window, at the window's own scale.

**Edits.** `GraphEdits` is empty unless the user asked for something.

| Field | When |
| --- | --- |
| `NodeRaised` | A press on a node, its pins and controls included. Bring it to the front by declaring it last |
| `SelectionChanged` | A press on a node or link, or a click on empty space, when that differs from the `Selected` flags declared. It replaces the whole selection. Nil means unchanged, and an empty `GraphSelection` clears it |
| `NodesMoved` | The release of a drag, with where the node started and where it was dropped |
| `LinkCreated` | The release of a connection on a pin: `FromPin` is the output and `ToPin` the input, whichever end the drag began at |

A control's edit arrives while the graph is being declared, in the same evaluation as the `NodeRaised` of its press.

The application may apply, adjust or decline each. It declares a link of its own for a connection it accepts. The canvas checks only that the two pins are still there and face opposite ways: types, duplicates and limits are the application's. The canvas then takes no input until [one more frame](#frames-and-scheduling) has drawn what the application kept, so the next click meets that graph. The application needs no `Invalidate`.

**The left button.** The front node under the pointer wins, over links too. A press on its title or body raises it, selects it and may start a drag. A press on a control only raises the node, and the control takes the same press as usual. A press within 10 logical units of a pin's center, at any zoom, only raises the node and may start a connection. On one node a control comes before a pin and a pin before the body, so a front pin's reach wins over a slider on the node behind. A fader away from its thumb counts as body. Otherwise the press selects the nearest link within 6 logical units of the curve on screen, at any zoom, and the later declared of two as near. A click on empty space clears the selection on release, and a drag there does nothing. A press anywhere but on a control clears control focus and focuses the canvas's [action region](#actions), if it is in one. Tab skips the canvas and visits the controls in it.

A drag starts once the pointer is more than 6 logical units from the press. The canvas then draws the node, with its links, where it would land. The application hears nothing until the release, which reports one move, or none if the node is back where it started. The canvas does not snap: the application can, when it applies the move.

**Connections.** Drag from a pin, output or input, more than 6 logical units to draw a bright curve from it to the pointer. Within 24 units of a pin of the other direction the free end takes the nearest one and highlights it. Only pins that show count: inside the canvas and not behind a nearer node. The snap is decided afresh on every redraw, so it lets go if the graph moves away under a still pointer. Outside the visible canvas the drag goes on without snapping. The release decides once more, against the graph on screen. On a pin it reports one `LinkCreated`, elsewhere nothing. The connection is dropped if a pin has gone or changed sides by then, and the drag ends if that happens to the pin it began at. A click on a pin starts nothing.

**Pan and zoom.** Dragging with the middle button pans, over nodes, controls and links as well. Control with the wheel zooms one level per notch around the pointer: 25, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140 and 150%. Fractions of a notch add up, and reversing drops them. The plain wheel does nothing here and scrolls the area around the canvas as usual. That area's [hold](#scroll-areas) also keeps Control+wheel from zooming a canvas scrolled under a still pointer. Neither panning nor zooming moves focus, changes the selection or reports an edit.

Over a slider or fader inside a node the wheel adjusts that, and there Control makes the step ten times as large. Zooming that has begun goes on all the same: the canvas holds Control+wheel until an event arrives more than 6 logical units from where the zoom began, or until a press, native focus loss or the canvas's removal. A slider that comes up under a still pointer is therefore safe. To give it the wheel, move the pointer along it. A changed zoom is shown before any later input runs, so a click or a Tab already queued meets the controls of the new zoom.

`View` returns the pan and zoom, and `SetView` changes them, taking the nearest level and the larger of two as near. `SetView(ui.CanvasView{Zoom: 1})` resets. Compare `View` between evaluations to save it. A view set after the canvas was recorded, by a button below it for example, shows in the next frame without an `Invalidate`. Presses and zooms already queued wait for it, and so do Tab, and keys and text for a control inside a node. They wait the same way after a pan. Escape never waits, and Tab cancels a gesture before it waits.

**One gesture at a time.** The first of the two buttons owns the pointer until its release. The other does nothing meanwhile, on the canvas or any control. Escape cancels a drag, a connection or a pan and goes no further. So do Tab, losing focus or capture, an input overflow, `SetView`, and the canvas, the node or the pin leaving the view. `SetView` ends a drag of a control inside a node too, keeping the value it last reported. A canceled drag reports no move. A canceled pan stays where it was. Selection and raising already reported stand.

**Drawing.** The size follows the [canvas](#canvas)'s rules and never the graph's. On each axis a point appears at `origin + (point + pan) × zoom` in logical units, the origin being the drawing area's top left. Hits use the drawn positions in physical pixels, and only what shows can be hit. Text is shaped at the zoomed size, and its width does not scale exactly. A node's right edge and output pins can therefore shift by a few pixels against its corner from one level to the next.

**Limits.** Scroll areas, trees, multiline text fields, dashes, workspaces and node canvases do not work inside a node, and nothing refuses them yet. Tab does not pan to a control outside the canvas's view: it skips it. There is no hover highlight, group selection, fit, mini-map, undo or keyboard navigation of the graph. Nothing scrolls when a drag reaches an edge. A left click during a pan is otherwise ignored, but it ends an input method's unfinished composition or a pending dead key in the focused [text field](#text-fields), and that text is lost. This is a deferred [defect](../future/roadmap/keep-a-composition-through-a-left-click-during-a-middle-pan.md). On Win32 the [input-order defect](#controls-and-input) can deliver a quick Control+0 before the button-up that preceded it. The drag is then canceled before its move is reported. A move already reported is unaffected.

## Frames and scheduling

A frame is one evaluation of the view: the framework calls `draw` once, measures the record, renders it and presents the image. Layout, rewrapping and exposure never call `draw` again. Frames arise from input, `Invalidate`, a changed surface size or scale, and active animation. A changed [text draft](#text-fields) or an edit to a [node canvas](#node-canvas)'s graph also schedules one frame without input to read back what the application kept. An exposed window whose image is still valid only repaints the retained image.

`Invalidate` is safe from any goroutine, never waits and never uses one of the window's 256 post slots. It advances a per-window generation under the runtime's producer mutex and shares the ordinary wake and wake-failure machinery; repeated calls coalesce and no goroutine is created. A frame clears only the generation it sampled at its start, so an invalidation racing a frame in progress causes a later frame. After the window starts closing, `Invalidate` returns `dfx2.ErrClosed`.

Each window has its own scheduling state: surface size, scale and visibility, a generation mark, a next animation deadline and a frame counter. A dispatch turn renders at most one frame per due window, in rotating window order, after the turn's bounded public callbacks; a frame requested while rendering waits for a later turn. A frame clears the window's animation request as it starts, and the view renews it only if another frame is needed; the next deadline is the frame's start plus 1/60 s of monotonic time. That is one-shot pacing, not display synchronization. Missed frames neither slow animation nor cause a catch-up burst, because animation reads elapsed time.

One app-owned one-shot timer on the runtime's supervisor serves the earliest live deadline and delivers through the private wake path; rendering stays on the UI thread. No live deadline means no armed timer, so an unchanged, settled window does no periodic work. A deadline the supervisor first sees already due is delivered by an immediate wake; an armed timer keeps its deadline even when the supervisor evaluates late. Timers stop before the dispatch target is released.

Windows reported hidden by the backend (unmapped or minimized), and zero-sized windows, render nothing and keep no armed deadline, while keeping their dirty mark. Eligibility is checked again as each selected frame starts, so a window that becomes hidden or zero-sized after the turn selected it, for example through a synchronous surface change during an earlier window's frame, runs no view and presents nothing; its queued input and invalidation wait for restoration. The core checks eligibility again before presenting. If the surface becomes hidden or zero-sized during its own frame, the core skips presentation and leaves a redraw pending for restoration. Input the view consumed stays consumed, and an open window can still release pointer capture for the completed gesture. No shipping backend is known to report such a change synchronously; the fake backend does. GTK/Wayland may not report minimization; its accepted limitation is described below. Becoming visible again renders once at the current monotonic time if the window is dirty or its animation deadline has passed. Compositor occlusion of a mapped window is not detected.

Closing seals content work at once: no further frame starts, a frame already rendering is not presented, the window's deadline stops counting toward the timer, and `Invalidate` is refused. After native teardown and its final callback, the content's caches, retained state and Go frame are released on the UI thread, outside the runtime's mutex. Until that release returns the window stays registered as closing: `Inspect` counts it and shutdown diagnostics report `content-release-pending=true`. Only then is it removed and `Done` closed.

Only one dispatch turn runs at a time, whichever native path delivered it, and setup counts as one. The core refuses a wake that arrives during a turn: no application callback, frame or view evaluation ever nests inside another. That wake is spent, so the running turn's closing check requests another if work remains. Backends need no knowledge of the refusal. On GTK it does not arise in practice; on Win32 it backs the size/move guards described below.

A view or canvas panic, a rendering error (for example an image over the size limit), a text-system error, a presentation failure or a failed capture release enters the runtime's fatal cancel-and-drain path with the window ID and frame number in the error. A panic in content release is a cleanup failure: `Run` returns it, with its stack, alongside any earlier failure.

## Rendering

Each window renders into one reusable, opaque, premultiplied BGRA frame on the CPU: clipped fills, antialiased lines and rounded rectangles, glyph coverage masks and premultiplied color glyphs, which a translucent text color fades. Logical geometry multiplies by the surface scale into physical pixels. Image dimensions use checked arithmetic and a 256 MiB limit per image; exceeding it is a reported rendering failure, and a failed resize keeps the previous frame. Storage is reused unless it is more than four times the new size.

Presentation hands the complete frame to the backend, which copies it synchronously into storage the backend owns; native code never retains the Go slice. That copy keeps ownership simple for the first renderer and has not been measured as a bottleneck.

## Text

Text runs through a private engine seam. The single engine, go-text, finds faces with per-rune fallback (preferred families, then the generic emoji family), shapes with its HarfBuzz port, resolves bidi levels and UAX #14 break opportunities, and rasterizes outlines with slight vertical hinting: zones and the x-height overshoot snap to whole pixels, while advances stay fractional. Pens are positioned to the nearest quarter pixel and baselines to whole physical pixels. PNG color glyphs (Noto Color Emoji's strikes) are scaled. SVG glyphs use their fallback outline when one is present. Formats the engine cannot draw, including SVG without a fallback outline, COLR paint and other bitmap encodings, render as a visible hollow box rather than blank space. Spaces inside fallback-font runs take the preferred face, so a space after an emoji keeps normal width.

Shaped data crossing the seam is engine-neutral and owned: font and glyph IDs, glyphs in visual order with cluster, advance and offsets, runs with bidi level and line metrics, and break classes. Wrapping and line assembly are shared code over that data. A paragraph is shaped once per text and size; a new width rewraps the same shaped runs without reshaping and without mutating them. Lines reorder runs by the UAX #9 L2 rule from their levels; trailing whitespace keeps its glyphs but no advance. Paragraph direction is always left to right; there is no ellipsis or justification. A label has no caret or selection. A [text field](#text-fields) shapes each line it shows as a paragraph that never wraps, keeps the advance of trailing spaces, and divides a cluster that draws several graphemes evenly among them.

Each window owns bounded caches: at most 16 MiB of glyph pixels, and 1 MiB of paragraph payload in at most 256 entries, including shaped data, wraps and owned UTF-8 cache keys. The shaped-run array is charged by capacity, including spare slots retained after append growth. A key is copied only when its paragraph is admitted, so a substring cannot retain its caller’s larger backing allocation. Admission reserves the key bytes once, and rewrapping preserves that charge; transient paragraphs retain no UTF-8 key. Glyph rasters are keyed by font, glyph, physical size (scale included) and quarter-pixel position; mask and color glyphs are stored separately and share the pixel budget. Entries are evicted only between frames, least recently used first, to restore the budgets and then to make room for entries the last frame could not admit. Every reference handed out during a frame stays valid until the frame ends, and evicted storage is dropped, never recycled. An entry that does not fit is used transiently for that frame only. Because entries the last frame used are never evicted, a window whose steady working set exceeds a budget uses the excess transiently every frame, rasterizing or shaping it again each time; transient scratch is bounded by the image limit and released when the frame ends. Wrapping is charged before it is kept, because a narrower width can more than double a paragraph's payload. Both the cache and transient scratch charge the full capacity of the wrapped line array and each line’s positioned-glyph array, including spare slots. A cached paragraph stores a new wrap only if the paragraph budget still holds; otherwise the new lines are lent as scratch for that frame, the entry keeps its previous wrap, and the shortfall is made up by evicting unused entries between frames, so a later frame stores the wrap without reshaping. Replacing a cached wrap already returned in this frame moves its old buffer into scratch accounting until frame end. An uncached paragraph charges every new wrap in full to scratch, retaining the charge for its earlier wraps. Reusing the stored wrap at the same width adds no charge. Exceeding the scratch limit is refused with an error, which fails the frame, and nothing is stored.

The frame's draw commands drop their borrowed text lines before scratch accounting resets, including on rendering errors and panics. The scene retained for internal inspection contains layout and command metadata, without text buffers.

Font discovery is separate from those budgets. The system font index is built on the first UI frame, cached on disk under the user cache directory (`dfx2/fontscan`), and kept with its loaded faces for the life of the process, like the native toolkit libraries. Windows hold only font IDs; closing a window releases its caches. The preferred family list defaults to `sans-serif`.

## Linux presentation

A content window adds a GTK drawing area to its toplevel before the window is shown, with the area referenced by the backend until the window's final release. Permanent shared callbacks, routed by numeric token, handle the area's `draw`, `size-allocate`, `notify::scale-factor`, `map` and `unmap` signals and the toplevel's `window-state-event`. Surface handlers copy the allocation, GTK's integer scale factor and visibility (mapped and not withdrawn or iconified) into a `SurfaceChanged` event only when one of them changes. The draw handler only paints the retained image; it never asks the core for a frame. After setting the source and painting, it checks `cairo_status` on the drawing context. A non-success status increments `PaintFailures` and retains the first pending error with the window ID, retained image size and status code. `Pump` reports it through the application failure path before blocking again; no further application dispatch is admitted while the error awaits delivery. A native wake deferred for that reason remains pending and is delivered on the next `Pump` call, so shutdown can safely coalesce into it. The core cancels and drains normally, and `Run` returns the failure. The Cairo error path has injected-call coverage; the native auditions exercise successful painting.

Presentation copies the frame into a Cairo-owned ARGB32 image surface: flush, row-by-row copy honouring Cairo's stride, mark dirty, set the device scale, queue a draw. Same-sized frames reuse the surface. A size change creates, checks and fills the replacement before destroying the previous surface, so a Cairo failure keeps the last valid image; an error surface is destroyed too. Content and drawing signals disconnect before teardown, and the retained surface is destroyed with the backend's final references after the destroy signal stack returns, before destruction is acknowledged.

GTK 3 learns of minimization only when the window system reports it. Under X11 (including XWayland) iconified windows suspend rendering and deadlines. In the GNOME Wayland session tested, a minimized window stops painting but GTK reports no iconified state, so frames and animation deadlines continue while it is minimized. The scale is GTK's integer factor; fractional desktop scaling is applied by the compositor afterward.

The drawing area is the one focusable widget, grabbing focus before the window is shown and again on each press. Input signals read their events through GDK's accessors rather than struct offsets, through permanent shared callbacks routed by token. Keys widgets use stop at the handler, which keeps Tab from GTK's own focus chain; so do shortcut keys while actions are attached. `GDK_2BUTTON_PRESS`, which follows a double-click's second ordinary press, becomes a double-click for the left button. A triple-click's extra event is ignored. GTK's [implicit grab](https://docs.gtk.org/gtk3/input-handling.html) keeps a drag routed to the area outside the window. It has no revocation call, so `ReleaseCapture` only stops holding the cursor. A second button pressed during the grab joins it, and it lasts until both are up. A canceled gesture ignores the remaining pointer events, and the grab ends at the button-up edge. `grab-broken-event` and a shadowing `grab-notify` report capture loss; focus-out reports focus loss.

The area also takes `scroll-event` with GDK's smooth-scrolling mask. A smooth event's deltas are the wheel movement, the vertical one negated: GDK counts one unit to a notch. A discrete step in any direction counts as one notch, unless GDK marks it as emulated from smooth input it also delivers. A smooth scroll's empty stop reaches GTK unhandled. Under GNOME's Wayland session one discrete notch arrived exactly once, and continuous scrolling arrived at a tenth of a notch per compositor unit. Under XWayland, driven by the nested shell's virtual pointer, GDK reported the first smooth scroll on each axis after each pointer motion with a zero delta, so that notch was lost; later notches at the same position were exact. This is an accepted, documented limit for now. Whether a physical mouse in an X11 session behaves the same is untested; a [follow-up](../future/roadmap/check-the-first-x11-wheel-notch-with-a-physical-mouse.md) tracks it. Smooth scrolling stays on everywhere, because turning it off stops touchpad scrolling under Wayland. See the [stage 2 record](../../evidence/example-ports/stage-2.md).

**Text.** A content window gets a `GtkIMMulticontext` with its first text request, which sees a key press before anything else while an editor has focus. A key the input method keeps has no other effect. Commits inside a key press are delivered with it, in order. A commit at any other time, or after unfinished text was shown, counts as a composition's result and carries the target it began under. Before a left press, a Tab or a new target is delivered, the context is reset and loses focus, always: IBus keeps composing after a reset alone, and under X11, where its GTK module takes keys through a snooper, it never says that it is composing. Until the core names the next target, keys are translated directly, which keeps plain typing after Tab whole. IBus also hands back keys it has seen, marked with bit 25 of the state, and only so marked is a second press with the same time the same press; on Wayland a held key's repeats carry the first press's time. The clipboard is GTK's, answered by callback, and the text offered stays in Go until another owner takes over.

Under X11, IBus's module prints a one-line warning about surrounding text on stderr. Ctrl with a letter needs a layout that produces that Latin letter, as [shortcuts](#actions) do.

A frame's cursor zones, a [dash](#dash)'s draggable gutters, the rows of an open [combo](#combo) list, an active [menu](#menus)'s rows and headings or a text field's I-beam, are resolved inside the backend. While a window has zones, `gdk_window_set_events` adds plain motion and crossings to the area's event mask; they are removed with the last one. Over gutters that motion only chooses the pointer's shape: it never enters the queue or requests a frame. Rows ask for hover, so the backend sends one `PointerMove` when the row under the unpressed pointer changes, at (-1, -1) when the pointer leaves the window. It compares the row with the one at the last position it sent, so moving within a row sends nothing. When rows arrive or scroll, `gdk_device_get_window_at_position_double` says where the pointer is now, because the last position sent can be elsewhere in its row. A `PointerMove` found that way is marked `Refreshed`, so a menu can tell rows that moved from a pointer that did. The cursor is also looked up from the pointer's current position when zones change, so it is right under a pointer that has not moved. A left or middle press fixes the shape until no such button is held, the grab breaks or the gesture is canceled. A window that never has zones keeps its event mask.

## Windows presentation

A content window has no child surface: the framework draws its client area directly. Surface events come from `WM_SIZE` and `WM_SHOWWINDOW` and from `WM_DPICHANGED`, whose scale is the window's DPI over 96, carrying the full client rectangle in physical pixels, only when a value changes. `SIZE_MINIMIZED` clears visibility and keeps the last client size, because Windows reports 0×0 while minimized and restoring an unchanged window should not read as a resize. Closing seals these reports.

Presentation copies the frame row by row into one `VirtualAlloc` allocation per window, then calls `InvalidateRect`, which only marks the window. Storage carries 25% headroom up to the 256 MiB limit, so growing by dragging rarely reallocates, and it is reused unless more than four times too large. A replacement is allocated and filled before the old allocation is freed, so a failed allocation keeps the last image and enters the fatal path. Native storage is a workaround the [text spike](../future/text.md) found for black frames: GDI set no lines for Go heap frames straddling a 4 MiB boundary. That allocation-boundary explanation remains an inference from one host.

`WM_PAINT` runs `BeginPaint`, `SetDIBitsToDevice` with a top-down 32-bit `BI_RGB` header, and `EndPaint`. It never asks the core for a frame. `WM_ERASEBKGND` fills only what the retained image will not cover, in black, so a grown window shows black rather than the class's white until its next frame. A failed `BeginPaint`, a failed fill, or a blit that sets no lines fails the application: the step counts in `Counters.PaintFailures` and its error reaches `Run` through `Pump`, with `EndPaint` still balancing a successful `BeginPaint` and `DefWindowProc` validating after a failed one. There is no exception for lock screens or disconnected sessions. On the tested Windows 10 RDP host, paints continued through both transitions with zero failures; this does not establish behavior on every host or at a changed reconnect resolution. Retained storage is freed after `WM_NCDESTROY`'s stack has returned, immediately before the destruction acknowledgment. A failed free keeps the allocation owned by its window: the first failure fails the application, `Counters.Problem` carries it to the shutdown diagnostics, and a one-shot 10 ms timer on the dispatch window retries it. The window's `Destroyed` waits until every allocation is released, so a persistent failure keeps `Done` and `Run` pending, as other stuck native cleanup does. `Destroyed` also carries each allocation's first error, so `Run` returns it even if an earlier failure took first place and the retry later succeeded. Ordinary windows keep the default paint and erase handling.

Windows has no implicit grab, so a left or middle press on a content window takes `SetCapture`, and it is given back when neither button is held any longer. As under GTK, a middle click during a left drag does not end it. `WM_CAPTURECHANGED` reports a loss only when something else took it, such as a size/move loop or another window's press; the backend's own release clears its flag first. `WM_KILLFOCUS` releases capture at once, because no frame may run until the window is visible again. Client coordinates are signed, because a captured pointer can be left of or above the window, and divide by DPI over 96 into logical units. Taking and releasing capture count as native operations for the size/move guards below. `ReleaseCapture` cannot break a size/move loop's capture, because the loop's taking it already cleared the backend's flag. `WM_MOUSEWHEEL` carries screen coordinates, which `ScreenToClient` converts before dividing by DPI over 96, and multiples of `WHEEL_DELTA` (120) to a notch, with fractions kept. Windows sends it to the focused window, or with inactive-window scrolling to the one under the pointer; either way the target is whatever lies at its position. A failed conversion drops the message to `DefWindowProc`. Control and Shift come from the message's own key-state bits, recorded when the notch happened, because the pre-dispatch pass can retrieve a later key release first. The message carries no Alt bit, so Alt is read with `GetKeyState` at dispatch: releasing Alt quickly after a notch can make that notch a full step instead of a tenth. That timing limit and the broader [input-order follow-up](../future/roadmap/preserve-win32-click-and-key-order-in-the-pre-dispatch-pass.md) stay open. `WM_MOUSEHWHEEL` follows the same rules for sideways movement, positive to the right. The window class asks for double-clicks with `CS_DBLCLKS`, so Windows sends a double-click message in place of the second press. The backend delivers that press first, for all three buttons and with the usual capture and cursor, and then a double-click for the left one. Keys and modifiers come from `WM_KEYDOWN`, `WM_KEYUP` and `GetKeyState`; unused keys reach `DefWindowProc` unchanged, and system keys are not intercepted, except for claimed [action](#actions) shortcuts and one more case: a content window answers `WM_SYSCOMMAND` `SC_KEYMENU` with no character itself, the command `DefWindowProc` raises when Alt (or F10) is released on its own. Left to `DefWindowProc`, a window without a menu bar enters an invisible keyboard menu mode, a modal loop that consumed every wheel message and the next Tab and ran no core turn until a key ended it; the [stage 2 Windows investigation](../../evidence/example-ports/stage-2.md#windows-investigation-and-fix--the-alt-wheel-stoppage--2026-11-30) traced it. Alt+Space still opens the system menu (its command carries the space), Alt+F4 still closes, Alt+Tab never reaches the window, and ordinary and browser windows keep the native behavior. The [native Windows controls audition](../../evidence/synthetic-mixer/windows/stage-3/results.md) exercised capture across window edges, signed coordinates, button-up release, navigation keys and focus loss during a drag. `ReleaseCapture` inside a real size/move loop remains modeled only; native capture loss to a menu or another process was not provoked. Native DPI transitions also remain untested. Ordinary windows deliver no input events.

**Text.** `TranslateMessage` posts the character a key press gives as its own message, so right after dispatching `WM_KEYDOWN` the pump fetches and dispatches that window's `WM_CHAR` and `WM_DEADCHAR`: the next key or click must not overtake it. Surrogate halves are joined, and control characters are dropped, since their keys arrive as keys. The input method is the default one, placed at the caret, and its result is read from `WM_IME_COMPOSITION` and kept from `DefWindowProc`, which would send it again as characters. Before a left press, a Tab or a new target, a composition is canceled and a pending dead key is cleared with `ToUnicodeEx`. A result the input method delivers during or after the cancellation is dropped; until the core names the next target the window has no input context. The clipboard is written on the UI thread and read on another, since its owner may be slow to produce the text, and the answer is delivered just before the turn its wake starts. That read can outlive its window and `Run`; an answer for a window that is gone, or a backend that has closed, is dropped. If its wake fails, the answer waits for the next turn something else starts. The [Windows return](../../evidence/example-ports/stage-7.md#windows-results-72) exercised all of this natively, with a slow clipboard owner; an input method with a candidate list and display scaling were not.

Cursor zones are answered from `WM_SETCURSOR` over the client area, with `GetCursorPos`; outside them `DefWindowProc` shows the class arrow. Only the rows of an open list, and a menu's headings, use `WM_MOUSEMOVE` without capture, under the same rules as [GTK](#linux-presentation), with `TrackMouseEvent` asking for `WM_MOUSELEAVE`. Windows sends no `WM_SETCURSOR` under capture, so a left or middle press sets the shape itself, and the end of capture and changed zones set it again if `WindowFromPoint` finds the pointer over this window's client area. While any drawn window has capture, the others only store their new zones. In the [Windows two-window test](../../evidence/example-ports/stage-5.md#windows-results), the resize cursor held over the second window as its panels changed. Releasing the drag restored the arrow before the pointer moved.

Desktop composition retains window contents, so occluding and uncovering a window normally sends no `WM_PAINT`. Exposure still repaints correctly when it does arrive; the audition forces one with `InvalidateRect`.

## Dispatch during Windows size and move loops

Dragging a title bar or border runs a modal loop inside `DefWindowProc`, so control does not return to `Pump`. During that loop every window keeps receiving bounded dispatch turns, so frames and posted callbacks keep advancing:

- `WM_ENTERSIZEMOVE` and `WM_EXITSIZEMOVE` track the loop's window. `WM_APP` still only latches readiness; inside a loop it additionally schedules delivery. It never runs callbacks from its own handler.
- Delivery is a one-shot timer on the application's message-only dispatch window, with a 10 ms delay (`USER_TIMER_MINIMUM`) that yields to the loop's own input and paint. Its handler kills it on entry, then delivers one ordinary core turn: at most 64 callbacks and one frame per window. A turn leaving work behind requests a wake, whose message arms the next one-shot; animation deadlines arrive the same way, from the supervisor's timer. So modal frame pacing is the deadline plus this delay, and animation stays correct because it reads elapsed time.
- With no latched wake nothing is armed, so holding a drag still on a settled application runs no timer at all.
- A turn runs only with the loop established, no other turn active and no unfinished native operation. `Create`, `Destroy`, `SetTitle`, `ShowWindow` and DPI repositioning count as native operations. A refused delivery keeps the wake latched; the end of that turn or operation re-arms. Leaving the loop kills the timer and hands any latched wake to `Pump`, which delivers it when the message's stack returns. A latched native failure also holds delivery, so the failure reaches appcore through `Pump` before more callbacks start. The cost is a known limit: once a native failure is latched inside a size/move loop, ordinary callbacks stop, but the core receives the failure only when the drag ends, so cancellation and drain wait for the mouse. A failed `SetTimer` keeps the wake and reports through `Pump` the same way.
- Timer IDs are never reused, so a late `WM_TIMER`, which `KillTimer` does not remove from the queue, cannot pass for the live timer. Release stops any armed timer before destroying the dispatch target.
- Destruction is acknowledged only after the destroyed object's stack has unwound. Another window closed during a loop is acknowledged right after the turn that destroyed it, so its `Done` does not wait for the mouse. The loop's own window can be destroyed from a turn inside its loop. The backend stops modal delivery and acknowledges once `Pump` regains control, tolerating an absent `WM_EXITSIZEMOVE`. Native validation confirmed that destroying the dragged window ends the loop and drains; it did not log the exact exit-message sequence.

Only size/move loops have this. A system menu, or other modal loops native code runs inside `DefWindowProc`, still defers callbacks until it ends, with wakes latched rather than lost. A press on a title bar may also block briefly before Windows announces a loop; the manual audition observed a pause under one second. Minor flicker while resizing and Alt+F4 being ignored during a drag were also reported.

Cleanup retries have a failure-only fallback when `SetTimer` fails: `Pump` pauses 10 ms, retries pending frees and services a message without blocking. This limits message servicing to roughly 100 messages per second, cannot retry while a native size/move loop holds `Pump`, and skips a retry on a `Pump` call that delivers a wake. Ownership and diagnostics remain live. These limits are documented; this fallback was not exercised by native Windows validation.

## Internal surfaces

`appcore.OpenContent`, `appcore.Invalidate`, `appcore.SetActionKeys` and the `Content` interface are the private bridge `ui` uses; a frame's `ActionKeys` result keeps the backend's shortcut opt-in current, and its `CursorZones` and `TextInput` reach the backend when they change. While its `Awaiting` names a clipboard read, the core holds the window's input back until the answer, Escape or focus loss settles it. `Reread` asks for one frame that lends no input, after a text field reported a draft or a node canvas an edit. A frame must consume at least one of the events it was lent, or the core fails it, since it would be rendered again at once forever. `Waiting` lifts that for the one frame in which a press, zoom or key waits for a node canvas view that has not been shown yet. `appcore.Inspect` reports frames, animating windows and deadline timers armed, `InspectContent` adds queued input and overflows, and the backend counters add presents, exposure paints, paint failures and, on Win32, size/move loops, modal turns, timers and refusals. `appcore.ContentWindows`, `InspectContent` and the backend audition hooks (resize, iconify/restore, exposure, retained-image PNG snapshot) serve the [mixer example](../../examples/mixer/README.md)'s native scripts. `appcore.AuditionContent` returns a live window's content on the UI thread, refusing closing windows, so the example can read each window's text cache counters through the content's `TextStats` method. The example may also set `text.DefaultBudget`, which each window copies as it opens, and its fixtures install pinned fonts with `gotext.Preset` before the shared engine first loads. None of them is public API. The root package imports none of the UI, renderer, text or font packages, which a transitive import test enforces.
