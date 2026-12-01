# Example ports stage 2: fader gallery and wheel input

Stage 2 of the [work order](../../docs/future/example-ports-work-order.md) is committed as `4c1d62d`, built from the stage 1 acceptance tree (`ea1a7f8` plus the closeout edits). Built behavior is in [ui.md](../../docs/current/ui.md). It implements the wheel policy Michael approved on 2026-11-30, unchanged. Michael’s Linux hands-on audition found an unwanted click-to-jump behavior. The thumb-only correction is implemented, its affected checks pass, and Michael approved its feel on 2026-11-30. Confirmatory Terminus `bc230c99554c` is clean with its one documentation advisory now addressed; The Windows Alt/menu fix has returned as `51333b3`; its Linux return review is recorded below. Michael accepted stage 2 on 2026-11-30, after the Linux and Windows auditions and the Alt/menu fix, with the limits and deferrals recorded here.

Host: Linux 7.0.0-44-generic amd64, Go 1.27.4, GTK 3.24.52, Cairo 1.18.4, GNOME Shell 50.1 (nested, headless). Every build, test and vet uses `CGO_ENABLED=0`.

## What was added

- **Platform:** a `Wheel` input kind with a `Scroll` amount in notches, positive up, carrying the pointer's own position. GTK takes `scroll-event` with the smooth-scrolling mask and three GDK accessors. Win32 takes `WM_MOUSEWHEEL` through `ScreenToClient`.
- **Core:** nothing new. Wheel events are edges in the existing bounded queue: they never coalesce, with motion or each other.
- **`ui`:** wheel routing in `input.go`, and dfx's fader appearance. The handle is 18 tall, inset 2, with 2 of reserved travel at each end, so the handle's center travels 138 instead of 148. Input and drawing share one `faderGeometry`, so the handle sits where the pointer puts it.
- **Render:** a private antialiased `RoundRect`, sharing the line's rasterizing path. No public API.
- **Example:** `examples/dfx2_example_faders`, with local conversion helpers. `make` installs it and `make clean` removes it.

## Decisions made while building

- **No hover tracking.** Each wheel event carries its native position, which `ui` hit-tests against the last completed layout's visible rectangles. Backends still report no hover motion.
- **Any pointer gesture blocks the wheel, not only a fader drag.** While anything holds capture, the wheel is ignored. It never queues behind the gesture.
- **Each native wheel event is one edit,** like a keyboard step: separately queued events take one evaluation each, and collapsing them would merge reported edits. One event carrying several notches moves that far in a single edit.
- **The handle grows from 12 to 18, with end reserves**, matching dfx's proportions. That moves the value under a given pointer position. The mixer's unit-test helper and `synthetic-mixer/linux/controls_drive.py`'s constants now follow the new geometry; the accepted earlier evidence stays tied to its recorded binaries and the driver at their commits.
- **The handle's colors follow dfx's measured relationships, without a shadow.** Sampled from dfx's own preview (`dfx_example_mixer`, built and screenshotted in the same nested shell): the handle body is the track's color, the border only slightly lighter, the marker light grey, and no shadow is visible. dfx2 keeps its own background and blue accent; dfx's preview uses a yellow fill. A first draft drew a lighter handle with a 70-alpha shadow; the reference comparison replaced it.

## Portable checks

`go test ./... -count=1` and `go vet ./...` pass, as do Windows vet and cross-builds of all six examples.

- **`ui/wheel_test.go`:**
  - Targeting: the fader under the pointer, focus unchanged, and nothing over empty space.
  - Direction, Control ×10, Alt ÷10, both cancelling, Shift ignored, and fractional notches.
  - Clamping without an edit.
  - Queued notches from a stale snapshot taking one evaluation each.
  - Gestures and other controls ignored, and only the visible part of a clipped fader reachable.
