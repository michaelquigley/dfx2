# Further representative dfx example ports

The [stage 4 actions work order](example-ports-actions-work-order.md) passed Mercurius plan review on 2026-12-13. Stage 4 is implemented and passed automated and hands-on checks on Linux. Windows validation and acceptance remain pending ([evidence](../../evidence/example-ports/stage-4.md)). [Stage 5](example-ports-dash-work-order.md) passed automated and hands-on checks on Linux. Native Windows validation and acceptance are pending ([evidence](../../evidence/example-ports/stage-5.md)). Michael approved preparing this second pass on 2026-12-01, before Sessionmixer. The first three [example-port stages](example-ports.md) remain complete with their recorded evidence and deferrals. Continue with stages 4–8 so evidence and handoffs have unambiguous names. The sequence below is agreed direction. Later stages still need their own interaction design and work orders before implementation.

The source survey uses `../dfx` at `92848de`. Port the defining interactions into dfx2's immediate-mode Go API, keeping application values and commands in application code. The examples should exercise reusable controls, not simulate missing interactions with a row of unrelated buttons. Neither source compatibility nor dfx's Component/State hierarchy is a goal. The root framework remains cgo-free.

Use dfx as the default design reference throughout this pass, as Michael directed. Preserve familiar approaches where they fit. For a departure, name the improvement or dfx2 constraint that warrants it; immediate-mode drawing does not require every application mechanism to be declared each frame.

## Sequence and dependencies

| Stage | Source and destination | Capabilities to exercise |
| --- | --- | --- |
| 4 | `dfx_example_actions` → `dfx2_example_actions` | Shortcut declarations, focused-view routing, window-wide fallback and ordinary application commands |
| 5 | `dfx_example_dash` → `dfx2_example_dash` | Resizable edge panels, visibility, layout precedence, panel focus and content clipping |
| 6 | `dfx_example_filetree` → `dfx2_example_filetree` | Scrollable content, disclosure rows, selection, keyboard navigation and activation |
| 7 | `dfx_example_workspace` → `dfx2_example_workspace` | Named view switching, preserved application state, selectors, text editing and menus |
| 8 | `dfx_example_nodecanvas` → `dfx2_example_nodecanvas` | Positioned interactive content, node/link selection, dragging, pan/zoom and graph edits |

Actions supply routing needed by later views. Dash establishes panel interaction; filetree establishes scrolling and hierarchical selection. Workspace combines those mechanisms and introduces editing and menus. Nodecanvas comes last because it adds coordinate transforms and competing gestures around embedded controls. Do not build all of those foundations in stage 4.

## Stage 4: actions

The dfx example toggles an extra button, increments/decrements a counter and quits through shortcuts. Its component actions and application actions expose the distinction we need to preserve. Extend the demonstration with two independently focusable view regions sharing a local shortcut, so routing is visible rather than merely asserted by code.

The current dfx2 input path reports only the keys its widgets use. Letters, digits and punctuation for shortcuts need deliberate native mapping; there is no public action API yet. Existing `Frame.Scope` names controls but does not create a focusable region. An action design must not silently turn every identity scope into a focus target.

### First contract decision: routing and ownership

Approved by Michael on 2026-12-01, following dfx's local-to-application action pattern:

- The application owns command effects and enablement. Buttons and shortcuts can invoke the same ordinary Go operation; the UI owns shortcut matching and consumption, not an undo stack or command executor.
- Shortcuts operate in the natively focused drawn window. “Application-wide” means a fallback available across that application's drawn views, not an operating-system global hotkey. No dispatch into another window, ordinary native window or embedded browser is implied.
- The innermost eligible action region containing keyboard focus gets first chance, then its enclosing action regions, then the window-wide fallback. With no eligible local focus, only the fallback participates. Hidden or removed regions do not receive local actions.
- One key event selects at most one action. A disabled local action leaves the chord available to an enabled enclosing or fallback action. Registration rejects duplicate chords within a registry, even when disabled.
- Region focus follows ordinary interaction and keyboard traversal. A region needs an explicit way to become active when its background is clicked; this belongs in the region API design, not in application code that guesses which child is focused. Selection and native window focus remain distinct.

Generic dfx containers can supply multiple children. dfx2 makes the focused region explicit and adds disabled-action fallback while keeping dfx's local-to-application order.

### Declaration and delivery: follow dfx registration

Michael objected to repeating action declarations in the view and asked to follow dfx's initialization-time registration. The earlier `Frame.Action(...) bool` proposal is withdrawn. Register bindings and their handlers once, associate the retained action sets with the relevant views, and dispatch on the UI thread before drawing the affected view. The view need not declare individual shortcuts or poll activation results.

The actual dfx mechanism at `92848de` is documented in `../dfx/docs/current/child-actions.md` and implemented by `action.go`, `component.go` and `app.go`:

