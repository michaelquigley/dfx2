# Example ports stage 4: actions

Michael accepted stage 4 on 2026-12-15 with the recorded keyboard layout limits and [review dispositions](#review-status). Candidate `636dec4` added [keyboard actions](../../docs/current/ui.md#actions), native shortcut delivery and `examples/dfx2_example_actions`. The [Windows return](#windows-validation--2026-12-14) is `b446efd`. Michael reported good hands-on results on both hosts and could not try the German layout on Windows. The [design](../../docs/future/example-ports-extended.md#stage-4-actions) and [completed order](../../docs/future/example-ports-actions-work-order.md) preserve the original scope.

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

- **Windows.** The native run below exercised mapping, claims and repeat. A system hotkey intercepted the German `Ctrl+Shift+0` test.
- **Linux layouts:** only US and German, by virtual keyboard. On German, `Ctrl+Shift` on the `=` evdev key (a dead key there) produced nothing, but nothing binds its symbol, so this does not establish the dead-key exclusion natively. AltGr was not exercised natively. Exclusions for both are modeled.
- **Linux input.** The driver used a virtual keyboard and did not exercise Super, Alt+Space or held Space. The held-Space repeat rule is modeled.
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
- **`win32-altgr-as-shortcut` (blocking, confirmed, fixed).** AltGr was detected only from printable-ASCII mappings. Layouts whose AltGr produces only non-ASCII text, such as US-International or UK, reported no AltGr, so AltGr+letter became a Ctrl+Alt chord. On Michael's disposition (option A), a layout without an ASCII AltGr mapping is probed with `€`, then U+00A1–U+017F, stopping at the first character needing Ctrl+Alt; the result is cached per layout. Layouts whose AltGr produces only other scripts remain a documented limit, and no `ToUnicodeEx` machinery was added. At review time the fix had model coverage. The subsequent Windows run verified the US-International case with both right Alt and deliberate left Ctrl+Alt.
- **`actions-plan-still-current` (advisory, addressed).** The status sentences in `AGENTS.md`, the extended plan and the work order said implementation awaited the go-ahead. On Michael's disposition they now link here and track implementation and validation status. At acceptance the work order became a historical record. Michael waived a further Terminus round for these documentation changes.

## Windows validation — 2026-12-14

Run on the Windows host at **`636dec4ea03f5460a2076df4662bf999236147f1`** (the committed candidate), clean tree before the runs, `CGO_ENABLED=0` throughout, no production code changed. Host: Windows 10 Pro 10.0.19045.6466, Go 1.27.4, PowerShell 5.1.19041.6456, Remote Desktop session `rdp-tcp#10` `Active`, one display at 3440×1440 and 96 DPI, inactive-window scrolling on, keyboard repeat delay 1 and speed 31. Only `en-US` (`00000409`) is installed; German (`00000407`) and US-International (`00020409`) were loaded for the session with `LoadKeyboardLayout`, activated on the example's UI thread through `WM_INPUTLANGCHANGEREQUEST`, and unloaded afterwards. Input is **synthetic `SendInput` in the interactive session**, with scan codes, from a new driver, [`windows/actions/`](windows/actions/); no physical keyboard or mouse. Michael worked through the checklist below by hand on this host the same day and reported that everything worked, apart from the German layout, which he could not test; an operator report, with no further measurement. Evidence: [`windows/stage-4-actions/`](windows/stage-4-actions/), binaries' SHA-256 in `binaries.sha256` and `regressions.sha256`.

**Executables.** `dfx2_example_actions` from the clean tree, `4d4ebaef…4498f379` (`vcs.modified=false`); a diagnostic build, `ee83cd84…5dd089`, from [`diagnostics.patch`](windows/stage-4-actions/diagnostics.patch): the existing `Backend.traceKeys` hook logging every retrieved keyboard message to stderr when `DFX2_WIN32_TRACEKEYS` is set, plus two temporary window bindings, `Ctrl+Alt+E` and `Ctrl+/`, that print a diagnostic note. The patch was removed from the tree before the final suite run.

**Portable checks.** `go test ./... -count=1 -timeout=900s` passes for all 19 packages and `go vet ./...` is clean, both before the diagnostics went in and after they came out. The Win32 model tests ran here as part of the suite.

**The actions example, scripted** (`main.result.json`, clean build, 37 of 37 checks; `altgr.result.json`, diagnostic build with the trace, 42 of 42 with one untested; `f4`, 2 of 2; `region-only`, 7 of 7). The driver finds regions by their panel color and the active one by its outline, as the Linux driver does, and judges the example's own stdout lines; screenshots are kept per step. Held keys are re-sent every 33 ms, since injected input gets no hardware auto-repeat; Windows marks those as repeats.

| Check | Result |
| --- | --- |
| No region | `Ctrl+R` runs the window's reset; `Ctrl+=` does nothing |
| Background clicks on A, then B | each routes `Ctrl+=`/`Ctrl+-` to its own counter; the outline follows |
| Held `Ctrl+=` for 1.6 s in B | 36 and 49 increments in the two runs (synthetic repeats) |
| Held `Ctrl+E` for 1.6 s | one toggle |
| Disabled local `Ctrl+R` | falls through to the window's reset |
| Enabled local `Ctrl+R` (checkbox reached by Tab and toggled by Space) | resets B only |
| Tab from A's background, Space | A's first button (`-`) runs; `Ctrl+=` still routes to A |
| `Alt+H` in B | B hides, one panel remains; three wheel notches then raise A's fader and Tab moves focus: no menu mode |
| A lone Alt release, and F10 alone | nothing runs, and `Ctrl+=` works right after each: no menu mode |
| `Alt+S` | both regions return |
| Hide and Show buttons (focused by Tab, activated by Space) | one panel after Hide and two after Show, each without further input |
| `Alt+Space` | the system menu opens (trace: `WM_SYSKEYDOWN` Space translated, then `WM_SYSCHAR` 0x20); two Escapes return and `Ctrl+=` works |
| `Alt+Home` on a focused fader | nothing changes and nothing prints; plain Home then moves it to 0 |
| US `Ctrl+Shift` on the `=` key | no match; plain `Ctrl+=` matches |
| **German `Ctrl+Shift+0`** | **untested on this host:** the key-down never reaches the example (only its key-up is retrieved), see below |
| German `Ctrl+Shift+7` (types `/`) against the temporary `Ctrl+/` binding | runs it: Shift is absorbed; US `Ctrl+Shift+/` (`?`) does not match it and US `Ctrl+/` does |
| US-International, left Ctrl+left Alt+E against the temporary `Ctrl+Alt+E` binding | runs it; right Alt (AltGr, by scan code)+E runs nothing |
| Resize to outer widths 520 and 1000 | the two regions share the client width |
| `Ctrl+Q` | prints the note and exits 0; stderr empty apart from trace lines |
| `Alt+F4` with actions attached (`f4`) | exits 0 |

**The German `Ctrl+Shift+0` limit is the host's, not the example's.** The trace shows the `0` key-up arriving with no key-down before it: Windows consumed the press. This Windows 10 user profile carries the stock IME switching hotkey `HKCU\Control Panel\Input Method\Hot Keys\00000104` (Ctrl+Shift, virtual key `0x30`, target `0xE0010411`), present without any East Asian language installed, and the hotkey claims `Ctrl+Shift+0` before any window sees it. The README's German recipe therefore cannot work on such a host; shift absorption on German is established natively with `Ctrl+Shift+7` instead. No code is involved; whether the README should say so is Michael's call.

**The self-hiding Alt trace with `-region-only`** (`region-only.result.json`, `system_key_trace`): hiding A with `Alt+H` is a claimed press and release. In B, a held `Alt+H` gives one claimed press (`translated=false`, retrieved by the pump), **21 claimed repeats** after B's registry, the last, detached, and the **claimed release retrieved by the pre-dispatch pass**, still untranslated: the originating claim survived detachment through repeat and release, across both pump paths. B hid exactly once. The fresh `Alt+H` afterwards is **translated** (`translated=true`): its `WM_SYSKEYDOWN`, a `WM_SYSCHAR` `h` and its release all went to `DefWindowProc`, and nothing printed. `Alt+F4` was native and the example exited 0. This is the modeled trace's sequence, run natively.

**Windows without actions are unchanged.**
- **Mixer controls regression** ([`mixer-controls/`](windows/stage-4-actions/mixer-controls/)): **17 of 17** cases and both text-cache runs pass on the clean mixer (`28ebf780…`), clean drain, 112 edits, commands conserved, exit 0. It took a driver correction, below.
- **The stage 2 Alt-wheel driver** ([`altwheel/`](windows/stage-4-actions/altwheel/)), on clean builds without the stage 2 diagnostics: on the mixer, every plain notch edits, including the two right after Alt release and the one after the first Tab, as in stage 2's fix; on the gallery, which prints no edits without diagnostics, the sequence runs and the example exits 0.

**Driver correction, `synthetic-mixer/windows/stage-4/controlsdrive`.** This driver had not run on Windows since `ebfc7ab`, before stage 2's thumb-only dragging. It still pressed faders at assumed values with the stage 1 handle geometry, and several cases relied on the old track click jumping the value. Under thumb-only dragging a press off the thumb takes the empty-space path and a click jumps nothing, so `independent_focus` failed twice ([`mixer-controls-attempt-1/`](windows/stage-4-actions/mixer-controls-attempt-1/), the untouched driver; [`attempt-2/`](windows/stage-4-actions/mixer-controls-attempt-2/), geometry and thumb presses only). A `ui` trace of the second attempt showed the press landing on the thumb and the Up key reaching window A's focused fader, which was at 1.0 from the keyboard case's End, so the step up was no edit by design; a scratch probe confirmed the product keeps each window's focus across activation. The driver now mirrors the Linux one: handle 18 with a 2 reserve, presses at the shown value from `status`, drags where the old click jumped, and `independent_focus` resets both gains first. No product behavior was adjusted to the driver.

**Observations.** Screen copies with `BitBlt` came back all black intermittently in this Remote Desktop session; the actions driver retries and falls back to `PrintWindow`. The [stage 5 investigation](stage-5.md#windows-results) later traced the black copies to the driver’s bitmap readback and switched it to a DIB section. The actions driver's first trial injected keys with scan code 0, which would have made every claim share one scan code; it now sends each key's scan code.

**Not covered here.** Physical keyboard and touchpad, Super, Alt+Tab (handled by the shell before any window procedure), F10 with a binding (none exists), keypad gestures, other DPIs, the outline dimming on native focus loss, and German `Ctrl+Shift+0` on a host without the IME hotkey. Modeled coverage of those stands as recorded above. Deferred items stay deferred.

**Findings.** None against the implementation: every scripted native result matches the modeled and Linux behavior. One host limitation (the IME hotkey) and one stale driver, both recorded.

### Windows hands-on checklist (completed by Michael, 2026-12-14)

With the clean build (`C:\Cygwin64\tmp\dfx2-actions.exe`, SHA-256 `4d4ebaef…`) and a physical keyboard:

1. The README's hands-on list, items 1 to 12. Watch especially: the held `Ctrl+=` rate against your own repeat setting, `Ctrl+E` once per hold, `Alt+H` then wheel and Tab, a lone Alt tap, F10, `Alt+Space` (expect two Escapes to return), `Alt+F4`, `Ctrl+Q`, and the outline dimming when you switch windows.
2. `-region-only`: hide A with `Alt+H`, hold `Alt+H` in B through a repeat, then tap `Alt+H` again: nothing should run, and `Alt+F4` should close.
3. If you add a German layout: `Ctrl+Shift+0` is expected to be swallowed by Windows' `Ctrl+Shift+0` IME hotkey on this profile; `Ctrl+Shift+7` with the diagnostic build below shows the mapping works.
4. With the diagnostic build (`C:\Cygwin64\tmp\dfx2-actions-diag.exe`, SHA-256 `ee83cd84…`) and US-International added: left Ctrl+left Alt+E prints `window: diagnostic Ctrl+Alt+E`; AltGr+E prints nothing.

Report what differed, if anything; no logs are needed.
