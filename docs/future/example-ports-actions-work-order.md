# Example ports stage 4: actions work order

Mercurius round 7 returned `ready_to_build` on 2026-12-13. This order covers the approved [stage 4 actions design](example-ports-extended.md#stage-4-actions) only. Implementation awaits Michael’s go-ahead.

## Outcome and reference

Build `examples/dfx2_example_actions` and the small reusable action mechanism it needs. Follow dfx at `92848de`: initialization-time action registration, retained handlers, local-to-application routing, handler execution before drawing, shortcut strings and registration-time conflict detection. Read `../dfx/action.go`, `app.go`, `component.go`, `docs/current/child-actions.md`, the actions example, and the action routing in `dashManager.go` and `workspace.go`.

Get the two-region example working end to end first. Keep registration out of the view and dispatch through the existing input path, with explicit region and window attachment, optional enablement and opt-in repeat. Use the example and existing controls to judge whether extra state or platform machinery is warranted. Record uncommon layout limitations that can wait for real use.

Leave out per-frame action declarations, boolean polling, a Component hierarchy, a command bus, a second event queue, a command palette, configurable keymaps, telemetry, undo, text editing and menus.

Read AGENTS.md, current UI/runtime docs and the latest journal. Keep accepted deferrals, including Win32 keyboard/pointer ordering and focus-transition repeat limits, deferred. The platform layer must not import UI types. All production code remains cgo-free, with fixed process-wide native callbacks.

## Public surface

Use the design's API sketch:

```go
func NewActionRegistry() *ActionRegistry
func (r *ActionRegistry) Register(id, keys string, handler func()) error
func (r *ActionRegistry) MustRegister(id, keys string, handler func())
func (r *ActionRegistry) RegisterAction(action Action) error

type Action struct {
    ID      string
    Keys    string
    Handler func()
    Enabled func() bool // nil means enabled
    Repeat  bool        // default false
}

func (w *Window) SetActions(actions *ActionRegistry) error
func (f *Frame) ActionRegion(key string, layout Layout, actions *ActionRegistry, body func(*Frame))
```

Configure registries outside drawing. Preserve dfx's familiar `MustRegister("toggle-extra", "Ctrl+E", model.ToggleExtra)` spelling. `RegisterAction` supplies enablement and repeat without complicating that common path. Parse once at registration. Reject malformed/unsupported chords and duplicate chords in one registry, even if disabled; duplicate chords across registries are legal overrides. Validate stable IDs and handler requirements consistently and document the chosen error cases. Store entry values rather than relying on later mutation of the supplied struct.

Registry setup is ordinary application initialization. Once used by live windows, any further registration is serialized on the UI thread; no concurrent registry mutation is promised. Handlers and enablement predicates refer to application state, never an ephemeral Frame. Enablement predicates should be side-effect-free. There is no need for unregister, remap or a registry synchronization service in this stage.

`SetActions` sets the window fallback, accepts nil to detach it, requests a frame, and follows the UI-thread/closed-window conventions of existing window methods. Application fallback can be one registry attached to several drawn windows. Dispatch and focus remain window-local; closing one window drops its references without destroying an application-shared registry. Keep UI registries out of root App/appcore types.

## Regions and routing

`ActionRegion` adds a keyed column, layout bounds and a child identity scope. Existing rows/columns and ordinary view helpers compose inside it. It associates a previously configured registry; it does not register its individual bindings. Identity-only `Frame.Scope` remains unchanged.

Use completed layout geometry for hit testing, including clipping. Focusing a child activates the enclosing action-region path. A background left press activates the innermost visible region and clears child focus without invoking an action or starting a drag. Child press targets take precedence. A fader thumb is a press target; its non-thumb track is background for this purpose. A left press there activates the innermost visible enclosing action region and clears child focus, without editing, taking UI control capture or starting a drag. Thumb dragging is unchanged. Faders outside action regions keep their existing off-thumb behavior. Background activation is specific to an explicit ActionRegion, not a global change to empty-space focus.

Regions add no ordinary Tab stops. Tab from background-only region focus enters its first eligible control; Shift+Tab enters its last. If it contains none, continue window traversal. Existing control traversal otherwise remains unchanged. Add a subtle visual indication of active region focus, dimmed with native focus loss, so the actions example is understandable without logs.

Route first through the innermost eligible focused region, then enclosing eligible regions, then window fallback. Disabled entries fall through. Select the first enabled matching binding before checking Repeat. An enabled binding with Repeat false consumes repeated key-downs without invocation or fallback; it does not expose an enclosing or window command on the same chord. A hidden, removed or fully clipped region cannot receive local actions; reconcile the route with completed layout and current control eligibility. Do not restore or redirect a command to an unrelated region merely because a target vanished. Derive that route only from an eligible focused control or an explicitly focused region background. Removing or fully clipping the focused child does not leave its former region implicitly active. Preserve existing control-focus identity during clipping; if that control becomes eligible again, derive its route normally. With neither eligible child focus nor explicit eligible background focus, use the window fallback. Native focus loss suspends shortcut dispatch; window-local state must not leak into another window.

## Keyboard contract and native mapping note

Approved rules: dfx-style shortcut strings, logical layout-aware keys, exact modifiers, registration-time errors, first key-down only by default, and native repeated key-downs only for actions with Repeat enabled. Preserve Alt+F4, Alt+Space and shell-owned commands. Exclude incoming Super/Win-modified gestures before action matching and native Alt claiming; preserve their modifier evidence until that check, without changing existing widget behavior. Do not add per-action repeat timers or promise ImGui's repeat cadence.

The [native mapping note](example-ports-actions-native.md) covers GTK and Win32 by source inspection; it claims no native runtime validation. Ignore lock toggles before deriving the action symbol on both hosts. Absorb Shift used to produce punctuation or digits, but retain Shift for case-normalized letters. The current platform Key set covers only existing widget keys, and Win32 currently leaves system-key messages to native handling. Do not infer new mappings from the host's US layout or from dfx's ImGui key names. Its proposed mechanisms and implementation checks cover:

- The initially supported string vocabulary and aliases, including the actions example's `Ctrl+E`, `Ctrl+=`, `Ctrl+-`, `Ctrl+Q` and letters/digits needed by the later selected examples. Use dfx as the reference; explicitly reject unsupported names rather than silently approximating them.
- Logical letters, digits and punctuation with Shift/Caps Lock and a second keyboard layout; distinguish modifier matching from the key's logical identity. `Ctrl+=` and `Ctrl+1` match their symbols even where producing them requires Shift; include one modeled digit-requires-Shift case. Return any concrete conflict with the approved rule before changing policy.
- AltGr and dead/composition keys: retain the planned exclusion for recognized AltGr and composition input, and do not mutate native composition state merely to identify a shortcut. Ctrl+Alt and Ctrl+Shift+Alt registrations remain supported. The physical Ctrl+Alt/text ambiguity on some layouts is explicitly deferred: those gestures may be claimed as shortcuts. No blanket ban or general layout-conflict detector is required. This is key mapping, not authorization to implement text input.
- Repeated key-down identification and reset on native focus loss or dropped input, preserving the recorded continuous-focus limits. Do not widen the stage into solving arbitrary focus-transition repeats.
- Alt-letter delivery on Win32 without swallowing reserved system commands or reintroducing the accepted Alt/menu stoppage. Keep ordinary and browser windows unaffected. Unused keys in existing drawn windows without actions should retain their native behavior and idle contract; identify the smallest native opt-in needed for registered shortcut input.

On Win32, while any action registry is attached to a drawn window, synchronously claim the supported nonreserved Alt shortcut family, including gestures with no registered or currently eligible handler. Cover both key messages and companion system characters before native menu handling can occur. Keep that ownership tied to the originating key even if its action detaches the last registry. Where the pump owns translation, prefer skipping TranslateMessage for an already claimed key. Use a region-only Alt action that hides its own region in the existing message-trace check. Hold through one native repeat and release; both retain the originating claim after detachment, and the next fresh gesture uses current attachment state. Label ordinary-pump versus pre-dispatch delivery in that trace and keep both paths on the same claim logic. Leave route/enablement decisions in queued UI dispatch; an unhandled claimed gesture does nothing and is not returned to Windows. Preserve Alt+F4, Alt+Space, shell commands, AltGr and no-focus system handling, and keep windows without actions unchanged. No native mirror of per-action focus or enablement is needed. Include one no-eligible-handler Alt case in the focused native-binding checks.

When a drawn window has keyboard focus and actions attached, explicitly admit non-Alt F10 from WM_SYSKEYDOWN/WM_SYSKEYUP to ordinary action matching. The system-key message kind alone does not mean an Alt gesture or lack of focus. Actual no-focus system messages remain native, and windows without actions keep their existing behavior. Add one focused F10 case to the existing modeled binding checks.

Use source inspection and focused probes if needed; do not launch a broad keyboard compatibility spike. Report untested layouts/devices honestly. A simple evidence-backed limitation is preferable to an invented general keyboard abstraction.

## Control precedence and dispatch

Existing control interaction wins before actions for input admitted by the existing widget path. Tab/Shift+Tab traverse, Space activates focused buttons/checkboxes, and fader navigation remains available. A key handled by a control or traversal cannot also run an action. The mapping note records that these existing bindings also consume modified keys; retain focused tests for that precedence and do not silently change it to make a new binding reachable. Unhandled chords follow action routing. Future text editing suppresses all application shortcuts, including fallback, as in dfx; record that integration boundary without claiming editor/composition coverage from this example.

Newly admitted Win32 Alt system-key events are action candidates only; they do not enter the existing widget key path. Apply widget precedence to input already admitted by that widget path, preserving its existing modified-key behavior. Attaching actions must not make Alt+Home reset a focused fader. With no matching action, that newly claimed gesture does nothing. Pin this distinction with one focused-fader Alt+Home case in the existing native-binding checks.

`ui/content.go` advances input before calling the view; `ui/input.go` currently returns a bool indicating whether an event could be consumed, not whether a control handled it. An unhandled key currently also returns true. Keep handled/unhandled separate from consumed/deferred when integrating shortcuts, or ordinary unhandled keys will either prevent fallback or be replayed.

Process events in the order the UI receives them. When earlier input has produced a button activation or control edit awaiting the view, leave a later unhandled shortcut candidate queued before testing its route or Enabled predicate, draw to let application code observe that result, and then resolve the shortcut with current routing/enablement. This includes an earlier edit enabling a previously disabled action. Implement this as the placement of the existing frame-boundary check, not additional queue or scheduling machinery. Run at most one shortcut handler before an evaluation; after it runs, leave subsequent input for the next frame and draw its result. Use the existing consumed-input count and scheduling; do not create a second command queue or change unrelated widget batching.

Handlers run on the UI thread outside the draw callback, without core locks held, under the existing failure path. If a handler closes its window or calls Quit, skip the view and report the consumed input count. Prefer checking the existing window context after the handler. Preserve normal cleanup and error propagation. If a core adjustment proves necessary, identify it explicitly and test that behavior.

If the window stays open, draw the result in this frame and resume normal idle behavior. Shared-model changes still invalidate other observing windows through application code. No global polling loop is introduced. The existing native Win32 ordering defect remains a documented limitation; these rules preserve UI-delivered order, not an unsupported guarantee about the original native queue.

## Example

Provide two clearly labeled regions with independent counters. Both regions use `Ctrl+=` and `Ctrl+-` for repeating local adjustments. Use `Ctrl+E` to toggle extra content once per press. Bind `Ctrl+Q` in the window fallback. Show binding labels and current state using existing labels, buttons and checkboxes. Buttons call the same application operations as the handlers. Register all commands during setup, keeping the draw helpers short.

Include a small enable/disable demonstration so a disabled local override visibly falls through to an enclosing or window action. Include hide/restore and a normal focusable control in each region so background focus, traversal and inactive-region routing can be exercised. The hide/restore demonstration can supply the Alt-letter shortcut for the audition. Do not grow this into a configurable action editor. Reuse existing layout and rendering for the focus indication.

In the example README, explain that shortcut labels name symbols. On a standard German keyboard, press `Ctrl+Shift+0` for `Ctrl+=`. Document the Windows main-keyboard coverage, including that duplicate positions producing one symbol may not all be mapped. This stage adds no numeric-keypad shortcut mappings and preserves existing widget keypad behavior.

## Proportionate checks

Use a few focused tests. Combine related checks in the same interaction.

- Check registration parsing, conflicts and exact modifiers. Super/Win must prevent both action matching and Alt claiming. Extend the native binding models for the new mappings.
- Check local, enclosing and window routing with disabled actions. An enabled non-repeating local binding shields a repeating fallback on the same chord.
- Check region background and child focus, removal and fallback when a focused child disappears or is fully clipped while its region remains. A fader-track press activates its region without an edit, UI control capture or drag. Native capture or grab is allowed.
- With the region background focused and no child consuming Space, use a repeating Space action to check held repeat. Keep the widget guard against repeated Space arming a control.
- Use the same focus setup for input ordering. After the view observes an edit enabling a non-repeating Space action, the queued original press must invoke it once. Also check a shortcut followed by later input.
- Exercise a close/Quit handler and the existing failure path. Skip exhaustive permutations, repetition campaigns and mandatory mutation suites.

Run the full no-cgo suite and vet, Windows vet and cross-build the examples. Use targeted race checks only for newly shared state. If shared core, focus or native key handling changes, run the relevant existing controls regressions; do not automatically repeat the browser/lifetime archives.

On Linux, audition local routing in both regions by clicking a child or background and using Tab. Check fallback, disabled override, shared button and shortcut effects, held repeat versus toggle, resize/clipping, idle and clean Quit/close. Exercise the mapped punctuation, an Alt-letter binding followed by wheel and Tab, and reserved shortcuts where the host can test them. Check normal fader, checkbox and button keys in the example or existing controls regressions. Record missing layout or native coverage.

Keep `evidence/example-ports/stage-4.md` compact: candidate revision/hash, focused test results, native observations, manual steps, known limits and Windows handoff. Add the example README and update the `make clean` list in the Makefile and root README together. Default `make` already installs examples. Update current docs only for implemented behavior.

## Review and handoff

Once authorized, implement stage 4 only. Run one Terminus stage review with the calibrated project canon and present material findings for disposition. Do not chase unrelated hardening or reopen accepted deferrals. A change to auditioned behavior needs the affected check, not every historic matrix.

Michael's Linux manual pass precedes his candidate commit and Windows transfer. The Windows implementer runs native tests/vet and the same ordinary-use checklist, including Alt menu behavior, repeat and shortcut mapping. Keep native evidence distinct from modeled tests and operator reports. Return for acceptance after both hosts; the operator commits, agents do not commit or push. This order authorizes no canon changes or implementation of dash, filetree, workspace, nodecanvas or Sessionmixer.

## Plan review status

Mercurius session `s_kv1jJ3jCSRRy`, round 1 (2026-12-02), returned `needs_changes`. Michael accepted `region-route-after-child-loss`: derive local routing from eligible child focus or explicit region-background focus, otherwise use window fallback, preserving existing control-focus identity during clipping. The design and this order now record that rule. Michael also accepted `shortcut-eligibility-after-edit` as a narrow clarification of the existing frame boundary: defer the candidate before checking routing/enablement, with no additional queue or scheduling mechanism. The planned ordering test covers disabled-to-enabled. Michael accepted `win32-alt-ownership`: claim supported nonreserved Alt gestures and companion system characters synchronously while actions are attached, even if queued dispatch finds no eligible handler. Routing/enablement stays in UI dispatch; reserved commands, AltGr and windows without actions keep native behavior. All three round 1 concerns are addressed in the plan. Michael accepted the `keypad-coverage` advisory as wording only: the native note states main-keyboard character coverage, and the example README must repeat it. No keypad shortcut support is added. All round 1 findings have dispositions; no implementation is authorized. The review covered this order, the extended design and the native mapping note; it did not execute native input tests.

Confirmatory round 2 in the same session (2026-12-02) returned `needs_changes`. Michael accepted `repeat-shadowing`: select the first enabled matching binding, then apply Repeat; declining a repeat consumes the event without fallback. The design and planned repeat check now state this ordering. Michael accepted `win32-alt-claim-survives-detach`: the originating claim covers the whole gesture despite registry detachment; prefer avoiding companion-message generation where the pump owns translation, and exercise a self-hiding region in the existing trace check. On 2026-12-05 Michael deferred `win32-altgr-equivalent-chords`: retain Ctrl+Alt support and planned recognized-AltGr handling, document the physical Ctrl+Alt/text ambiguity, and add no general layout-conflict detector. The proposed blanket ban was withdrawn after checking baab’s Ctrl+Shift+Alt lens bindings. All round 2 concerns now have dispositions; its verdict remains `needs_changes`. Michael accepted advisory `space-retry-coverage`: use a non-repeating Space action with region-background focus in the existing edit-before-shortcut test and require the deferred original press to invoke once. All round 2 dispositions are recorded; round 3 subsequently reviewed the revised plan. The reviewer found the region-focus and pending-edit boundaries aligned with the existing input path. No implementation or native input validation was performed.

Round 3 in the same session (2026-12-05) returned `needs_changes`. Michael accepted `digit-shift-semantics` on 2026-12-07: digit-producing Shift follows the punctuation rule, with letter Shift still explicit. The native note and planned modeled check now record it. Michael accepted `fader-track-region-focus`: a non-thumb track press activates the innermost visible enclosing region background and clears child focus without editing or starting a drag; outside action regions, existing behavior stays unchanged. The existing region-focus check now includes this case. Michael accepted `unsupported-modifier-aliasing`: exclude incoming Super/Win-modified gestures before matching or Alt claiming instead of discarding that modifier, with existing widget behavior unchanged. All three round 3 concerns are addressed in the plan. Michael accepted advisory `win32-pump-trace`: label the existing Alt trace with ordinary-pump versus pre-dispatch delivery and keep both callers on shared claim logic. All round 3 dispositions are recorded; round 4 subsequently reviewed the revised plan. The reviewer found routing, pending-edit boundaries and repeat shadowing clear. This remains source-level review; no implementation or native execution is claimed.

Round 4 in the same session (2026-12-07) returned `needs_changes`. Michael deferred `win32-duplicate-symbol-positions`: VkKeyScanExW returns one key/modifier pair and can omit another main-keyboard position producing the same symbol (the review cites US backslash positions). The design and native note record this initial mapping limit; the example README must disclose it. No broader translation mechanism is required for stage 4. Michael accepted `space-repeat-with-background-focus`: use a Repeat-enabled Space action with region-background focus in the existing repeat test, preserving the widget hold guard. Michael accepted `win32-alt-hold-after-detach`: hold through one repeat and release in the existing self-hiding Alt trace, retaining the claim until release, then check that a fresh gesture uses current attachment state. All round 4 findings now have explicit dispositions. The recorded verdict remains `needs_changes`. Michael directed continuing plan review until `ready_to_build`, keeping accepted deferrals explicit; implementation is not yet authorized. The reviewer found the revised region focus, control ordering, repeat precedence and Alt opt-in consistent. This was source inspection only; no native test was run.

Round 5 in the same session (result recorded 2026-12-08) returned `needs_changes`. Michael accepted `win32-alt-widget-delivery`: newly admitted Win32 Alt system keys are action candidates only, preserving existing widget input and precedence; the planned binding check includes Alt+Home on a focused fader. Michael accepted `win32-focused-f10-delivery`: admit focused, non-Alt F10 to action matching when actions are attached, with one modeled binding case; actual no-focus system messages stay native. Michael accepted advisory `capture-check-terminology`: the track-click check requires no UI control capture, edit or drag; native mouse capture/grab is not prohibited. The reviewer found region routing, repeat precedence and pending-edit boundaries consistent with current code. All round 5 findings have dispositions. This was source inspection, not native execution; the revised plan continues to review for ready_to_build.

Round 6 in the same session (2026-12-08) returned `needs_changes`. Michael accepted both findings and the advisory on 2026-12-13. For `lock-state-in-symbol-translation`, ignore locks before symbol lookup and reuse the planned digit check. For `win32-reverse-map-dead-keys`, exclude unshifted entries flagged as dead keys before matching or claiming Alt. For `reuse-window-context-after-action`, prefer the existing window context to skip drawing after a closing handler. The reviewer found region routing, control precedence, repeats and queued frame boundaries sufficiently specified. Source inspection only. Native validation is pending.

Round 7 in the same session (2026-12-13) returned `ready_to_build` with no concerns or questions. The reviewer found the two-region example, input ordering and native shortcut handling sufficiently specified. Michael accepted advisory `readme-logical-shortcut-example` to show the German gesture for `Ctrl+=` in the example README. This was a source review. Both native auditions remain ahead.
