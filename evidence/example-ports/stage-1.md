# Example ports stage 1: button, counter and composition

Stage 1 of the [work order](../../docs/future/example-ports-work-order.md) is committed as `caf1982`, built from `4dae18d`. Built behavior is in [ui.md](../../docs/current/ui.md). The plan passed Mercurius session `s_G0dx7txj22oV` round 4 as `ready_to_build`, with no blocking findings. That verdict covers the plan, not this implementation. Michael reported successful Linux and Windows hands-on auditions on 2026-11-30. Michael accepted stage 1 on 2026-11-30 by directing progression to stage 2. No automated Windows test results have been supplied; that coverage limit remains.

Host: Linux 7.0.0-44-generic amd64, Go 1.27.4, GTK 3.24.52, Cairo 1.18.4, GNOME Shell 50.1 (nested, headless). Every build, test and vet uses `CGO_ENABLED=0`.

## What was added

- **`ui`:** `Frame.Button(key, label string) bool`, as a third interactive role in the existing input, layout and rendering paths. It adds no event queue and no drawing primitive.
- **Examples:** `examples/dfx2_example_counter` and `examples/dfx2_example_composition`, public API only. `make` installs them and `make clean` removes them.

## Decisions made while building

- **One pending activation per window.** `content.activated` holds at most one button path. A release or Space release that finds it occupied stays in the queue, through the existing deferral. It is cleared after every view evaluation, so an activation whose button left the view is dropped and holds no slot.
- **The Space hold is shared by checkboxes and buttons.** `content.spaceDown` tracks the physical hold separately from the armed control (`spaceHeld`). The checkbox therefore gains the same rule: a hold carried across Tab no longer arms the next checkbox. Native focus loss clears the hold; overflow does not, so a lost key release can cost one press rather than allow an activation from a hold.
- **The composition sidebar requests a follow-up frame.** The sidebar comes before the panels, as Mercurius round 4 advised, so selection and panel changes apply before the panels are recorded. Up, Down, Remove and Restore also change the sidebar's own list above them; the view reports that, and the draw function calls `Invalidate` once.
- **Buttons do not stretch.** A button takes its label's measured size, wrapped to the room on offer. A width or style option would be new public API, and nothing in this stage requires one.

## Portable checks

`go test ./... -count=1` and `go vet ./...` pass, as does `GOOS=windows go vet` over `ui` and both examples. New tests in `ui/button_test.go`:

- **Pointer activation and cancellation:** release outside, focus loss, capture loss, Tab and the right button all cancel. Nothing replays.
- **Focused Space:** a held, repeating Space activates once on release; a stray release does nothing.
- **Two queued activations:** two of one button take two evaluations. A pointer click and a focused Space press on a second button take one evaluation each, in input order.
- **View order:** Select B followed by Remove Selected, recorded in the opposite order, selects and then removes B.
- **Deferred release across reorder:** two clicks at A, with the model order changed to B/A before the first evaluation. The test asserts that the completed layout puts B under the original click before retrying the deferred release, and the second activation reaches A, never B. A second test removes A before the retry: nothing activates.
- **Space across traversal:** Tab and Shift+Tab, starting with and without a focused control. Neither the held press nor its repeats activate the new focus; a fresh press activates it once. One case runs from a button to a checkbox.
- **Other cases:** focus loss ending the hold, recorded-order traversal mixing all three control kinds, scoped identity through reorder, removal and restoration, a same-evaluation label update, and measurement, wrapping and clipping of a long label in a 120-wide window.

Three single mutations confirmed that the tests detect a missing rule: without the repeat guard, without the per-window limit, and without the retained release target.

## Initial native Linux audition

[`linux/ports_drive.py`](linux/ports_drive.py) runs inside the nested GNOME Shell from `synthetic-mixer/linux/controls_drive.py --exec`, with real virtual-pointer and keyboard input on Wayland at scale 1. The examples have no audition hooks. The driver finds button faces by their fill color in compositor screenshots and judges outcomes by comparing screenshot regions. [`linux/stage-1`](linux/stage-1/) holds `summary.json` and the screenshots; all 30 checks pass.

- **Counter, automated comparisons:** the count region differs after one click, after two further clicks, and after held Space is released. It is unchanged after Tab and after Space held across Tab. A second sample after the first click matches. These comparisons do not read numeric values or count activations.
- **Composition actions, automated comparisons:** the panel region differs after Add clicks and after selecting Beta. For Up, Remove and Restore, it differs at the first post-action sample, taken after the driver's 0.6 s settle delay; the whole client matches a second sample 1.5 s later. These are delayed observations, not proof of an update in a particular frame. After Up, the first sidebar button matches Beta's original button pixels. Remove leaves six sidebar buttons and four panel buttons; Restore returns those counts to seven and six.
- **Composition Space, automated comparisons:** the panel region is unchanged after holding Space across traversal, starting with or without a focused control; it differs after a fresh Space press. This does not itself identify the selected panel or prove that repeats occurred.
- **Idle and close:** the process used zero CPU ticks over 3 s after activity settled (four samples). Each window closed through the shell, and each process exited 0 with empty stderr.
- **Negative control:** a temporary composition build without the `Invalidate` call failed exactly the three sidebar-list checks. The panels updated, but the sidebar stayed stale and stable, which is what the follow-up frame prevents.

