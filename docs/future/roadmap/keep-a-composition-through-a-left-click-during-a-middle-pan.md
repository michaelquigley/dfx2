---
title: Keep a composition through a left click during a middle pan
state: inbox
created: 2026-12-31
tags: [defect]
source: example ports stage 8.1, Terminus 4798bd7d27b1
log:
  - stamp: 2026-12-31
    note: "Context: docs/journal/2026-12-31.md"
---

While the middle button pans a node canvas, the canvas ignores a left click, and a focused text field keeps its focus. The click still ends an input method's unfinished composition or a pending dead key in that field, and the text is lost. Keep the composition when the press is ignored because another button owns the pointer. Keep ending it for every left press that can move focus. Test both backends, and test that text composed across such a click is committed to the same field.

## background

GTK and Win32 both call `loseTarget` on every left press, before the UI sees it. `content.apply` then advances the text target before it checks which button owns the pointer. The backends do not know whether a canvas is panning. A middle button held anywhere else must not protect the composition, because a left press then moves focus as usual. The fix therefore has to carry pan ownership from `ui` to the backends, or reconcile the target afterward.