- **Fader geometry:** the existing drag, keyboard and deferral tests pass with constants derived from the new geometry. The drawing test checks the marker and border positions at value 1.
- **Backends:** GTK covers discrete up and down, smooth deltas, and dropped horizontal, stop and emulated events. It also covers the event mask and signal. Its bindings match the installed GDK headers, a PASS here, not a skip. Win32 covers screen-to-logical conversion at 192 DPI on a negative-origin monitor, ±120 and 30-unit deltas, modifiers and a failed conversion. It also checks the SDK argument count for `ScreenToClient`.
- **Core:** wheel events beside motion and each other stay uncoalesced, in order.
- **Render:** `RoundRect` covers straight edges, partial corner coverage, the pill clamp and the clip.
- **Example:** conversion endpoints, round trips, integer rounding and the documented taper points.

## Native Linux audition

[`linux/wheel_drive.py`](linux/wheel_drive.py) drives the mixer's faders with the nested shell's virtual pointer. It checks the exact values in the mixer's JSON edit records. Results are in [`linux/stage-2/wheel-wayland`](linux/stage-2/wheel-wayland/) and [`wheel-x11`](linux/stage-2/wheel-x11/), from the final mixer binary `217ef4b1…`; the runs before the review fixes gave identical results.

| Case | Wayland | X11 (XWayland, accepted limit) |
| --- | --- | --- |
| One discrete notch up, then two down: 0.51, 0.50, 0.49 | pass | first notch lost, then 0.49, 0.48 |
| Control, Alt, both, Shift: 0.6, 0.601, 0.611, 0.601 | pass | pass |
| Scroll over strip b with a focused: b edits, the arrow key still edits a | pass | b's notch lost |
| Continuous −0.5, −0.25, +1 compositor units | pass: 0.5005, 0.50075, 0.49975 | first lost; then proportional, at the same scale |
| Horizontal continuous and a left step: no edit | pass | pass |
| Notches during a drag, over a and over b: no edit | pass | over a: pass; over b: inconclusive, its notch followed pointer motion and arrived with a zero delta |
| At 1: two notches up, no edit; one down, 0.99 | pass | pass |
| Idle: no view evaluation over 2 s after settling | pass | pass |

- **One notch is exactly 0.01, once.** On Wayland each discrete notch produced exactly one edit, so neither a smooth event nor an emulated discrete step was counted twice. Raw GDK events were traced only under X11.
- **Continuous scrolling moves in proportion,** at a tenth of a notch per compositor unit on both backends. That is the compositor's and GTK's unit, measured with synthetic events. No physical touchpad was exercised.
- **X11 loses the first scroll after pointer motion.** A temporary instrumented build (not in the tree) logged the raw GDK events, in [`gdk-scroll-trace.txt`](linux/stage-2/wheel-x11/gdk-scroll-trace.txt). Under XWayland, the first smooth scroll after each pointer motion carries a zero delta, which GDK uses to reset its XI2 valuator baseline. No discrete fallback reaches the widget. Whether a physical mouse under a real X server behaves the same after entering the window is untested. Michael accepted this as a documented limit; see Review dispositions.

**Mixer smoke check:** the existing mixer controls audition, `synthetic-mixer/linux/controls_drive.py`, passed 17/17 with the new geometry and updated constants, on binary `95449e1f…`. That predates the handle colors and the two wheel fixes; none changes drag, keys or checkbox behavior, so it was not rerun. Ownership drained cleanly and the process exited 0 ([summary](linux/stage-2/mixer-smoke/summary.json)).

**Appearance:** [screenshots](linux/stage-2/shots/) of the gallery and the mixer at scale 1 under Wayland and at scale 2 under X11 (`GDK_SCALE`, which Wayland ignores), taken after the handle colors changed; the later wheel fixes draw nothing. They show the pill handle, border and marker crisp at both scales. [`dfx_example_mixer-scale1.png`](linux/stage-2/shots/dfx_example_mixer-scale1.png) is dfx's current fader preview, from `../dfx` at `92848de`, in the same nested shell. It differs in size (its preview uses a 28-tall handle and 300-tall travel), ticks, fill color and font. The final judgment is Michael's.

## Not covered