Separately, the implementer inspected the retained screenshots: the counter showed 4 after three clicks and one Space press, and Beta’s count and selection survived removal/restoration. Those are visual observations, not numeric assertions made by the driver. The narrow (460) and wide (1100) screenshots were checked by eye. Text wraps in the narrow window, and the third panel clips at the right edge below the panels' minimum width.

## Focused composition rerun after triage

The changed composition passed **20/20** checks on nested GNOME Wayland at scale 1 in [`linux/stage-1-triage-rerun`](linux/stage-1-triage-rerun/), using the corrected driver labels. `candidate.json` records the command and binary SHA-256 `2f4576bf393f9aa90bcebf06b9e9ef8e352c55c7fad2307cf81953788165b768`. All three composition processes exited 0 with empty stderr; both 3-second idle samples used zero CPU ticks. The counter was not rerun because its code is unchanged.

The automated checks remain pixel comparisons and button counts, not numeric value or frame-timing assertions. Separately, the counted screenshot was inspected: Alpha shows 3, Beta 1 and Gamma 0. The driver does not toggle Show description; that change has the focused portable regression and Michael’s later manual audition, recorded below.

The first attempt, retained in [`linux/stage-1-triage`](linux/stage-1-triage/), failed before any checks because the nested shell resolved a relative screenshot path under its temporary home. The successful retry uses an absolute output path. The initial stage-1 evidence is unchanged.

## Not covered

- **Windows automated checks:** both examples cross-build on Linux. Michael’s Windows hands-on result is recorded below; no Windows-host test or vet output has been supplied.
- **Key repeat:** GTK synthesizes Space repeats on the client. The driver held Space beyond the default repeat delay but cannot observe the repeats themselves. The repeat rules rest on the portable tests.
- **Other configurations:** X11, scale 2 and fractional scaling were not run in these automated auditions. Michael’s later manual pass is recorded below; its display configuration was not recorded.
- **Unchanged native paths:** lifecycle, browser and mixer matrices were not rerun, since nothing outside `ui` and the new examples changed. The checkbox Space-hold change has portable coverage only.

## Review status

Terminus `c1e038e48ea9` returned **not clean**, with three blocking findings and one advisory. Michael accepted finding 1 as a documented limitation: a Space hold carried through native focus loss/regain can arm the retained focused control through a repeat. The agreed rule covers continuous native focus; no Windows-only repeat filtering is added in this stage. This is a disposition, not a fixed defect or a clean review verdict.

Finding 2 is fixed in the example only: Add 1 always increments by one, and the checkbox independently shows or hides the description. No framework ordering rule changed. Michael explicitly chose not to harden every possible cross-control frame-order interaction in this early implementation.

`TestPanelCheckboxDoesNotChangeQueuedAdd` drives the real panel/widgets on the UI thread with both actions in one evaluation, in both orders. Against the previous example, both cases reported 10 instead of 1; both pass after the change. The composition and UI tests, composition vet and Windows/amd64 composition cross-build pass. This is portable coverage, not native validation. The initial Linux audition describes the earlier composition binary; the focused rerun above covers the changed example. Counter code is unchanged.

Finding 3 is corrected by narrowing the driver’s check names and comments to the pixel comparisons and delayed samples it actually performs. The evidence separates these checks from the implementer’s visual inspection. The check predicates and timing are unchanged; the Python source compiles. Raw screenshots and summaries retain their original names and are not rewritten. The focused composition rerun uses the corrected labels.

The wording advisory is addressed: the plan identifies Button as implemented, with acceptance pending. All findings from `c1e038e48ea9` now have dispositions; its verdict remains **not clean**. The focused composition audition is complete. Windows native validation, Michael’s manual audition and stage acceptance remain pending. The follow-up review is recorded below.

### Follow-up Terminus `1e16e4dbc557`

The full-rubric working-tree review returned **not clean**: two blocking findings and one advisory, with 84 starting-point files covered, one excluded (Makefile), and none uncovered. All 11 qualities were selected.

- Both new examples can suppress a joined fatal/cleanup error when caller cancellation is also present. Fixed locally in both examples using the lifetime example’s cancellation-only check: only cancellation alone is suppressed; any other error record is printed and produces exit 1.
- The focused composition test omitted `showDescription`. Fixed: both input orders now assert that the description starts visible and becomes hidden in the same evaluation that increments the count to one. The focused regression passes. This is test-only; the application binaries are unchanged.
- The root README inventory is corrected: it includes buttons and names all five example commands removed by `make clean`, matching the Makefile.

The shutdown fix has focused portable coverage in each example. Cancellation alone (including a one-element join) is clean; a real failure, cancellation joined with a failure, and a wrapped join are not. With the old `errors.Is` predicate extracted into the helper, both joined-failure cases failed in both examples; all cases pass with the correction. Both example packages pass tests and vet, and both Windows/amd64 binaries cross-build.