- `Register(id, keys, handler)` parses a shortcut string at registration; `MustRegister` is its panic-on-error convenience. Actions retain the handler and parsed chord. Duplicate chords are rejected within a registry, while matching chords across registries are resolved by precedence.
- Component and application registries use the same API. `dfx_example_actions` registers its component shortcuts and application Quit shortcut outside the draw function.
- `App.processEvents` runs after the tick and menu-bar drawing, before root component drawing. It polls ImGui's frame key state; registration does not install a separate native callback for each binding.
- It gathers child registries in reverse child order, then parent-local registries, then application actions. `DashManager` exposes its focused panel or central content; `Workspace` exposes its current view. The generic traversal itself does not derive focus or visibility for every component.
- Modifier matching is exact. The first matching non-nil handler runs synchronously and ends that dispatch pass. This is at most one shortcut handler per pass, not an event-queue ordering guarantee.
- While ImGui requests text input, all keyboard action dispatch is suppressed. There is no explicit enabled predicate in the current dfx Action. A nil handler is skipped. The approved dfx2 enablement/fallback rule is an extension, not a source behavior to claim as already implemented.
- Menu actions reuse a retained Action and handler. The current menu path calls the handler directly, separately from the keyboard observer path; reproducing that observer detail is unnecessary here.

In dfx2 the application creates each registry independently of the view. A button calls the same application operation as its shortcut. The existing event queue supplies the input order and frame boundaries.

### Action API direction

Michael approved the API direction on 2026-12-01. This sketch shows the planned setup for a window and one of its counters. Give each counter its own model and local registry.

```go
// Configure once, outside the draw function.
appActions := ui.NewActionRegistry()
appActions.MustRegister("quit", "Ctrl+Q", app.Quit)

counterActions := ui.NewActionRegistry()
counterActions.MustRegister("toggle-extra", "Ctrl+E", model.ToggleExtra)
for _, action := range []ui.Action{
    {ID: "increment", Keys: "Ctrl+=", Handler: model.Increment, Repeat: true},
    {ID: "decrement", Keys: "Ctrl+-", Handler: model.Decrement, Repeat: true},
} {
    if err := counterActions.RegisterAction(action); err != nil {
        return err
    }
}

// Attach the window-wide fallback during UI-thread setup after ui.Open.
if err := w.SetActions(appActions); err != nil {
    return err
}
```

The view attaches the registry around an ordinary draw helper using the counter's stable key.

```go
f.ActionRegion(model.ID, ui.Layout{Flex: 1}, counterActions, func(f *ui.Frame) {
    drawCounter(f, model)
})
```

Proposed surface:

```go
func NewActionRegistry() *ActionRegistry
func (r *ActionRegistry) Register(id, keys string, handler func()) error
func (r *ActionRegistry) MustRegister(id, keys string, handler func())
func (r *ActionRegistry) RegisterAction(action Action) error

type Action struct {
    ID      string
    Keys    string
    Handler func()
    Enabled func() bool // nil means enabled; evaluated on the UI thread
    Repeat  bool        // false: first key-down only; true: allow held-key repeat
}

func (w *Window) SetActions(actions *ActionRegistry) error
func (f *Frame) ActionRegion(key string, layout Layout, actions *ActionRegistry, body func(*Frame))
```

The registry follows dfx's string registration, early chord-conflict errors and retained handlers. `RegisterAction` supplies the optional enablement predicate without complicating the common three-argument registration. Duplicate chords within one registry are rejected even when disabled; use separate regional registries for intentional overrides. Registry entries are copied on registration. Configure them during initialization; once attached, registration and use are UI-thread serialized, not concurrently mutable. Unregister/remap operations are not needed for this first example.

`SetActions` attaches or replaces the window fallback (nil clears it) and requests a redraw, under the existing UI-thread/closed-window conventions. An application may attach the same application-owned registry to several drawn windows; focus and active-region routes remain window-local. Closing a window detaches its references without destroying an application-shared registry. This keeps the root `dfx2.App`/appcore layer independent of UI-specific registry types; dfx's App owns one UI root, whereas dfx2's App can also own plain and browser windows.

Region-focus behavior was approved by Michael on 2026-12-02. An `ActionRegion` is a keyed column with the supplied layout, child scope and clipped background hit area; rows or other columns can be composed inside it. It attaches its registry and supplies the geometry needed for local focus. It is not a separate retained view object. Child focus selects its enclosing region path. A left press on its background activates the region and clears the previously focused child; it does not invoke an action or start a drag. Nested regions use the innermost visible hit. A fader’s non-thumb track counts as background for region activation: a left press activates the enclosing region and clears child focus without editing or starting a drag. The thumb retains press priority, and faders outside action regions keep their existing off-thumb behavior. Tab continues through controls rather than adding a tab stop for every region; Tab from a background-only focus enters that region's first eligible child (Shift+Tab its last), or continues through the window if it has none. A small region focus indication should make background-only activation visible in the example.

Routing uses the last completed region geometry, just as control input does. Removing or fully clipping an active region removes it from subsequent routing; native focus loss suspends dispatch. Persistent application registries do not make hidden views eligible. Derive the local route from an eligible focused control or an explicitly focused region background. If a focused child is removed or fully clipped, its former enclosing region does not retain implicit activation; use window fallback unless an eligible local focus source exists. Preserve existing control-focus identity during clipping, so becoming eligible again can restore its derived route. This does not convert child focus into background focus or add a second independent focus tree.