- **Windows:** everything builds and the model tests pass; nothing has run natively. That includes `WM_MOUSEWHEEL` routing to focused or inactive windows, `ScreenToClient` across monitors and DPI, high-resolution wheels and precision touchpads.
- **Physical devices:** no physical wheel or touchpad on either host. Fractional behavior is exercised only with synthetic continuous events.
- **Linux configurations:** fractional desktop scaling.
- **The gallery itself:** it was not driven natively beyond screenshots; the mixer carries the numeric wheel checks over the same `ui` path. Michael's audition and visual comparison with dfx are pending.

## Review dispositions

Terminus `5ebcac930536` (on the tree before the handle colors changed) is not clean, with four findings.

- **`gtk-x11-first-notch-lost`: accepted as a documented limit.** A temporary build without the smooth-scroll mask (outside the tree; [x11](linux/stage-2/no-smooth-mask/wheel-x11.json), [wayland](linux/stage-2/no-smooth-mask/wheel-wayland.json)) delivered every X11 notch exactly. It also rounded X11 continuous scrolling to whole notches and stopped Wayland continuous scrolling entirely. Michael kept smooth scrolling everywhere and chose no display-specific behavior on this evidence. The loss was seen only under XWayland with a virtual pointer. Physical-device validation is an inbox follow-up.
- **`deferred-wheel-retargets`: fixed.** A notch deferred behind its fader's pending edit now keeps that fader and its movement (`deferredWheel`, following `deferredFaderPress`). On retry it applies to the fader's latest value, and it is discarded if the fader was removed or input overflowed. Two regressions in `ui/wheel_test.go` cover reorder and removal; each asserts that the deferring evaluation's layout put B under the pointer. Both fail with the recorded target disabled and pass with it. The overflow path has no dedicated regression.
- **`win32-wheel-modifier-snapshot`: fixed.** Control and Shift now come from `WM_MOUSEWHEEL`'s `MK_CONTROL` and `MK_SHIFT` bits; Alt, which the message lacks, keeps the `GetKeyState` reading at dispatch. A model test disagrees with the keyboard state both ways. Releasing Alt quickly after a notch remains a documented timing limit, for the Windows hands-on check. The broader keyboard-before-pointer order stays with its existing inbox follow-up.
- **`fader-gallery-doc-inventory`: addressed.** The root README's `make clean` inventory, `AGENTS.md` and the plan pair now describe stage 2 as built and pending Windows validation, review and acceptance.

## Review status

Latest review `bc230c99554c`, covering the thumb-only correction, is **clean** with its one documentation advisory now addressed (see the final section). Earlier reviews `5ebcac930536` and `cd62a405e014` remain not clean with explicit dispositions; their deferred findings stay deferred. Michael’s Linux manual recheck passed. The Windows return and its reviews are recorded below; Michael accepted the stage on 2026-11-30.

Confirmatory Terminus `cd62a405e014`, on the tree with the three fixes above, is not clean, with three findings:

- **`win32-wheel-key-order`: deferred.** This is the known keyboard-before-pointer order in the pre-dispatch pass, reached through the wheel. A notch up then Home on one fader at 0.5 can end at 0.01 instead of 0. Michael kept it with the existing inbox card, which now names this case, and `ui.md` describes it. The Windows hands-on records whether it appears; there is no timing hunt.
- **`xwayland-drag-wheel-coverage`: corrected.** The trace shows the notch over a under capture had a real delta, but the notch over b followed pointer motion and arrived with a zero delta, so X11's "over b" result is inconclusive. The table says so; Wayland's pass stands.
- **`wheel-event-granularity-doc`: corrected.** `ui.md` describes movement as 0.01 per notch, with one edit per native wheel event.

## Windows validation

Build from the committed candidate with `CGO_ENABLED=0` and run on the Windows host:

- **Portable gates:** `go test ./... -count=1` and `go vet ./...`.
- **The gallery, `dfx2_example_faders`:** follow its README's hands-on steps with a physical wheel mouse.
  - **Thumb-only drag:** clicking the track above, below or beside a thumb does nothing, and focus stays put. Pressing the thumb off-center and releasing without moving changes nothing. A drag from an off-center grab does not jump. Dragging beyond the window still tracks under capture and clamps.
  - One notch moves one step on each strip, and Control and Alt behave as specified.
  - Scrolling over an unfocused fader edits it and leaves focus alone.
  - Scrolling during a drag does nothing, and values stop at the ends.
  - **Alt timing:** hold Alt, scroll one notch and release Alt immediately; record whether the notch moved a tenth or a full step. A full step is the documented limit, not a new defect.
  - **Ctrl timing:** repeat with Control; it should always move ten steps.
  - **Wheel then key:** if a notch followed quickly by Home on the same fader ever ends one step above 0, note it. That is the deferred pre-dispatch order, not a new defect.
  - With a precision touchpad, if available, note whether scrolling is smooth and proportional.
  - Try a window that is not focused, with Windows' inactive-window scrolling on and off.
  - If a second monitor or a scaled display is available, confirm the scroll lands on the fader under the pointer.
- **Mixer smoke check:** `mixer -controls`. The faders look like the gallery's, a track click does nothing, thumb drags and keys still work, and the wheel edits the hovered strip.
- **Appearance:** compare with dfx's fader preview on Windows if it builds there, or with the Linux screenshots.

## Linux hands-on feedback — thumb-only dragging

Michael’s 2026-11-30 feedback: the only behavior he identified as problematic was a fader jumping to the clicked position. He requires movement by grabbing and dragging the thumb, not clicking the track. This supersedes the older click-to-jump contract. The shared UI correction must also preserve the grab offset so pressing off-center on the thumb does not jump. Wheel and keyboard behavior remain unchanged.

That entry recorded the requested change. The correction is now implemented, uncommitted, with no Terminus round on it yet.

### Implementation

- **Thumb-only press.** `ui/input.go`'s `press` hit-tests the fader's thumb through the shared `faderGeometry.thumb`, which drawing also uses. It tests the thumb as the last completed layout drew it, at the control's shown value and within its clip. A press elsewhere on a fader takes the empty-space path: no edit, no capture and no focus change. The planning review retains that focus choice as consistent with treating an off-thumb press as empty space; `ui.md` documents it.
- **Grab anchor.** A thumb press records the pointer's logical y and the latest value, including an edit not yet shown. `dragValue` moves that value by the pointer's travel since the press, clamped. At the press position it returns exactly the grabbed value, so an off-center press and release without motion edits nothing.
- **Deferred press removed.** A press can no longer edit, so the deferred-press machinery is gone: `deferredFaderPress`, its retry branch, its `forget` and cancel handling. A deferred drag release still keeps its fader by capture identity, and a deferred wheel notch by its own record.
- **Unchanged:** wheel targeting (the whole visible fader), keyboard steps, capture cancellation and clamping.

### Tests

- **New, `ui/fader_test.go`:**
  - Track presses above, below and beside the thumb edit nothing and leave capture and focus alone, while the thumb's edge row still grabs.
  - Off-center press and release without motion, at five offsets, changes nothing.
  - A drag from an off-center grab moves relative to it, clamps at both ends and returns exactly to the grabbed value.
  - Two single mutations fail them: letting a track press grab, and mapping the pointer absolutely.
- **Adapted:** existing drag tests that pressed the track to make their first edit now grab the thumb and move. Their assertions are unchanged. The core batching tests needed new event sequences to keep their original edit counts.
  - `TestDeferredFaderPressKeepsItsTarget` became `TestDeferredFaderReleaseKeepsItsFader`, with the same reorder, removal and overflow cases on a deferred release.
  - `TestDeferredFaderPressKeepsItsResolvedValue` was removed: a press has no value to resolve any more.
  - `TestAnEditWhoseTargetIsRemovedThatFrameIsNeverDelivered` moved its press onto the thumb, which it needs to make a real edit.
  - The mixer's drag test grabs strip a's thumb at 0.2 before moving to 0.8.