The final exit-status correction changes both binaries but not their views or input handling. The retained native evidence remains tied to the preceding binaries; it is not a native test of this correction. No visual-matrix rerun is required solely for this local error check. All findings from `1e16e4dbc557` have dispositions; its verdict remains **not clean**; the confirmatory review is recorded below. Windows execution, Michael’s manual audition and stage acceptance remain pending.

### Confirmatory Terminus `0eb2f01500d3`

The working-tree review returned **not clean**, with one blocking finding and no advisories. All 11 qualities were selected; 87 starting-point files were covered, one excluded (Makefile), and none uncovered.

`clipped-buttons-remain-keyboard-active`: Tab traversal included hits with an empty visible rectangle, and Space activation did not check visibility. Michael approved a shared input eligibility check using the existing layout rectangles, so faders, checkboxes and buttons inherit the same rule. Fully clipped controls are skipped by traversal and ignore keyboard edits. A completed layout that clips an armed Space target cancels that gesture, keeping the hold tracked so a repeat cannot rearm it after restoration. Partial visibility remains eligible; there is no scrolling or automatic focus movement. Pointer capture and previously resolved deferred pointer releases are unchanged. The previous round’s three findings were not raised again.

The three focused regressions cover traversal, keyboard edits on a retained clipped focus, and clipping/restoration during an armed Space hold. All eight role subcases failed against the old code and pass after the fix; the traversal test also checks partially visible controls remain usable. The UI and example suites, their vet checks, and the full Windows/amd64 cross-build pass. The example suite needed localhost listener access outside the sandbox for the existing mixer fixture tests. The next Terminus round is recorded below; Windows native validation, Michael’s manual audition and acceptance remain pending.

The counter and composition native regression audition passed **30/30** on the corrected tree in nested GNOME Shell, Wayland, scale 1: [`linux/stage-1-clipping`](linux/stage-1-clipping/). `candidate.json` retains both binary hashes and the command. This also includes the local shutdown-error corrections. The existing driver was unchanged: its checks do not directly exercise clipped keyboard traversal or resize during Space, which the portable tests cover. Earlier native evidence remains intact; no broader native matrix ran for this input change.

### Confirmatory Terminus `dd9c60aa7752`

The full-rubric working-tree review returned **not clean**, with one blocking finding and no advisories. All 11 qualities were selected; 123 starting-point files were covered, one excluded (Makefile), and none uncovered.

`deferred-space-release-lost-on-clipping`: the new clipping cancellation can discard a Space release already validated against the previous visible layout but deferred by the one-button-activation-per-evaluation limit. A temporary test overlay reproduced it: focus B, queue two complete Space taps, narrow the surface before evaluation, then drain the remaining release. Only one B activation was reported instead of two. The probe used the existing bench and changed no repository test or product code. This is distinct from canceling a press whose release has not arrived.

Michael chose to **record and defer** this finding. The controlled probe establishes the mechanism, not its frequency in human use; no native occurrence has been observed. The consequence shown is a missed activation during clipping. At this early stage, preserving every such frame interleaving does not justify more interaction state. The code is unchanged, the current limitation is documented, and a [follow-up](../../docs/future/roadmap/revisit-deferred-space-release-on-clipping.md) is in the inbox. The Terminus verdict remains **not clean**, with its sole finding deliberately deferred; this is not stage acceptance. Next are Michael’s Linux audition and the committed candidate’s Windows validation. No further review or test run was needed for this documentation-only disposition.

## Linux manual audition — 2026-11-30

Michael reported “everything looked reasonable to me” after the counter and composition checklist. It covered ordinary clicks, focused Space activation and cancellation, independent panel counts and Reset, Show description, selection/reorder/remove/restore, Tab and Shift+Tab traversal, narrow/wide layout and clipping, repainting, appearance and closing. No issue was reported. This is a user-reported hands-on pass, not instrumented evidence of timing or frame counts; the unusual queued-taps-during-resize case remains deliberately deferred.

The Linux audition is complete. The candidate is ready for Michael’s commit and Windows validation. Terminus `dd9c60aa7752` remains not clean with its sole finding explicitly deferred; stage acceptance still awaits Windows.

## Windows manual audition — 2026-11-30

After the same counter/composition checklist was requested on Windows, Michael reported “windows looked identical to linux.” This records a user-reported Windows hands-on pass with no difference or issue raised. The report supplies no host version, DPI setting, binary hash or automated test output; it is not an automated Windows validation claim.

Both hosts’ manual auditions are complete. The committed candidate is `caf1982`; stage acceptance remains Michael’s decision. The deferred Space-release/clipping finding is unchanged.

## Acceptance — 2026-11-30

Michael directed progression to stage 2 after committing `caf1982` and the Windows manual return record `ea1a7f8`. Stage 1 is accepted on its recorded Linux automated and Linux/Windows manual evidence, with the documented limits and review dispositions. This does not turn Terminus `dd9c60aa7752` into a clean verdict or claim Windows automated coverage. The deferred clipping/release and native-focus Space limits remain as recorded. Stage 2 starts with confirmation of the proposed wheel policy.
