---
title: Retry the Win32 clipboard answer's failed wake
state: inbox
created: 2026-12-17
tags: [defect]
source: Terminus review ea5c20892c4a, finding win32-clipboard-final-wake-not-retried (example ports stage 7.2)
log:
  - stamp: 2026-12-17
    note: "Deferred by Michael at stage 7.2: beyond the hardening needed now. Context: docs/journal/2026-12-17.md"
---

`ReadClipboard` in `internal/platform/win32/text_amd64.go` reads on a worker goroutine, queues the answer in `b.replies` and calls `Backend.Wake` itself. If that post fails, the worker only records `backendErr`. A pump blocked in `GetMessage` does not see it, and the core's wake supervisor never learns of the failure, so it schedules no retry. A window waiting for the paste then holds its input until something else starts a turn. Route the answer's wake through a path the core retries, without making shutdown wait for the clipboard. Add a modeled case that fails the final wake and still delivers the answer with no other producer.
