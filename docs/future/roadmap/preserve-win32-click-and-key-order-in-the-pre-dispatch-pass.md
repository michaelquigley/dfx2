---
title: Preserve Win32 click and key order in the pre-dispatch pass
state: inbox
created: 2026-11-24
tags: [defect]
source: Terminus round 7b428eff75ad, finding X1 (webview stage 4 triage)
log:
  - stamp: 2026-11-24
    note: "Context: docs/journal/2026-11-24.md"
  - stamp: 2026-11-30
    note: "Wheel case from Terminus cd62a405e014 (example ports stage 2); context: docs/journal/2026-11-30.md"
---

Make the Win32 backend's pre-dispatch message pass in `internal/platform/win32/backend_amd64.go` retrieve keyboard and pointer input in the order it was queued. It currently peeks the keyboard range before the mouse ranges, so a pointer press queued before a key can be handled after it. **That can reverse a user's click and key order:** for example, a click that moves focus followed by a key press, where the key reaches the old focus. Wheel input reaches the same order: a notch up queued before Home on the same fader, starting at 0.5, should report 0.51 then 0, but Home handled first reports 0 then 0.01 and leaves the wrong value, with no focus change involved. Retrieve input in one bounded, order-preserving pass. Cover it with modeled pump tests of a focus-changing press followed by a key edge and of a wheel notch followed by Home, with a wake ready, and validate natively on Windows. This is accepted foundation and synthetic-mixer code; change it deliberately, not as part of the webview arc.