- **Gates:** `go test ./... -count=1`, `go vet ./...`, Windows vet and Windows cross-builds of all six examples pass.

### Native Linux rerun on the corrected candidate

The mixer binary is `d07fc4d1…` and the gallery binary `32bf29f7…`. The results are in [`linux/stage-2-thumb`](linux/stage-2-thumb/), beside the earlier runs, which stay tied to their own binaries. All input is synthetic, from the nested GNOME Shell's virtual pointer and keyboard; no physical mouse or touchpad was used.

- **Driver changes.** `synthetic-mixer/linux/controls_drive.py`'s calibration used to infer the window origin from the value a track press jumped to; a relative drag cannot reveal that.
  - It now takes the origin from the content background's bounding box in a compositor screenshot, and confirms it with a thumb drag of strip a to 0.6. The screenshot is [`calibrate-A.png`](linux/stage-2-thumb/mixer-smoke/calibrate-A.png).
  - Cases that pressed the track now use a `grab` helper: they press the thumb at the strip's shown value and move to the target. Their assertions are unchanged.
  - `independent_focus` now sets a and c to 0.5 first, the precondition the old jump created as a side effect.
- **Mixer smoke check:** the controls audition passes 17/17, with a clean drain and exit 0 ([summary](linux/stage-2-thumb/mixer-smoke/summary.json)). Its drag cases grab the thumb natively, including drags outside the window, across a reorder and removal, and through focus loss.
- **Wheel audition:** results identical to the earlier final candidate. Wayland passes 8/8. X11 shows only the accepted first-notch loss, and its drag-over-b check stays inconclusive.
- **Not exercised by this native driver:** a track click doing nothing and an off-center grab without motion have portable tests and Michael’s later hands-on pass, recorded below.

### Focused planning review of the thumb correction

The shared hit test and relative drag calculation match the requested behavior. Leaving focus unchanged on an off-thumb click is retained as the empty-space behavior; no additional focus feature is needed. The three focused tests in `ui/fader_test.go` were rerun and pass. Michael still needs to try track clicks and off-center thumb grabs on the corrected binary. The correction has not yet had a Terminus round, and Windows execution remains pending.

## Linux manual pass of the thumb correction — 2026-11-30

Asked to check that track clicks do nothing, off-center thumb grabs cause no jump, and dragging feels right in the gallery and mixer, Michael reported “it looks good.” This closes the pending Linux hands-on correction check. It is a user-reported pass, not instrumented timing or physical-device delta evidence. The previously recorded deferrals remain unchanged. A confirmatory Terminus round follows on this product change; Windows execution and stage acceptance remain pending.

## Confirmatory Terminus `bc230c99554c`

The full-rubric working-tree review of the thumb-only correction returned **clean**, with no blocking findings and one advisory. All 11 qualities were selected; 66 starting-point files were covered, one excluded (Makefile), and none uncovered. The earlier reviews retain their verdicts and explicit dispositions; their deferrals remain unchanged.

The advisory `stage1-current-status` is addressed on Michael’s decision: `docs/current/ui.md` now records stage 1 acceptance after both manual auditions, retaining the lack of Windows-host automated test results. The neighboring stage 2 status now also records the completed Linux manual pass and clean review. Only status documentation changed after the review; no further test or review round was run for this correction. The candidate is ready for Michael’s commit and Windows validation. Stage 2 acceptance remains pending.

## Windows hands-on finding — intermittent wheel nonresponse

Michael reports that wheel operation on Windows sometimes works normally and sometimes appears to stop responding entirely. This is an unresolved ordinary-use finding; stage 2 acceptance and further-stage progression wait for investigation. It is not assumed to be either accepted Win32 modifier/message-order limitation or the XWayland first-notch issue. The affected example and device/session details have not yet been established. Michael subsequently confirmed Alt scrolling as a reliable trigger; the recovery observation and reproduction are recorded below.