Handlers and enablement predicates run on the UI thread outside the view callback and without core locks held, under the existing failure path. Predicates should only read application state. Handlers can change it, close the window or quit. Neither should block awaiting UI work or retain an ephemeral Frame. The affected window draws the result in the current frame if still open. The application invalidates any other windows observing the same model.

The intentional differences from dfx are the explicit region attachment in place of a Component hierarchy, window fallback attachment in place of a UI-specific App method, and optional enablement. Registration and command handling remain familiar. Menu metadata can be added with the workspace menu design; it is not required to register shortcuts now.

### Shortcut matching

Approved by Michael on 2026-12-01: keep dfx's registration-time strings and exact modifier matching. `Ctrl+S` does not also match `Ctrl+Shift+S`; the latter must be registered separately. Reject malformed or unsupported binding strings at registration rather than silently dropping modifiers or keys. Preserve operating-system commands such as Alt+F4 and Alt+Space and shell-owned combinations. Exclude incoming Super/Win-modified gestures before action matching or native Alt claiming; do not silently drop that modifier and invoke a simpler chord. Existing widget modifier behavior is unchanged.

For letters, digits and punctuation, prefer logical keys under the active keyboard layout, not hard-coded US physical positions. This is an approved dfx2 policy, not a claim that every dfx/ImGui backend already implements that mapping identically. On 2026-12-02 Michael approved matching punctuation symbols across layouts: Shift required to produce the symbol is absorbed before comparing the remaining modifiers. Thus `Ctrl+=` also matches German Ctrl+Shift+0; letters still retain explicit Shift, so Ctrl+S and Ctrl+Shift+S remain distinct. On 2026-12-07 Michael extended the same rule to digits: Ctrl plus the gesture producing `1` matches `Ctrl+1`, even when that gesture needs Shift. Letter Shift remains explicit. Shortcut keys are separate from committed text. Initial Windows mapping has an accepted coverage limit: the reverse lookup may map only one main-keyboard position when several produce the same symbol. Duplicate-position support is deferred; mapped inputs still follow the symbol rule. The [native mapping note](example-ports-actions-native.md) records the proposed mechanisms and AltGr/composition exclusions; repeat and control precedence are recorded separately below.

On 2026-12-02 Michael approved native ownership of supported, nonreserved Alt shortcuts while a drawn window has actions attached. Claim these gestures before queued dispatch, whether or not a registered handler is currently eligible. Queued routing still decides which handler runs; with none eligible, the gesture does nothing and is not replayed to Windows. Apply the claim consistently to the key and companion system-character messages. The originating claim survives removal of the last registry, so an action hiding its own region cannot return the rest of that gesture to native menu handling. Alt+F4, Alt+Space, shell commands and AltGr retain native behavior, and windows without actions remain unchanged. This avoids duplicating focus and enablement logic in the native backend.

On 2026-12-05 Michael confirmed that Ctrl+Alt and Ctrl+Shift+Alt shortcuts stay supported, following dfx and baab’s working usage. Keep planned handling for recognized AltGr input; defer the ambiguity where physical Ctrl+Alt also produces text on a particular layout. Such gestures may be claimed as shortcuts. This is a recorded limitation, not a reason to ban the modifier combination or build a general layout-conflict detector in this stage.

### Held-key repeat

The pinned dfx binding repeats: `App.processEvents` calls `imgui.IsKeyPressedBool`, and cimgui-go v1.6.1's `imgui/wrapper.cpp` forwards that call with `repeat=true`. This applies to toggles and ordinary commands as well as increment/decrement; dfx has no per-action repeat option.

Approved by Michael on 2026-12-01: ordinary registrations activate on the first key-down only. An optional `Repeat bool` in the extended Action registration enables held-key repetition for operations such as increment/decrement. The action example should opt those in while leaving toggle-extra and Quit non-repeating. This avoids a held toggle rapidly alternating without removing useful repeated adjustment. It is a deliberate departure from dfx's blanket repeat behavior, not a compatibility claim.

Resolve the first enabled matching binding in the current local-to-window route before applying its Repeat flag. If that binding declines a repeated key-down, consume the event without invoking a handler or falling through to another binding. Disabled bindings still fall through. This is a routing-order rule, not a separate held-command mechanism.

Use the existing/native key-repeat stream for opted-in actions rather than introducing per-action repeat timers. Do not promise ImGui's exact cadence. Precise repeat identification on GTK and Win32, and reset behavior on focus loss, belong in the native input design. Preserve the already accepted continuous-focus limits; this policy alone does not authorize solving all focus-transition repeat cases.

### Focused controls and text input

Approved by Michael on 2026-12-01: preserve the focused control's normal keyboard interaction before considering application shortcuts. A key event consumed by traversal or a focused control does not also activate an action. Tab/Shift+Tab remain traversal, Space remains activation for a focused button or checkbox, and the focused fader retains its documented navigation keys. Chords not consumed by those bindings proceed through local-to-window action routing. Source inspection confirms that these existing control bindings also consume modified versions (Shift selects Tab direction). Preserve that behavior for keys admitted by the existing widget path. Newly admitted Win32 Alt system keys are action candidates only, so attaching actions cannot make Alt+Home reset a focused fader. The [native mapping note](example-ports-actions-native.md) makes the boundary explicit.

