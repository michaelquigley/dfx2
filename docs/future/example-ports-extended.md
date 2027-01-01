# Further representative dfx example ports

**The [stage 8.2 work order](example-ports-nodecanvas-controls-work-order.md) passed Mercurius review.** Michael approved the six [controls and connections decisions](#stage-82-controls-and-connections) on 2026-12-31. The implementation passed its [Linux audition and awaits Windows validation and acceptance](../../evidence/example-ports/stage-8.md#stage-82-controls-and-connections). Michael accepted the [workspace port](../../evidence/example-ports/stage-7.md) on 2026-12-29 and [stage 8.1, navigating and moving nodes](../../evidence/example-ports/stage-8.md) on 2026-12-31. The [8.1 work order](example-ports-nodecanvas-work-order.md) covers the first thirteen [node canvas decisions](#stage-8-node-canvas).

Michael approved the second pass on 2026-12-01. He accepted [stage 4 actions](../../evidence/example-ports/stage-4.md) and [stage 5 dash](../../evidence/example-ports/stage-5.md) on 2026-12-15 and [stage 6 scrolling and the file tree](../../evidence/example-ports/stage-6.md) on 2026-12-16. The [first three stages](example-ports.md) remain complete. The completed sections preserve the original decisions. Use [current UI behavior](../current/ui.md) for the implemented contracts.

The source survey uses `../dfx` at `92848de`. Port the defining interactions into dfx2's immediate-mode Go API, keeping application values and commands in application code. The examples should exercise reusable controls, not simulate missing interactions with a row of unrelated buttons. Neither source compatibility nor dfx's Component/State hierarchy is a goal. The root framework remains cgo-free.

Use dfx as the default design reference throughout this pass, as Michael directed. Preserve familiar approaches where they fit. For a departure, name the improvement or dfx2 constraint that warrants it; immediate-mode drawing does not require every application mechanism to be declared each frame.

## Sequence and dependencies

| Stage | Source and destination | Capabilities to exercise |
| --- | --- | --- |
| 4 | `dfx_example_actions` → `dfx2_example_actions` | Shortcut declarations, focused-view routing, window-wide fallback and ordinary application commands |
| 5 | `dfx_example_dash` → `dfx2_example_dash` | Resizable edge panels, visibility, layout precedence, panel focus and content clipping |
| 6 | `dfx_example_filetree` → `dfx2_example_filetree` | Scrollable content, disclosure rows, selection, keyboard navigation and activation |
| 7 | `dfx_example_workspace` → `dfx2_example_workspace` | Named view switching, preserved application state, selectors, text editing, sliders, custom drawing and menus |
| 8 | `dfx_example_nodecanvas` → `dfx2_example_nodecanvas` | Positioned interactive content, node/link selection, dragging, pan/zoom and graph edits |

Actions supply routing needed by later views. Dash establishes panel interaction; filetree establishes scrolling and hierarchical selection. Workspace combines those mechanisms and introduces editing and menus. Nodecanvas comes last because it adds coordinate transforms and competing gestures around embedded controls. Keep the scope of each stage tied to its example.

## Stage 4: actions

The dfx example toggles an extra button, increments/decrements a counter and quits through shortcuts. Its component actions and application actions expose the distinction we need to preserve. Extend the demonstration with two independently focusable view regions sharing a local shortcut, so routing is visible rather than merely asserted by code.

Before stage 4, dfx2 delivered only the keys its widgets used. Letters, digits and punctuation needed native mapping. The design kept `Frame.Scope` for identity and introduced explicit focusable regions.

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

### Completed order

The [native mapping note](example-ports-actions-native.md) informed the [actions work order](example-ports-actions-work-order.md). The [stage 4 record](../../evidence/example-ports/stage-4.md) covers the native checks and remaining limits. Preserve the [focused control and action routing rules](../current/ui.md#actions) when adding tree navigation.

## Stage 5: dash

The [completed dash order](example-ports-dash-work-order.md) covered four resizable edge panels around a center, visibility transitions, focus and corner precedence. The [stage 5 record](../../evidence/example-ports/stage-5.md) covers both hosts. Keep any future panel scrolling on the shared stage 6 input path.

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

## Stage 6: file tree

Michael approved this division of responsibilities on 2026-12-15. The [completed work order](example-ports-filetree-work-order.md) followed the nine decisions below and [passed plan review](example-ports-filetree-work-order.md#plan-review-status). The [stage record](../../evidence/example-ports/stage-6.md) covers both hosts and acceptance.

- **Scroll area.** Provide reusable scrolling, clipping, scrollbars and wheel routing for ordinary UI content. A single wheel event must have one consumer, including when a fader sits inside the area.
- **Tree control.** Present application-owned data with stable node IDs. Support expansion, row selection, arrow navigation and activation by double-click or keyboard. Keep the focused row visible during keyboard navigation.
- **`dfx2_example_filetree`.** Read a chosen directory, keep directories plus `.go` and `.md` files, and report the path of an activated file. The example owns traversal, filtering and the effect of activation. Leave editing, file changes and filesystem watching out.

### Reference cases

In `../dfx` at `92848de`, `fileTree.go` separates `BuildTree` from `NewFileTree`. The former walks a directory recursively. The latter draws inside an ImGui scrolling child, with a separate disclosure arrow and callbacks for selection and double-click. `examples/dfx_example_filetree/main.go` sets up the filter and callbacks once. The themes gallery builds its tree entirely in memory. In `../baab/studio/hiveBrowser.go`, the application decides what activating a `.baab` file means.

dfx's click handling is not a reference. `FileTree` checks an open directory's click after drawing its children, so ImGui answers for the last child. Clicking the last row of an open directory leaves the directory selected. A wheel notch over a fader in an ImGui child also moves the fader and scrolls the child.

### Decision 1: application API and state ownership

Approved by Michael on 2026-12-15. Keep dfx's shape: build the nodes, configure a tree and its callbacks once, then draw it. As with `DashManager`, the application owns the configured struct.

```go
// Setup.
b.tree = &ui.Tree{
    Roots: []*ui.TreeNode{
        {ID: "cmd", Label: "cmd", Children: []*ui.TreeNode{
            {ID: "cmd/main.go", Label: "main.go"},
        }},
        {ID: "tools", Label: "tools", Children: []*ui.TreeNode{
            {ID: "tools/main.go", Label: "main.go"},
        }},
    },
    Expanded:   map[string]bool{"cmd": true},
    OnActivate: func(n *ui.TreeNode) { b.opened = n.ID },
}

// View.
f.Label("Opened: " + b.opened)
f.Tree("files", ui.Layout{Flex: 1}, b.tree)
f.Label("Selected: " + b.tree.Selected)
```

The filesystem example supplies nodes from its own traversal. Replacing them keeps selection and expansion:

```go
func (e *explorer) reload() error {
    roots, err := readTree(e.dir, keep) // example code; IDs are paths below e.dir
    if err != nil {
        return err
    }
    e.tree.Roots = roots
    return nil
}
```

Proposed surface, completed by the later decisions:

```go
type Tree struct {
    Roots      []*TreeNode
    Selected   string          // node ID; empty means none
    Expanded   map[string]bool // by node ID; nil means none
    OnSelect   func(*TreeNode)
    OnActivate func(*TreeNode)
    Scroll     Scroll // position, shared with the scroll area; see decision 3
}

func (f *Frame) Tree(key string, layout Layout, t *Tree)
```

**Ownership.**

| State | Owner |
| --- | --- |
| Nodes, labels, filtering and the effect of activation | Application |
| Selection, expansion and scroll position | The application's `Tree`, updated by user input before the view runs |
| Keyboard focus, presses and scrollbar drags | Framework, per window |

- **Persistence.** Selection, expansion and scroll position survive hiding and restoring the tree. dfx2 discards a hidden dash panel's control state, so the framework cannot hold them.
- **Identity.** IDs are authoritative. A node pointer is a convenient callback argument, but identity survives rebuilding the nodes. Path-based IDs are fine.
- **Expansion map.** The application never has to initialize an empty map; the framework allocates one when the user first opens a node.
- **Scrolling.** `Frame.Tree` scrolls itself, as dfx's does. It is built on the general scroll area and holds the same state type.

**Callbacks.** They follow stage 4's handler rules: on the UI thread, outside the view and before it runs, so the view always draws their result.

- `OnSelect` fires only when user input changes the selection. `Selected` is updated first. Assignments by the application and ordinary redraws never call it.
- `OnActivate` covers double-click and keyboard activation, so it replaces dfx's `OnDoubleClick`.

**Other departures from dfx.**

- **Expansion is visible.** ImGui hides it, so a dfx tree always starts as one collapsed row. Here the application can open, save and restore nodes.
- **`Roots` is a list.** The application chooses whether the top directory has its own row.
- **No `Filter`.** The application supplies only the nodes it wants shown.

**Alternatives set aside.** Rows declared in the view would repeat the per-frame clutter rejected for actions, and their results would arrive after part of the view was drawn. A provider interface suits huge or lazy trees, which are deferred.

### Decision 2: tree data

Approved by Michael on 2026-12-15. Keep the data model to one plain struct, without provider interfaces or virtualization.

```go
type TreeNode struct {
    ID       string      // unique within the tree, never displayed
    Label    string
    Children []*TreeNode
    Branch   bool        // a branch even with no children
}

// IsBranch reports n.Branch || len(n.Children) > 0.
func (n *TreeNode) IsBranch() bool

// Node returns the node with id anywhere in the tree, or nil.
func (t *Tree) Node(id string) *TreeNode
```

**Identity.**

- IDs are opaque strings, unique across the whole tree. The framework never parses them or composes them from parents, and never substitutes the label. Trees in one window may reuse each other's IDs.
- A node whose label changes but whose ID doesn't is the same node. The filesystem example uses paths as IDs, so there a renamed file is a new node.
- An empty ID, a duplicate ID or a nil node panics, like other key mistakes. Check every row of the expanded hierarchy, including rows scrolled out of view. Collapsed descendants go unchecked until they are expanded, which keeps the cost in proportion to what is shown.

**Branches.** A branch gets a disclosure arrow. An empty one opens to nothing, as in dfx. Applications and the framework both use `IsBranch`, so the two definitions cannot drift. The filesystem example sets `Branch` on every directory.

**Changing data.** The application may replace `Roots` or edit nodes at any time on the UI thread, then call `Invalidate`. A background read hands its result over with `Post`. The framework writes `Selected` and `Expanded` only on user input.

| Change | Result |
| --- | --- |
| Siblings added or reordered | Selection and expansion follow their IDs |
| Selected node disappears | No row is highlighted. `Selected` keeps its value and `OnSelect` does not fire. The highlight returns with the node |
| Open branch disappears, then returns | It is still open |
| Input queued for a node that has since been removed | Discarded |

- **Stale input.** Resolve an event's ID against the current data, and drop the event if the node is gone. Callbacks therefore never receive a node from a replaced tree. Add no change tracking.
- **`Node`** searches the entire supplied hierarchy with a plain traversal, collapsed descendants included. An application that would rather drop a missing selection clears it when `Node(Selected)` is nil.
- **Another directory.** When the example changes its root directory it resets selection, expansion and scroll position, because relative paths can match by coincidence.

**Left out.** `Parent`, because the ID already carries what dfx's `Path` needed and a tree can then be written as one literal. An application `Data` field, because the ID is enough for the reference cases. An expansion callback, which matters only if decision 8 reads directories on demand.

### Decision 3: the scroll area

Approved by Michael on 2026-12-15. One container scrolls ordinary content, with an application-owned position.

```go
// Scroll is a scroll position, in logical units from the content's top left.
type Scroll struct{ X, Y float64 }

func (f *Frame) Scroll(key string, layout Layout, s *Scroll, body func(*Frame))   // vertical
func (f *Frame) ScrollXY(key string, layout Layout, s *Scroll, body func(*Frame)) // both ways
```

The body is a column, and `key` scopes its controls, as in `ActionRegion`. A scroll area is not an action region. `Tree` holds the same `Scroll` type and always scrolls both ways.

**Composition.** Dash panels keep clipping. An application puts a fixed header in the panel and a scroll area below it, as baab does with an ImGui child:

```go
func (d *devices) drawPanel(f *ui.Frame) {
    f.Row(ui.Layout{Padding: 8, Gap: 8}, d.drawButtons)
    f.Scroll("list", ui.Layout{Padding: 8, Gap: 8}, &d.scroll, func(f *ui.Frame) {
        for _, dev := range d.items {
            f.Scope(dev.ID, func(f *ui.Frame) { drawDevice(f, dev) })
        }
    })
}
```

This departs from dfx, whose edge panels scroll their own content with a 5-unit bar; only its center does not scroll. A dfx2 panel that scrolled itself would offer its body unlimited height, so an area below a header could no longer fill the rest of the panel. The original proposal wrongly said dfx turns panel scrolling off. Michael confirmed clipping with this reason on 2026-12-15.

Two areas in a row scroll independently. A strip of faders, like Sessionmixer's cue mix, is a `ScrollXY` with a fixed `Height` around a `Row`.

**Size and measurement.**

- **Implicit fill.** With no size given along its container's main axis (`Width` or `Height`, its maximum, or `Flex`), the area takes the room left, as if `Flex: 1` were set. dfx's zero-size child and `SizeDebugger` do the same. Explicit dimensions and limits keep their meaning, and `Layout` is unchanged for everything else.
- **Bounds.** The area fills a bounded axis. On an unbounded one it takes its content's size, up to its maximum. So `MaxHeight` in a column lets it grow and then scroll, and an unsized area inside another takes its full height and leaves the scrolling to the outer one.
- **Wrapping.** `Scroll` bounds the body's width, so text wraps. `ScrollXY` bounds neither axis, so text keeps its natural width.
- **Padding** scrolls with the content.
- **Scrollbar lane.** `Scroll` always reserves a narrow lane on the right, even when everything fits. The content's width then never depends on its height, so a frame still measures once and text does not rewrap as a bar comes and goes. `ScrollXY` does not wrap, so its bars take space only when needed.

**Position.** Distinguish the requested position, which `Scroll` stores, from the displayed one, as dash panels do with sizes.

- The wheel and scrollbars write the stored position before the view runs, starting from the displayed position. Each axis stands alone: scrolling one leaves the stored value of the other as it was.
- Bringing something into view, for Tab, a key or `Tree.Reveal`, writes it in the same frame, after the layout is solved and before content is placed and painted, because it needs that frame's sizes. A view that displays the raw position sees that change on its next evaluation. Michael approved this refinement on 2026-12-15.
- The application may set it at any time on the UI thread. Out-of-range values are clamped for display and never rewritten, so clearing a filter that shortened a list returns to the same place. A very large `Y` shows the end, and keeps showing it as content grows, until the user scrolls.
- NaN panics, as does a nil `*Scroll`.

**Controls scrolled out of view.** Ordinary clipping outside a scroll area keeps its existing behavior. A control hidden only by scrolling differs:

| Situation | Behavior |
| --- | --- |
| Tab or Shift+Tab | Reaches the control and reveals it with the least movement, through every enclosing area |
| Focused control is scrolled away | Keeps focus. Its action region stays active while any of the region is visible |
| Its region is scrolled completely out of view | Stage 4's exclusion applies: the region receives no shortcuts |
| A key the control would use | Reveals it without an edit. The next press acts |
| A press on a partly visible control | Behaves normally and does not scroll, which would move the control from under the pointer |

The revealing key's whole gesture is consumed: it runs no shortcut, its release activates nothing, and its held repeats do nothing. A browser would apply the key at once, but a fader that drives hardware should not move while it is out of sight.

**Limits.** The body is evaluated and measured in full every frame. Only the tree can skip text that is out of view, because its rows share one height. There is no animated scrolling and no further public configuration. An area without controls cannot be scrolled from the keyboard; decision 7 revisits that.

**Alternatives set aside.** Scrolling built into dash panels, for the reason above. A `Horizontal` field on `Scroll` would mean nothing to a tree, and whether text wraps belongs with the view's layout. A vertical lane that appears on demand needs a second measurement or lets the layout jump.

### Decision 4: scrollbars

Approved by Michael on 2026-12-15, after comparing screenshots of dfx's Classic and Faceplate bars with a mock in dfx2's palette. Follow Faceplate.

**Appearance.**

- **Size.** The lane is 12 units wide and the thumb 8, centered, with corners of radius 2. There is one size everywhere, without dfx's 5-unit dash version.
- **Color.** There is no trough. The thumb is a neutral gray (a 25% mix of the foreground into the background) and takes the pressed-button blue while dragged. It has no hover highlight, because hover never reaches the core.
- **Length.** The thumb's share of the track is the viewport's share of the content, with a minimum of 24 units, capped by the track's length. dfx's minimum of 12 is a small target in a long tree.
- **When content fits,** no thumb is drawn. `Scroll` keeps its blank lane, and `ScrollXY` gives the space back to the content. Where both bars show, the corner stays empty.

**Interaction.**

- **Hit area.** The thumb takes presses across the full 12-unit lane along its length, so a near miss beside it does not page the content.
- **Dragging** keeps the grab offset and holds capture outside the bar, like faders and dash gutters. The drag anchors at the displayed position, and returning to the press point restores it exactly. A press and release without movement writes nothing, so a stored position past the end survives.
- **Track.** A press beyond the thumb moves one page toward the pointer, once per press. A page is 90% of the viewport. dfx's full page splits a row cut off at one edge across both pages, so it is never seen whole.
- **Focus.** Pressing a bar leaves control and region focus alone. A bar is not a Tab stop. A blank lane is ordinary background, so pressing it focuses the enclosing region.
- **Cancellation** follows the gutters: native focus loss, capture loss, Tab, queue overflow, or the area leaving the view or no longer needing the bar. Positions already written stay.
- **Dispatch.** Position writes are immediate, before the view, and do not join the one-edit-per-evaluation deferral. The wheel is ignored during a drag.

**Left out.** Repeating while the track is held, Shift+press to jump, and overlay bars that fade. They can be added without changing the API.

### Decision 5: wheel routing

Approved by Michael on 2026-12-15. dfx is not a reference here. Scrolling a list with the pointer at rest changed five of eight faders as they passed beneath it, because dfx's fader reads the wheel without claiming it.

**One consumer.** A wheel event goes to the innermost thing under the pointer that uses its axis, and stops there. Reaching a limit does not pass it on: a fader at its limit consumes the event, and so does a scroll area at its end. An area whose content fits has no claim on that axis. Consider a page that scrolls vertically, holding a sideways-scrolling bank of faders and a short list with its own height:

| Pointer over | Plain wheel | Sideways, or Shift+wheel |
| --- | --- | --- |
| A fader | Edits the fader | Scrolls the bank |
| A fader at its limit | Nothing | Scrolls the bank |
| A gap between strips | Scrolls the page | Scrolls the bank |
| The list | Scrolls the list | Nothing |
| The list at its end | Nothing | Nothing |
| The list when its content fits | Scrolls the page | Nothing |

**The hold.** An area that starts scrolling keeps the wheel, so faders and nested areas that slide under a resting pointer do not take over.

- It keeps its area and starting point until it ends. An enclosing area that scrolls meanwhile does not take it over.
- It lasts until a wheel event arrives more than 6 units from where the hold began. A pointer press, window focus loss or removal of the area also clears it. There is no timeout: pausing to read and scrolling on must not change a fader.
- While it lasts, every wheel event is routed from the held area outward for the axis it asks for. Reversing direction, or pressing or releasing Shift, therefore never reaches a fader beneath the pointer. Neither does Control or Alt, which areas ignore.
- Wheel events carry their own position, so the hold needs no hover tracking. ImGui's similar lock lasts at most 0.7 seconds, and dfx's faders ignore it.

**Axes and modifiers.**

- **Shift** makes the wheel sideways everywhere. It supersedes stage 2, where Shift+wheel edited a fader. The existing test and `docs/current/ui.md` change with it.
- **Control and Alt** stay the fader's coarse and fine modifiers. They never scroll an area.
- **Native sideways scrolling.** Both backends report it in a new `platform.Input` field: GTK from the scroll event's horizontal delta and discrete left/right steps, Win32 from `WM_MOUSEHWHEEL`.
- **Diagonal events** use only their larger axis.

**Amounts.** One notch scrolls 70 logical units on either axis, capped at two thirds of the viewport. That is five lines of text, dfx's vertical step. Smooth devices move in proportion. A notch that cannot move the area writes nothing, and the wheel never moves focus.

**Validation.** Include a regression that scrolls past several faders, pauses, then continues without moving the pointer; no fader changes. Prove sideways direction and routing in the native auditions on both hosts.

**Limit.** The system's lines-per-notch setting is not consulted.

**Alternatives set aside.** Passing the wheel outward at a limit would carry a fast scroll through a list on into the page. Turning a plain wheel sideways over an area that scrolls only that way would stop a page whenever the pointer crossed a fader bank.

### Decision 6: disclosure, selection and double-click

Approved by Michael on 2026-12-15, after comparing rendered rows with dfx's. Keep dfx's press behavior and fix its faults.

Everything happens on press. A row takes presses across its full width, with no gaps between rows. Its arrow has its own 20-unit box.

| Press on | Single | Double |
| --- | --- | --- |
| Arrow | Opens or closes the branch; neither selects nor calls back | Toggles twice |
| Leaf row | Selects | Calls `OnActivate` |
| Branch row | Selects; does not toggle | Toggles, then calls `OnActivate` |
| Blank space | Focuses the tree; keeps the selection | Nothing |

```go
OnActivate: func(n *ui.TreeNode) {
    if !n.IsBranch() {
        openFile(n.ID)
    }
},
```

- **Selection.** Double-clicking an unselected file calls `OnSelect` once, then `OnActivate`; dfx calls its `OnSelect` for both presses. A selected branch is highlighted like a leaf, which dfx omits.
- **Activation target.** Both presses must hit the same tree, the same node ID and the row body. An arrow press never contributes to an activation, even when the second press lands beside the arrow within the system's double-click distance.
- **Collapsing over the selection.** `Selected` stays and `OnSelect` is not called. Expanding the branch again shows the highlight.
- **Expansion writes.** Opening sets `Expanded[id]`; closing deletes the entry, so a saved map lists only open branches.
- **Modifiers and buttons.** A left press means the same with Shift or Control held. There is no multiple selection. Other buttons do nothing.

**Native double-click.** Both backends use the system's detection, so its time and distance settings apply. A new `DoubleClick` input kind follows the second ordinary press, which every control still receives.

- **GTK** sends the event after the second press. Before stage 6, dfx2 dropped it.
- **Win32** needs `CS_DBLCLKS` on the window class. The message then replaces the second press, so the backend supplies that press itself, with the same delivery and capture as before, for all three buttons. The [Windows run](../../evidence/example-ports/stage-6.md#windows-results) checked two rapid button clicks and a drag starting on the second press.

**Rows.** Each is 22 units high and indented 16 units per level, with a label on one line. Long labels scroll sideways. The arrow is a thin chevron drawn with the existing line primitive. The highlight spans the full width: blue while the tree has focus, gray otherwise. There is no hover highlight.

**Text cost.** Each expanded label's width is measured once and remembered; only rows in view are shaped and drawn. A remembered width is for one label at one display scale, so it is measured again when a label changes under the same ID or the scale changes. Shaping all of 1,500 rows took about 26 ms a frame.

**Alternatives set aside.** Toggling a branch without activating it would stop an application from acting on folders. Moving the selection to a collapsing branch, as Windows Explorer does, would call `OnSelect` and change what the application shows. Timing presses inside `ui` needs event times and system settings carried through the platform layer.

### Decision 7: keyboard, focus indication and programmatic selection

Approved by Michael on 2026-12-15, after comparing rendered focus options. dfx's tree has no keyboard support. The reference is baab's library list, which binds Up, Down and Return itself, moves the selection directly and scrolls it into view. The tree builds that in and needs no action registry.

**Keys.** The selected row is the current row; there is no separate cursor.

| Key | Effect |
| --- | --- |
| Up, Down | Select the previous or next shown row |
| Page Up, Page Down | Move by the rows in view, less one |
| Home, End | Select the first or last shown row |
| Right | Open a closed branch; on an open one, select its first child |
| Left | Close an open branch; otherwise select the parent |
| Enter | Same as a double-click: toggle a branch first, then call `OnActivate` |

- **Callbacks.** `OnSelect` runs for each change of selection. At either end nothing happens.
- **Held keys** repeat, except Enter: one activation per fresh press.
- **Scrolling.** The new row is shown with the least movement. The tree moves sideways only when the start of the row's label is out of view, so stepping past long names does not shift it. Keys are ignored during a scrollbar drag.
- **Ownership.** A focused tree always takes these plain keys, even when they do nothing, so they never run a shortcut there. Space, Escape, letters and any key with Control, Shift or Alt go to shortcuts. Faders keep taking arrows with any modifier.

**When the selected row is not shown.** Keys never open, close or activate a row the user cannot see.

| Selected row | Next key |
| --- | --- |
| Scrolled out of view | Up, Down, paging, Home and End work normally. Left, Right and Enter only bring the row back into view |
| Inside a closed branch | Selects the nearest shown ancestor, without opening or activating it. Home and End work normally |
| None, or missing from the data | Selects the first row, or the last for End. Enter does nothing |

**Scrolled sideways.** The highlight spans the tree, so it can show while the row's label and arrow are both scrolled off to the side. For Left, Right and Enter such a row is out of view, and they only bring it back. Any visible part of the label or arrow is enough for them to act. The highlight and focus ring do not change. Michael approved this on 2026-12-15, because the strip shows that something is selected but not what.

A key that only reveals consumes its held repeats until a fresh press, as in decision 3. That decision also applies when the whole tree is scrolled out of an enclosing area.

**Focus.**

- The tree is one Tab stop. Tabbing in brings the selected row into view if it is shown. It never selects a row or opens a branch. Pressing a row, an arrow or blank space also focuses the tree.
- A blue row means keys go to this tree. The row is gray when focus is elsewhere or the window is inactive.
- The usual focus ring appears only when no selected row is in view. An always-on ring adds a second outline inside a dash panel's own.

**Selecting from code.**

```go
// Select a file, open the branches above it and scroll to it.
func (e *explorer) show(id string) {
    e.tree.Selected = id
    e.tree.Reveal(id)
}

func (t *Tree) Reveal(id string)
```

- **`Selected`** only moves the highlight. It does not scroll, open branches or call `OnSelect`, so restoring a saved selection leaves the view alone.
- **`Reveal`** is a one-shot request. It opens the branches above the node at once, not the node itself, and scrolls the next time the tree is drawn, so it works while the tree is hidden. A row already in full view does not move; otherwise it lands in the middle, as in baab. An unknown ID does nothing. It never changes the selection, takes focus or calls back.

**Platform change.** Enter, ordinary or keypad, becomes a key that controls receive, with or without a registry. Both backends already mark held repeats on every key press; the `platform.Input` contract should say so. Buttons still ignore Enter.

**Left out.** Typing to find a row needs the text input of stage 7. No dfx2 control can be focused from code yet. Keyboard scrolling of an area without controls waits for a concrete example, such as a text or log viewer. On Windows, the known [input-order defect](roadmap/preserve-win32-click-and-key-order-in-the-pre-dispatch-pass.md) remains: if a click and Enter are queued together, Enter can act on the previous selection.

**Alternatives set aside.** Scrolling to `Selected` automatically would fight the user. baab's Performance lens asks for it every frame, so its list appears impossible to scroll away from the selected row. One `Select` method doing both jobs could not restore a selection quietly.

### Decision 8: the example's directory reading

Approved by Michael on 2026-12-15. All of this belongs to `dfx2_example_filetree`; the framework learns nothing about files. dfx's `BuildTree` follows links and fails entirely on one broken link, unreadable folder or link loop, confirmed with a probe of each.

```go
// readTree lists the folders and the .go and .md files in dir/rel. IDs are
// paths below dir.
func readTree(dir, rel string) ([]*ui.TreeNode, error) {
    entries, err := os.ReadDir(filepath.Join(dir, rel))
    var folders, files []*ui.TreeNode
    for _, entry := range entries {
        name := entry.Name()
        node := &ui.TreeNode{ID: filepath.Join(rel, name), Label: name}
        switch ext := filepath.Ext(name); {
        case strings.HasPrefix(name, "."):
            // hidden: .git above all
        case entry.IsDir():
            children, err := readTree(dir, node.ID)
            if err != nil {
                log.Print(err)
                node.Label += " (couldn't read)"
            }
            node.Branch, node.Children = true, children
            folders = append(folders, node)
        case ext == ".go" || ext == ".md":
            files = append(files, node)
        }
    }
    return append(folders, files...), err
}
```

| Case | Result |
| --- | --- |
| Order | Folders first, then files, each in `os.ReadDir`'s order |
| Names starting with a dot | Skipped. The README documents the whole filter |
| Folder with nothing to show, empty or filtered | Kept as a branch |
| Unreadable folder | Kept, with "(couldn't read)" in its label; the reason goes to the log |
| Link to a folder, or a Windows junction | Not followed, so there are no loops; Go does not report either as a directory |
| Link to a `.go` or `.md` file | An ordinary leaf, even if broken, because the example only reports its path |

**Starting.** `dfx2_example_filetree [directory]` defaults to the current directory. It reads everything before opening the window. If that directory cannot be read, the program prints the error and exits. The directory's contents are the top rows, its path is in a label, and a label says so when there is nothing to show. dfx2's 991 folders took 19 ms, and the 31,000 folders under `~/Repos/q` took 0.6 s.

**Reload.** A button reads the directory again and replaces `Roots`. Selection, open folders and scroll position survive, which demonstrates the API's separation of nodes and state. The scan runs in a `Window.Go` task and its result returns through `Window.Post`, because a long scan is noticeable during interaction. One reload runs at a time, and the current tree stays visible and usable. A failed read keeps the current rows and shows the error in a label. There is no progress report.

**Left out.** Changing directory while running needs a text field or folder picker. The example therefore never needs decision 2's reset for a changed root; the advice stands for applications. There is no reading on expansion and no watching.

### Decision 9: example composition and validation

Approved by Michael on 2026-12-15 with two adjustments: keep the existing view-ordering convention, and review once.

**The window.** `dfx2_example_filetree` is one 800 × 600 window, dfx's size, with two scrolling panes:

```
[Reload]  /home/michael/Repos/q/products/dfx2
┌───────────────────────────────┐ ┌──────────────┐
│ ⌄ ui                          │ │ Opened       │
│     action.go                 │ │ [ui/dash.go] │
│     dash.go                   │ │ [README.md]  │
│ › webview                     │ │              │
└───────────────────────────────┘ └──────────────┘
Selected: ui/dash.go
```

- **The tree** scrolls itself.
- **Opened** is an ordinary `Scroll` area of buttons, newest first, with each file once. Pressing one sets `Selected` and calls `Reveal`. The pane gives `Reveal` a practical purpose and shows an independently scrolling collection of controls.
- **Left out:** a dash, shortcuts and file contents. With no action registry, the example also shows that Enter works without one.

**View ordering.** `Frame.Tree` follows the immediate-mode convention and reads the tree when it is called. An Opened button is recorded after the tree, so it calls `Invalidate` for a follow-up frame, as the composition example does. Michael declined a special late-reading contract for the tree.

**Faders in a scroll area.** The file tree has no faders, so the existing fader gallery demonstrates decision 5. Its dfx source is a "Horizontal Scrollable Mixer", and stage 2 dropped that scrolling. Wrapping the gallery's row in `ScrollXY` restores it.

**Validation.** Automated tests cover the decided rules. Native runs on both hosts use a small generated folder and the gallery. Each host gets a hands-on checklist against the dfx2 repository. Rerun the wheel, controls and dash scripts. Record frame times for large trees as observations only: they gate nothing, and virtualization stays deferred.

**Order of work.** One work order, two implementation phases and one Terminus review. Build and validate scrolling and the fader gallery first, so scrolling problems surface early. Then build the tree and its example, and review the integrated candidate.

The implemented [scroll area](../current/ui.md#scroll-areas) and [tree](../current/ui.md#tree) contracts include the input ordering and wheel hold decisions from review.

## Stage 7: workspace

Michael accepted all five increments with the limits and dispositions in the [stage record](../../evidence/example-ports/stage-7.md). The decisions below describe each increment at the time it was planned. The [example README](../../examples/dfx2_example_workspace/README.md) covers the complete workspace.

The dfx workspace shows one named view at a time. Preserve stable IDs separate from labels, switching by selector and shortcut, and application values surviving a view's absence. Only the active view receives local actions.

### First increment: named view switching

Michael accepted [stage 7.1](../../evidence/example-ports/stage-7.md) on 2026-12-17. The twelve decisions below preserve the design behind the [completed work order](example-ports-workspace-work-order.md). See [Combo](../current/ui.md#combo) and [Workspace](../current/ui.md#workspace) for current behavior.

In `../dfx` at `92848de`, `workspace.go` keeps an ordered list of views. The first one added becomes current. An optional combo selects by display name, and the current component draws in the remaining space. The example registers Editor, Viewer and Settings once. Its selector, shortcuts and Workspace menu all use the same switching logic. A change calls `OnSwitch(oldID, newID)` once.

In `../baab/studio` at `b48e769`, `shell.go` puts the workspace in the center of a dash. Leaving the performance or composition lens deactivates its inputs. Entering the kit lens runs its setup. `shellExtension.go` saves and restores the active lens by ID. A switch from code needs the same effects as a switch from the selector.

### Decision 1: workspace ownership

Approved by Michael on 2026-12-16. Keep dfx's workspace manager.

- The application owns a `ui.Workspace` with views in registration order. Each has a stable ID and a separate display label.
- `Current()` returns the active ID. The selector, shortcuts and application code use the same `Switch(id)` operation. When the active ID changes, `OnSwitch(oldID, newID)` runs once. This gives the application one place to handle leaving and entering views, including when restoring a saved ID.
- Each view's values live in the application and survive switching away. Only the current view draws and contributes local actions.
- Register switching shortcuts once on the [window](../current/ui.md#actions). In the example, `Ctrl+1`, `Ctrl+2` and `Ctrl+3` select Editor, Viewer and Settings.

**Why window actions.** In `dfx_example_workspace`, `ws.Actions()` delegates to the current component. At registration that is Editor. After a switch, `ChildActions()` exposes only the new component, so those bindings no longer participate. Baab registers lens switching at the application level. Check Editor → Viewer → Settings → Editor entirely by shortcut, then verify that a shared local chord reaches only the displayed view.

### Decision 2: register draw functions at setup

Approved by Michael on 2026-12-16. Follow dfx's setup pattern. Each registration pairs an ID and display label with a Go draw function.

```go
// Setup, once.
d.workspace = ui.NewWorkspace()
d.workspace.Add("editor", "Editor", d.drawEditor)
d.workspace.Add("viewer", "Viewer", d.drawViewer)
d.workspace.Add("settings", "Settings", d.drawSettings)
d.workspace.OnSwitch = d.onSwitch
```

```go
func (d *demo) view(f *ui.Frame) {
    f.Workspace("main", ui.Layout{Flex: 1}, d.workspace)
}
```

`Frame.Workspace` calls only the active view's `func(*ui.Frame)`, passing the current frame. It automatically scopes the view's controls under the workspace key and the view ID. Two views can both use a control key such as `"reset"` without sharing its identity. Changing the display label leaves that identity intact.

A [dash](#stage-5-dash) has fixed slots and takes draw functions each frame. A workspace can have any number of named views. Pairing each function with its registration keeps the order and the drawing code together. The registered methods read current data through their receivers and never retain a frame.

### Decision 3: a reusable combo selector

Approved by Michael on 2026-12-16. Follow dfx's `Workspace` and use the same public dropdown control for the workspace selector and ordinary choices. Baab also uses `Combo` for device selection and quantization.

```go
if index, changed := f.Combo("mode", "Mode", m.mode, modes); changed {
    m.mode = index
}
```

`Frame.Combo(key, label string, current int, items []string) (int, bool)` reports the selected index and whether the user changed it. The workspace translates that index to its stable view ID and calls `Switch(id)`. The frame key supplies identity, so an empty label hides the caption.

`ui.NewWorkspace()` sets `ShowSelector` to `true`, `SelectorLabel` to `"Workspace"` and `SelectorWidth` to 200 logical units. Hiding the selector gives the active view the entire workspace. The framework draws the dropdown over existing content. Keep the popup machinery private and limited to the combo's needs.

### Decision 4: dropdown interaction

Approved by Michael on 2026-12-16. Clicking a combo opens its dropdown. A fresh Enter or Space press opens a focused combo. Each press can open the list or commit a choice once. Repeats from the same hold can neither commit after opening nor reopen after committing. Only one dropdown can be open per window.

Opening the dropdown or committing any choice ends input processing for that frame, even if the user chose the item already displayed. Consume the event and leave later events queued until the completed layout shows the open list or the result of the choice.

The current selection starts highlighted. Moving the highlight leaves the application value alone until the user commits a choice.

| While open | Effect |
| --- | --- |
| Up or Down | Move the highlight |
| Home or End | Highlight the first or last item |
| Enter, Space or a click on an item | Commit the choice and close |
| Escape or window focus loss | Cancel and close |
| Tab or Shift+Tab | Cancel, close and continue focus traversal |
| Click outside | Cancel, close and consume the click |

The open dropdown takes keyboard and wheel input. Underlying controls and application shortcuts stay inactive. Long lists use the existing scrolling machinery. A closed combo leaves the wheel to the surrounding scroll area so scrolling through settings cannot accidentally change a device selection.

Deliver Escape as a control key on GTK and Win32, as for Enter in the tree. Cancellation must work without an action registry. Defer typing to search until text input is available.

### Decision 5: dropdown placement and appearance

Approved by Michael on 2026-12-16. The closed field has standard control height and a default width of 200 logical units. Show the selection with a down arrow at the right edge of the field and the optional caption to its right. Use the existing control colors and focus ring.

Open the list immediately below the field. If the list will not fit below and there is more room above, open it above. Give it at least the field's width and let it grow to fit longer items within the window. Follow dfx's ImGui default of up to eight visible items. Use the tree's 22-unit rows and the existing vertical scrollbar for overflow. Bring the highlighted item into view on opening.

Draw the dropdown last, over the window's contents. It can extend beyond a dash panel or scroll area and stays inside the native window. Keep the overlay private.

**Hands-on adjustment, 2026-12-17.** Michael found it hard to tell which row a click would choose. Keep the current value marked and the keyboard target visible. Give the row under the pointer its own subtle highlight. Hover changes neither the value nor the keyboard target. Only an open dropdown needs this feedback. Pointer movement requests a frame only when the hovered row changes, including when the pointer leaves the rows. General hover support stays deferred.

The dropdown stays open while any part of its field remains visible. If layout clips the field completely, cancel the dropdown without changing the selection. Bringing the field back into view leaves the dropdown closed.

While a dropdown is open, suppress all dash resize cursor zones in that window. Even a click on an uncovered gutter only dismisses the dropdown. When it closes, publish the live gutters from the current layout again.

### Decision 6: combo selection and changing items

Approved by Michael on 2026-12-16. A valid index displays its item. Use `-1` for no selection. Any index outside the list leaves the field blank. Opening with no selection highlights the first item. An empty list leaves the field blank and inactive.

Queue the chosen index on every commit. The application may have changed its selection since the last layout. After checking the item list, `Frame.Combo` reports a change only if the chosen index differs from `current` on the call that delivers the choice. Otherwise return the supplied index and `false`, even when the index is out of range. Dfx substitutes the first item for an invalid index, which could make a different device appear selected after a disconnect.

Items are identified by index. Duplicate labels are allowed. If the list's contents or order change while open, cancel and close the dropdown. This check extends through delivery of the selection. If the list changed after the user chose an item but before `Frame.Combo` reports it, discard the pending choice and return `(current, false)`. Applications map stable IDs to indices, as the workspace does internally. Leave out item IDs in the combo API, individually disabled items and custom rendering.

### Decision 7: workspace registration and switching

Approved by Michael on 2026-12-16. Keep the operations used to set up, switch and rename views.

```go
func NewWorkspace() *Workspace

func (w *Workspace) Add(id, name string, draw func(*Frame))
func (w *Workspace) Switch(id string) bool
func (w *Workspace) Current() string
func (w *Workspace) GetName(id string) string
func (w *Workspace) SetName(id, name string) bool
```

An empty workspace draws nothing and `Current()` returns `""`. The first view added becomes current without calling `OnSwitch`. Adding an existing ID replaces its name and draw function in place. An empty ID or nil draw function in `Add` panics.

`Switch` returns `false` for an unknown ID and leaves the current view alone. It returns `true` for a registered ID. When that changes the active ID, `Current()` already reports the new ID inside the single call to `OnSwitch(oldID, newID)`. Switching to the current ID or renaming it leaves the view active without a callback.

Defer removal, switching by index, enumeration and access to the current component. Baab's shell registers its lenses at setup and switches and restores them by ID.

### Decision 8: workspace-local actions

Approved by Michael on 2026-12-16. Register each view's actions at setup by stable view ID.

```go
func (w *Workspace) Actions(id string) *ActionRegistry
```

```go
ws.Actions("editor").MustRegister("reset", "Ctrl+R", d.resetEditor)
ws.Actions("viewer").MustRegister("reset", "Ctrl+R", d.resetViewer)
ws.Actions("settings").MustRegister("reset", "Ctrl+R", d.resetSettings)
```

Each view has its own registry, created on first use. Only the active view's registry participates in routing. Explicit IDs keep registration independent of which view happens to be current at setup. The window registry owns switching and other application-wide commands. Draw functions need no action declarations or extra `ActionRegion` wrapper for these bindings.

### Decision 9: focus and shortcut routing

Approved by Michael on 2026-12-16. The workspace is one action region around the selector and active view. It uses the active view's registry. A nested region gets first refusal, followed by the active view, enclosing regions and the window. An open dropdown retains the input rules from decision 4.

A standalone workspace is the default local route when no region has focus. A workspace in a dash center participates in the center's default route, as in baab's lens selector. A focused region elsewhere takes priority. An unhandled chord there never falls through to the workspace.

As with the dash center, the default route is independent of keyboard focus. A switch drops focus from disappearing controls, leaves outside focus alone and gives no control in the new view automatic focus. The selector keeps focus after a selection. Keep no per-view focus history.

In the standalone example, switching to Viewer with `Ctrl+2` and then pressing `Ctrl+R` resets Viewer without an intervening click. Selecting Settings from the dropdown and pressing `Ctrl+R` resets Settings while the closed selector has focus.

### Decision 10: switching and callback timing

Approved by Michael on 2026-12-16. `Switch` changes the active ID immediately and calls `OnSwitch` synchronously on the UI thread when the ID changes. The callback runs at the call site, including during view evaluation.

The shortcut handler runs before the view. As in dfx, `Frame.Workspace` processes the selector before calling the active view's draw function. Both paths show the new view in the same frame, as does a call to `Switch` before `Frame.Workspace`. Input queued behind a selector change, including Tab and shortcuts, waits until the new view has been drawn.

A switch inside the active view or after recording the workspace follows the usual [view ordering rule](../current/ui.md). The application calls `Invalidate` for a follow-up frame. Background work uses `Window.Post` to switch on the UI thread and invalidate the window. The workspace stores no window reference and requests no redraws itself.

Check the recorded view ID against `Current()` both before offering a key to a focused control in the workspace body and when routing a shortcut through the workspace. If the IDs differ, the key bypasses the departing view's controls and local actions, including nested regions. Enclosing regions and window actions remain eligible. The new view's local actions become eligible once it has been drawn. Process the shortcut once, without holding it for the redraw.

Apply the same ID check before a dropdown in the workspace body takes input. Cancel a departing view's dropdown without consuming the incoming event. The workspace selector belongs to the workspace itself and keeps its usual dropdown behavior across a change of view.

### Decision 11: first workspace example

Approved by Michael on 2026-12-16. Build `dfx2_example_workspace` in dfx's 800 × 600 window with the workspace selector above three views. Each view keeps its own application values across switches.

| View | First increment | Later increments |
| --- | --- | --- |
| Editor | Read-only Go sample with a checkbox for line numbers | Multiline text editing |
| Viewer | Zoom combo and four `SizeDebugger` boxes that resize with zoom | Continuous zoom and custom-drawn colored rectangles |
| Settings | Dark mode checkbox, volume fader and reset button | Username text input and horizontal slider |

Viewer offers 50% through 300% zoom in 25 percentage point steps. Its eleven choices exercise scrolling past the eight visible rows. Editor's read-only sample lets the user check that the line-number preference survives a switch. Text editing remains open.

Bind `Ctrl+1`, `Ctrl+2` and `Ctrl+3` to Editor, Viewer and Settings respectively, and `Ctrl+Q` to quit. Each view binds `Ctrl+R` to reset only its own values. As in dfx, `OnSwitch` prints the old and new IDs. Leave the File, Workspace and Help menus for a later increment.

### Decision 12: implementation and validation

Approved by Michael on 2026-12-16. Use [one work order](example-ports-workspace-work-order.md) and one integrated Terminus review for the first increment. Build the combo and dropdown first, then workspace switching and routing, then the three-view example.

Cover the control and manager contracts with focused tests, including a workspace inside a dash. Drive the example in the nested Linux shell on Wayland and XWayland and with `SendInput` on Windows. Check switching by keyboard and selector, preserved values, local reset, scrolling the eleven zoom choices and cancellation without activating the control underneath. Rerun the actions and dash regressions on both hosts. Michael checks appearance and interaction hands-on on both.

### Stage 7.2: text entry and editing

Michael approved the eleven decisions below on 2026-12-17 and accepted [stage 7.2](../../evidence/example-ports/stage-7.md#stage-72-text-entry-and-editing) on 2026-12-18 with the recorded limits and review dispositions. The [completed work order](example-ports-editing-work-order.md) covers the editable username in Settings and the multiline field in Editor. See [Text fields](../current/ui.md#text-fields) for current behavior. Syntax highlighting and a general document model remain outside this increment.

In `../dfx` at `92848de`, `controls.go` provides `Input` and `InputMultiline`. Both take a string and return the edited string and a change flag. The workspace example stores both strings in application code. Switching views preserves the text, and resetting Settings restores the username to `user`.

#### Decision 1: who owns the text

Approved by Michael on 2026-12-17. Follow dfx for both fields. The application supplies the current string and stores each edit, so the text survives a workspace switch. The two controls share editing behavior. The framework keeps the caret, selection, scroll position and unfinished composition under the control's key while the field is present. The key is independent of the label. Use dfx2's layout to give the multiline field the space left above the status line.

```go
// Settings keeps the draft separate from the submitted name.
name, changed, submitted := f.InputWithSubmit("username", "Username", d.draft)
if changed {
    d.draft = name
}
if submitted {
    d.username = name
}

// Editor
if value, changed := f.InputMultiline("source", ui.Layout{Flex: 1}, d.source); changed {
    d.source = value
}
```

#### Decision 2: live edits and submission

Approved by Michael on 2026-12-17. Keep live changes and submission independent.

In `../baab/studio` at `b48e769`, `libraryLens.go` filters as the search string changes and `nodeInspector.go` issues one rename command on Enter. The node picker in `nodeRegistry.go` needs both signals in the same field. Typing filters the results, and Enter creates the chosen node.

Keep `Input` and `InputMultiline` returning the current string and a change flag. Offer `InputWithSubmit` for single-line fields that also need to act on Enter. It uses the same editing code and returns the string, `changed` and `submitted`. The application can keep a draft separate from the value a command will change.

A fresh Enter press submits once, even when the text is unchanged. Enter used by an input method to finish composition belongs to that input method. Tab and focus loss never submit. In a multiline field, Enter inserts a newline.

#### Decision 3: native text input and composition

Approved by Michael on 2026-12-17. Let the host input method handle composition. Give it the focused field's caret location from the last completed layout and let it present any intermediate feedback and candidate list. Losing editing focus or receiving a different draft from the application cancels unfinished composition. A replacement keeps focus. Ignore late results so they cannot edit the replacement or another field. Defer drawing unfinished text inside the field ourselves. Feedback during composition can vary by input method.

When a click or a traversal key changes fields, cancel the old composition before filtering the next key. Ordinary typing immediately after the switch must reach the new field.

**Accepted timing limit.** If a user starts a new composition immediately after Tab, the first dead key can arrive before the host learns which field gained focus. The new field may miss the start of that composition. Composition must never edit the wrong field. Revisit focus synchronization if native use shows a practical problem.

Keep text separate from key commands in the internal input queue. Ordinary typing follows queued focus changes even when delivered through the input method. A composition result belongs to the field and draft where it began. The editor inserts a committed string once, replacing any selection. Until then the application string stays unchanged. For example, composing `é` after `caf` produces one edit to `café`. Cancelling that composition leaves `caf`. A key used to confirm a candidate cannot also submit a form or insert a newline. Preserve the [stage 4 rule](#focused-controls-and-text-input) that an active editor suppresses application shortcuts.

On Linux, use [GTK's input context](https://docs.gtk.org/gtk3/class.IMContext.html) for key filtering and committed text. [Requesting external feedback](https://docs.gtk.org/gtk3/method.IMContext.set_use_preedit.html) leaves its availability to the input method. On Windows, handle Unicode [character messages](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-char) and leave [composition display](https://learn.microsoft.com/en-us/windows/win32/intl/wm-ime-composition) to the default input method window. Validate dead keys, AltGr and composition on each host where available. Record any missing coverage separately.

#### Decision 4: focus and leaving an editor

Approved by Michael on 2026-12-17. Clicking a field or reaching it by Tab starts editing immediately. While it owns keyboard input, application shortcuts including workspace switching, reset and quit are suppressed. System commands keep their usual behavior. Give the input method first use of keys during composition. A key it consumes has no second effect.

Keep ordinary text and editing commands available in windows whose last layout contains a field or a workspace with at least one view. A switch, Tab and the first letter can all arrive before the new view draws. Only the focused editor accepts text. This can cost a frame for unbound typing in a workspace without editors, while shortcut delivery still depends on the registered actions.

| Key | Single line | Multiline |
| --- | --- | --- |
| Tab or Shift+Tab | Move to the next or previous control | Same, with no tab character inserted |
| Enter | Leave the field. Only `InputWithSubmit` reports submission | Insert a newline and keep editing |
| Escape | Leave the field and keep the current text | Same |

Leaving by Escape or single-line Enter returns focus to the enclosing action region if there is one, otherwise it clears control focus. If the application replaces the draft targeted by a queued Enter, that Enter neither submits nor moves focus. A subsequent shortcut follows the resulting focus. For example, edit several lines, press Escape, then press `Ctrl+2` to switch to Viewer. Returning to Editor shows the edits.

dfx uses ImGui's default Escape behavior, which restores the text from the start of the edit. In dfx2, Escape is also the keyboard route back to application shortcuts. Restoring that earlier value could discard an entire editing session just to switch views. Applications that need a cancellable rename can keep a draft and apply it only on submission.

#### Decision 5: caret movement and selection

Approved by Michael on 2026-12-17. Use the same editing gestures in all three fields. Follow the familiar dfx interactions and use the existing go-text segmenter for character and word boundaries.

- Click to place the caret, drag to select, double-click to select a word. Shift+click or Shift with a movement key extends the selection from its anchor. Ctrl+A selects the whole field.
- Tab into a single-line field to select its contents for replacement. In the multiline editor, return to the last caret position while the control is present, initially at the start. Entering it by Tab never selects the entire document automatically.
- With a selection, plain Left collapses it to its logical start and plain Right to its end, without an extra step. Otherwise Left and Right move one user-perceived character (grapheme) at a time. Backspace and Delete remove the preceding or following grapheme. Ctrl with these keys moves or deletes by word. A selection takes priority for deletion and replacement.
- Home and End reach the beginning and end of the line. Ctrl+Home and Ctrl+End reach the beginning and end of the field. In multiline text, Up and Down move by line, keeping the preferred horizontal position across short lines.

For example, Backspace at the end of `café` leaves `caf` whether the accent was stored separately or as part of `é`. Keep the letters of `fi` separately editable even when the font draws them together. Include trailing spaces in caret positions and pointer hit testing. The current label layout excludes their advance.

Use logical text order for horizontal movement in this increment. The existing renderer still draws bidirectional text. In a line mixing left-to-right and right-to-left text the caret can move in a different direction on screen. Defer visual arrow navigation across direction changes.

#### Decision 6: clipboard

Approved by Michael on 2026-12-17. Use the system clipboard for plain Unicode text in all three fields. Keep clipboard access internal to the controls for this increment.

- Ctrl+C copies the selection. Ctrl+X copies it and removes it only if the clipboard accepts the text. With no selection, both leave the field and clipboard alone. Use Ctrl+A first to copy or cut the whole field.
- Ctrl+V replaces the selection or inserts at the caret as one edit. Empty, unavailable or non-text clipboard contents leave the field and selection alone. Pasting never submits a field.
- Later keyboard and pointer input to controls in the same window waits for a pending paste. Process a clipboard reply, Escape and native window focus loss in arrival order, even within one frame. If the reply arrives first, check the draft even for an empty or failed read. If the draft is still current, resolve the paste and run waiting input before Escape or focus loss.
- Escape or window focus loss cancels a still-pending paste. Escape leaves the field. Window focus loss preserves the draft and control focus left by earlier input. Replacing the draft cancels the paste and keeps the field focused on the new value. Field removal and input cancellation also end the wait. On cancellation, discard the held input, including clicks and Enter, and ignore any late reply.
- Treat CRLF, CR and LF as line breaks. In a single-line field, replace each line break or tab with one space. In multiline text, use LF for pasted line breaks and preserve tabs so pasted Go code keeps its indentation. The Tab key still moves focus.

dfx uses ImGui's default behavior, where cutting with no selection can empty a single-line field. Requiring a selection avoids that surprise and keeps the same rule in both kinds of field. Leave rich text, Linux primary selection and middle-click paste for later.

#### Decision 7: undo and redo

Approved by Michael on 2026-12-17. Keep a small, bounded undo history per text field. In dfx, ImGui handles text undo while `app.go` suppresses application shortcuts. Baab's `studio/nodeInspector.go` submits a rename as one application command, and `studio/shell.go` routes undo to the active document. Keep that distinction in dfx2.

- While editing, Ctrl+Z undoes a text edit. Ctrl+Shift+Z or Ctrl+Y redoes it. An empty history still consumes the shortcut. Once editing ends, the application's normal shortcut routing resumes.
- Group consecutive typing within a word. Moving the caret, changing the selection or leaving the field ends the group. Each cut, paste or selection replacement is one edit. Undo and redo restore text, caret and selection, report a change and never submit. A new edit clears redo.
- Keep history across focus changes while the field remains in the view. Clear it when the application supplies a different value from the one the field last returned, or when the field leaves the view. Switching workspace views preserves the application string and discards the field's history.

**Difference from dfx.** In dfx's `cimgui-go` v1.6.1, ImGui keeps one text editing state per context. Clicking a checkbox and returning to the same unchanged field can preserve its history. Activating a second text field replaces that state. Keeping history by control key in dfx2 lets a user move between two fields and still undo typing in the first. It costs a separate history for each edited field that remains in the view.

Keep document history and command undo in the application. No public history API is needed for the workspace.

#### Decision 8: scrolling and long lines

Approved by Michael on 2026-12-17. Follow dfx's workspace editor. Only explicit line breaks start a new line. Narrowing the window leaves the sample's line numbers and the meaning of Up, Down, Home and End unchanged. Defer optional word wrapping.

- Single-line fields scroll horizontally to keep the caret visible, with no scrollbar. The wheel stays available to the surrounding area.
- The multiline field scrolls on both axes. Reuse the [scroll area](../current/ui.md#scroll-areas) rules for bars, wheel input and Shift+wheel. Show each bar only when needed. The field owns its scroll position.
- Scrolling to read leaves the caret and selection in place. The next edit or keyboard movement takes effect immediately and brings the resulting caret into view. For example, scroll up to check a declaration, then type. The first character goes where the caret was, and the editor shows it.
- If an outer area has scrolled the entire field out of sight, Escape still exits immediately and Tab still traverses. The first editing gesture, including Enter, only reveals the field. For printable input, the committed text triggers that reveal, even when it arrives without a separate key event. Ignore repeats of the revealing key. The next fresh gesture acts normally.
- Page Up and Page Down move the multiline caret by a screenful of lines with one line of overlap. Shift extends the selection. Dragging a selection beyond an edge scrolls in that direction while there is more text to reach.

#### Decision 9: field appearance and feedback

Approved by Michael on 2026-12-17. Use dfx's familiar text field and I-beam pointer, with dfx2's existing control metrics and colors.

- Match the [combo](../current/ui.md#combo) for single-line fields. The field is 200 logical units wide or the available width if smaller, one button high, with an optional caption to its right. The multiline editor takes the space assigned by its layout. Use the normal UI typeface and inset the text from the field edges.
- Show the usual focus outline and a thin, steady caret in the foreground color while editing. Hide the caret when the field or window loses focus. Dim the outline when the window is inactive.
- Highlight selected text in blue. Use a subdued gray distinct from the field background when the selection is inactive.
- Show an I-beam over the editable area, including blank space. Exclude the caption and scrollbars. Reuse the backend cursor zones so moving the pointer over text requires no frames.

dfx uses ImGui's blinking caret. The existing dfx2 animation request schedules another frame after 1/60 second. A steady caret lets a focused field sit idle without adding a separate blink timer.

#### Decision 10: workspace example

Approved by Michael on 2026-12-17. Extend `dfx2_example_workspace` in its existing 800 × 600 window. Keep the selector, view shortcuts and Viewer unchanged. As agreed in decision 4, application shortcuts resume after leaving a field.

- **Editor.** Make the Go sample editable with `InputMultiline`. Replace the Line numbers checkbox with Show statistics, on by default. Draw a status line below the editor with the current line and byte counts when enabled. Editor's Ctrl+R restores the checkbox only, preserving the user's text.
- **Settings.** Use `InputWithSubmit` for Username. Show the current draft in the field and the last submitted username below it. Enter applies the draft. Escape and Tab leave it available for further editing. Reset and Ctrl+R restore both strings to `user` along with the current dark mode and volume defaults.
- **Switching views.** Keep the sample text, statistics preference and both username strings in the application. Returning to a view restores those values.

The original dfx example shows counts below the editor. Stage 7.1 added a line-number column to demonstrate state surviving a switch. Its separate labels cannot follow the editor's private scroll position. Using a statistics toggle keeps the same demonstration without adding a line-number API. Adapt the Linux and Windows workspace checks to verify the new preference and edited text across switches and local resets.

#### Decision 11: implementation and validation

Approved by Michael on 2026-12-17. Use one [work order](example-ports-editing-work-order.md) for stage 7.2. Build the shared editing behavior and the single-line fields first. Try typing, submission, clipboard and shortcut suppression in Settings on Linux before extending the same code to multiline editing and scrolling. Run one integrated Terminus review after the Linux checks.

- **Focused tests.** Cover all three controls, including plain `Input` without an action registry. Check exact text and selection, grapheme movement, submission, clipboard behavior and the boundary between field and application undo. Edit two fields and return to the first. Verify Ctrl+Z affects only that field, even when its history runs out, and reaches a bound application action after Escape.
- **Native runs.** Extend the [Linux workspace driver](../../evidence/example-ports/linux/workspace_drive.py) on Wayland and XWayland and the [Windows driver](../../evidence/example-ports/windows/workspace/) using `SendInput`. Cover typing through the keyboard separately from pasting Unicode text. Check selection, scrolling, submission, switching, reset, a focused editor at idle and clean exit. Keep the combo checks and rerun actions, dash and file tree on both hosts.
- **Hands-on.** Michael checks typing, caret placement, selection, scrolling, clipboard exchange with another application and the return to shortcuts on each host. Exercise dead keys, AltGr and composition where available. Record unsupported or untested cases separately from modeled results.

Run the usual cgo-free tests, vet and builds, with targeted race checks on Linux. Michael tries the Linux candidate and commits it for Windows validation. Keep stage 7.1 evidence intact and record the stage 7.2 results, limits and review dispositions in the [workspace record](../../evidence/example-ports/stage-7.md).

### Stage 7.3: horizontal sliders and continuous zoom

Michael accepted [stage 7.3](../../evidence/example-ports/stage-7.md#stage-73-horizontal-sliders-and-continuous-zoom) on 2026-12-18. The [completed work order](example-ports-slider-work-order.md) used one horizontal slider control for Viewer's continuous zoom and Settings' volume. Viewer kept the four `SizeDebugger` boxes as placeholders for [custom drawing](#stage-74-custom-drawing).

#### Reference cases

- In `../dfx` at `92848de`, `examples/dfx_example_workspace/main.go` uses `Slider` for both values. Zoom runs from 0.5 to 3.0 and starts at 1.0. Each box has side length `50 × zoom` and the gap stays 10. Volume runs from 0 to 100 and starts at 50.
- In dfx's `controls.go`, `Slider` and `WheelSlider` both take the application's value and bounds and return the value and a change flag. The latter adds wheel sensitivity and display options. The node canvas example uses it for cutoff (20–20000), resonance and level (0–1). In `../baab` at `b48e769`, `studio/performanceLens.go` uses it for timeline zoom and `studio/nodeControls.go` for parameters including bipolar shifts.
- The dfx2 [fader gallery](../../examples/dfx2_example_faders/main.go) maps application values to normalized travel, including a nonlinear taper for amplitude. Zoom and Volume both have linear ranges. Keep the fader's public contract and its thumb-only dragging intact.

#### Decision 1: slider API and value ownership

Approved by Michael on 2026-12-18. Use one continuous horizontal slider with dfx's value and bounds, a separate dfx2 key and `float64` throughout.

```go
func (f *Frame) Slider(key, label string, value, min, max float64) (float64, bool)
```

The application owns the value in its own units. The slider maps the range linearly to thumb travel and returns edits in those same units. As with `Fader`, only a user edit reports `changed`. A value supplied by the application, including a reset, does not.

```go
// Viewer
if zoom, changed := f.Slider("zoom", "Zoom (×)", d.zoom, 0.5, 3); changed {
    d.zoom = zoom
}

// Settings
if volume, changed := f.Slider("volume", "Volume (%)", d.volume, 0, 100); changed {
    d.volume = volume
}
```

Passing bounds of 0 and 1 gives normalized travel. An application can use that range for its own nonlinear mapping. Leave integer variants, custom sensitivity and formatting options for a concrete need.

#### Decision 2: pointer interaction

Approved by Michael on 2026-12-18. Follow dfx's slider behavior. A left press on the track moves the thumb to the pressed position immediately and starts a drag. A press on the thumb preserves the grab offset, so an off-center grab without movement leaves the value unchanged. Both presses focus the slider and take capture. Dragging updates the value continuously, clamped to the endpoints. Release ends capture. On cancellation, including loss of focus, keep edits already reported.

The distinction is the control's purpose. Ordinary sliders allow click-to-position in either orientation. A `Fader` often controls audio gain, where an unintended jump matters, so its thumb-only rule stays. Stage 7.3 adds the horizontal slider to the workspace.

Wheel editing is standard for both horizontal and vertical sliders and stays available on faders. Keep fine adjustment available through the wheel. Defer dfx's Ctrl+click numeric editor.

#### Decision 3: keyboard and wheel

Approved by Michael on 2026-12-18. Use the [fader's keyboard and wheel rules](../current/ui.md#controls-and-input), with steps measured as fractions of the slider's full range. A step adds to or subtracts from the current value. Dragging remains continuous.

| Input | Movement | Zoom (0.5–3) | Volume (0–100) |
| --- | --- | --- | --- |
| One wheel notch or an arrow key | 1% | 0.025 | 1 |
| Ctrl+wheel or Page Up/Down | 10% | 0.25 | 10 |
| Alt+wheel | 0.1% | 0.0025 | 0.1 |
| Ctrl+Alt+wheel | 1% | 0.025 | 1 |
| Home / End | Minimum / maximum | 0.5 / 3 | 0 / 100 |

Up, Right, Page Up and wheel up increase the value. Down, Left, Page Down and wheel down decrease it. Clamp at the endpoints. Keys act on the focused control. A vertical wheel event acts on the slider under the pointer without moving focus. Fractional wheel movement applies proportionally. Ignore wheel and keyboard adjustments during a drag.

Keep the [scroll area's wheel hold](../current/ui.md#scroll-areas) so a slider moving under a resting pointer can't take over. Shift+wheel and native sideways scrolling stay with scroll areas. A slider at its limit consumes a notch without changing the value or scrolling the area.

#### Decision 4: appearance and sizing

Approved by Michael on 2026-12-18. Follow dfx's slider arrangement and use the existing dfx2 field metrics. The rectangular field is 200 logical units wide, or the available width if less, and the height of a single-line input. Put the optional caption six units to its right. Only the field takes pointer and wheel input. Use the existing focus ring.

Draw a slightly rounded thumb 14 units wide in muted blue, brighter during a drag. Center the value over the field so it stays legible as the thumb passes behind it. Leave out hover highlighting.

Display up to four decimal places and trim trailing zeros. Round only for display. One Alt+wheel notch up from the defaults shows `1.0025` for Zoom and `50.1` for Volume. The application supplies units in the caption.

#### Decision 5: workspace example and validation

Approved by Michael on 2026-12-18. In Viewer, keep the eleven choices from 50% to 300% in a Preset combo above the continuous Zoom slider. Both edit one application-owned zoom factor. Derive the preset index from that value. Between presets, pass `-1` so the combo is blank. The four boxes follow the current zoom immediately. Ctrl+R restores 1× and the 100% preset.

Record Preset first so the slider sees a new choice before the next wheel event. If a slider edit changes which preset should show, invalidate once to refresh the combo. A redraw alone cannot put a new value into the slider before queued input runs.

Keeping the presets shows two controls sharing a value. It also preserves the only dropdown in the example with more than eight choices. The three-view selector alone cannot exercise scrollbar dragging or hover while rows scroll under a stationary pointer.

In Settings, replace the vertical Volume fader with a horizontal slider in percent, initially 50. Preserve the remaining controls and their reset behavior.

Use focused tests and extend both the [Linux](../../evidence/example-ports/linux/workspace_drive.py) and [Windows](../../evidence/example-ports/windows/workspace/main.go) workspace drivers. Keep the combo and editing checks. Exercise continuous values between presets, synchronization, drag, keyboard and wheel adjustments, and reset. Rerun the fader gallery and mixer controls if their shared input paths change. Review the integrated candidate once with Terminus and audition it on both hosts. See the [stage 7.3 work order](example-ports-slider-work-order.md).

### Stage 7.4: custom drawing

Michael accepted [stage 7.4](../../evidence/example-ports/stage-7.md#stage-74-custom-drawing) on 2026-12-28. The [completed work order](example-ports-canvas-work-order.md) and the decisions below preserve the design for the [workspace Viewer](../../examples/dfx2_example_workspace/main.go). See [Canvas](../current/ui.md#canvas) for the implemented behavior.

#### Drawing references

- In `../dfx/examples/dfx_example_workspace/main.go` at `92848de`, Viewer draws four filled squares in a child window's draw list, starting at the cursor. Red, green, blue and yellow run left to right. Each side is `50 × zoom` and the gap stays 10. A dummy item advances the cursor for a normal text label below the drawing.
- In `../baab/studio/performanceLens.go` at `b48e769`, the timeline shares one origin and draw list across the ruler, regions and playhead. Its width comes from the timeline and its height depends on the space available. A drawing can need its allotted size even when the workspace squares do not.
- In `../dfx/nodeCanvas.go`, drawing works together with hit testing, connection gestures, layering and embedded controls. Leave those interactions for [stage 8](#stage-8-node-canvas).

#### Decision 1: a drawing surface

Approved by Michael on 2026-12-18. A canvas occupies one ordinary [layout](../current/ui.md#layout) item. The application draws shapes in local logical units with the origin at the canvas's top left. The framework positions, scales and clips the drawing. The [renderer](../current/ui.md#rendering) draws the shapes in the order supplied, so a playhead can cross several regions of a timeline.

The canvas is keyless and non-interactive. It has no focus, hit targets, retained application state or independent animation loop. Viewer draws all four squares on one canvas.

#### Decision 2: callback timing and dimensions

Approved by Michael on 2026-12-18. The view registers a drawing callback. After layout, the framework calls it once for each canvas with a nonempty visible area, while building that frame's drawing commands. A fully clipped canvas skips the callback. Measuring the canvas never calls application code, and the view still runs once per frame.

```go
func (f *Frame) Canvas(layout Layout, draw func(*Canvas))
func (c *Canvas) Size() (width, height float64)
```

`Size` reports the full drawing area allocated in this frame, in logical units. Partial clipping leaves its size and local origin unchanged, so scrolling reveals another part of the same drawing. The callback records drawing commands only. The view's `Frame` has expired by then, and the `Canvas` is valid only during the callback.

#### Decision 3: canvas sizing

Approved by Michael on 2026-12-18. Layout establishes the canvas dimensions before drawing. The shapes have no effect on measurement.

- An empty `Layout` fills the remaining space. Use the [scroll area's](../current/ui.md#scroll-areas) default of `Flex: 1` along the parent's main axis when no size, maximum or flex weight is specified there. Fill the offered cross axis unless sized explicitly.
- Explicit dimensions, flex weights and minimum and maximum sizes follow the existing [layout rules](../current/ui.md#layout). Where an axis has no bound and needs an intrinsic size, use the `SizeDebugger` fallback of 120 logical units wide or 80 high.
- `Padding` insets the drawing area. Its top left is the local origin, and `c.Size()` reports its inner dimensions. `Gap` is unused.
- Clip drawing to the inner area and the enclosing layout. For scrollable drawings, place the canvas inside an existing `Scroll` or `ScrollXY` area.

#### Decision 4: drawing primitives

Approved by Michael on 2026-12-18. Start with four operations supported by the existing renderer.

```go
func (c *Canvas) FillRect(x, y, width, height float64, color Color)
func (c *Canvas) StrokeRect(x, y, width, height, thickness float64, color Color)
func (c *Canvas) FillRoundRect(x, y, width, height, radius float64, color Color)
func (c *Canvas) Line(x1, y1, x2, y2, thickness float64, color Color)
```

Coordinates, dimensions, stroke thicknesses and corner radii are in logical units. Rectangles start at their top left. `StrokeRect` draws its border inside the rectangle. Pass the coordinates and dimensions directly, as with `Layout`.

Viewer uses filled rectangles. Borders, rounded panels, grid lines and playheads also fit these operations. Leave circles, Bézier curves, arbitrary paths, gradients, images and transforms until an example needs them.

#### Decision 5: colors

Approved by Michael on 2026-12-18. Use Go's `image/color.NRGBA` directly through a public alias. Its four 8-bit channels match the renderer's straight-alpha colors.

```go
type Color = color.NRGBA

func RGB(r, g, b uint8) Color
func RGBA(r, g, b, a uint8) Color
```

`RGB` sets alpha to 255. With `RGBA`, 0 is transparent and 255 is opaque. Supply the same red, green and blue values at any opacity. The canvas leaves its background untouched and blends each drawing operation over the existing content in order.

Viewer's four colors use 204 and 51 for dfx's 0.8 and 0.2 channels. Leave palettes, themes, interpolation and other color spaces for later.

#### Decision 6: text

Approved by Michael on 2026-12-18. Pair text measurement and drawing as dfx does for node labels. Both methods use the existing UI font, shaping engine and text cache.

```go
func (c *Canvas) Text(x, y float64, text string, color Color)
func (c *Canvas) TextSize(text string) (width, height float64)
```

`Text` positions the top left of the line box at `(x, y)`. `TextSize` reports that box's width and height. Positions and dimensions are in logical units. Both methods use only the first line, without wrapping. The canvas clips text just as it clips shapes.

Leave font selection, custom sizes, alignment options and multiline text for later. Revisit font scaling with the node canvas.

#### Decision 7: Viewer composition

Approved by Michael on 2026-12-18. Keep [Preset and Zoom](#decision-5-workspace-example-and-validation) above the drawing. Use the zoom factor after both controls have run so either edit sizes the squares in the same frame. Replace the four `SizeDebugger` placeholders with one canvas in a `ScrollXY` area.

```go
colors := [...]ui.Color{
    ui.RGB(204, 51, 51),
    ui.RGB(51, 204, 51),
    ui.RGB(51, 51, 204),
    ui.RGB(204, 204, 51),
}
side := 50 * d.zoom
f.ScrollXY("content", ui.Layout{Gap: 10}, &d.scroll, func(f *ui.Frame) {
    f.Canvas(ui.Layout{Width: 4*side + 30, Height: side}, func(c *ui.Canvas) {
        for i, color := range colors {
            c.FillRect(float64(i)*(side+10), 0, side, side, color)
        }
    })
    f.Label(fmt.Sprintf("Viewing at %.2f%%", d.zoom*100))
})
```

Keep the gaps at 10 logical units at every zoom. The ordinary label below the squares scrolls with them. Preset and Zoom stay put. Store the scroll position alongside zoom so both survive switching views. Viewer's Ctrl+R restores 100% and the scroll origin.

#### Decision 8: validation

Approved by Michael on 2026-12-18. Cover sizing, padding, callback timing, local coordinates and clipping, including partial visibility in a scroll area. Use focused tests for all four shapes, drawing order, transparency, text measurement and placement. Exercise logical coordinates at 100%, 125% and 200% display scale.

Extend both [Linux](../../evidence/example-ports/linux/workspace_drive.py) and [Windows](../../evidence/example-ports/windows/workspace/main.go) workspace drivers to measure the fills. With all four squares visible, check their order and colors, equal sides and fixed gaps. Dimensions below are in logical units.

| Viewer zoom | Square side | Total drawing width |
| --- | ---: | ---: |
| 50% | 25 | 130 |
| 100% | 50 | 230 |
| 150% | 75 | 330 |
| 300% | 150 | 630 |

Preserve the workspace checks and exercise continuous zoom, scrolling, view switching and reset. On both hosts compare the drawing with dfx, judge the feel of dragging Zoom and try scrolling in a narrow window. Verify that switching away and back keeps the position and Ctrl+R restores the default presentation.

Use the usual portable checks and Windows cross-builds. Review the integrated result once with Terminus. Rerun other examples only where shared behavior changes. Keep the existing test tools. The [stage 7.4 work order](example-ports-canvas-work-order.md) received `ready_to_build` in Mercurius round 1 (session `s_jDEHbFBnlsvq`).

### Stage 7.5: menus

Michael accepted [stage 7.5](../../evidence/example-ports/stage-7.md#stage-75-menus) on 2026-12-29. The [completed work order](example-ports-menus-work-order.md) and the decisions below preserve the design of File, Workspace and Help. See [Menus](../current/ui.md#menus) for current behavior. When a menu choice and a shortcut resolve to the same action, they share its handler and enablement rule.

#### Menu references

- In `../dfx` at `92848de`, `app.go` draws the optional `Config.MenuBar` with ImGui and gives the root component the space below it. In `examples/dfx_example_workspace/main.go`, File has Exit, Workspace switches among Editor, Viewer and Settings by ID, and Help → About prints the current view's ID and name. The example repeats the switch calls and shortcut labels in the menu.
- `../dfx/examples/dfx_example_menu/main.go` creates each menu action once, draws it with `DrawMenuItem` and registers it for keyboard use. At `b48e769`, `../baab/studio/shell.go` uses that pattern for Edit and View alongside menus built from current data, including Open Recent and the checked style choices.
- The [dfx2 workspace](../../examples/dfx2_example_workspace/main.go) already registers Ctrl+1/2/3 and Ctrl+Q once. The [combo](../current/ui.md#combo) demonstrates a list drawn over the window contents with row hover and dismissal. The [action rules](../current/ui.md#actions) cover Win32 handling of Alt and F10.

#### Decision 1: drawn presentation

Michael approved framework-drawn menus on 2026-12-28. A window can have one menu bar across the top of its drawing area. Reserve the bar's height above the content, as dfx does. In the workspace example the view selector stays below the bar. Open menus overlay the content and stay inside the window, following the combo's approach to drawing, hover and dismissal.

This keeps one interaction model on Linux and Windows and avoids separate GTK and Win32 menu implementations. The framework takes responsibility for keyboard navigation and fitting the lists into the available space.

#### Decision 2: application-owned menus and shared actions

Attach an application-owned `*ui.MenuBar` with `Window.SetMenuBar` during setup. The view need not repeat menu declarations or shortcut bindings. The window retains the bar and reads its current structure when drawing. The application can replace a menu's `Items` on the UI thread and invalidate the window when an update needs a frame. For example, baab can keep a reference to Open Recent and rebuild just that submenu when its recent files change. This needs no menu builder callback or reattachment.

To change the entries or rebind a handler while a list may be open, assign a fresh `Items` slice with new backing storage. This dismisses the affected open list and cancels its pending choice even if the labels are identical. Predicates can change their answers without replacing any rows.

An item can name a registered action by ID or supply a handler for a command without a shortcut.

```go
workspaceItems := []ui.MenuItem{
    {Label: "Viewer", Action: "viewer"},
    {Label: "Reset", Action: "reset"},
}
helpItems := []ui.MenuItem{
    {Label: "About", Handler: d.about},
}
```

Resolve an action ID along the existing shortcut route, from the active region out to the window. The registered action supplies the shortcut hint, enablement and handler. This lets a single Reset item use the current workspace view's `reset` action, just as Ctrl+R does. The application supplies the menu label. The hint reports the registered binding. A focused control can consume the key or a nearer region can bind that chord to a different command. Choosing the menu item still uses its ID.

#### Decision 3: menu items

Michael approved commands, submenus, separators, checked items and disabled items. The bar and submenu entries both refer to menus by pointer so the application can keep a reference to a menu such as Open Recent and replace its rows directly.

```go
type MenuBar struct {
    Menus []*Menu
}

type Menu struct {
    Label string
    Items []MenuItem
}

type MenuItem struct {
    Label     string
    Action    string
    Handler   func()
    Enabled   func() bool
    Checked   func() bool
    Submenu   *Menu
    Separator bool
}
```

- A command with an `Action` uses the registered action's enablement. A command with a direct `Handler` can supply its own `Enabled` predicate.
- An optional `Checked` predicate reads application state. For instance, Viewer can test `d.workspace.Current() == "viewer"` so its checkmark follows switches made by the selector, shortcuts or menu. The command handler changes that state. This covers independent toggles and mutually exclusive choices without a radio group API.
- A submenu gets its label and items from the referenced `Menu`. A separator divides groups of items.

Leave icons, custom-drawn entries, context menus and dedicated section headings for later.

#### Decision 4: pointer interaction

Michael approved these rules as a starting point for the hands-on audition.

- A left press on a heading opens its menu. Releasing there leaves it open. Pressing the open heading again closes it. Once a menu is open, hovering over another heading switches menus immediately.
- Hover highlights commands and opens submenus alongside their parent. Keep the submenu open while the pointer crosses ordinary rows in the parent. Entering another submenu row replaces it.
- Releasing over an enabled command closes the menus and invokes the command once. Support both clicking the command and pressing the heading, dragging down to the command and releasing. Disabled items and separators do nothing.
- If a submenu has to overlap its parent and opens under the drag pointer, releasing at the opening position leaves it open without choosing. The user can drag farther onto a command or click it.
- A press outside the menus closes them and consumes the click. Losing native focus closes them too.

In dfx's ImGui version, `BeginMenuEx` considers the pointer's direction when deciding whether to close a submenu. Start without trajectory calculations or hover timers. In the audition, try moving diagonally into a submenu across ordinary rows and past a neighboring submenu. Judge the feel before refining the rule.

#### Decision 5: focus and keyboard navigation

Michael approved keyboard navigation on 2026-12-29. dfx leaves ImGui keyboard navigation off. In dfx2 the menu temporarily takes input while preserving the underlying control focus and action route. For example, opening Workspace and choosing Reset in Viewer still invokes Viewer's reset. Dismissing the menu returns input to the underlying view.

| Key | Effect |
| --- | --- |
| F10 | Activate the bar and highlight the first heading. While active, leave the menu system entirely. |
| Left / Right | Move between headings. Right on a submenu opens it. Left inside a submenu returns to its parent. |
| Down / Enter on a heading | Open its menu. |
| Up / Down in a list | Move between enabled items, skipping separators and wrapping at the ends. |
| Home / End | Highlight the first or last enabled item. |
| Enter / Space on a command | Invoke the highlighted command once. Consume the hold through release, including repeats and text from that key. |
| Escape | Close one level at a time, eventually leaving the bar. |

While the menu is active, underlying controls and application shortcuts receive none of its input. An open [combo](../current/ui.md#combo) consumes F10 and stays open. Dismiss it first, then use a fresh F10. Preserve the [text editing rule](../current/ui.md#text-fields). Escape leaves the field, then F10 can enter the menu. A pointer press can open a menu directly while editing.

Leave bare Alt activation and letter mnemonics out of this increment. F10 gives keyboard access while existing Alt shortcuts and Win32 system key handling keep their roles.

#### Decision 6: appearance and constrained space

Use one horizontal line for the bar. Follow the [combo](../current/ui.md#combo) for the lists, with an opaque background, a subtle border and 22-unit rows. Reserve a column for checkmarks, align labels on the left and shortcut hints and submenu chevrons on the right. Mute disabled items and draw thin separators.

- Open a list below its heading, shifting it horizontally to stay inside the window. Open a submenu on the right or, when there is too little room, on the left. Clip long labels as needed.
- Use the full space below the bar to size each list. Shift a submenu upward as needed to fit, even when its parent row is near the bottom. For a longer list, reuse the scrollbar and wheel behavior. baab's Open Recent defaults to 12 entries, so even an ordinary menu can exceed the combo's eight-row limit.
- Keyboard navigation brings its target into view. The wheel or scrollbar can scroll it completely out of sight. As in the [tree](../current/ui.md#tree), the first activation key then reveals the target and only a fresh press chooses it.
- Clip headings that do not fit on the bar. Keep them reachable by keyboard. Defer overflow menus and adaptive layouts.

#### Decision 7: workspace example

Keep the [workspace selector](../../examples/dfx2_example_workspace/main.go) and shortcuts. Follow dfx's three headings and extend Workspace to show how a menu can follow application state.

| Menu | Contents |
| --- | --- |
| File | Exit uses the window's `quit` action (Ctrl+Q). |
| Workspace | Editor, Viewer and Settings use the existing Ctrl+1/2/3 actions. Check the current view. After a separator, show the current view's item, then Reset through its `reset` action (Ctrl+R). |
| Help | About prints the current workspace ID and name to stdout, as in dfx. |

Build the initial items for Editor at setup. Update the view-specific item in `OnSwitch`, preserving the existing switch report. A change by selector, shortcut or menu has the same result.

- **Editor** offers Show statistics, checked from the checkbox's value.
- **Viewer** offers a Zoom submenu with the same eleven presets as the combo. Check only the exact preset. Choosing a percentage updates the shared zoom factor.
- **Settings** offers Dark mode, checked from the checkbox's value.

Use focused tests for disabled commands. Keep the example free of placeholder commands and dialogs.

The [stage 7.5 work order](example-ports-menus-work-order.md) received `ready_to_build` in Mercurius round 4 (session `s_KkSSPa2HrFZ9`).

## Stage 8: node canvas

### Decision 1: scope and ownership

Michael approved a dedicated `Frame.NodeCanvas` on 2026-12-30. Keep [`Frame.Canvas`](../current/ui.md#canvas) passive. Follow `../dfx/examples/dfx_example_nodecanvas` at `92848de`. The application owns node IDs, positions, links, selection and stacking. The canvas owns pan, zoom and the gesture in progress.

During a drag the canvas previews the move. Releasing a moved node reports one completed move to the application. The application can apply or decline it, or make the whole drag one undo command. This keeps graph edits in the application's existing command system, as in baab's visual system editor.

Design each increment before building it.

1. **8.1 — navigate and move.** Use dfx's five nodes (source, filter, gain, meter and notes) and four existing links, including the sidechain. Show the values as labels. Support clipping, hit testing, single selection of nodes and links, node dragging, pan and zoom.
2. **8.2 — controls and connections.** Add embedded controls, decide which target receives wheel and drag input, and let users draw links between pins. The application validates each request.
3. **8.3 — editing a graph.** Add multiple and box selection, fit and center, locked mode and application-owned undo for graph edits. Assess the mini-map, saving and restoring the view and reduced detail at low zoom against the source before finalizing parity. Record deliberate omissions.

Specify coordinate spaces, gesture ownership and cancellation together. Do not build a generic scene engine first. Begin with the source's small synthetic graph; device routing, graph execution, collaboration and large-graph performance work are outside this pass.

### Decision 2: declaring the graph

Michael approved dfx's declaration and return pattern on 2026-12-30. Set up the canvas once. On each view evaluation, call `Frame.NodeCanvas` with a scoped declaration function that takes the place of dfx's `Begin` and `End`. Declare nodes back to front, then links. The call returns the interaction results together for the application to apply.

```go
func (e *editor) view(f *ui.Frame) {
    edits := f.NodeCanvas("graph", ui.Layout{Flex: 1}, &e.canvas, func(g *ui.Graph) {
        for _, n := range e.nodes {
            g.Node(n.ID, n.Pos, n.Flags, n.draw)
        }
        for _, l := range e.links {
            g.Link(l.ID, l.From, l.To, l.Flags)
        }
    })
    e.applyEdits(edits)
}
```

The names and argument types illustrate the call shape. The declaration function and node bodies run during the view, so later increments can record ordinary controls inside a node. In baab, a control can change a node's pins. Declaring the pins after those controls and the links after all nodes lets the view reflect that change in the same evaluation.

### Decision 3: graph identity

Michael approved using `any` for graph IDs on 2026-12-30. The canvas itself takes an ordinary dfx2 string key. Within each canvas, nodes, pins and links share one ID namespace. IDs must be non-nil, comparable, unique and stable across frames. Compare them as Go values. Renaming a label, moving a node or changing declaration order leaves identity intact. Results carry the original IDs.

The dfx example uses strings, patchbay uses a tagged struct, and baab uses model objects, including pointers to connections. Accepting these values directly saves baab from assigning separate string keys to its pins and connections. Applications may need type assertions when consuming results, and invalid ID types are detected at runtime.

### Decision 4: returning graph edits

Michael approved the result shape on 2026-12-30 subject to its fit with existing callers. `Frame.NodeCanvas` returns a `GraphEdits`. Its zero value reports no changes.

```go
type GraphEdits struct {
    NodeRaised       any
    SelectionChanged *GraphSelection
    NodesMoved       []NodeMove
}

type GraphSelection struct {
    Nodes []any
    Links []any
}

type NodeMove struct {
    ID       any
    From, To Point
}

type Point struct{ X, Y float64 }
```

- A press on a node requests that the application bring it to the front. `NodeRaised` holds its ID, or nil when there is no request. Raising is independent of selection so a future control can take a click while its node comes forward.
- A press on a node or link that changes selection reports the full replacement selection. A nil `SelectionChanged` leaves selection alone. A click on empty space clears an existing selection by returning a non-nil, empty `GraphSelection`.
- A drag previews the move. Release reports the node's starting and final positions in canvas units if they differ. Pan and zoom produce no graph edits.

Stage 8.1 selects one node or link and moves one node at a time. Both baab and patchbay already handle raising and selection separately. The slices let a group drag remain one operation, as in baab's undo command and patchbay's `MoveBlocks`. Stage 8.2 will add `LinkCreated` for the application to validate.

### Decision 5: showing applied edits

Michael approved an automatic follow-up frame on 2026-12-30. By the time `Frame.NodeCanvas` returns, the view has already declared the graph. The application can accept, adjust or decline the results. When the canvas returns a nonempty `GraphEdits`, request one follow-up frame without input using the existing `FrameResult.Reread` mechanism for text drafts. A press that both raises and selects a node needs only one such frame.

Later queued input waits until the view has shown the graph the application kept. The application need not call `Invalidate` to show edits it applies on return. Drag previews, pan and zoom update directly and request no extra frame on their own. A settled canvas stays idle.

### Decision 6: node contents

Michael approved a scoped `*ui.Node` for declaring a node's contents on 2026-12-30.

```go
g.Node("gain", pos, ui.NodeFlags{Selected: selected}, func(n *ui.Node) {
    n.Title("Gain")
    n.Label("Level: 0.75")
    n.Input("gain.in", "Input")
    n.Input("gain.side", "Sidechain")
    n.Output("gain.out", "Output")
})
```

Content flows vertically in declaration order. The optional title comes first. A node can contain labels alone, like the notes card in the dfx example. The canvas measures the contents and adds standard padding. The declared position anchors the outer top-left corner, so the card grows to the right and down. Each pin has its own labeled row, with the marker centered vertically on that row at the left edge for an input or the right edge for an output. `NodeFlags` carries `Selected` and an optional `Accent` color.

Start with `Title(string)`. The example and baab each build a single title string. Patchbay draws a suffix and badge in separate colors, a reason to revisit dfx's richer `TitleBar` callback when needed. Stage 8.2 will allow ordinary controls in the node body.

### Decision 7: links and selection

Michael approved dfx's link declarations and selection rules for 8.1 on 2026-12-30. Each link names its own ID and the two pin IDs. `LinkFlags` carries `Selected` and an optional `Color`.

```go
g.Link("source-filter", "source.out", "filter.in", ui.LinkFlags{})
g.Link("filter-gain", "filter.out", "gain.in", ui.LinkFlags{Selected: true})
```

Draw links in declaration order behind all nodes as cubic Bézier curves with horizontal tangents. Use a width of two canvas units normally and three with a highlight when selected. During a drag, the ends follow the moving pins. Skip a link for drawing and hit testing if either pin is absent from that frame's declarations. Keep the curve drawing private to the node canvas.

The frontmost node under the pointer wins over other nodes and links. Otherwise select the nearest link within six logical screen units of its curve, independent of graph zoom. An exact tie goes to the later declaration. A click on empty canvas clears the selection.

Defer link hover in 8.1. The current hover mechanism works with rectangles. Judge whether links are easy to select in the hands-on pass before adding curve tracking. Revisit pin hover with connection gestures in 8.2.

### Decision 8: pan and zoom

Michael approved dfx's navigation model on 2026-12-30. Use `screen = origin + (canvas + pan) × zoom` on each axis. Positions and pan are in canvas units. The origin is the drawing area's top-left corner in window logical units. Apply display scaling separately. Nodes, labels, pins, links and the grid zoom together. Show the zoom percentage in the lower-right corner at the ordinary UI text size.

- Middle-drag pans from anywhere on the canvas, including over a node. Keep the last displayed pan if capture is lost. GTK and Win32 already deliver middle-button presses and releases. Extend their drag paths to deliver motion and maintain capture for middle-button drags.
- Ctrl+wheel zooms around the pointer, keeping the canvas point beneath it fixed. Plain wheel has no canvas action. Ignore wheel input during a drag.
- Start at 100%. Use fixed levels of 25%, 40%, 50%, 60%, 70%, 80%, 90%, 100%, 110%, 120%, 130%, 140% and 150%. One notch moves one level, stopping at either end. Accumulate fractional wheel movement.

The dfx example chooses two notches per level. Start with dfx's default of one, used by baab and patchbay. Judge the feel during the audition before adding configurable levels or sensitivity.

### Decision 9: canvas state and persistence

Michael approved dfx's `View` and `SetView` pattern on 2026-12-30. The application keeps a `ui.NodeCanvas` instance and passes its address to `Frame.NodeCanvas`. Its zero value starts at zero pan and 100% zoom.

```go
type CanvasView struct {
    Pan  Point
    Zoom float64
}

func (c *NodeCanvas) View() CanvasView
func (c *NodeCanvas) SetView(v CanvasView)
```

`View` returns a comparable value. `SetView` snaps zoom to the nearest supported level, and a subsequent `View` reads back the result immediately. Use `c.SetView(ui.CanvasView{Zoom: 1})` to reset. Hiding the canvas or switching workspace views cancels any active gesture. Pan and zoom survive as long as the application retains the instance.

The application decides when and where to save the view. Baab and patchbay compare the view after declaring the graph, so no change callback or persistence service is needed. Fit, centering and public coordinate conversion helpers can wait until the example exercises them.

### Decision 10: node dragging and cancellation

Michael approved the drag rules on 2026-12-30. A left press on a node's title or body raises and selects it as in [decision 4](#decision-4-returning-graph-edits). Keep the original grab point for a stationary viewport. Movement up to six logical screen units counts as a click at every zoom. Once the pointer goes farther, preview the full displacement from the press, converted to canvas units. Capture keeps the drag working outside the canvas and window.

Release reports one move from the starting position to the destination. Returning to the starting position before release reports no move. Escape, focus or capture loss, Tab traversal, input overflow, removal of the dragged node or disappearance of the canvas cancel the preview without reporting a move. Any selection or stacking changes already applied stand.

Leave edge panning manual. The canvas reports the actual destination so applications such as baab and patchbay can apply their own grid snapping.

### Decision 11: focus and keyboard shortcuts

Michael approved using the [existing action system](../current/ui.md#actions) on 2026-12-30. A left press on the canvas clears control focus and activates the innermost enclosing action region, if any. Middle-button panning and wheel zoom leave focus alone. Moving focus elsewhere preserves the graph selection.

Escape cancels an active canvas gesture and otherwise follows normal shortcut routing. Tab skips the canvas and its nodes. Ordinary controls embedded in 8.2 will participate in Tab traversal. Leave keyboard node navigation and arrow-key nudging out of 8.1.

Applications can wrap a canvas in an `ActionRegion` for local commands. The canvas needs no separate registry. For example, dfx's example binds `F` to zoom to fit while baab uses it to fetch a node. The 8.1 example registers `Ctrl+0` to reset pan and zoom and `Ctrl+Q` to quit. Leave Delete, undo, redo, fit, center and locked mode for the later graph-editing increment.

### Decision 12: visual presentation

Michael approved following dfx's visual defaults with dfx2's palette and renderer on 2026-12-30. Draw a faint grid every 50 canvas units over the standard dark window background. Give nodes a slightly lighter body, a corner radius of four canvas units and eight units of padding. A title, when present, occupies a full-width colored band. Pins are filled circles of radius five. The border is one unit wide, brightening and widening to two on selection.

`NodeFlags.Accent` colors the title band and pins and supplies the highlight for the selected border. Links are muted by default and brighten on selection, retaining any `LinkFlags.Color` tint. Leave node and link hover highlighting out of 8.1.

Render node text at the effective font size for the zoom and display scale. Keep the zoom percentage at ordinary UI size in a small translucent box in the lower-right corner. Judge readability at 25% in the hands-on pass before deciding on reduced detail. Keep the styling defaults internal for now.

### Decision 13: example and validation

Michael approved the example and checks on 2026-12-30. Open `dfx2_example_nodecanvas` at 1280 × 800 with a short navigation and shortcut hint and the canvas filling the remaining space. Match dfx's positions, stacking and connections, including the blue filter and source-to-filter link, the sidechain and the untitled notes card. Show the filter and gain settings as labels until 8.2. Ctrl+0 resets the view and leaves the graph where the user moved it.

Test transforms, clipping, selection, stacking, preview, cancellation and the application's response to edits. Exercise selection, captured drags, middle-button pan, pointer-anchored zoom, reset, idle and exit natively on Linux and Windows. Rerun the affected capture and wheel checks. On both hosts compare the result with dfx and judge link selection without hover, zoom sensitivity and readability at low zoom. Run one Terminus review on the integrated candidate after Linux validation.

### Stage 8.2: controls and connections

Start with the [accepted 8.1 graph](../../evidence/example-ports/stage-8.md). Michael found link selection without hover, one notch per zoom level and the 25% overview usable. Keep those choices while adding controls and connections.

#### References for 8.2

- In `../dfx/examples/dfx_example_nodecanvas/main.go` at `92848de`, Filter has Cutoff and Resonance sliders and Gain has Level. Below 100% the example substitutes value labels. Pins remain available at every zoom. A connection drag can start at either end. The canvas reports the output and input in that order and the example rejects duplicates.
- In `../baab/studio/visualSystemEditor.go` at `b48e769`, an expanded node draws its controls at 100% and above. A control can run an application command that changes the node's pins. The editor reads pins after controls and connections after all nodes. It can replace an existing connection on a single-input port as one undoable command.
- In `../patchbay/internal/ui/canvas.go` at `5c5d8fa`, the canvas maps the two pins to port serials and sends the application a request. The next drawing shows the connections reported by the model. The node body needs no interactive controls.

#### Decision 1: embedded controls

Michael approved `Node.Controls(func(*Frame))` on 2026-12-31. Call the body once, synchronously, where it appears in the node declaration. It uses ordinary controls, rows and columns. A helper that draws controls on a `*ui.Frame` can also draw them inside a node.

```go
func (d *demo) drawGain(n *ui.Node) {
    n.Title("Gain")
    if n.Zoom() >= 1 {
        n.Controls(func(f *ui.Frame) {
            if v, changed := f.Slider("level", "Level", d.level, 0, 1); changed {
                d.level = v
            }
        })
    } else {
        n.Label(fmt.Sprintf("Level: %.2f", d.level))
    }
    n.Input("gain.in", "Input")
    n.Input("gain.side", "Sidechain")
    n.Output("gain.out", "Output")
}
```

Within a canvas key and instance, scope control keys by [node identity](#decision-3-graph-identity). Two nodes can both use `"level"`, and raising one preserves its controls' identities. Replacing the canvas instance removes its controls. Control edits reach the application through their usual return values, so a command can change which pins the application declares next. `GraphEdits` remains for graph gestures. Leave complex nested containers for a demonstrated need.

#### Decision 2: layout and zoom

Michael approved `func (n *Node) Zoom() float64` on 2026-12-31. It returns the zoom used for this graph declaration, with 1 meaning 100%. The application decides which controls and labels to declare at each zoom. The example follows dfx by showing sliders at 100% and above and value labels below 100%. It declares the pins at every zoom. Another application can keep a large toggle interactive at 80%.

The framework measures the declared content and sizes the node around it. Use ordinary layout values in canvas units. The framework applies graph zoom and display scale to the controls, spacing and text, and uses the displayed geometry for input. Applications need no scaling calculations.

#### Decision 3: input ownership

Michael approved trying dfx's control precedence with a zoom hold on 2026-12-31. Search nodes front to back for a left press. On each node check controls, then pin press radii, then the node face before continuing to the next node. As in dfx, a front pin's reach extends beyond its node face and takes the press even over a rear slider. A covered control cannot receive a press or wheel movement through a nearer node.

| Gesture | Over a slider field | Over the node background |
| --- | --- | --- |
| Left press | Raise the node and give the press to the slider. Graph selection stays put. | Raise and select the node. |
| Left drag | Adjust the slider. | Move the node. |
| Middle drag | Pan. | Pan. |
| Plain wheel | Adjust the slider. | No canvas action. |
| Ctrl+wheel | Adjust the slider at ten times the usual step. | Zoom around the pointer. |
| Alt+wheel | Adjust the slider at a tenth of the usual step. | No canvas action. |

An embedded control keeps its ordinary hit area, focus, Tab traversal and keyboard behavior. Full coverage counts as full clipping for the pointer and for closing an open combo. Tab and keyboard edits go by what scrolling can reveal, less what nearer nodes cover. A partly visible combo keeps its list and the list's ordinary input priority.

The first drag owns the pointer through release or cancellation, including outside the node and over another node. An armed button or checkbox consumes the release but activates only over its visible, uncovered area. `SetView` cancels pointer gestures on embedded controls in that canvas and leaves reported edits intact.

Ignore wheel input during a drag. A slider at a limit still consumes its notch. When a wheel event changes the zoom level, the view runs before the next queued input so pointer and keyboard targets reflect the new layout.

Keep the [scroll area's wheel hold](../current/ui.md#scroll-areas). Apply the same convention to continued Ctrl+wheel after the canvas starts zooming. For example, start at 80% over Gain's value label. As the view reaches 100%, the slider appears under the pointer. The next Ctrl+wheel notch should reach 110% with the gain unchanged. The canvas keeps those zoom events until the pointer moves more than six logical units from the start or a button is pressed. There is no timeout. After moving onto the slider beyond that distance, Ctrl+wheel adjusts the gain again.

#### Decision 4: pin targeting and connection gestures

Michael approved dfx's target sizes and connection gesture on 2026-12-31. Keep the drawn pin radius at five canvas units. Measure the press radius (10), drag threshold (6) and snap radius (24) in logical screen units so the targets remain usable when zoomed out.

A left press on an input or output pin raises its node and leaves selection alone. A click ends there. The starting pin keeps its ID and direction from the press. Removing it or changing its direction cancels the gesture. After the pointer travels more than six units from the press, draw a bright curved preview from the starting pin to the pointer. Snap the free end to the nearest visible pin of the opposite direction within 24 units and highlight that pin. Resolve the snap on each redraw, even when the graph changes under a stationary pointer. Release on a snapped target requests one connection. Releasing without a target or pressing Escape cancels the preview.

Only visible pins are eligible for pressing and snapping. Snapping also requires the pointer inside the visible canvas. Outside it, the drag continues with an unsnapped, clipped preview and release requests nothing. In dfx, snapping searches even pins covered by another node. Keep pin highlighting to the gesture in 8.2 and judge the need for idle hover during the audition. The canvas checks direction. The application decides type compatibility, duplicate handling, connection limits and whether to allow a connection within a node.

#### Decision 5: connection requests

Michael approved dfx's connection result on 2026-12-31. Add `LinkCreated *LinkCreate` to [`GraphEdits`](#decision-4-returning-graph-edits).

```go
type LinkCreate struct {
    FromPin any // output
    ToPin   any // input
}
```

Report the request once on release, with the output first whichever way the user dragged. Both pins must still be declared on their respective sides. Otherwise `LinkCreated` is nil. The application can use the original IDs directly.

```go
if link := edits.LinkCreated; link != nil {
    d.connect(link.FromPin, link.ToPin)
}
```

The application validates the request, assigns any new link its ID and declares the links it wants shown. Use the [existing follow-up frame](#decision-5-showing-applied-edits) to show its response. An application waiting on an external model can keep drawing the observed graph until that model changes. Leave compatibility checks, replacement and pending state to the application.

#### Decision 6: example and validation

Michael approved extending [the node canvas example](../../examples/dfx2_example_nodecanvas/README.md) in place on 2026-12-31. Keep the five nodes and four initial connections. At 100% zoom and above, replace the three value labels with ordinary sliders using dfx's ranges and starting values. Below 100%, show the current values in the labels. Leave Source, Meter and Notes as they are.

| Node | Slider | Range | Initial value |
| --- | --- | --- | --- |
| Filter | Cutoff | 20–20,000 | 1200 |
| Filter | Resonance | 0–1 | 0.30 |
| Gain | Level | 0–1 | 0.80 |

Every input starts connected. Let several outputs feed an input and reject duplicate output/input pairs, as dfx's example does. Report both outcomes on stdout. New links behave like the original four, including selection and following moved nodes. Ctrl+0 resets only the view. Deletion and undo wait for [8.3](#decision-1-scope-and-ownership).

Extend the Linux and Windows node canvas drivers, preserving the 8.1 checks. Exercise embedded slider input and stacking, the zoom hold, connection drags in both directions, snapping, cancellation, duplicate rejection and moving a connected node. Use focused tests for the remaining rules and rerun the workspace slider and fader gallery regressions. Run one integrated Terminus review after Linux validation. On both hosts, judge the zoom hold, target sizes and whether pins need a hover cue before a drag. The [8.2 work order](example-ports-nodecanvas-controls-work-order.md) gives the checks and handoff.

## Review, evidence and completion

Write a stage work order only after its interaction decisions and API sketch are settled. Each order identifies ordinary-use checks, native changes and the Linux/Windows hands-on steps. Reuse the existing tools; introduce automation only where it gives meaningful evidence for new behavior.

Use focused tests and the calibrated project review. Do not make exhaustive repetition, mutation campaigns or a clean verdict at any scope the goal. Material defects in the stage need disposition; unrelated or already accepted limits stay separate. Shared framework changes receive the affected regression checks, not every historical matrix by default.

Keep evidence in `evidence/example-ports/stage-N.md`, distinguishing modeled, automated native and operator reports. Each example gets a README and the existing `make` installation/clean integration. Windows cross-builds do not substitute for native interaction. Michael commits and accepts stages. Canon changes need deliberate review; this draft authorizes none.

Keep the completed first-pass records and plan available while this design develops. Update stale status without rewriting historical evidence. After this second pass, reassess the read-only parallel Sessionmixer frontend using the controls exercised here. Device integration does not start as part of these ports.
