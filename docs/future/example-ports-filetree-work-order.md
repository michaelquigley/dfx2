# Example ports stage 6: file tree work order

Approved by Michael on 2026-12-15 and `ready_to_build` after [plan review](#plan-review-status). Built on Linux the same day; the [stage record](../../evidence/example-ports/stage-6.md) has the results and what remains. The [stage 6 design](example-ports-extended.md#stage-6-file-tree) records the nine approved decisions with their reasons and rejected alternatives. This order is the build contract; where it adds something the decisions do not say, [Details settled here](#details-settled-here) lists it.

## Outcome and reference

Build `examples/dfx2_example_filetree` and the reusable pieces it needs:

- `Frame.Scroll` and `Frame.ScrollXY`, scroll areas for ordinary content, with scrollbars and wheel routing;
- `Frame.Tree`, a tree over application-owned nodes;
- sideways wheel movement, native double-click and Enter in the platform input contract.

Also restore sideways scrolling to `examples/dfx2_example_faders`.

Work in two phases. Phase 1 is scrolling and the fader gallery. Phase 2 is the tree and its example. One Terminus review covers the integrated candidate.

Follow dfx at `92848de`. Read `../dfx/fileTree.go`, `style.go`, `fader.go`, `examples/dfx_example_filetree/main.go` and the `FaderBank` child in `examples/dfx_example_mixer/main.go`. For real use, read `hiveBrowser.go` and `libraryLens.go` in `../baab/studio`.

- **Keep from dfx:**
  - nodes built first, then one configured tree with its callbacks;
  - a separate disclosure arrow, selection on press and activation on double-click;
  - double-clicking a branch toggles it and calls back;
  - the Faceplate scrollbar and the 70-unit wheel step;
  - explicit scroll areas below fixed headers.
- **Change from dfx:**
  - selection, expansion and scroll position belong to the application;
  - one consumer for each wheel event, and no fader edits from scrolling past;
  - full-width rows with no dead space, and highlighted branches;
  - built-in keyboard navigation;
  - dash panels clip instead of scrolling themselves;
  - one bad folder no longer fails the whole tree.

Read AGENTS.md, `docs/current/ui.md`, `docs/current/runtime.md` and the latest journal. The platform layer must not import UI types. Production code stays cgo-free, and native callbacks remain a fixed process-wide set. Keep accepted deferrals deferred, including Win32 keyboard/pointer ordering and the lost first scroll after motion on XWayland.

Out of scope:

- virtualization, node providers and change tracking;
- filesystem watching, editing, reading on expansion and changing directory while running;
- multiple selection, drag and drop, inline rename and node icons;
- typing to find a row, and focusing a control from code;
- keyboard scrolling of areas without controls;
- animated scrolling, overlay bars, repeated paging while a track is held, and scroll configuration;
- performance gates.

## Public surface

```go
// Scroll is a scroll position, in logical units from the content's top left.
type Scroll struct{ X, Y float64 }

func (f *Frame) Scroll(key string, layout Layout, s *Scroll, body func(*Frame))   // vertical
func (f *Frame) ScrollXY(key string, layout Layout, s *Scroll, body func(*Frame)) // both ways

// TreeNode is one node of application-owned data.
type TreeNode struct {
    ID       string // unique within the tree, never displayed
    Label    string
    Children []*TreeNode
    Branch   bool // a branch even with no children
}

func (n *TreeNode) IsBranch() bool // n.Branch || len(n.Children) > 0

// Tree is a tree's data and interaction state. The application owns it.
type Tree struct {
    Roots      []*TreeNode
    Selected   string          // node ID; empty means none
    Expanded   map[string]bool // by node ID; nil means none
    Scroll     Scroll
    OnSelect   func(*TreeNode)
    OnActivate func(*TreeNode)
    // plus an unexported pending Reveal
}

func (t *Tree) Node(id string) *TreeNode // anywhere in the hierarchy, or nil
func (t *Tree) Reveal(id string)

func (f *Frame) Tree(key string, layout Layout, t *Tree)
```

**When state is read.** A recorded area or tree reads its struct when it is called, as every control does. A view that changes one after recording it calls `Invalidate` for a follow-up frame.

**When state is written.** User input goes to the `*Scroll` or `*Tree` recorded in the last completed frame. The framework writes `Scroll`, `Selected` and `Expanded`, and nothing else the application owns.

**Validation.** Like other programmer mistakes, these panic:

- an empty or duplicate key, an invalid `Layout`, or a nil body, `*Scroll` or `*Tree`;
- NaN in a position. Infinity clamps like any other large value;
- a nil node, or an empty or duplicate ID, anywhere in the expanded hierarchy, including rows scrolled out of view. Descendants of a closed branch go unchecked until it opens.

`Gap` does not apply to a tree. Document that rather than reusing it.

## Phase 1: scrolling and the fader gallery

### Layout

The body is a column, and `key` scopes its controls. A scroll area is not an action region. `Padding` and `Gap` belong to the content, so padding scrolls; every other `Layout` field sizes the area.

- **Implicit fill.** If the area's `Layout` gives no size along its container's main axis (`Width` or `Height`, its maximum, or `Flex`), treat it as `Flex: 1`. A minimum alone does not count as a size.
- **Offered a bounded length,** the area takes it, within its own limits. Offered an unbounded one, it takes its content's size up to its maximum. So `MaxHeight` in a column grows and then scrolls, and an unsized area inside another takes its full height and leaves the scrolling to the outer one.
- **`Scroll`** offers its body the width left after the padding and a right-hand lane, which is always reserved, and unbounded height.
- **`ScrollXY`** offers unbounded room both ways and shows each bar only when that axis overflows. One bar's lane can make the other axis overflow; resolve that without measuring the content again. On an axis sized by its content, add the other bar's lane.

Each node is still solved once a frame. A body is evaluated and measured in full.

### Position

- The **stored** position is the application's. The **displayed** one is the stored one clamped to the content. Clamp for display only and never rewrite the stored value, so a filtered list returns to its place when the filter clears.
- Hit testing and limits come from the last completed layout. The starting value is the current stored one, clamped to those limits, so several events in one evaluation add up: two notches queued together travel two notches.
- Treat each axis on its own. Input writes only the axis it moves, clamped, and writes nothing if that axis would not move. So scrolling sideways while a filter shortens the list does not lose the stored `Y`. Reveals follow the same rule.
- Place content on whole physical pixels.

Wheel and scrollbar writes are immediate, before the view. They do not join the one-edit-per-evaluation deferral.

### Scrollbars

| Part | Value |
| --- | --- |
| Lane | 12 units, blank, with no trough |
| Thumb | 8 units wide, centered, radius 2; a 25% mix of foreground into background, or the pressed-button blue while dragged |
| Thumb length | The viewport's share of the content, at least 24 units, capped by the track |
| Corner between two bars | Empty |

- **Pressing the thumb** anywhere across its 12-unit lane takes capture and anchors at the displayed position. Motion keeps the grab offset. Returning to the press coordinate restores the anchor exactly, including when only the release reports the return. A press and release without movement writes nothing.
- **Pressing the track** beyond the thumb moves 90% of the viewport toward the pointer, once.
- **Focus** is left alone by both. A bar is not a Tab stop. A blank lane is ordinary background.
- **Priority.** A press tries controls, then bars, then dash gutters, then region backgrounds.
- **Cancellation** follows the gutters: native focus loss, capture loss, Tab, queue overflow, or the area leaving the view or no longer needing that bar. Positions already written stay.

### Wheel routing

Add `ScrollX float64` to `platform.Input`, in notches, positive right. `Scroll` stays vertical, positive up.

- **GTK:** take both smooth deltas and the discrete left and right steps. Keep dropping emulated duplicates and stop events.
- **Win32:** handle `WM_MOUSEHWHEEL` beside `WM_MOUSEWHEEL`, with the same coordinate and modifier rules. Positive is already to the right.

Choose one axis for each event. Take the larger movement, vertical on a tie. With Shift held, vertical movement becomes sideways, and wheel down moves right; native sideways movement stays sideways.

| Event | Goes to |
| --- | --- |
| Vertical, over a fader, no hold | The fader, even at its limit, with Control and Alt as today |
| Any other event with Control or Alt held | Nothing |
| Everything else | The innermost area under the pointer whose content overflows on that axis, even at its end |

An area includes its lanes. A notch moves 70 units, or two thirds of the viewport if that is less, and fractions move in proportion. The wheel never moves focus and is ignored during any pointer gesture. Shift+wheel no longer edits a fader; `TestWheelDirectionModifiersAndFractions` changes with it.

**The hold.** When no hold is active and a wheel event moves an area, that area holds the wheel from that pointer position. The holder and the position then stay as they are until the hold ends. An enclosing area that scrolls meanwhile does not take the hold over, and further events do not move its starting point.

- Until it ends, route every wheel event from the held area outward for the axis it asks for, never to a fader. Control and Alt events do nothing.
- It ends when a wheel event arrives more than 6 units away in a straight line; route that event afresh. It also ends on any pointer press, native focus loss, or the area leaving the view.
- There is no timeout.

### Controls scrolled out of view

Distinguish a control hidden **only by scrolling** from one clipped in the ordinary way. A control inside an area is reachable if scrolling that area, and the areas around it, would show any of it. Outside every area, reachable means visible, and stage 1 to 5 behavior does not change.

Assume an area fits the container around it. If a smaller container cuts an area off, revealing may leave a control hidden behind that edge; record it as a limit.

| Use | Requires |
| --- | --- |
| Pointer and wheel hit testing, arming Space | Visible |
| Tab, Shift+Tab and entry from a region background | Reachable |
| Keeping an action region active from a focused control | Reachable, and the region itself visible |

- **Tab** focuses the control and requests a reveal.
- **A key the focused control would use,** while the control is hidden only by scrolling, only requests a reveal. Consume the rest of that key's gesture: held repeats until a fresh press, and the release. It runs no shortcut. A key the control would not use goes to shortcuts as usual.
- **A partly visible control** behaves normally, and pressing it does not scroll.
- An armed Space press is still canceled when its control leaves view.

**Reveal requests.** Apply a request in the same frame, after the layout is solved and before content is placed and painted. A view that displays the raw position sees the change on its next evaluation. Scroll each enclosing area, innermost first, by the least movement that shows the target where the inner areas have left it; if it does not fit, show its start. Drop the request if its target is not in the layout. A later pointer press in the same batch also drops a request raised by input, so what was pressed does not move before the release. While a request raised by input is pending, the next key press waits for the following frame, because whether its target is in view is not yet known. That is the only kind that holds back keys: a waiting `Tree.Reveal` never does. Raise requests only for targets inside an area, so Tab elsewhere keeps its current timing.

### Fader gallery

Wrap the existing row, and nothing else, in a scroll area. The instructions stay above it.

```go
f.ScrollXY("bank", ui.Layout{}, &b.scroll, func(f *ui.Frame) {
    f.Row(ui.Layout{Gap: 16}, b.strips)
})
```

At its starting size everything fits and no bar shows, as today. Narrowing the window shows the sideways bar; shortening it shows the vertical one. Update the instruction label and README for Shift+wheel and for resizing the window to see scrolling.

### Phase 1 checks

Use focused tests that combine related checks.

- **Layout.**
  - Implicit fill in a row and a column, explicit sizes, `MaxHeight` growing and then scrolling, and an unsized area inside another.
  - A vertical area's text wraps to the same width whether or not its content overflows.
  - `ScrollXY` with neither, either and both bars, including the case where one lane causes the other.
  - Scales 1.25 and 2. Panics for NaN and nil.
- **Position.** Clamped for display without being rewritten; restored when content grows back, including after a wheel step, a thumb drag and a reveal on the other axis; infinity shows the end and follows growth; kept while the area is out of the view.
- **Scrollbars.** Thumb length at both limits; grab offset across the full lane; exact return, including by release alone; a click that preserves a stored position past the end; paging; focus unchanged; each cancellation.
- **Wheel.**
  - Every row of decision 5's table.
  - The regression Michael asked for: scroll past several faders, let several seconds pass on the test clock, then continue without moving the pointer. No fader changes.
  - Reversing, pressing and releasing Shift, and Control and Alt during a hold; the 6-unit limit, including a slow drift past it; each way a hold ends. In a sideways bank inside a vertical page, Shift+wheel, plain wheel and Shift+wheel again from one position move the bank, the page and the bank.
  - The viewport cap, fractions, a diagonal event and a notch at the end. Two notches in one evaluation travel as far as two in separate ones.
- **Keyboard.** Tab and Shift+Tab reveal through nested areas. A focused control scrolled away keeps focus and its region, until the region is out of view; a chord bound in that region and an enclosing one then reaches the enclosing one, and the inner one again once it is back in view. Arrows and Space only reveal, with repeats and release consumed; the next press acts. Tab then Space queued together activates the button. Tab to a scrolled-out button, then a press on a visible one, queued together: nothing scrolls and the release activates the visible one. Ordinary clipping outside areas is unchanged.
- **Backends, modeled.** GTK deltas, discrete left and right, emulated and stop events. Win32 sign, screen coordinates at 192 DPI and modifiers for `WM_MOUSEHWHEEL`.

Then run the gallery natively on Wayland and XWayland, as described under [Native checks](#native-checks). Report the results to Michael with the gallery ready to try. Continue to phase 2 unless he or the results raise a scrolling problem.

## Phase 2: the tree and its example

### Recording and rows

`Frame.Tree` walks the expanded hierarchy once, validates it, and records the rows, the selection, the position and any pending `Reveal`. Recording takes the request out of the `Tree`, so one made later in the same view waits for the next frame instead of being cleared with this one. The tree is one control in the window: one identity, one focus and one Tab stop. It scrolls both ways, using phase 1's area.

| Part | Value |
| --- | --- |
| Row | 22 units high, the same whole number of pixels for every row, with no gaps |
| Indent | 16 units a level |
| Arrow box | 20 units, for branches, including empty ones. Leaves leave it blank, so labels align |
| Arrow | A chevron from two existing lines: right when closed, down when open |
| Highlight | The viewport's full width; a 35% mix of accent into background when keys go to this tree, otherwise the button-face gray |

A label stays on one line. Keys go to the tree when it has focus and its window has native focus.

**Text.** Measure each expanded label once and remember its width with the label text and display scale, so a change of either measures again. Shape and draw only rows in view. Do not keep widths indefinitely for rows that are gone.

### Pointer

Everything happens on a left press. Shift and Control change nothing; other buttons do nothing.

| Press on | Single | Double |
| --- | --- | --- |
| Arrow box of a branch | Toggles; no selection, no callback | Toggles twice |
| Leaf row | Selects | Calls `OnActivate` |
| Rest of a branch row | Selects; does not toggle | Toggles, then calls `OnActivate` |
| Blank space | Focuses the tree only | Nothing |

Every one of these presses focuses the tree. Pressing a partly visible row does not scroll. The press takes no drag.

**Double-click.** Add a `DoubleClick` input kind, for the left button, delivered after the second ordinary `PointerDown`.

- **GTK** reports `GDK_2BUTTON_PRESS`, which the backend drops today.
- **Win32** adds `CS_DBLCLKS` to the window class. The double-click message then replaces the second press, so the backend supplies that press for all three buttons, with the same delivery, capture and cursor handling as an ordinary one. Only the left button adds a `DoubleClick`.
- **The tree** activates only if the last two left presses hit the same tree, the same node ID and the row body. Use those recorded presses; do not hit-test the double-click itself. An arrow press never counts.

### Selection, expansion and callbacks

- Resolve each event's node ID against the current data, and drop the event if the node is gone.
- `Selected` is written before `OnSelect`, which runs only when user input changes it. Selecting the selected row again does nothing.
- Opening sets `Expanded[id]`, allocating the map if needed. Closing deletes the entry.
- Closing a branch over the selection changes neither `Selected` nor calls `OnSelect`.
- A missing selection keeps its value and highlights nothing.

Callbacks follow stage 4's handler rules: on the UI thread, outside the view and before it, at most one an evaluation, with later input left for the next. Every press on a row, every double-click and every key the tree takes waits while an earlier edit or activation has not reached the view. Decide that before anything else, including whether the input would change anything, because the view may be about to change the selection or the nodes. Otherwise a click on Remove followed by a click on another row would remove the wrong one. A press that waits keeps the node and the part of the row it hit, as a deferred wheel event keeps its fader.

Input still queued when a handler runs is matched against the next completed layout, as for every control today. Add nothing to change that.

### Keyboard

Deliver Enter, main and keypad, in `Input.Key` for every drawn window, with or without a registry. Document that `Repeat` is set on every `KeyDown`, as both backends already do. Buttons, checkboxes and faders still ignore Enter, so it goes on to shortcuts.

A focused tree always takes these keys when no modifier is held. Everything else, including any of them with a modifier, goes to shortcuts.

| Key | Effect |
| --- | --- |
| Up, Down | Select the previous or next shown row |
| Page Up, Page Down | Move by the whole rows in view, less one, and at least one |
| Home, End | Select the first or last shown row |
| Right | Open a closed branch; on an open one, select its first child |
| Left | Close an open branch; otherwise select the parent |
| Enter | Toggle a branch first, then call `OnActivate`. Once per fresh press |

Each key that selects requests a reveal of the new row. At either end nothing happens. Keys are ignored during a scrollbar drag.

| Selected row | Next key |
| --- | --- |
| Entirely out of view, or only its highlight in view | Up, Down, paging, Home and End work normally. Left, Right and Enter only reveal it, consuming their held repeats; a fresh press acts |
| Inside a closed branch | Selects the nearest shown ancestor, without toggling or activating it. Home and End work normally |
| None, or missing | Selects the first row, or the last for End. Enter does nothing |

**Only its highlight.** The highlight spans the tree, so it can show while the label and arrow are both scrolled off to the side. For Left, Right and Enter, a row is in view only if some part of its label, or of a branch's arrow box, is visible in the window. Any part is enough; do not measure how much can be read. The highlight and the focus ring do not change.

If the whole tree is scrolled out of an enclosing area, phase 1's rule applies: the first of these keys only reveals it.

### Focus and revealing

- **The target** of every reveal below is the row itself, first in the tree's own viewport and then in each enclosing area, by the least movement. A row already in view moves nothing. A tree taller than the area around it can show a row in its own viewport that is still out of sight. "In view" and "out of view" in this phase mean what is visible in the window, through every enclosing area.
- **Tab** focuses the tree and reveals the selected row if it is shown. It never selects a row or opens a branch. With no shown row, the target is the tree's viewport instead. A key that only brings back a tree scrolled out of view has the same targets.
- **The ring.** Draw the usual focus ring around the tree's viewport only when it has focus and no part of a selected row, highlight included, is in view. It dims without native focus, like the others.
- **Vertically,** show the row's full height. **Sideways,** what must show is the start of the label: its first 48 units, or all of a shorter one. If that is in view, nothing moves sideways, even if the arrow or the rest of the label is not. Otherwise move by the least amount that shows it together with the arrow box. The same holds in the tree and in each enclosing area.
- **`Reveal(id)`** opens the branches above the node at once, not the node itself, and scrolls the next time the tree is drawn. Centering is vertical only: if the row's full height already shows in the tree's own viewport, the tree does not move vertically; otherwise it places the row in the middle, as far as its scroll range allows. Sideways it follows the label rule above, so a long name that runs off the edge moves nothing. Enclosing areas then move by the least amount that shows the row. It is one-shot and ignores an unknown ID. It waits only while the view leaves the tree out, without delaying any input. A recorded tree that is scrolled entirely out of the window is revealed at once, through the areas around it. It never selects, focuses or calls back. If a key's reveal and a `Reveal` are both pending, `Reveal` wins.

### Example

`examples/dfx2_example_filetree [directory]`: an 800 × 600 window titled "File tree". The directory defaults to the current one. Read it before opening the window; if that fails, print the error and exit 1. Keep all filesystem code in the example, with `readTree` exactly as [decision 8](example-ports-extended.md#decision-8-the-examples-directory-reading) gives it.

```go
type explorer struct {
    dir          string // absolute
    tree         *ui.Tree
    opened       []string // node IDs, newest first
    openedScroll ui.Scroll
    message      string
    reading      bool
    window       *ui.Window
}

func (e *explorer) view(f *ui.Frame) {
    f.Row(ui.Layout{Gap: 10}, func(f *ui.Frame) {
        if f.Button("reload", "Reload") {
            e.reload()
        }
        f.Label(e.dir)
    })
    if e.message != "" {
        f.Label(e.message)
    }
    if len(e.tree.Roots) == 0 {
        f.Label("No folders, .go or .md files here.")
    }
    f.Row(ui.Layout{Flex: 1, Gap: 10}, func(f *ui.Frame) {
        f.Tree("files", ui.Layout{Flex: 2}, e.tree)
        f.Scroll("opened", ui.Layout{Flex: 1, Gap: 6}, &e.openedScroll, func(f *ui.Frame) {
            f.Label("Opened")
            for _, id := range e.opened {
                if f.Button(id, id) {
                    e.show(id)
                }
            }
        })
    })
    f.Label("Selected: " + e.tree.Selected)
}

// show selects a file and brings it into view.
func (e *explorer) show(id string) {
    e.tree.Selected = id
    e.tree.Reveal(id)
    _ = e.window.Invalidate() // this frame has already recorded the tree
}

// reload reads the directory again in the background, one read at a time. The
// current tree stays usable, and its selection, open folders and position
// carry over to the new nodes.
func (e *explorer) reload() {
    if e.reading {
        return
    }
    e.reading = e.window.Go("reload", func(context.Context) error {
        roots, err := readTree(e.dir, "")
        // Post refuses a closing window, where the result no longer matters,
        // and a full queue, which this example never fills.
        _ = e.window.Post(func() {
            e.reading, e.message = false, ""
            if err != nil {
                e.message = err.Error()
            } else {
                e.tree.Roots = roots
            }
            _ = e.window.Invalidate()
        })
        return nil // returning the error would end the application
    }) == nil
}
```

- **`OnSelect`** prints a line. **`OnActivate`** prints the full path and whether it is a folder. For a file it then puts the ID at the front of `opened` unless it is already listed. A folder needs nothing more, because the tree has toggled it.
- **Stdout.** Each selection, activation and finished reload prints one line, as in the earlier examples, so drivers can follow along. Toggling by the arrow prints nothing, which tells it apart from a folder's activation.
- **No registry.** Closing the window exits 0. Closing it during a scan exits when the scan finishes.

**README.** It includes:

- run instructions and prerequisites;
- the whole filter: folders plus `.go` and `.md` files, dot names skipped, folders kept even when nothing in them matches, links to folders not followed, unreadable folders marked;
- mouse and keyboard behavior, including what keys do when the selected row is not shown;
- what survives Reload, and why: IDs are paths, so a renamed file is a new node;
- Opened as a history: it keeps files that have since disappeared, and pressing one updates the "Selected" line but highlights nothing;
- a short "Differences from dfx" section;
- the hands-on checklist.

Add the example to the `make clean` list in the Makefile and the root README together.

### Phase 2 checks

- **Data.** Panics for nil nodes and for empty and duplicate IDs, in rows scrolled out of view but not under a closed branch. Selection and expansion follow IDs through replaced, reordered, removed and returned nodes. `Node` finds nodes under closed branches.
- **Pointer.**
  - Every cell of the press table, with `OnSelect` called once for a double-click on an unselected file.
  - No activation when the presses hit an arrow and then the body, two rows, or two trees, or when `OnSelect` replaced the nodes and the second press hit another ID.
  - Closing over the selection and reopening.
  - Shift and Control held.
- **Ordering.** A button activation followed by a tree press in one batch: the view sees the old selection with the activation. With A selected, an Opened button for B and then a press on row A end with A selected. A waiting press keeps its node through a layout change and is dropped if the node is gone.
- **Keyboard.** Both key tables; Enter held; a selected row with only its highlight showing, where Enter held reveals it without acting, a fresh Enter acts, and a partly visible label or arrow lets the first one act; Down then Enter queued together; keys with modifiers reaching shortcuts; the tree's plain keys not reaching them; keypad Enter; no registry attached.
- **Revealing.** Least movement; sideways only for the start of a label; `Reveal` centered, hidden, repeated and unknown, and moving nothing for a fully shown row with a long name; `Reveal` after the tree was recorded taking effect on the next frame, and two in consecutive evaluations, as from two quick Opened presses, both taking effect; a handler whose result shrinks the tree still leaves the selected row in view. A tree taller than the scroll area around it, with its selected row below that area's viewport: Tab, a reveal-only key and `Reveal` each bring the row into the window.
- **Idle.** A settled tree and a settled area request no further frames.
- **Focus.** The ring with no selection, and with a selection that is hidden, scrolled away or missing. The gray row in an inactive window. Tab selecting and opening nothing.
- **Scale.** At 125%, End shows the last row of a tall tree in full, and pressing it selects it.
- **Text.** Rows out of view are not shaped again. A label changed under the same ID and a changed scale are measured again.
- **Backends, modeled.** GTK double-click order. Win32 double-click messages for all three buttons: one press each, capture for the left, and a `DoubleClick` only for the left. Enter with and without a registry.
- **Example.** `readTree` on a temporary folder: filter, order, dot names, empty folders, a link loop and a broken link. On Linux, also an unreadable folder.

**Observations.** Record frame times for 100, 500 and 1,500 expanded rows in a 400 × 600 view, and the first frame after expanding them. They gate nothing.

## Native checks

Run the full no-cgo suite and vet, Windows vet and the examples' cross-build. A race check over `./ui` and the changed platform packages is enough.

**Linux.** Run inside the nested GNOME Shell from `synthetic-mixer/linux/controls_drive.py`, once on Wayland and once on XWayland, at scale 1, with screenshots at scale 2. Read operations from stdout and positions from compositor pixels.

- **Phase 1: the gallery.** Extend `evidence/example-ports/linux/wheel_drive.py`, updating its Shift case.
  - Narrow and shorten the window: each bar appears and goes.
  - Drag both thumbs, including off the bar and back; page both tracks.
  - Sideways movement by Shift+wheel, by discrete left and right steps and by continuous scrolling.
  - Start scrolling on a strip's label until its fader is under the pointer, pause, and continue. No readout changes. Move the pointer more than 6 units and the fader takes the wheel again. Repeat after sideways scrolling with Shift, ending with a fader under the pointer and releasing Shift without moving it.
- **Phase 2: the file tree.** Add `filetree_drive.py` with a generated folder: deep and wide branches, long names, enough rows to scroll, and each `readTree` case.
  - Every press in the table, and each key.
  - Main and keypad Enter, and Enter held.
  - Reload after adding, renaming and removing files, with selection, open folders and position checked.
  - Opened entries revealing files in closed branches.
  - Idle once settled: at most one processor tick over three seconds, as in the earlier drivers. A window that kept evaluating would exceed it.

**Windows.** The Windows implementer runs native tests and vet, and extends the `SendInput` drivers for the same operations. Also check:

- the direction of `WM_MOUSEHWHEEL`;
- two quick clicks on a button counting twice, with `CS_DBLCLKS` now set;
- a double press on a fader's thumb that becomes a drag, keeping capture outside the window.

**Regressions.** Wheel, press and key handling change underneath existing controls. Rerun the mixer controls driver (`--no-text`), the dash driver and the wheel driver on both hosts; on Windows the wheel driver is `altwheel`. Do not repeat the browser or lifetime archives.

## Hands-on checklist

For Michael, on each host. Use a touchpad for sideways scrolling if one is available.

**Fader gallery**

1. Narrow the window until the sideways bar appears. Shift+wheel over a fader moves the bank; stop with a fader under the pointer. Release Shift and, without moving the pointer, scroll on: no readout changes. Move the pointer more than 6 units and scroll over a fader: it moves.
2. Shorten the window. Start scrolling on a strip's label. When its fader slides under the pointer, pause, then scroll on: no readout changes. Move the pointer more than 6 units, still over the fader, and scroll: it moves.
3. Drag each bar, including away from it and back. Press beside the thumb to page.
4. Tab to a fader that is scrolled out of view: it scrolls in. Scroll it away again and press Up: it comes back without changing. Press Up again: it moves.

**File tree,** run on the dfx2 repository

1. Open folders by their arrows; nothing is selected. Click rows: files and folders both highlight. Double-click a folder and a file.
2. Close a folder over the selected file, then reopen it: the highlight returns.
3. Walk the tree with the arrows, Page Up and Page Down, Home and End. Press Enter on a folder and on a file, with each Enter key. Hold Enter: it acts once.
4. Scroll the selected row away and press Enter: it comes back without opening. Press Enter again.
5. Tab between the tree and the Opened list. The row turns gray when focus leaves.
6. Open several files, then collapse their folders. Press an entry in Opened: its file is selected and shown.
7. Add and delete a file outside the program, then press Reload. Selection, open folders and position stay.
8. Open enough folders to make the tree long. Say whether scrolling or stepping feels slow.
9. Leave the window alone: it stays idle. Close it: it exits 0.

## Details settled here

The nine decisions left these open, and Michael approved them with this order. They follow from how the existing code queues input and lays out frames.

1. **Reveals are applied after layout, not before the view.** The wheel and scrollbars write the position before the view runs. A reveal needs this frame's sizes: an `OnSelect` that shows a details panel can shrink the tree and hide the row just selected. Decision 3 now records this.
2. **The next key press waits for a reveal raised by input.** Otherwise Down then Enter, queued together, would judge the new row out of view and lose the Enter.
3. **Tree input waits for an unseen edit or activation,** so a button acts on the selection the user saw.
4. **Shortcuts from a scrolled-away control** start at the innermost enclosing region that is still visible. If none is, stage 4 and 5's unfocused routing applies.
5. **`Reveal` also scrolls enclosing areas,** so it works for a tree inside a larger scrolling page.

## Evidence

Keep `evidence/example-ports/stage-6.md` compact, distinguishing modeled tests, automated native runs and operator reports. It records:

- the candidate revision and binary hashes;
- host details;
- test, suite and regression results for each phase;
- the native driver summaries with captures;
- the frame-time observations;
- Michael's hands-on reports;
- known limits:
  - no keyboard scrolling without controls;
  - the system's lines-per-notch setting is ignored;
  - scroll bodies are measured in full;
  - an area cut off by a smaller container may keep a revealed control hidden;
  - a click queued behind a handler that moves rows selects by the new layout;
- the Windows handoff, with a section for Windows results.

Update `docs/current/ui.md` and `runtime.md` only for implemented behavior, including stage 2's Shift+wheel rule.

## Review and handoff

Once authorized, implement stage 6 only, in the two phases. Run one Terminus stage review of the integrated candidate, with the calibrated project canon, once both phases work on Linux. Present material findings for disposition one at a time. Do not chase unrelated hardening or reopen accepted deferrals. A change to auditioned behavior needs the affected check, not every historical matrix.

Michael's Linux hands-on pass precedes his candidate commit and the Windows transfer. Return for acceptance after both hosts. Agents do not commit or push. This order authorizes no canon changes and no work on workspace, nodecanvas or Sessionmixer.

## Plan review status

Michael approved the order on 2026-12-15, before review. Mercurius `s_YNdoT06KgF2r` then ran nine rounds the same day. The first eight returned `needs_changes`.

- **Clarified:** which area holds a wheel movement, when a scroll position is written, when a pending `Reveal` takes effect, and that a row or control already in view moves nothing.
- **Decided by Michael:** when the selected row's label and arrow are both scrolled out sideways, Left, Right and Enter first reveal them. Clicks queued behind a handler keep today's behavior.
- **Withdrawn in round 7:** rules added in rounds 2 to 6 for a scroll area cut off by a smaller container. Neither example has one, and Michael cautioned against over-building, so the order records it as a limit.
- **Round 8:** `Reveal` centers vertically only.

Round 9 returned `ready_to_build` with no concerns or questions. Its one advisory is reflected above in the phase 1 keyboard check. This was a plan review. Implementation status is at the top.