For future text editors, follow dfx's conservative rule: while a text-editing control owns keyboard input, suppress application action dispatch, including window fallback actions. Editing/navigation and committed text/composition stay with the editor. Operating-system commands are separate and retain their native behavior. Do not invent an exception list for Save/Quit or a capture-priority shortcut system in this stage; editor-aware command exceptions can be considered with the workspace editing contract if ordinary use requires them.

Stage 4 introduces no text editor. Record the rule as a future integration constraint and test it natively when an editor exists, without claiming text/composition coverage from the actions gallery.

### Dispatch timing

Approved by Michael on 2026-12-01: keep dfx's handler-before-view behavior, but use dfx2's existing bounded input queue rather than polling all bindings ahead of earlier control input.

- Process input in the order delivered to the UI. If earlier input has produced a control edit or button activation that the view has not yet observed, leave a later unhandled shortcut candidate queued before checking its route or enablement, evaluate the view to apply that result, then resolve the shortcut on the following frame. An earlier edit may enable it; do not discard it using the pre-view state or retain a speculative handler.
- Run at most one shortcut handler before an evaluation. After it runs, stop consuming later input, evaluate the updated view, and leave the rest for the next frame. If the handler closes the window or quits, follow normal shutdown rather than forcing a view evaluation.
- The consuming window redraws through normal frame scheduling, without polling or an action timer. Other windows observing shared application values still require application invalidation.

For example, a button that selects B followed by Delete must let the view apply selection before Delete's handler reads it. Delete followed by another input event gets a completed view of the deletion before the later event is interpreted. This adds boundaries around action dispatch without changing the accepted batching of unrelated widget edits or claiming to correct Win32's deferred native keyboard/pointer ordering defect. Use the existing consumed-input count and next-frame mechanism; no second command queue or general transaction model is needed.

### Work-order readiness

The user-facing stage 4 decisions are approved: registration/attachment, local-to-window routing, logical keys and exact modifiers, opt-in repeat, focused-control/text precedence, dispatch timing, and region focus. They are consolidated in the [actions work order](example-ports-actions-work-order.md).

The [native mapping note](example-ports-actions-native.md) is complete as a source-level preflight, including punctuation, AltGr/dead keys, repeat/focus reset, Alt system keys and existing control modifiers. It claims no native execution. Implementation must verify the proposed mechanisms on both hosts and bring back a concrete policy conflict rather than silently choosing different behavior. Preserve the accepted Win32 keyboard/pointer ordering limitation.

Stage 4's audition should show local routing in both regions, fallback with no local match or a disabled override, shared button/shortcut effects, ordinary focus changes and idle/close. Holding an adjustment should repeat it. Holding the toggle should change it just once. No command palette, configurable keymap, chord sequences, telemetry or general command framework is required.

## Stage 5: dash

Reproduce four edge panels around central content, with independently controlled visibility and drag resizing. Changing horizontal versus vertical precedence changes which panels occupy the corners. Keep useful minimum sizes and clipping when the window becomes small; content and focus should remain understandable as panels hide or return.

The source also animates panel visibility and routes local actions through the focused panel. Decide the transition behavior explicitly before implementation; if retained, use elapsed time and stop requesting frames when settled. Reuse the actions work for toggles and precedence, with visible controls as well. The application owns panel sizes and visibility where those are application values; retain only gesture/focus/animation state in UI mechanisms as appropriate.

Choose a reusable split/panel primitive based on this example. Do not introduce docking, floating tool windows, saved desktop layouts or a second component tree. Any scrolling needed for panel content should share the viewport work used by filetree rather than acquire a separate wheel dispatcher.