Initial Linux-side code inspection finds no established cause. The UI deliberately suppresses wheel input while a gesture owns capture and also requires a fader hit at the event coordinates. The Windows path converts the message’s screen position to client coordinates before sending it to the core. A Windows investigation should first locate where events stop: native message arrival, coordinate conversion, core delivery, or UI suppression/hit testing. Use temporary diagnostics and the physical reproduction before choosing a fix; no new dispatch redesign is authorized by this symptom alone.

### Recovery clue

Michael reports that the first Tab restores scrolling without changing the selected control; a second Tab advances selection. In the shared UI, a delivered Tab cancels the gesture and traverses focus in the same call. This means a stuck UI capture alone does not fully explain the report; trace whether the first Tab reaches that code and what focus identity it sees.

A candidate to test is native Alt/menu processing: the Win32 host leaves system-key messages to `DefWindowProc`, and Microsoft documents that [releasing Alt sends `SC_KEYMENU`](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-syskeyup). This makes an Alt-triggered native input mode plausible, not established. Compare a fresh window using plain wheel only with one using Alt+wheel and then releasing Alt; trace system-key/menu messages alongside wheel and Tab delivery. Do not suppress system shortcuts speculatively.

### Reproducible trigger and Windows investigation

Michael confirmed that Alt+wheel followed by releasing Alt reliably triggers the nonresponse. Plain scrolling then stops; the first Tab restores scrolling without advancing selection, and the second advances selection. The trigger is confirmed by hands-on observation; the exact native message sequence remains untraced.

The Windows implementer should reproduce this sequence on `4c1d62d`, then use temporary diagnostics to correlate Alt/system-key release, `WM_SYSCOMMAND`/`SC_KEYMENU`, menu-loop entry/exit, wheel arrival and the first Tab. Confirm whether native menu handling intercepts input before the UI, rather than assuming a stuck UI gesture. If confirmed, fix the Alt-wheel/menu interaction narrowly for drawn windows. Preserve Alt+F4, Alt+Tab and Alt+Space and leave ordinary/browser windows alone; do not change the shared dispatch ordering or add a wheel workaround to the widget.

Return a focused regression and native evidence that plain wheel still works after Alt is released, Alt fine adjustment remains correct, and the first Tab reaches normal traversal. Check the gallery and mixer. Keep previous deferrals deferred; do not claim this intermittent stoppage is covered by the accepted Alt modifier-timing limitation. If the trace contradicts this mechanism or the fix requires broader scope, return the evidence for a decision. Stage 2 acceptance waits for the correction and its Windows return.

## Windows investigation and fix — the Alt-wheel stoppage — 2026-11-30

Run on the Windows host against **`4c1d62d`** (the checkout is `95ad5de`, which adds only docs), `CGO_ENABLED=0` throughout. Host: Windows 10 Pro 10.0.19045.6466, Go 1.27.4, Remote Desktop session `rdp-tcp#8` `Active`, one display at 3440×1440 and 96 DPI, inactive-window scrolling on (`MouseWheelRouting` 2). Input: **synthetic `SendInput` in the interactive session**, from a small driver, [`windows/altwheel/`](windows/altwheel/); no physical mouse or keyboard. Evidence: [`windows/stage-2-altwheel/`](windows/stage-2-altwheel/), with the binaries' SHA-256 in each directory's `binaries.sha256`.

**Reproduction.** The driver starts an example, activates its window with a click on the caption, hovers the first fader (the gallery's `level` strip at client (18,155), the mixer's strip a at (34,96)), and injects: a plain notch; Alt down; a notch; Alt up; two plain notches; Tab; a notch; Tab; a notch. It reads the example's own output, the mixer's `edit` records and, in builds with the temporary diagnostics, trace lines on stderr, and counts them per step. Both examples reproduced Michael's report on the first attempt ([`before/`](windows/stage-2-altwheel/before/)): the two notches after Alt release produced no edit and never reached the core, the first Tab traversed nothing, the next notch edited again, and the second Tab was ordinary.

