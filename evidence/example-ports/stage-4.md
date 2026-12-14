# Example ports stage 4: actions

Stage 4 of the [extended example ports](../../docs/future/example-ports-extended.md#stage-4-actions) follows its [work order](../../docs/future/example-ports-actions-work-order.md). The candidate is based on `7cb3abe`. It adds keyboard actions to `ui`, shortcut key delivery to the GTK and Win32 backends, and `examples/dfx2_example_actions`. The automated Linux checks and Michael's hands-on audition passed. Native Windows validation and acceptance are pending.

Host: Linux 7.0.0-48-generic amd64, Go 1.27.4, GTK 3.24.52, Cairo 1.18.4, GNOME Shell 50.1 (nested, headless). Builds, tests and vet use `CGO_ENABLED=0`; only the race check enables cgo.

## What was added

- **`ui`:**
  - `ActionRegistry`, `Action`, `Register`, `MustRegister` and `RegisterAction` (`action.go`), with dfx's chord strings parsed at registration.
  - `Frame.ActionRegion` (`region.go`): a keyed column that scopes its body, with background focus, Tab entry, routing and its outline.
  - `Window.SetActions` for the window fallback.
  - The shortcut step in `input.go`'s key path, and the after-handler checks in `content.go`.
- **`internal/platform`:**
  - `Input.Chord` and `Input.Repeat`, plus named and printable key values.
  - `Backend.SetActionKeys`, the opt-in for shortcut keys.
  - The fake backend records the opt-in.
- **`internal/appcore`:** `SetActionKeys`, and `FrameResult.ActionKeys`, which keeps the opt-in current after each frame.
- **GTK (`keys_linux_amd64.go`):** layout-aware chords from the hardware keycode, and repeat detection from held keycodes.
- **Win32 (`keys_amd64.go`):**
  - A reverse symbol map per keyboard layout.
  - The Alt and F10 system-key claim.
  - Skipping `TranslateMessage` for claimed keys through one `dispatchMessage` shared by both pump paths, with a test-only trace hook labeled by path.
- **Example:** two regions with counters, the window fallback, `-region-only`, a README, and its `make clean` entry in the Makefile and the root README.
- **Docs:** [ui.md § Actions](../../docs/current/ui.md#actions), plus one runtime.md clause naming the backend opt-in.

## Decisions beyond the brief

- **`Chord` is separate from `Key`.** `Input.Key` still carries only the keys widgets use. A shortcut-only key arrives with `Key` 0 and a `Chord`, so the widget path cannot see it. A Win32 claimed system key is the same: Alt+Home is never the fader's Home.
- **The opt-in follows the last completed layout.** The backend learns a region's registry after the first frame that records it, and stops computing chords after the frame that drops the last one. `SetActions` updates it immediately. While it is on, every chord-bearing key requests a frame, bound or not; detaching restores idle typing.
- **Super is withheld, not modeled.** Backends produce no chord for a gesture holding Super/Win, so no `ModSuper` was added. Widget keys are unchanged.
- **GTK finds the group by search.** GTK 3 has no accessor for an event's group, so the backend translates the hardware keycode in each group until one yields the event's own key value, then translates again without locks. A symbol at shift level 2 or above is AltGr's.
- **GTK repeat is a held hardware keycode.** GDK 3 does not mark repeats. The set clears on focus loss.
- **The Win32 claim covers every chord-producing Alt gesture,** bound or not. Alt+F4, Alt+Space, Alt+Tab and Alt+Esc are reserved. Keypad positions produce no chord, which also keeps Alt+keypad character entry native.
- **Unbound chords are consumed without a frame boundary,** unless an earlier edit or activation awaits the view; then any chord waits, since the view may attach different registries. Only a handler that runs ends the frame's input.
- **The region has a faint panel as well as its outline,** so an unfocused region's extent can be seen and clicked.
- **A nil registry is allowed** in `ActionRegion` and `SetActions`; it attaches nothing.
- **Example extras:** `Ctrl+R` exists in both places to show the disabled override; `Alt+H`/`Alt+S` provide the Alt-letter case and its restore. Each region also has a fader, for the track-press case. `-region-only` drops the window registry for the self-hiding check.

## Automated checks

- **Gates:** `go test ./... -count=1`, `go vet ./...`, Windows vet, gofmt and Windows cross-builds of all eight examples pass.
- **`ui/action_test.go`:**
  - Parsing, aliases, exact modifiers and all error cases, including Super and duplicate chords.
  - Local, enclosing and window routing with disabled actions.
  - Repeat chosen after the first enabled match: a non-repeating local binding shields a repeating fallback.
  - Background and child focus:
    - A fader-track press activates the region with no edit or capture.
    - Tab and Shift+Tab entry.
    - Removal and full clipping of a focused child.
  - Control precedence for Tab, Space and the fader keys, modifiers included.
- **`ui/action_order_test.go`:**
  - A wheel edit enabling a Space action: the queued press waits one evaluation, then runs once. A later key waits for the handler's frame.
  - A wheel edit that switches a region to a registry binding `Ctrl+D`: the queued `Ctrl+D` waits for the view, then runs the new handler once. It fails when a binding lookup precedes the deferral.
  - Held Space repeats a `Repeat` action from region background focus and never arms a control.
  - Handlers that close their window or quit skip the view.
  - A handler panic fails the application.
  - The backend opt-in follows attachment through regions and `SetActions`; `SetActions` on a closing window returns `ErrClosed`.
- **GTK, modeled (`keys_linux_amd64_test.go`):** a fake US and German keymap with 19 cases:
  - German `Ctrl+Shift+0` → `Ctrl+=`, and US `Ctrl+Shift+=` gives `+`, not `=`.
  - Letters keep Shift; Caps Lock and Num Lock are ignored.
  - AltGr, the dead key, Super and the keypad give no chord.
  - No chord without actions; repeat while held, cleared by focus loss.
- **Win32, modeled (`keys_amd64_test.go`):** US, German, US-International and AZERTY layouts.
  - 23 mapping cases, including German AltGr, the dead apostrophe, and US-International and UK AltGr found through `€`, plus a Latin-only AltGr layout. Left Ctrl+Alt stays a shortcut on them, and US right Alt stays Alt.
  - The AltGr search beyond ASCII: none after an ASCII hit, `€` first and alone on US-International, cached per layout, the Latin ranges in order up to a hit, and the full range on US.
  - The claim matrix:
    - Claimed: an unbound Alt+H, extended Alt+Home and focused F10. Alt+Home arrives as a chord only, with no widget `Key`.
    - Native: keypad Alt+Home, Alt+F4, Alt+Space, Super, a window without actions, no-focus system keys and unfocused F10.
  - The self-hiding trace: a pre-dispatch press, then the registry detaches. The pumped repeat, `WM_SYSCHAR` and release stay claimed and untranslated. A fresh press then goes native and is translated.
- **Race check:** `go test -race` over `./ui`, `./internal/appcore`, `./internal/platform/...` and the example passes once. It is a targeted run, not a stress campaign.
- **Spot mutations,** not a suite: removing the repeat shield, Tab entry, the pending-edit deferral or the after-handler stop each fails a focused test.

## Native Linux audition

[`linux/actions_drive.py`](linux/actions_drive.py) runs inside the nested GNOME Shell from `synthetic-mixer/linux/controls_drive.py --exec`, once on Wayland and once on XWayland (`--gdk-backend x11`), at scale 1. Both runs used `f3cb040d0bdc551b…`, built after the Hide and Show button fix.

Input comes from the shell's virtual keyboard and pointer, as evdev codes, so the active XKB layout decides symbols. Layouts are switched with `org.gnome.desktop.input-sources` inside the shell. The example has no hooks. The driver finds regions by panel color and focus by outline color, and reads each operation from the example's stdout.

[`linux/stage-4-buttons/wayland`](linux/stage-4-buttons/wayland/) and [`x11`](linux/stage-4-buttons/x11/) hold `summary.json`, stderr and screenshots. All 29 checks pass on both.

The [earlier runs](linux/stage-4/) passed 27/27 on both backends. With the two new button checks, [that same binary on Wayland](linux/stage-4-buttons/before-wayland/) (`33f4de2e927cfe90…`) passed 27/29. Both clicks changed the status line but left the old panel layout visible. The driver counts panels in a screenshot after each click, before sending further input. It sends Tab after checking Hide so it can test Show independently even if Hide left the display stale.

The example now requests another frame when either button changes visibility after the view has chosen its layout. The shortcuts already run before that choice. This fix changed no framework code. The full cgo-free Go test suite passed again, along with Linux and Windows vet for the example and its Windows/amd64 cross-build.

| Check | Result (both backends) |
| --- | --- |
| No region focused | `Ctrl+R` runs the window's reset; `Ctrl+=` does nothing |
| Background click on A, then B | each routes `Ctrl+=`/`Ctrl+-` to its own counter; the outline follows |
| Held `Ctrl+=` for 1.6 s | 38 increments on Wayland, 37 on XWayland |
| Held `Ctrl+E` for 1.6 s | one toggle |
| Disabled local `Ctrl+R` | falls through to the window |
| Enabled local `Ctrl+R`, child focus via Tab and Space on the checkbox | local reset only |
| Tab from A's background, Space | A's first button (`-`) runs; `Ctrl+=` still routes to A |
| `Alt+H` in B | B hides; one region remains |
| After `Alt+H` | the wheel still edits a fader and Tab still traverses: no menu mode |
| Window `Alt+S` | B returns |
| Click Hide in B, then Show Region B | one panel after Hide and two after Show, each without further input |
| Fader-track press in A | A activates; the fader's pixels are unchanged |
| German `Ctrl+Shift+0` | `Ctrl+=` |
| US `Ctrl+Shift` on the `=` key | no match; plain `Ctrl+=` then matches |
| Resize to 520 and 1000 wide | both regions share the width |
| Settled window | 0 CPU ticks over 3 s |
| `Ctrl+Q` | exit 0, empty stderr |
| `-region-only`: held `Alt+H` in A, then `Alt+H` in B | each hides once |
| `-region-only`, all hidden | `Ctrl+Q` and `Alt+S` do nothing |
| `-region-only`, `Alt+F4` | exit 0, empty stderr |

Two wheel notches are sent after the Alt shortcut. Under XWayland the first notch after pointer motion carries a zero delta, the [accepted stage 2 limit](stage-2.md); Wayland edits on either.

The **mixer regression** (`synthetic-mixer/linux/controls_drive.py --no-text`) passed 17/17 on Wayland with a clean drain and exit 0 on [the rebuilt mixer](linux/stage-4-buttons/mixer-smoke/summary.json) (`81aa87bb92a3fcb9…`). The [earlier run](linux/stage-4/mixer-smoke/summary.json) used `8eaca0f88e38dd2e…`. The audition covers drags, checkbox, keyboard, independent focus and focus loss in a window without actions.

## Automated coverage limits

- **Windows:** nothing has run on Windows. Mapping, claims, repeat and the trace are modeled from documented API behavior. See the handoff below.
- **Linux layouts:** only US and German, by virtual keyboard. On German, `Ctrl+Shift` on the `=` evdev key (a dead key there) produced nothing, but nothing binds its symbol, so this does not establish the dead-key exclusion natively. AltGr was not exercised natively. Exclusions for both are modeled.
- **Physical devices:** none, and no native Super, Alt+Space or held-Space checks. The held-Space repeat rule is modeled.
- **Clipping:** the resize check compares widths only; clipped-region routing is modeled.
- **The outline:** the driver checks its accent color on the active region. No test or driver checks its dimming on focus loss; that is in the hands-on list.
- **Win32 AltGr coverage:** layouts whose AltGr produces only other scripts are not recognized.
- **Deferred:** Win32 duplicate symbol positions; the right-Alt/AltGr ambiguity; keypad shortcuts; text-editor suppression; the Win32 pre-dispatch input order; focus-transition repeats.

## Linux hands-on checklist

On 2026-12-14 Michael reported that the actions example worked well in his Linux hands-on testing after the Hide and Show fix. This was an overall assessment. He did not report individual results by keyboard layout or device.

Run `CGO_ENABLED=0 go run ./examples/dfx2_example_actions` and follow the [README's hands-on list](../../examples/dfx2_example_actions/README.md#hands-on). In particular, check:

1. Background clicks and Tab put the outline where shortcuts go, and switching windows dims it.
2. Held `Ctrl+=` repeats while `Ctrl+E` toggles once.
3. The disabled/enabled local `Ctrl+R`.
4. Space, arrows and Home on a focused fader and checkbox behave as before.
5. Click Hide, then Show. Each should update the layout without further input. Try `Alt+H`, then wheel and Tab.
6. `Ctrl+Shift+0` on a German layout, if convenient.
7. `Alt+F4`, `Alt+Space` and `Ctrl+Q`.
8. Then `-region-only`: hide both regions and check that shortcuts stop.

## Windows handoff

On the Windows host, after the Linux candidate is committed:

1. `go test ./... -count=1` and `go vet ./...` with `CGO_ENABLED=0`. The Win32 model tests also run there.
2. The README's hands-on list with a physical keyboard. In addition:
   - **Alt and menus:**
     - `Alt+H` hides with no beep and no menu mode; the wheel and the first Tab work right after.
     - A lone Alt release still enters no menu mode, as after stage 2.
     - `Alt+Space` opens the system menu; `Alt+F4` closes.
     - F10 with no binding does nothing and enters no menu mode.
   - **Repeat:** held `Ctrl+=` climbs; held `Ctrl+E` and held `Alt+H` act once.
   - **Mapping:** add a German layout and check `Ctrl+Shift+0` → `Ctrl+=`. On US, `Ctrl+Shift+=` must not match. For US-International, use a temporary diagnostic binding for `Ctrl+Alt+E` that logs when it runs. Left Ctrl+left Alt+E should trigger it and AltGr+E should not. The stock example has no such binding, so silence alone cannot establish this distinction.
   - **Fader:** Tab to a fader, then `Alt+Home`. It must not reset the fader, and nothing runs. Plain Home still moves it to 0.
3. **The self-hiding Alt trace with `-region-only`.** As in [stage 2's investigation](stage-2.md#windows-investigation-and-fix--the-alt-wheel-stoppage--2026-11-30), use a temporary diagnostic build that sets `Backend.traceKeys` to log to stderr. That hook already labels each message `pre-dispatch` or `pump`, with its `translated` flag.
   - Hide A with `Alt+H`.
   - In B, hold `Alt+H` through at least one repeat and release. The press, repeat and release must stay claimed and untranslated even though the last registry detached.
   - A fresh `Alt+H` must then go to `DefWindowProc` and be translated. Record which path delivered each message.
4. Rerun the mixer controls regression, and the stage 2 Alt-wheel driver on the fader gallery, to confirm windows without actions are unchanged.

Keep native results, operator reports and modeled tests distinct in the return record.

## Review status

Terminus `2e067baca42b` (project rubric, 11 qualities, all 67 starting-point files covered) is **not clean**. It has two blocking findings and one advisory, each verified against the code. All three are addressed below on Michael's dispositions. No confirmatory round has run.

- **`shortcut-dropped-before-view` (blocking, confirmed, fixed).** `shortcut` checked `bound` before `awaitingView`, so a chord that only a registry the pending edit would attach binds was consumed and lost. On Michael's disposition, `bound` is removed and the deferral comes first; routing alone decides whether anything binds the chord. The regression uses a wheel edit on a fader recorded before the region, not a button activation: an activation focuses its button, whose route holds only regions recorded before the button reported it, so a registry it switches applies from the following frame. The Linux audition was repeated on the fixed binary.
- **`win32-altgr-as-shortcut` (blocking, confirmed, fixed).** AltGr was detected only from printable-ASCII mappings. Layouts whose AltGr produces only non-ASCII text, such as US-International or UK, reported no AltGr, so AltGr+letter became a Ctrl+Alt chord. On Michael's disposition (option A), a layout without an ASCII AltGr mapping is probed with `€`, then U+00A1–U+017F, stopping at the first character needing Ctrl+Alt; the result is cached per layout. Layouts whose AltGr produces only other scripts remain a documented limit, and no `ToUnicodeEx` machinery was added. Modeled only; no native rerun applies, since Linux is unaffected.
- **`actions-plan-still-current` (advisory, addressed).** The status sentences in `AGENTS.md`, the extended plan and the work order said implementation awaited the go-ahead. On Michael's disposition they now link here and track implementation and validation status. The design documents stay as they are until acceptance. Michael waived a further Terminus round for these documentation changes.
