---
title: Clear an open list's hover when the pointer leaves under XWayland
state: inbox
created: 2026-12-29
tags: [defect]
source: example ports stage 7.5, Linux workspace runs
log:
  - stamp: 2026-12-29
    note: "Context: docs/journal/2026-12-29.md"
---

Under XWayland, a combo row stays lit after the pointer leaves the window. Find out why and clear it. Reproduce with `evidence/example-ports/linux/workspace_drive.py --gdk-backend x11`, whose check "leaving the window clears it" opens Preset's list, points at a row and moves the pointer past the window's right edge. Start with whether GTK receives a leave event there.

## background

The failure is older than the menus: a clean build of `564e8c0` fails with the same reading (`evidence/example-ports/linux/stage-7.5/regressions/workspace-x11-564e8c0.json`). The check passes on Wayland, and it passed under XWayland for stage 7.4 on 2026-12-19. Mutter (50.1-0ubuntu2.6) and Xwayland (24.1.10-1ubuntu0.1) were upgraded on that host on 2026-12-21. That timing suggests the upgrade, but nothing has confirmed it.