**Trace.** The temporary diagnostics (kept as [`diagnostics-and-fix.patch`](windows/stage-2-altwheel/diagnostics-and-fix.patch), enabled by `DFX2_WIN32_TRACE`, removed from the tree afterwards) log selected messages at the window procedure, the time `DefWindowProc` holds them, and each input copy handed to the core. The sequence is the same in the gallery and the mixer (`before/faders-main.stderr`, `before/mixer-main.stderr`):

1. Alt down: `WM_SYSKEYDOWN` VK_MENU to `DefWindowProc`, which returns at once. The notch while Alt is held arrives as `WM_MOUSEWHEEL`, reaches the core and edits a tenth (gallery 0.760 → 0.761).
2. Alt up: `WM_SYSKEYUP` VK_MENU to `DefWindowProc`, which sends the window **`WM_SYSCOMMAND` `SC_KEYMENU` (0xf100) with lParam 0**. That too goes to `DefWindowProc`, which enters a menu loop on the system menu: `WM_ENTERMENULOOP`, `WM_INITMENU`, `WM_MENUSELECT` for the system menu item, then `WM_ENTERIDLE` with `MSGF_MENU` while it waits. Nothing is drawn, because the window has no menu bar.
3. While the loop runs, no `WM_MOUSEWHEEL` reaches the window procedure at all: the loop consumes them. No core turn runs either, since `DefWindowProc` holds the UI thread; both `DefWindowProc` calls stayed open for 1.80 s in each run.
4. The first Tab's `WM_KEYDOWN` is consumed by the loop and ends it (`WM_CAPTURECHANGED`, `WM_MENUSELECT` 0xffff0000, `WM_EXITMENULOOP`); the two `DefWindowProc` calls return; only the Tab's `WM_KEYUP` reaches the window, so the UI traverses nothing. Wheels then arrive normally and the second Tab is delivered whole.
5. **Alt pressed and released alone, with no wheel, does the same** (`before/faders-altonly`). The trigger is any lone Alt release, which is what Microsoft documents for [`WM_SYSKEYUP`](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-syskeyup); Alt scrolling only made it visible.

So the hypothesis is confirmed: native Alt/menu handling inside `DefWindowProc`, not UI capture or hit testing. The UI never saw the lost wheels or the first Tab's press.

**The fix** (`internal/platform/win32/backend_amd64.go`, ten lines, plus the `WM_SYSCOMMAND` and `SC_*` constants): a drawn window (`w.content`) answers `WM_SYSCOMMAND` itself, with 0, when the command (wParam masked to its high 12 bits, since Windows uses the low four) is `SC_KEYMENU` and lParam is 0. Everything else is unchanged: `SC_KEYMENU` with a character (Alt+Space carries the space and opens the system menu), `SC_CLOSE` (Alt+F4), every other system command, and every message of ordinary and browser windows. Alt+Tab never reaches a window procedure. The fader and the shared dispatch order are untouched.

**Regression.** `TestDrawnWindowsDeclineTheKeyboardMenuModeOfALoneAltRelease` (`menu_amd64_test.go`, modeled) records the `WM_SYSCOMMAND` messages that reach the model's `DefWindowProc` from a drawn, an ordinary and a browser window. Against `4c1d62d` it failed: the drawn window forwarded the lone-Alt command, `f100:0` and `f103:0` for the masked bits. After the fix exactly Alt+Space (`f100:20`), Alt+F4 (`f060:0`) and the ordinary and browser windows' lone Alt are forwarded.

**Native validation after the fix** ([`after/`](windows/stage-2-altwheel/after/), trace builds of the fixed tree; [`after-clean/`](windows/stage-2-altwheel/after-clean/), builds with the diagnostics removed):

