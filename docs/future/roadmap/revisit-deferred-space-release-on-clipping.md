---
title: Revisit deferred Space release on clipping
state: inbox
created: 2026-11-26
tags: [defect]
source: Terminus dd9c60aa7752, deferred-space-release-lost-on-clipping
log:
  - stamp: 2026-11-26
    note: "Deferral rationale: docs/journal/2026-11-26.md"
---

Revisit missed Space activations during clipping if hands-on use warrants it. With the existing UI test bench, focus the second button, queue two complete Space taps, narrow the surface so that button is clipped, and drain the input: only one activation is reported. If fixing this, preserve a release already validated before deferral while still canceling a press awaiting release when its target becomes clipped. Keep the correction in the shared input path and cover the distinction with a focused regression.

## why

Michael deferred this on 2026-11-26 to avoid hardening every frame interleaving in the early implementation. The portable probe demonstrates the mechanism; no native occurrence or frequency in human use has been established. The stage 1 review keeps its not-clean verdict with this explicit disposition.
