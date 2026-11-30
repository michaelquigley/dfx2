---
title: Check the first X11 wheel notch with a physical mouse
state: inbox
created: 2026-11-30
tags: [defect, spike]
source: Terminus round 5ebcac930536, finding gtk-x11-first-notch-lost (example ports stage 2 triage)
log:
  - stamp: 2026-11-30
    note: "Context: docs/journal/2026-11-30.md"
---

Find out whether a physical mouse in a real X11 session loses the first wheel notch after pointer movement, as the nested XWayland audition did with a virtual pointer. There, GDK reported the first smooth scroll after each motion with a zero delta (`evidence/example-ports/linux/stage-2/wheel-x11/gdk-scroll-trace.txt`), so moving to a fader and scrolling once did nothing. Run the gallery or `mixer -controls` under an X11 session with a physical wheel mouse, and if available a touchpad: move between faders and scroll one notch each time. Record what arrives. Only if the loss reproduces, propose a change, weighing it against the measured trade-off: the GTK backend would drop smooth scrolling under X11 only, so mouse notches are exact but touchpad fractions round to whole notches, and that needs display-type detection. Turning smooth scrolling off everywhere would stop Wayland touchpad scrolling entirely, so it is not an option.