- **Gallery and mixer, the same sequence:** every plain notch after Alt release reaches the core and edits (gallery 0.771, then 0.761; mixer `edit` records); no menu loop is entered; the first Tab arrives whole, press and release both reaching the core, and traverses; the second Tab is ordinary. The clean mixer build shows the same edits with no diagnostics, and the clean gallery exits normally.
- **Alt fine adjustment:** the notch under Alt moved 0.001 (0.760 → 0.761) and plain notches 0.010, before and after.
- **Alt+Space** (`after/faders-alt-space`, and the same sequence on the pre-fix build in `before/`): `SC_KEYMENU` with lParam 0x20 still reaches `DefWindowProc`, which opens the system menu popup (`WM_INITMENUPOPUP`). One Escape closes the popup and Windows stays in its menu mode on the invisible system menu; a second Escape ends it (`WM_EXITMENULOOP`), and the wheel edits again. This is identical before and after the fix: the two-Escape recovery is Windows' own behavior for a window without a menu bar and is not changed here.
- **Alt+F4** (`after/faders-alt-f4`): `SC_CLOSE` goes through, the window closes and the gallery exits 0 before the driver's own close step.
- **Alt+Tab** was not injected; the shell handles it before any window procedure, and this change cannot reach it.
- `go test ./... -count=1` passes for every package and `go vet ./...` is clean on the tree with the diagnostics removed; the regression passes there too.

**Limits.** The automated input is synthetic. Michael repeated the steps by hand on this host the same day and reported them clean: an operator report, with no further measurement. Per-step counts rely on 500 ms settles and the trace's own clock. The driver sees the gallery's edits only with the diagnostics present, so `after-clean/faders-main` establishes a normal exit alone. F10 alone, which raises the same command with no character, is declined by the same line and was not exercised. One early trial activated the window with `SetForegroundWindow` alone, which the foreground lock refused, so the Alt went elsewhere and that run showed no stoppage; the driver now activates by a caption click and records `foreground`. Deferred items stay deferred: the Alt modifier timing, the pre-dispatch key order and the XWayland first notch.

## Linux review of Windows return `51333b3`

The production change is confined to Win32: drawn windows decline `SC_KEYMENU` with no character after masking the system-owned low bits. The regression checks that Alt+Space and close commands still forward, and that ordinary/browser windows keep native handling. The retained before/after traces confirm the reported invisible menu loop and show wheel input and the first Tab delivered after the fix. The clean mixer run independently records the recovered edits. The clean gallery run establishes exit only, as disclosed; its detailed delivery evidence comes from the instrumented run and the reported manual recheck.

One packaging omission was found and corrected on return: `windows/altwheel/main.go` lacked a platform constraint, so Linux `go test ./...` and vet tried to compile Windows-only syscall APIs. It now has `//go:build windows && amd64`, matching its documented 40-byte x64 input structures. This does not alter Windows application or driver behavior.

Return checks pass: the full no-cgo suite, Linux and Windows/amd64 vet, and the full Windows/amd64 cross-build. The suite needed localhost access outside the sandbox for existing endpoint tests. The new menu regression also failed as expected with the old backend overlaid, forwarding `f100:0` and `f103:0`. No Linux native matrix was rerun: the production fix is confined to Win32 and the local correction only excludes its diagnostic driver from other platforms. The prior Linux native evidence remains applicable. The focused Terminus review of the Windows return is recorded below; existing deferrals remain deferred, and stage acceptance is not claimed.

### Return Terminus `9cd33ee6872e`

The project-rubric review of the 55 Windows-return paths at the current tree returned **clean**, with no blocking findings and one advisory. All 55 starting-point files were covered, none excluded or uncovered. Ten qualities were selected; the text-data/cache quality was excluded from this run. The scope includes the Win32 fix, regression, driver (with its corrected build constraint), current UI documentation and returned evidence. It is a review of the return, not a new full-tree acceptance claim.

The advisory `stage2-windows-status` is confirmed: `docs/current/ui.md:7` still says Windows validation is pending. It should instead name the completed Windows Alt/menu reproduction, fix validation and reported hands-on recheck with their limits, keeping stage acceptance pending. Michael took the advisory. The current UI status now records the scoped Windows validation and manual recheck, retains the coverage limits and deferrals, and leaves stage acceptance pending. Only documentation changed after review; no further review round was run for this status correction.
