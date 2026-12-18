# Example ports stage 7.2 — text entry and editing

Completed. Michael accepted [stage 7.2](../../evidence/example-ports/stage-7.md#stage-72-text-entry-and-editing) on 2026-12-18 with the recorded limits and [review dispositions](../../evidence/example-ports/stage-7.md#review-status-72). This order preserves the [eleven decisions](example-ports-extended.md#stage-72-text-entry-and-editing) and [Mercurius review](#review-evidence-and-handoff) (`ready_to_build`, round 11). See [Text fields](../current/ui.md#text-fields) for the implemented contract, including how the application accepts, transforms or rejects a draft.

## Outcome and build order

In the existing [workspace example](../../examples/dfx2_example_workspace/README.md), type a username, undo a mistake, press Enter to apply it, then switch to Editor. Edit several lines, paste code from another application and scroll away to read. Escape followed by Ctrl+2 should take you to Viewer. Returning to Editor should show your edits.

The work was planned in two phases.

1. Build the shared editor, native text and clipboard paths, single-line controls and Settings. Try typing, submitting, pasting and suppressing application shortcuts in Settings on Linux. Report any problem that changes the design before building on it. Otherwise continue.
2. Extend the same editor to multiline text and scrolling. Finish the workspace, tests and native Linux runs. Review the integrated candidate once with Terminus.

Read [AGENTS.md](../../AGENTS.md), the latest journal, [UI behavior](../current/ui.md) and [runtime](../current/runtime.md). Follow `../dfx` at `92848de`, especially `controls.go`, `app.go` and `examples/dfx_example_workspace/main.go`. See `../baab/studio` at `b48e769` for live search in `libraryLens.go`, submission in `nodeInspector.go` and both together in `nodeRegistry.go`.

Keep production builds cgo-free. Use the existing GTK 3 and Win32 backends and the shared Go renderer. Keep platform types independent of `ui`. Create a fixed set of permanent purego callbacks once and route by numeric IDs. Native notifications never run a view or application handler.

Leave menus, sliders, custom drawing and type-to-search for later. Exclude syntax highlighting, a document model, soft wrapping, inline composition rendering, visual navigation across changes in text direction and public clipboard, cursor or history APIs. The accepted Win32 key/pointer ordering and XWayland first-notch limits remain separate.

## Public surface

Add three methods in `ui`.

```go
func (f *Frame) Input(key, label, value string) (text string, changed bool)
func (f *Frame) InputWithSubmit(key, label, value string) (text string, changed, submitted bool)
func (f *Frame) InputMultiline(key string, layout Layout, value string) (text string, changed bool)
```

Use the usual frame lifetime, scoped keys and layout validation. Labels are optional captions and never identify a control. The application owns the string and stores edits. Use the field's returned value for work in the same evaluation.

```go
// A live filter.
if query, changed := f.Input("search", "Search", m.query); changed {
    m.query = query
    m.filter(query)
}

// Settings. Enter can submit an unchanged draft.
name, changed, submitted := f.InputWithSubmit("username", "Username", d.draft)
if changed {
    d.draft = name
}
if submitted {
    d.username = name
}

// Editor. Draw statistics after accepting the edit.
if source, changed := f.InputMultiline("source", ui.Layout{Flex: 1}, d.source); changed {
    d.source = source
}
```

A text change reports `changed` once. Focus, selection, scrolling and unfinished composition alone report no change. Only a fresh Enter in `InputWithSubmit` reports `submitted`, once. Pasting, losing focus, Escape and Tab never submit.

The framework keeps caret, selection, scroll position and undo history per window and scoped field key. Preserve them across focus changes while the field remains present. Removing a field drops its state. A new field in another workspace view starts fresh even if it uses the same local key.

## Input and focus

Follow `ui/input.go`, `ui/region.go` and the [workspace rules](../current/ui.md#workspace). An open dropdown keeps exclusive input. Use existing focus rules for other controls, region backgrounds, scrollbars and dash gutters.

### Input order

These rules apply even when several events arrive before one frame.

1. **Route by focus.** Process the window's queue against the last completed layout. Route each event once using the focus left by earlier events. Ordinary typing follows that focus, even through an input context. Ignore it outside an editor. A departing workspace view receives no further keys or text.
2. **Let the view see earlier changes.** Let the view observe an edit, submission, button activation or view switch before handling input that depends on it. The final letter must reach the draft before Enter, and a shortcut after Enter must see the submitted name. Each frame consumes at least one event from any nonempty batch lent to it.
3. **Check the draft.** Start edits from the last displayed string. If the application supplies a value different from the field's last return, keep focus and use the replacement. Clear selection and local history, keep the caret on a valid boundary and cancel unfinished composition and paste. Discard stale edits and submissions. A replacement alone reports neither change nor submission. In particular, a stale single-line Enter neither submits nor leaves the field. Resolve this before routing the next shortcut.
4. **Keep composition with its original field and draft.** Give the input method first use of composition keys. A consumed key has no second effect. Cancel unfinished composition on loss of editing focus or draft replacement and ignore late results. When a click or traversal moves focus away, stop the old composition before filtering the next key. The backend can cancel on primary press or when the input method passes Tab or Shift+Tab through.
5. **Keep a paste in input order.** Hold all later keyboard and pointer input to controls in the requesting window until the paste resolves or is cancelled. A click cannot open a dropdown ahead of the paste. Keep processing the events below. Let completion wake the window without repeatedly lending blocked input to a frame. Shutdown never waits for the clipboard.

### Pending paste

Process the clipboard reply, Escape and native window focus loss in arrival order.

| First event | Result |
| --- | --- |
| Reply | Check the requesting field's draft even for an empty or failed read. If it still matches, resolve the paste and process waiting input before any later Escape or focus loss. In Username, Ctrl+V then Enter submits the resulting draft, unchanged if the read failed. |
| Escape | Cancel the paste and leave the editor. Subsequent shortcuts route normally. |
| Window focus loss | Cancel the paste and preserve the draft and control focus left by earlier input. |

Draft replacement, field removal and input cancellation also cancel a pending paste. Every cancellation ends the wait immediately. Discard the held input, including clicks, Enter and shortcuts, and ignore any late reply.

### Editing gestures

A click or Tab into a field starts editing immediately. Tab into a single-line field selects all. Tab into a multiline field returns to its previous caret, initially at the start. While editing, suppress all application shortcuts, including unhandled chords and window bindings such as Ctrl+R, Ctrl+2 and Ctrl+Q. Preserve system commands such as Alt+F4. Editor commands work without an action registry.

| Gesture | Result |
| --- | --- |
| Tab / Shift+Tab | Traverse forward / backward, including from multiline text |
| Enter or keypad Enter | End single-line editing, reporting submission only where requested. Insert a newline in multiline text |
| Escape | Cancel any pending paste, end editing immediately and keep the current text |
| Click / drag / double-click | Place caret / select from the press / select a word |
| Shift+click or Shift with a movement key | Extend from the selection anchor |
| Left / Right | Plain arrows collapse a selection to its logical start / end, with no extra step. Otherwise move one grapheme, or by word with Ctrl |
| Backspace / Delete | Remove selection, otherwise preceding / following grapheme, or by word with Ctrl |
| Home / End | Line start / end, or field start / end with Ctrl |
| Up / Down in multiline text | Move by line and remember the desired horizontal position across shorter lines |
| Page Up / Page Down in multiline text | Move by the visible line count less one, at least one line |
| Ctrl+A | Select the whole field |

Escape and single-line Enter return focus to the enclosing action region, or clear control focus outside a region. Escape followed by Ctrl+2 switches workspace views even in one batch.

On native focus loss hide the caret, end any drag and keep the resulting draft and control focus for the user's return. Input loss, capture loss and removal also cancel a drag.

## Host integration

Keep text commits, editing commands and shortcut symbols distinct and ordered through `internal/platform`, `internal/appcore` and `ui`. Copy native text into Go-owned storage before returning from the callback. One commit may contain several characters. Extend the private backend interface and fake backend as needed.

Enable ordinary text and editing commands when the last layout contains an editable field or a workspace with at least one view. Use the existing workspace region. This covers a switch to an unvisited view followed immediately by Tab and typing, without inspecting inactive views. Unbound typing may request a frame. The window stays idle without input. Other windows keep their existing key handling. Leave browser windows to their engines.

Text delivery is independent of `SetActionKeys`. Keep delivering enabled chords so the UI can suppress shortcuts in queue order. Only the focused editor owns native composition. Report its caret location from the last completed layout, accounting for scale and scrolling.

- **GTK 3.** Use a [GTK input context](https://docs.gtk.org/gtk3/class.IMContext.html) for the drawing area. Track focus, [filter press and release events](https://docs.gtk.org/gtk3/method.IMContext.filter_keypress.html), receive [committed strings](https://docs.gtk.org/gtk3/signal.IMContext.commit.html) and report the [caret location](https://docs.gtk.org/gtk3/method.IMContext.set_cursor_location.html) in client coordinates. Request [external composition feedback](https://docs.gtk.org/gtk3/method.IMContext.set_use_preedit.html). Availability depends on the input method. The commit signal carries both ordinary typing and composition results, so the callback alone cannot identify the target.
- **Win32.** Preserve keystroke order in both the ordinary pump and the pre-dispatch pass. When a letter is followed by Enter, deliver the letter's text to the shared queue before the Enter command, even though [`TranslateMessage`](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-translatemessage) posts the character separately. Use [Unicode character messages](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-char) and assemble UTF-16 surrogate pairs. Keep [composition display](https://learn.microsoft.com/en-us/windows/win32/intl/wm-ime-composition) with the default input method window and supply the [caret position](https://learn.microsoft.com/en-us/windows/win32/api/imm/nf-imm-immsetcompositionwindow). Insert each committed result once. Avoid also inserting control characters generated by editing keys or Ctrl chords.
- **Both.** Preserve AltGr and dead-key input. Give the text path a chance to receive printable characters before discarding unbound keys. Space inserts one space. Enter used to confirm a composition only confirms it.

**Accepted timing limit after Tab.** A dead key that starts a new composition before the backend learns the new focus may be missed. Ordinary typing must still work immediately, and a composition must never change the wrong field.

## Clipboard and undo

Use plain Unicode text on the system clipboard and follow the [pending paste rules](#pending-paste). Ctrl+C copies the selection. Ctrl+X removes it only after the clipboard accepts it. With no selection both leave field and clipboard alone. Ctrl+V replaces the selection or inserts at the caret in one edit. Queue the whole paste together. Empty, unavailable or non-text contents leave text and selection alone. Convert each CRLF, CR or LF to one line break. Paste line breaks and tabs as spaces in single-line fields. Multiline fields keep tabs and use LF. Leave Linux primary selection and middle-click paste out.

GTK's [asynchronous text request](https://docs.gtk.org/gtk3/method.Clipboard.request_text.html) avoids dispatching a [nested event loop](https://docs.gtk.org/gtk3/method.Clipboard.wait_for_text.html) during a frame. Use an operation that reports whether the clipboard accepted a cut, such as [setting text targets with data](https://docs.gtk.org/gtk3/method.Clipboard.set_with_data.html). On Windows use [Unicode clipboard text](https://learn.microsoft.com/en-us/windows/win32/dataxchg/standard-clipboard-formats) and check [ownership transfer](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setclipboarddata). Treat ordinary clipboard unavailability as a failed edit.

Ctrl+Z undoes and Ctrl+Shift+Z or Ctrl+Y redoes. Even an empty local history consumes the shortcut. Restore text, caret and selection, then report the change without submitting. Group consecutive typing within a word across frame boundaries. Moving the caret, changing selection or leaving the field ends the group. Each cut, paste or selection replacement is one edit. A fresh edit clears redo. Keep per-field limits on entry count and retained text modest. The application owns its command history and chooses when to issue a command from the draft.

## Layout, caret and scrolling

Use the existing go-text segmenter for grapheme and word boundaries. Keep caret placement and selection in shared code over the shaped text. Use the same positions for drawing and hit testing. A base letter and combining accent form one editing step. The letters of `fi` stay individually editable when drawn as a ligature. Use logical text order for Left and Right and preserve the renderer's bidirectional display.

Assume valid UTF-8, with no line breaks in single-line values and LF in multiline values. Display each multiline tab as four spaces and keep it as one editable character. Include trailing spaces, blank lines and the final empty line after a newline. `internal/text/wrap.go` drops the advance of trailing spaces for labels. Keep that label behavior. Preserve the existing text cache budgets and frame lifetime of borrowed lines. Own any geometry needed to interpret the next input.

- Single-line fields follow the combo's width of 200 logical units, clipped to available room, one button high with the optional caption to the right. Scroll horizontally to follow the caret. Leave wheel input to the parent.
- Size the multiline field with its layout. Only explicit line breaks start lines. Reuse the [scroll area](../current/ui.md#scroll-areas) behavior for both axes, including bars only on overflow, wheel routing and Shift+wheel. The field owns the scroll position.
- Scrolling within a field preserves caret and selection. The next edit or keyboard motion acts immediately and reveals the resulting caret. A selection drag beyond an edge scrolls while it can extend further. Stop requesting frames when the drag ends or reaches the limit.
- When an enclosing scroll area has hidden the entire field, Escape still exits immediately and Tab still traverses. The first editing gesture, including Enter, only reveals the field. Consume its repeats. A fresh Enter can then submit, leave the field or insert a newline as usual.
- For printable input to a fully hidden field, the committed string triggers the reveal. The preceding printable key-down alone does nothing. This also covers a commit with no preceding key event. Keep text and selection unchanged until the next fresh gesture.
- Use the normal UI font, inset text, focus outline and a thin steady caret. Hide the caret when inactive. Dim the focus outline on window focus loss. Use blue for selection and a distinct subdued gray while inactive. Add an internal I-beam cursor zone for the visible editable area, including blank space and excluding caption and bars. An open combo still owns the pointer. Resting in a field or moving over it without dragging needs no periodic frames.

## Workspace example

Keep the 800 × 600 window, selector, Viewer, view shortcuts and Ctrl+Q. Update the [README](../../examples/dfx2_example_workspace/README.md) and the sample's introductory comment.

- **Editor.** Store the Go sample as one editable string. Replace Line numbers with Show statistics, initially on. Put the multiline field between the checkbox and the optional status line. After accepting an edit, show the line count (one plus the number of LF characters) and byte count (`len`). Editor's Ctrl+R restores the checkbox only. It must never erase edits.
- **Settings.** Keep a username draft and a submitted username, both initially `user`. Use `InputWithSubmit` and show the submitted name below it. Enter applies the draft. Escape and Tab keep the draft available. Reset to defaults and Settings' Ctrl+R restore both names, Dark mode on and volume 50%. Draw Username immediately after the Reset button so it receives the reset draft in that evaluation. Keep the existing invalidation for controls above the button.
- **Switching.** Preserve the sample, statistics preference, both names and existing application values. Leaving a view drops its field history. Return to application shortcuts with Escape before switching by keyboard.

## Validation

### Focused tests

Exercise all three controls. Compare exact text, caret, selection and returned flags. Queue the events in each burst before one evaluation. Let the fake backend honor the previous frame's delivery settings.

| Interaction | Check |
| --- | --- |
| Focus and routing | In a window without a registry, Tab into plain `Input` and type. The first letter arrives once. In the workspace, Ctrl+2 is suppressed while editing. Escape then Ctrl+2 opens Viewer. |
| First visit | In a workspace without registries or a visible editor, switch by selector to an unvisited view, Tab and type a word in one burst. The whole word arrives once with shortcuts still off. |
| Submission | Queue the last letter, Enter and a bound shortcut. Its handler sees the complete submitted username once. Also check unchanged and held Enter, Tab, Escape, focus loss and multiline newline insertion. |
| Changed draft | Replace the draft targeted by a queued Enter followed by a shortcut. Focus stays in the replacement, with no submission or shortcut. From a nondefault name, Reset, Tab and `x` in one burst produce draft `x` and submitted name `user`. |
| Composition | Confirm a multi-character commit with Enter. Check one edit and no second effect. Cancel by clicking or Tabbing into another field or by replacing the draft. A late commit changes neither field. Fresh typing in the same burst reaches the focused field once. |
| Win32 | Model surrogate pairs and both pump paths. Deliver the final letter's separately posted `WM_CHAR` once before the Enter command. |
| Selection | Check combining accents, ligatures, words, trailing spaces and hit testing at ordinary and fractional scales. Select a word in either direction. Left then typing adds a prefix, Right then typing a suffix. Shift extends from the anchor. |
| Multiline | Cover blank lines, line and page movement, a long unwrapped line, scrolling to read, typing to return and dragging a selection beyond the viewport. |
| Hidden field | Scroll the whole field away. Escape then Ctrl+2 still switches views. Held Enter, a standalone commit or a repeating printable key only reveals the field. A fresh Enter submits once in Username and a fresh typed character inserts once. |
| Undo | Edit two fields, return to the first and check grouping, undo and redo with selection, a fresh edit after undo, external replacement and removal. Exhaust local Ctrl+Z without invoking a bound action. Escape then Ctrl+Z invokes it once. |

Use a fake clipboard to check normalization, failed cut, no selection, empty or failed reads and undo of a whole paste. With Enter waiting, verify that the window stays idle until the reply wakes it. Exercise the [paste rules](#pending-paste).

- Deliver a successful reply and Escape or window focus loss before the same frame, in both orders. Reply first submits once. Cancellation first leaves both names unchanged. Check the resulting focus on return, including typing without another click after cancellation by focus loss.
- With Enter and Ctrl+R waiting, Escape then Ctrl+2 opens Viewer before the reply, without submitting or resetting. Removal also ends the wait immediately. Replacing the draft lets fresh typing edit the replacement before the reply. In every cancellation case ignore the late reply.

Run `make test` on Linux, targeted race checks on the affected packages, and Windows/amd64 vet and example cross-builds with cgo disabled. On Windows run `go test ./... -count=1`, `go vet ./...` and build the examples with `CGO_ENABLED=0`.

### Native runs and regressions

Extend the [Linux workspace driver](../../evidence/example-ports/linux/workspace_drive.py) on Wayland and XWayland and the [Windows SendInput driver](../../evidence/example-ports/windows/workspace/). Keep the existing switching, local reset, combo, hover and cancellation checks. Both drivers currently exercise Line numbers, which starts off. Adapt them to Show statistics, which starts on, and the new controls and Tab order.

On each host, use a temporary window with two plain `Input` fields and no action registry. From the first field, send Tab followed immediately by `go now` in one burst. Verify the first field is unchanged and the second contains the exact text, including the first letter and a single space. Press Ctrl+A, replace the selection with one character and press Ctrl+Z. Verify that `go now` returns selected.

Where an input method is available, start composing in the second field after focus is established. Before confirming, click the empty first field and type one ordinary letter. Check that the second string is unchanged and the first contains just that letter.

In the Windows workspace run, type the last letter of Username and press Enter in one `SendInput` burst. Verify the exact submitted name, including the last letter.

Type through the keyboard separately from pasting Unicode test text. Check the visible draft and submitted name, selection, multiline editing and scrolling, undo, shortcut suppression and return, switching with edited values and local resets.

On both hosts, select all the existing text in Editor and paste a multiline sample containing a tab and a final newline. Edit one word so the expected text differs from the clipboard contents. Press Escape, switch away and back, then reset Editor with Ctrl+R. Focus the field, select all and copy. Compare the entire clipboard text with the expected edited sample, normalizing only platform line endings. The tab and final newline must survive.

Check idle with the caret focused and clean exit by shortcut and window close. Rerun actions, dash and file tree on both hosts.

### Hands-on on each host

Run `CGO_ENABLED=0 go run ./examples/dfx2_example_workspace` on Linux or the native workspace executable on Windows.

1. In Settings, Tab into Username and replace the selected text. Leave by Tab and Escape, then apply a different name with Enter. Check the two displayed values. Click Reset, refocus Username and press Ctrl+Z. Both names should remain `user`.
2. In Editor, click between letters, double-click a word, extend a selection and replace it. Undo and redo. Check the I-beam, steady caret and inactive selection when switching windows.
3. Cut a word containing Unicode text, paste it into another application, then return and undo the cut. Paste several lines of indented code. Narrow the window, scroll both ways, drag a selection past an edge, then scroll away and type.
4. Check that Ctrl+2, Ctrl+R and Ctrl+Q leave the active editor alone. Press Escape, switch away and back, then reset Editor. Text survives. Check that Settings resets independently.
5. Where available, try dead keys, AltGr and an input method with candidates. Confirm and cancel a composition. Confirming with Enter must leave a single-line field open and insert no extra newline in multiline text. Also try starting a dead-key sequence immediately after Tab. Record any missed start separately from composition with focus established.

## Review, evidence and handoff

**Plan review, 2026-12-17.** Round 10 clarified that clicks wait behind a paste. Mercurius round 11 of session `s_57Rib2dBIF7t` returned `ready_to_build` with no concerns or questions.

**Optional native check.** If a clipboard owner that delays its reply is available, observe idle and wake on GTK and try Escape and window close during the wait on Windows.

Update [current UI behavior](../current/ui.md) and the [workspace record](../../evidence/example-ports/stage-7.md) for the implementation. Use fresh evidence directories and preserve stage 7.1. Separate modeled tests, automated native runs and Michael's observations. Name missing input-method and layout coverage explicitly.

After the Linux checks, run one integrated Terminus review. Verify findings and bring material decisions to Michael one at a time. Record the verdict, dispositions, affected reruns and remaining limits. Michael tries the Linux candidate and commits it for Windows validation. Hand off the committed revision, commands, checks and evidence location. Review the Windows return and Michael's hands-on results before acceptance. Leave the planning documents in place until then. Changes to the canon and work on later increments need separate decisions.