The source survey (`../dfx` at `92848de`: `dash.go`, `dashManager.go`, `examples/dfx_example_dash`, `allocation_test.go`, and baab studio's `shell.go` and `editor.go`) found that dfx positions each panel as an overlapping ImGui child window. dfx does not resolve constrained space, so dfx2 must decide that itself. The original example already demonstrates panel-local routing: every panel's `SizeDebugger` registers `Shift+Alt+D`, and the window registers `Alt+L/R/T/B/P`.

### Decision 1: primitive shape and ownership

Approved by Michael on 2026-12-14. Keep dfx's dash manager as the public primitive:

- **Four slots.** There are four fixed edge slots around a center.
- **Setup.** Visibility, size, limits, precedence and per-panel registries are configured once, during setup, in application-owned structs.
- **View.** The view call supplies only the draw functions.

```go
d.dash = &ui.DashManager{
    Left:   &ui.Dash{Visible: true, Size: 300, MinSize: 120, Actions: d.left.actions},
    Bottom: &ui.Dash{Visible: true, Size: 150, MinSize: 80, Actions: d.bottom.actions},
    // Right, Top ...
}

f.Dash("dash", ui.Layout{Flex: 1}, d.dash, ui.DashViews{
    Left: d.left.draw, Bottom: d.bottom.draw, Center: d.center.draw,
})
```

- **Names.** Keep `Dash`, `DashManager`, `DashViews` and `Frame.Dash`.
- **Resizing.** `Fixed bool` opts a panel out of resizing; panels are resizable by default.
- **Precedence.** `HorizontalPrecedence` is the zero value.
- **Draw functions.** They stay in `DashViews`, not in the structs, so they can capture the current frame's application data. This matches `ActionRegion`: registry at setup, body in the view.
- **Optional slots.** A nil slot or missing draw function is absent. A hidden panel's draw function is not called.
- **Edge identity.** Each edge has a stable identity, independent of precedence and visibility.
- **Framework state.** The framework keeps only the drag gesture, the animated displayed size and focus.
- **General split.** A general-purpose split primitive is deferred until another example needs one. Build the dash on an internal resizable-edge node.

### Decision 2: resize edits write `Dash.Size`

Approved by Michael on 2026-12-14, following dfx. A panel's size is a layout preference the application keeps, not a device command awaiting acknowledgment, so the fader's value/change convention does not apply. The application owns the `Dash` struct. The framework may update only `Size`, on the UI thread, during a resize gesture.

- **When the write happens.** A handle drag writes `Size` while queued input is processed, before the view runs, where stage 4 runs shortcut handlers. The whole frame, and any shortcut queued after the drag, sees the new value. The write goes to the `*Dash` recorded at that edge in the last completed frame, as regions retain their registries.
- **Anchor and motion.** The drag anchors at the displayed size, not the stored preference: a panel preferring 300 but shown at 200, dragged inward by 10, becomes 190. A press and release without movement writes nothing, so the stored 300 survives. Use the solved pixel extent before clipping, divided by the press scale and clamped to the effective logical limits. Use the already logical coordinates in `platform.Input`. Add displacement from the press on Left and Top and subtract it on Right and Bottom, with positive axes rightward and downward. Round to whole logical units before clamping. Preserve fractional limits and the exact bounded anchor when returning to it. Compare successive targets in press-scale pixels so pushing against a stop preserves the stored preference. Compare release with the last processed coordinate, initially the press, so release alone can carry the return.
- **Nothing else is written.** `Visible`, `Precedence` and the limits are never written. Neither is `Size` because of lack of room or animation: the displayed size can be smaller, and the stored size returns when room does.
- **Clamping.** Written values are clamped to the panel's limits and the available space; see decision 3.
- **During a drag.** The gesture owns `Size`. If it differs from the value seen at press or last written by the gesture, the next motion reapplies the gesture target even at an unchanged pixel limit. Hiding the panel or removing the dash cancels the drag.
- **Sharing.** A `DashManager` shared by several windows needs the application to invalidate the other windows, as with any shared model.
- **No notification.** `Frame.Dash` returns nothing. There are no callbacks, change notifications or persistence machinery; the application reads `Size` when it saves.

### Decision 3: geometry and constrained space

Approved by Michael on 2026-12-14.

**Layout.**

- **Horizontal precedence**, the zero value, gives Top and Bottom the dash's full width. Left, Center and Right share the band between them.
- **Vertical precedence** is the transpose.
- **Gutters.** A gutter separates each shown panel from the band. Hidden panels take no space and no gutter. Gutter thickness belongs to decision 4.
- **Two axes.** Each axis solves independently as leading panel, gutter, center, gutter, trailing panel. The outer axis treats the band as its center.
- **Switching precedence** re-nests immediately, without touching sizes or edge identities.
- **Center bodies** receive exact sizes on both axes and lay out inside with the existing containers.

**Shrink order.** When space on an axis runs short, the parts give way in this order:

1. The center, down to `MinCenter`.
2. The trailing panel (Right or Bottom), down to its `MinSize`.
3. The leading panel (Left or Top), down to its `MinSize`.
4. The center, down to zero.
5. Panel minimums then hold, and the dash clips at its trailing edge under the existing overflow rule.

Growth reverses that order. Stored sizes are never rewritten, so each panel returns to its preference when room allows.

Worked example, horizontal axis: Left is 300 with minimum 120, Right is 250 with minimum 120, `MinCenter` is 80 and gutters are 6.

| Dash width | Left | Center | Right |
| --- | --- | --- | --- |
| 1000 | 300 | 438 | 250 |
| 642 | 300 | 80 | 250 |
| 600 | 300 | 80 | 208 |
| 512 | 300 | 80 | 120 |
| 450 | 238 | 80 | 120 |
| 332 | 120 | 80 | 120 |
| 252 | 120 | 0 | 120 |
| 200 | 120 | 0 | 68 visible of 120 |

**Drag limits.** A drag is clamped to `[MinSize, MaxSize]`. It may also grow only into the center's room above `MinCenter`, never taking space from the opposite panel. At press, add the center's spare pixels above its pixel minimum to the solved panel pixels, then convert and clamp as for the anchor. That fixes the upper bound for the gesture. The user can therefore always reverse a drag to where it began. At width 600, Left at 300 drags in to 290 and Right recovers from 208 to 218; dragging back to 300 is allowed, and Right returns to 208. If the window shrinks mid-drag, the shrink order above governs what is displayed.

Freed space returns to a compressed panel before the center. The leading panel gives way last, so a dragged panel always displays exactly the value written. Proportional shrinking would break that.

**Defaults and validation.**

- `MinSize` zero defaults to 40 logical units, capped by any smaller nonzero `MaxSize`. A panel whose `Size` is below its effective minimum shows at that minimum.
- `MaxSize` zero means unbounded.
- `MinCenter` zero means 80.
- Negative or non-finite values, or a minimum above a maximum, panic like other layout mistakes.
- `Fixed` removes only the handle. A fixed panel still gives way down to its `MinSize`; one that must never shrink sets `MinSize` equal to `Size`.
- The dash fills bounded room within its layout constraints. On an unbounded axis it measures at the displayed panel preferences plus `MinCenter` and gutters.

**Clipping and focus** reuse the existing framework behavior. A panel clipped to nothing still has its draw function called, so its controls keep their state and focus identity. A fully clipped panel leaves routing under stage 4's rule. This differs deliberately from dfx, which skipped exhausted panels and dropped their focus.

### Decision 4: gutter handles and resize cursors

Approved by Michael on 2026-12-14.

**The handle.** Each shown, resizable panel's gutter is its handle, replacing dfx's corner grip and the 27-unit handle row it reserved.

- **Placement.** The gutter runs the full length of the panel's inner edge. It is 6 logical units thick, both as drawn and as hit area, and its thickness is not configurable yet.
- **Appearance.** A grip mark about 24 units long sits centered in the gutter and turns the accent color while pressed.
- **Press.** A live gutter takes capture before an enclosing region can treat the press as a background click. It preserves control and region focus and edits nothing until motion, per decisions 2 and 3.
- **Inert gutters.** The gutters of `Fixed` panels, and of panels in a visibility transition, are inert spacing.
- **No keyboard.** There is no keyboard resizing and no extra Tab stop.

**Cursors.** Resize cursors are part of stage 5. dfx2 adds an internal mechanism of backend-owned cursor zones, following the `FrameResult.ActionKeys` → `Backend.SetActionKeys` pattern. The UI publishes zones only; hover never reaches the core and requests no frames. The platform layer imports no UI types.

- **Internal API.** The cursor API is internal: a `Cursor` enum with `Default`, `ResizeHorizontal` and `ResizeVertical`, plus `CursorZone{Rect, Cursor}` in physical pixels. `Backend.SetCursorZones` is called only when the list changes, and the fake backend records it. New shapes, such as stage 7's I-beam, are added when needed.
- **Zone geometry.** Zones come from the same clipped geometry as hit testing: the live gutters of the last completed layout.
- **Drag and release.** Resolve the cursor at the press even without prior hover. Hold the resize cursor throughout the drag, including outside the gutter. On release or cancellation refresh the cursor at the pointer without waiting for motion.
- **GTK.** Bind `gdk_cursor_new_from_name` (`ew-resize`, `ns-resize`), `gdk_window_set_cursor` and `gtk_widget_get_window`, caching the cursors once. The backend switches cursors on motion without button 1 and never queues that motion.
  - Hover tracking: `gtk_widget_set_events` needs an unrealized widget, and `gtk_widget_add_events` (used today, before realization) only adds events. Investigate `gdk_window_set_events` to enable and disable hover motion while a window has zones. If that becomes complicated, it is acceptable to enable motion once for each window that participates and filter it internally.
- **Win32.** Load `IDC_SIZEWE` and `IDC_SIZENS` once. Handle `WM_SETCURSOR` for `HTCLIENT` with `GetCursorPos` and the existing `ScreenToClient`, falling through to `DefWindowProc` outside zones. Use the same zone lookup at capture boundaries.
- **Zone updates.** Button-up can precede the final layout. When changed zones arrive outside capture, refresh the shape under the stationary pointer if it is over this window's client area. This needs no extra frame.

### Decision 5: visibility transitions

Approved by Michael on 2026-12-14. Keep dfx's short animation, using the existing elapsed-time mechanism. There is no new scheduler or animation framework.

**Timing.**

- **Progress.** Each edge keeps a framework record under its stable edge path: progress `p`, from 0 (hidden) to 1 (shown).
- **Start and pace.** A transition starts when `Frame.Dash` first observes a change in `Dash.Visible`: it records the starting progress and `f.now`. Progress then moves linearly over 100 ms from that start time.
- **After idle.** The time elapsed since the previous frame must not count. After ten idle seconds, Alt+R still animates over the next 100 ms.
- **Reversal.** A reversal mid-flight starts again from the current progress at the frame that observes it.
- **Frames.** `f.animate` is set only while some edge is in transition; a settled dash requests no frames.
- **Hidden windows.** A window hidden mid-transition completes it on return.
- **Pruning.** Drop an edge's record when its slot or draw function disappears or the dash leaves the view. A visibility toggle keeps the record.
- **Fixed for now.** The 100 ms linear duration is not configurable. There is no `TransitionMs` field until an application needs one.

**Geometry.** Scale the panel's preferred size after clamping it to its own limits, its effective minimum and its gutter by `p` before decision 3's space solve. This keeps the endpoints consistent with the settled layout.

At width 600, with Left at 300, showing Right grows it into the center's slack first. Once the center reaches its minimum, Right gives way, settling at 208 while still preferring 250. Left never moves.

**Content.** The empty panel face and inert gutter animate. The draw function is called only once the panel has settled shown, and stops at once when hiding starts, so decision 1's rule that a hidden panel is not drawn holds literally. A focused panel that starts hiding leaves routing in that frame. Its control state is discarded under the existing removal rule.

**Edges.**

- The first frame that records a dash or an edge starts settled at the current `Visible`.
- Only `Visible` changes animate. Nil slots and missing draw functions are simply absent. Precedence switches and drags are immediate.
- A drag is cancelled when its panel starts hiding.
- Reduced-motion system settings are not consulted. That limitation is recorded and deferred.

**Tests.** Use fake-clock frames to check:

- progress at 0, 50 and 100 ms;
- a transition that starts after a long idle gap and still takes 100 ms;
- no animation request once settled;
- reversal mid-flight;
- the constrained show sequence;
- no transition on first appearance;
- no draw-function call while hiding, or before the panel settles shown.

### Decision 6: focus and routing

Approved by Michael on 2026-12-14. This preserves dfx's routing: the focused panel's actions run first, and with no panel focused, the center's actions (`Inner`) apply.

**Regions.** Each edge panel and the center is an action region, recorded under stable paths below the dash key: `left`, `right`, `top`, `bottom` and `center`. Stage 4's behavior applies unchanged:

- A background press focuses the region.
- A focused child control activates its region.
- Tab enters the region from a focused background.
- An outline marks the active region and dims without native focus.
- A clipped-out or removed region leaves routing.
- A region with a nil registry can still take focus.

The registries are `Dash.Actions` for each edge and `DashManager.CenterActions` for the center. There is no manager-wide registry. For dash-wide actions, the application wraps the dash in an `ActionRegion`, whose registry encloses all five regions.

**Default route.** When no region is active, shortcuts route through the dash's center and its enclosing regions, then the window fallback. "No region active" means nothing is focused, or focus is on a control outside every region. The center is outlined while it holds the default.

This is a deliberate dash-specific extension of stage 4's rule; plain `ActionRegion`s are unchanged. The center is the dash's declared default when nothing is active, not a redirect chosen because a target vanished.

- **Routing is not focus.** The default route is distinct from keyboard focus: the center can receive shortcuts without holding focus. Keep the default lookup separate from `focusedRegion()`, which `enterRegion()` uses, so Tab from an unfocused window follows ordinary traversal. A focused test pins this.
- **A default, not a fallback.** The center is a default, not an additional fallback. With Left focused, an unbound or disabled shortcut goes through Left's enclosing regions and then the window, never the center.
- **Several dashes.** The first recorded dash owns the default, chosen before visiting its children. If its center is clipped out and there is no focused route, shortcuts go to the window. Other dashes are not searched for a replacement.
- **Focus moves on hiding.** When the focused panel hides or is clipped out, the next key routes to the center, as in dfx. If a clipped panel's focused control becomes visible again, routing returns to it.

**Order and focus.**

- Draw functions run in reading order for the current precedence, and that order sets Tab order. Horizontal precedence runs Top, Left, Center, Right, Bottom; vertical runs Left, Top, Center, Bottom, Right.
- Showing a panel does not focus it.
- A gutter press preserves focus.

**Tests.**

- Routing with nothing focused, with focus outside the dash, and with edge focus.
- An unbound or disabled chord with Left focused skips the center.
- A focused panel hiding, and clipping out then returning.
- The center clipped to zero.
- The first-dash default rule.
- Tab order under both precedences.
- Initial Tab traversal from an unfocused window with the center default active.

### Decision 7: example composition and SizeDebugger

Approved by Michael on 2026-12-14.

**SizeDebugger.** `Frame.SizeDebugger(showLabel bool)` ports dfx's exported `SizeDebugger`. It is a stateless, keyless widget, independent of `Dash`, useful beyond this example. It knows its allocated size at layout time, so no layout introspection API is needed.

- **Fill.** It fills the room left in its row or column as if it had `Flex: 1`, and takes the container's full cross size. Its intrinsic extent on an unbounded axis is 120 wide or 80 high.
- **Drawing.** It draws a 4-unit inset outline and both diagonals in a muted accent.
- **Label.** With `showLabel`, it centers `( x: W, y: H )`, clipped, giving its own allocated dimensions in whole logical units. dfx kept the label flag inside the component; dfx2 keeps it in application code.

**Panel bodies.** Panel and center bodies are columns with no padding and a 10-unit gap. An application that wants an inset wraps its content.

**The example.** Each part holds a "Size label  Shift+Alt+D" checkbox and a SizeDebugger, laid out according to the panel's resize axis.

- **Left and Right:** the checkbox sits above the debugger, so the debugger keeps the full width.
- **Top and Bottom:** the checkbox sits beside the debugger, in a row with `Flex: 1`, so the debugger keeps the full height.
- **Center:** the checkbox sits above.

So whenever a panel is unconstrained, the dimension being resized equals the preference shown in the status line. All five size labels start visible. Each label flag is toggled by its part's local `Shift+Alt+D` and by its checkbox, which call the same operation.

- **Toolbar.** A toolbar row above the dash holds the visibility checkboxes (`Alt+L/R/T/B`) and a "Swap precedence  Alt+P" button. Because these are recorded before `Frame.Dash`, their edits take effect in the same frame, with no `Invalidate`.
- **Status line.** The status line below shows the precedence and the four stored preferences. It is recorded after the dash, and drags write before the view runs, so it is always current.
- **Window.** The window is 1200 × 800 with horizontal precedence.
- **Panel sizes.** Left is 300, Right 250, Top 200 and Bottom 150. Minimums are 120 for Left and Right and 80 for Top and Bottom.
- **Bindings.** The window registers `Alt+L/R/T/B/P` and `Ctrl+Q`, and `CenterActions` registers the center's `Shift+Alt+D`.

The [Dash work order](example-ports-dash-work-order.md#plan-review-status) reached `ready_to_build` in Mercurius round 4 on 2026-12-14. It is implemented; see [its evidence](../../evidence/example-ports/stage-5.md).

## Stage 6: file tree

Provide a reusable hierarchical presentation over application-owned data: stable node IDs, expansion, row selection, activation and scrolling. The example reads a chosen directory and filters to directories plus `.go` and `.md` files, following the source. Activating a file reports its path; opening an editor, modifying files and filesystem watching are outside this port.

Design disclosure versus selection, double-click/keyboard activation, arrow navigation and keeping the focused row visible. Define wheel routing between a scroll area and controls inside it so a fader and its parent do not both consume one event. Scrolling and clipping should be general UI capabilities; filesystem traversal and filtering stay in the example.

Use a modest fixture for repeatable checks and a real directory for hands-on use. Set a simple traversal policy, including symlinks and errors, without turning the example into a filesystem service. Consider lazy directory expansion when choosing the application data flow; large-tree virtualization is a separate decision if ordinary use demonstrates a need.

## Stage 7: workspace

The dfx workspace is a named-view selector, not docking. Preserve stable IDs separate from labels, switching by selector and shortcut, and application values surviving a view's absence. Only the active view receives local actions.

The source's editor, viewer and settings intentionally exercise more than switching: single-line and multiline text input, selection/clipboard behavior, a zoom control with custom drawing, and menus. Plan these as reviewed increments within stage 7, beginning with view switching and then adding the missing editing and menu controls. Do not call a static label replacement an editor port.

Text editing needs an explicit native text-input/composition contract, caret/selection and scrolling behavior before implementation. Identify what Linux and Windows can actually support and validate. Do not infer committed text from shortcut key-downs. This is ordinary text editing, not a syntax-highlighting IDE or general document system. Menus should use the same command semantics as shortcuts, with an explicit choice of native or drawn presentation.

## Stage 8: node canvas

Keep graph truth in the application: node IDs, positions, links, selection and stacking. The canvas owns transient gestures and view transforms and reports completed edit intents. The dfx example already demonstrates this separation; it does not require importing its ImGui types or undo system.

Break implementation into usable increments, designing each before it starts:

1. Positioned nodes and links, clipping, hit testing, selection, node dragging and pan/zoom.
2. Embedded controls, wheel/drag arbitration, pin-to-pin connection gestures and application-side link validation.
3. Multi-selection/box selection, fit/center, locked mode and application-owned undo for graph edits. Assess mini-map, view save/restore and reduced-detail rendering against the source before finalizing parity; record any deliberate omissions.

Specify coordinate spaces, gesture ownership and cancellation together. Do not build a generic scene engine first. Begin with the source's small synthetic graph; device routing, graph execution, collaboration and large-graph performance work are outside this pass.

## Review, evidence and completion

Write a stage work order only after its interaction decisions and API sketch are settled. Each order identifies ordinary-use checks, native changes and the Linux/Windows hands-on steps. Reuse the existing tools; introduce automation only where it gives meaningful evidence for new behavior.

Use focused tests and the calibrated project review. Do not make exhaustive repetition, mutation campaigns or a clean verdict at any scope the goal. Material defects in the stage need disposition; unrelated or already accepted limits stay separate. Shared framework changes receive the affected regression checks, not every historical matrix by default.

Keep evidence in `evidence/example-ports/stage-N.md`, distinguishing modeled, automated native and operator reports. Each example gets a README and the existing `make` installation/clean integration. Windows cross-builds do not substitute for native interaction. Michael commits and accepts stages. Canon changes need deliberate review; this draft authorizes none.

Keep the completed first-pass records and plan available while this design develops. Update stale status without rewriting historical evidence. After this second pass, reassess the read-only parallel Sessionmixer frontend using the controls exercised here. Device integration does not start as part of these ports.
