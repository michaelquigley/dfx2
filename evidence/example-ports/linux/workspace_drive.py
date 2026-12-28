#!/usr/bin/env python3
"""Example ports stage 7: drive dfx2_example_workspace with real compositor
input inside the nested GNOME Shell that the synthetic mixer's controls_drive.py
provides (--exec). Stage 7.3 replaced the Volume fader with a slider and added
the slider run. Stage 7.4 measures Viewer's drawn squares instead of the debug
outlines they replaced, and adds the canvas run.

The example has no hooks. Its switch lines on stdout say which IDs changed; the
compositor's pixels say what each view shows. Text is compared through the
clipboard, with the shell as the other application.

    python3 controls_drive.py BINARY --out DIR --no-text --exec \\
        python3 workspace_drive.py BINARY --out DIR [--gdk-backend x11]
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import time

from PIL import Image, ImageChops

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("fields_drive", HERE / "fields_drive.py")
fields = importlib.util.module_from_spec(spec)
spec.loader.exec_module(fields)
base = fields.base
base.TITLE = TITLE = "Workspace"
base.EV.update(one=2, two=3, three=4, up=103, down=108, pgup=104, pgdn=109)
Failure, Shell, PRESSED, RELEASED = base.Failure, base.Shell, base.PRESSED, base.RELEASED
BACKGROUND, ACCENT = base.drive.BACKGROUND, base.ACCENT
FACE = (62, 63, 67)        # ui's buttonFace: a field or a button
HIGHLIGHT = (47, 77, 110)  # ui's dropHighlight, the keyboard's row
HOVER = (72, 72, 76)       # ui's dropHover, the pointer's row
BOTH = (69, 95, 124)       # ui's dropBoth, when they are one
BORDER = (111, 111, 112)   # ui's dropBorder
SQUARES = ((204, 51, 51), (51, 204, 51), (51, 51, 204), (204, 204, 51))  # Viewer's red, green, blue and yellow
THUMB = (81, 81, 84)       # ui's scrollColor
SLIDER = (71, 118, 166)    # ui's sliderFace, a slider's thumb
GRABBED = (76, 148, 220)   # ui's sliderGrabbed, the thumb during a drag
LEFT, ROW = 28, 22         # the root's and the workspace's padding; a list's row
START, TRAVEL = 9, 182     # a 200-wide slider's thumb center: 9 into the field at the minimum, then 182 of travel
SWITCH = "switched from '{}' to '{}'".format


class Workspace(fields.Keys):
    backend = "wayland"

    def look(self, name=None):
        """Measure a screenshot, in client coordinates."""
        time.sleep(0.3)
        path = self.out / (f"workspace-{name}.png" if name else "workspace-last.png")
        frame = self.frame()
        self.shell.screenshot(path, frame)
        img = Image.open(path).convert("RGB")
        px = img.load()
        ys = [y for y in range(img.height) if px[img.width - 8, y] == BACKGROUND]  # beside the workspace
        xs = [x for x in range(img.width) if px[x, max(ys) - 4] == BACKGROUND]
        x0, y0, x1, y1 = min(xs), min(ys), max(xs) + 1, max(ys) + 1
        img = img.crop((x0, y0, x1, y1))
        px = img.load()

        def runs(x, color, least):
            colors = color if isinstance(color, set) else {color}
            out, start = [], None
            for y in range(img.height + 1):
                same = y < img.height and px[x, y] in colors
                if same and start is None:
                    start = y
                elif not same and start is not None:
                    if y - start >= least:
                        out.append((start, y))
                    start = None
            return out

        border = runs(LEFT, BORDER, 2 * ROW)
        # The selection's bar is at the list's left edge, inset in its row.
        marks = [r for r in runs(LEFT + 2, ACCENT, ROW // 2) if border and border[0][0] <= r[0] and r[1] <= border[0][1]]
        squares = [fill(img, color) for color in SQUARES]
        filled = sum(px[x, y] == ACCENT for x in range(LEFT + 5, LEFT + 17) for y in range(60, min(130, img.height)))
        # A slider's thumb can cover the column the fields are found in.
        fields = runs(LEFT + 4, {FACE, SLIDER, GRABBED}, 18)

        def thumb(top):
            """Where a slider's thumb is, 0 to 1, from a row above its readout; None for other fields."""
            xs = [x for x in range(LEFT, LEFT + 200) if px[x, top + 4] in (SLIDER, GRABBED)]
            return round(((min(xs) + max(xs) + 1) / 2 - LEFT - START) / TRAVEL, 3) if xs else None

        thumbs = [thumb(top) for top, _ in fields]
        self.seen = dict(
            frame=frame, origin=(x0, y0), img=img, size=img.size,
            fields=fields, thumbs=thumbs,
            slider=next((t for t in thumbs if t is not None), None),  # the view's first slider
            grabbed=any(px[x, y] == GRABBED for top, bottom in fields for y in (top + 4,) for x in range(LEFT, LEFT + 200)),
            list=border[0] if border else None,
            highlight=(runs(LEFT + 4, {HIGHLIGHT, BOTH}, ROW // 2) or [None])[0],
            hover=(runs(LEFT + 4, {HOVER, BOTH}, ROW // 2) or [None])[0],
            mark=marks[0] if marks else None,
            thumb=any(runs(x, THUMB, 24) for x in range(LEFT + 180, LEFT + 200)),
            squares=squares,
            # The squares' height is the side rounded, even where the list hides some
            # of them; yellow, the furthest from the list, is measured first.
            side=next((sq[3] - sq[1] for sq in reversed(squares) if sq), None),
            checked=filled > 90)
        return self.seen

    def drawing(self):
        """What is wrong with the last look's four squares, or None: each solid in
        its color, in order, level, as wide as high and 10 apart, give or take the
        rounding of a fractional side."""
        sq = self.seen["squares"]
        if not all(sq):
            return f"squares missing: {sq}"
        if any(not q[4] for q in sq):
            return f"not solid: {sq}"
        side = self.seen["side"]
        if any(q[1] != sq[0][1] or q[3] != sq[0][3] for q in sq):
            return f"not level: {sq}"
        if any(abs((q[2] - q[0]) - side) > 1 for q in sq):
            return f"not square at side {side}: {sq}"
        gaps = [b[0] - a[2] for a, b in zip(sq, sq[1:])]
        if any(abs(g - 10) > 1 for g in gaps):
            return f"gaps {gaps}"
        return None

    def notch(self, up=True, *modifiers):
        # Accepted limit: under XWayland the first scroll after pointer motion
        # arrives as zero, so this sends one to be lost.
        for m in modifiers:
            self.key(m, PRESSED)
        for _ in range(1 + (self.backend == "x11" and self.moved)):
            self.shell.eval(f"__p.notify_discrete_scroll(0, {0 if up else 1}, 1); 1")
            time.sleep(0.1)
        for m in reversed(modifiers):
            self.key(m, RELEASED)
        self.moved = False
        time.sleep(0.3)

    def at(self, x, y):
        f, o = self.seen["frame"], self.seen["origin"]
        self.shell.pointer(f["x"] + o[0] + x, f["y"] + o[1] + y)
        self.moved = True
        time.sleep(0.05)

    def press(self, x, y):
        self.at(x, y)
        self.shell.button(PRESSED)
        self.shell.button(RELEASED)
        time.sleep(0.25)

    def field(self, i):
        """Press the i-th field or button, top to bottom."""
        top, bottom = self.look()["fields"][i]
        self.press(LEFT + 30, (top + bottom) // 2)

    def row(self, i, act=None):
        """Press, or just point at, a row of the open list as it stands on screen."""
        opened = self.look()["list"]
        if not opened:
            raise Failure("no open list")
        (act or self.press)(LEFT + 60, opened[0] + 1 + i * ROW + ROW // 2)

    def rows(self, name, shot=None, **want):
        """Check which rows show the selection, the keyboard's highlight and the pointer's."""
        seen = self.look(shot)
        top = seen["list"][0] + 1 if seen["list"] else 0
        got = {k: seen[k] and (seen[k][0] - top) // ROW for k in ("mark", "highlight", "hover")}
        want = dict(dict(mark=None, highlight=None, hover=None), **want)
        return self.check(name, bool(seen["list"]) and got == want, saw=got, want=want)

    def select(self, i):
        self.field(0)
        self.row(i)

    def wheel(self, notches):
        # Accepted limit: under XWayland the first scroll after pointer motion
        # arrives as zero, so this sends one to be lost.
        for _ in range(notches + (self.backend == "x11" and self.moved)):
            self.shell.eval("__p.notify_discrete_scroll(0, 1, 1); 1")
            time.sleep(0.1)
        self.moved = False
        time.sleep(0.3)

    def said(self, name, *want):
        out = self.drain(0.4)
        return self.check(name, out == list(want), stdout=out, want=list(want))

    def sees(self, name, shot=None, **want):
        seen = self.look(shot)
        got = {k: seen[k] for k in want}
        if "side" in want and want.get("list", seen["list"]) is None:
            got["drawing"], want["drawing"] = self.drawing(), None  # all four show: measure them all
        return self.check(name, got == want, saw=got, want=want)


def fill(img, color):
    """The bounding box of the pixels exactly color, and whether it is solid, or None."""
    bands = [band.point(lambda v, c=c: 255 if v == c else 0) for band, c in zip(img.split(), color)]
    mask = ImageChops.multiply(ImageChops.multiply(bands[0], bands[1]), bands[2])
    box = mask.getbbox()
    if not box:
        return None
    area = (box[2] - box[0]) * (box[3] - box[1])
    return (*box, mask.crop(box).histogram()[255] == area)


def audition(g):
    e, v, s = "editor", "viewer", "settings"
    start = g.look("editor")
    g.check("the client is 800 by 600", start["size"] == (800, 600), size=start["size"])
    g.chord("ctrl", "one")
    g.said("Ctrl+1 reselects Editor without a word")
    g.chord("ctrl", "two")
    g.sees("Viewer starts at 100%", "viewer", side=50)
    g.chord("ctrl", "three")
    settings = dict(checked=True, slider=g.look("settings")["slider"])
    g.check("Settings starts with Dark mode on and the volume at 50", g.seen["checked"] and near(settings["slider"], 0.5), slider=settings["slider"])
    g.chord("ctrl", "one")
    g.said("with no click, the shortcuts go round", SWITCH(e, v), SWITCH(v, s), SWITCH(s, e))

    # A value in each view.
    g.check("Editor starts with its statistics on", g.look()["checked"])
    g.press(LEFT + 11, g.look()["fields"][0][1] + 50)
    g.sees("and they can be turned off", "no-statistics", checked=False)
    g.chord("ctrl", "two")
    g.field(1)
    g.sees("the zoom list shows eight rows and a bar", "zoom-list", thumb=True)
    top, bottom = g.seen["list"]
    g.check("its rows are 22 high", bottom - top == 8 * ROW + 2, list=(top, bottom))
    g.check("it opens on the current choice", g.seen["highlight"] == (top + 1 + 2 * ROW, top + 1 + 3 * ROW), highlight=g.seen["highlight"])
    g.row(4)
    g.sees("150% sizes the squares", side=75, list=None)
    g.chord("ctrl", "three")
    g.press(LEFT + 11, g.look()["fields"][0][1] + 50)
    g.press(*thumb_middle(g, 1))  # Volume's thumb: focus, and no edit
    for _ in range(10):
        g.chord("up")
    changed = dict(checked=False, slider=g.look("settings-changed")["slider"])
    g.check("Dark mode is off and the volume is up to 60", not g.seen["checked"] and near(changed["slider"], 0.6), slider=changed["slider"])
    g.drain()
    g.select(0)
    g.sees("by selector, Editor kept them off", checked=False)
    g.select(1)
    g.sees("Viewer kept its zoom", side=75)
    g.select(2)
    g.sees("Settings kept both values", **changed)
    g.said("each choice in the selector is one switch", SWITCH(s, e), SWITCH(e, v), SWITCH(v, s))
    g.select(2)
    g.said("choosing the view that shows is none")

    g.chord("ctrl", "one")
    g.chord("ctrl", "two")
    g.chord("ctrl", "r")
    g.sees("Ctrl+2 then Ctrl+R, with no click, resets Viewer", "viewer-reset", side=50)
    g.chord("ctrl", "one")
    g.sees("and not Editor", checked=False)
    g.chord("ctrl", "three")
    g.sees("nor Settings", **changed)
    g.drain()

    # The far end of a long list.
    g.chord("ctrl", "two")
    g.drain()
    g.field(1)
    opened = g.look()["list"]
    g.at(LEFT + 60, opened[0] + 40)
    g.wheel(2)
    g.sees("the wheel scrolls the list and keeps it open", "zoom-scrolled", side=50, list=opened)
    g.row(7)
    g.sees("the last row is 300%", side=150, list=None)
    g.chord("enter", hold=1.2)
    last = g.look("zoom-reopened")
    g.check("a held Enter opens the list once, at the last row", last["list"] and last["highlight"]
            and last["highlight"][1] >= last["list"][1] - 2, list=last["list"], highlight=last["highlight"])
    g.chord("up")
    g.chord("up")
    moved = g.look()["highlight"]
    g.check("Up moves the highlight two rows", moved == (last["highlight"][0] - 2 * ROW, last["highlight"][1] - 2 * ROW), highlight=moved)
    g.chord("esc")
    g.sees("Escape keeps 300%", side=150, list=None)
    g.chord("space")
    g.chord("home")
    g.chord("enter")
    g.sees("Space opens it, and Home and Enter choose 50%", side=25, list=None)
    g.chord("space")
    g.chord("tab")
    g.sees("Tab closes it without a choice", side=25, list=None)
    g.said("none of that switches views")

    # The selection, the keyboard's row and the pointer's row, from 100%.
    g.chord("ctrl", "r")
    g.field(1)
    g.rows("the list opens on 100%", mark=2, highlight=2)
    g.chord("down")
    g.row(4, g.at)
    g.rows("100% selected, 125% highlighted and 150% hovered all show", "zoom-three-rows", mark=2, highlight=3, hover=4)
    g.sees("and the squares keep 100%", side=50)
    g.chord("enter")
    g.sees("Enter chooses 125%, not the hovered 150%", side=63, list=None)
    g.field(1)
    g.row(5, g.at)
    g.rows("reopened, 125% is selected", mark=3, highlight=3, hover=5)
    g.row(3, g.at)
    g.rows("hover on the highlight shows both", "zoom-shared-row", mark=3, highlight=3, hover=3)
    g.at(LEFT + 191, g.seen["list"][0] + 60)
    g.rows("the scrollbar lights no row", mark=3, highlight=3)
    g.row(5, g.at)
    g.rows("back on a row", mark=3, highlight=3, hover=5)
    f = g.seen["frame"]
    g.shell.pointer(f["x"] + g.seen["size"][0] + 60, f["y"] + 200)  # and over nothing
    g.rows("leaving the window clears it", mark=3, highlight=3)
    g.row(6, g.at)
    g.rows("entering straight onto a row lights it", mark=3, highlight=3, hover=6)
    for _ in range(2):  # a notch is not a whole number of rows
        g.wheel(1)
        g.check("after a notch the row now under the pointer is lit", under(g, 6), hover=g.seen["hover"])
    g.chord("home")
    g.rows("Home scrolls back under the pointer", highlight=0, mark=3, hover=6)
    g.row(5)
    g.sees("a click chooses the hovered row, 175%", side=88, list=None)
    g.said("hovering and choosing switch no view")
    g.field(1)
    g.chord("home")
    g.chord("enter")

    # An open list keeps the window's input.
    g.chord("ctrl", "three")
    g.drain()
    g.field(0)
    g.chord("ctrl", "two")
    g.said("Ctrl+2 behind the open selector does nothing")
    g.sees("Settings and the list stay", "selector-over-settings", **changed)
    g.check("the list is open", g.seen["list"] and g.seen["highlight"], list=g.seen["list"])
    g.field(2)  # under the open list, Volume is field 1
    g.sees("a click on Reset only closes the list", list=None, **changed)
    g.field(2)
    g.sees("the next one resets", "settings-reset", list=None, **settings)
    g.said("still no switch")

    # The list stays inside a small window, and idle pointer motion costs nothing.
    g.chord("ctrl", "two")
    g.shell.on_window(TITLE, "w.move_resize_frame(true, 40, 80, 420, 260);")
    time.sleep(1)
    g.field(1)
    small = g.look("small-window")
    g.check("in a small window the list fits and scrolls", small["list"] and small["list"][1] <= small["size"][1] and small["thumb"],
            list=small["list"], size=small["size"])

    def hover(across):
        g.at(LEFT + 20, small["list"][0] + 12)
        time.sleep(0.3)
        before = g.cpu_ticks()
        for i in range(120):
            g.at(LEFT + 20 + i, small["list"][0] + 12 + (ROW * (i % 2) if across else i % 4))
        return g.cpu_ticks() - before

    across, along = hover(True), hover(False)
    g.chord("esc")
    time.sleep(0.3)
    closed = hover(True)
    # GDK delivers motion to the backend while a list is open, which costs a
    # little. Only crossing rows draws.
    g.check("motion within a row draws nothing, and costs nothing with the list closed",
            along * 3 < across and closed * 3 < across, ticks=along, closed=closed, across_rows=across)
    g.shell.on_window(TITLE, "w.move_resize_frame(true, 40, 80, 800, 640);")
    time.sleep(1.5)
    before = g.cpu_ticks()
    time.sleep(3)
    used = g.cpu_ticks() - before
    g.check("a settled window is idle", used <= 1, ticks=used)
    g.drain()
    g.chord("ctrl", "q")
    g.finish("Ctrl+Q")


def sliders(g):
    """Stage 7.3: Viewer's Preset and Zoom share one factor; Settings' Volume is in percent."""
    v, s = "viewer", "settings"
    def preset():
        """Whether Preset, Viewer's field 1, shows a choice: any text in it, as last seen."""
        top, bottom = g.seen["fields"][1]
        px = g.seen["img"].load()
        return any(px[x, y] != FACE for x in range(LEFT + 8, LEFT + 176) for y in range(top + 5, bottom - 5))

    def readout(i):
        top, bottom = g.look()["fields"][i]
        return g.seen["img"].crop((LEFT, top, LEFT + 200, bottom)).tobytes()

    def shows(name, want_zoom, side, chosen, shot=None):
        g.look(shot)
        got = dict(zoom=round(0.5 + 2.5 * g.seen["thumbs"][2], 3), side=g.seen["side"], preset=preset(), drawing=g.drawing())
        return g.check(name, abs(got["zoom"] - want_zoom) <= 0.015 and got["side"] == side and got["preset"] == chosen
                       and got["drawing"] is None, saw=got, want=dict(zoom=want_zoom, side=side, preset=chosen, drawing=None))

    notch = g.notch

    g.chord("ctrl", "two")
    g.drain()
    shows("Viewer starts at 1x, 100% and 50-unit squares", 1, 50, True, "slider-viewer")
    x, y = thumb_middle(g, 2)
    g.press(x + 4, y)
    shows("pressing Zoom's thumb off-center changes nothing", 1, 50, True)
    for _ in range(4):
        g.chord("right")
    shows("four Right presses give 1.1x, a blank Preset and 55-unit squares", 1.1, 55, False, "slider-between")
    g.field(1)
    g.row(4)
    shows("choosing 150% gives 1.5x and 75-unit squares, and Zoom follows", 1.5, 75, True, "slider-preset")
    g.chord("ctrl", "r")
    shows("Ctrl+R restores 1x, 100% and 50-unit squares", 1, 50, True)

    # The track, a drag through the presets, and past the field's end.
    g.at(*track(g, 2, 0.8))
    g.shell.button(PRESSED)
    time.sleep(0.25)
    g.check("a press on the track jumps there at once and grabs", near(g.look("slider-grabbed")["thumbs"][2], 0.8, 0.01)
            and g.seen["grabbed"] and abs(g.seen["side"] - 125) <= 1, thumb=g.seen["thumbs"][2], side=g.seen["side"])
    sides = []
    for position in (0.6, 0.4, 0.2):
        g.at(*track(g, 2, position))
        time.sleep(0.2)
        sides.append(g.look()["side"])
    g.check("the squares follow a drag through the presets", sides[0] > sides[1] > sides[2] and abs(sides[2] - 50) <= 1, sides=sides)
    # Below the window, as a stream: GDK holds back a lone last motion.
    x, _ = track(g, 2, 0.2)
    height = g.seen["size"][1]
    for i in range(1, 6):
        g.at(x, height + 20 * i)
    g.at(track(g, 2, 0.6)[0], height + 100)
    time.sleep(0.3)
    g.look("slider-outside")
    g.check("outside the window the drag goes on: 2x, still grabbed", near(g.seen["thumbs"][2], 0.6, 0.01) and g.seen["grabbed"],
            thumb=g.seen["thumbs"][2], grabbed=g.seen["grabbed"])
    for i in range(1, 6):
        g.at(track(g, 2, 0.6)[0] + 100 * i, height + 100)
    time.sleep(0.3)
    g.shell.button(RELEASED)
    shows("past the field's end, still outside, it stops at 3x and the release there keeps it", 3, 150, True, "slider-dragged")
    g.check("released, the thumb is muted again", not g.seen["grabbed"])

    # The wheel, from 1x, leaving focus on Preset.
    g.chord("ctrl", "r")
    g.chord("shift", "tab")  # from Zoom to Preset
    g.at(*track(g, 2, 0.5))
    notch()
    shows("a notch up gives 1.025x", 1.025, 51, False)
    notch(False)
    shows("and one down returns to 100% exactly", 1, 50, True)
    notch(True, "ctrl")
    shows("Ctrl moves ten times as far, to 125%", 1.25, 63, True)
    before = readout(2)
    notch(True, "alt")
    alt = readout(2)
    shows("Alt moves a tenth: off the preset, the squares all but still", 1.2525, 63, False)
    g.check("and the readout changed", alt != before)
    notch(True, "ctrl", "alt")
    shows("Ctrl+Alt is a plain notch, to 1.2775x", 1.2775, 64, False)
    before = readout(2)
    notch(True, "shift")
    g.check("Shift turns the wheel sideways, which edits nothing", readout(2) == before)
    g.chord("enter")
    g.check("the wheel left focus on Preset: Enter opens its list", g.look("slider-focus")["list"] is not None, list=g.seen["list"])
    g.chord("esc")

    # Keys on the focused slider.
    g.chord("tab")
    g.chord("pgup")
    shows("Page Up adds a tenth of the range", 1.5275, 76, False)
    g.chord("end")
    shows("End is 3x", 3, 150, True)
    g.chord("home")
    g.chord("pgdn")
    shows("Home is 0.5x, and Page Down there does nothing", 0.5, 25, True)
    g.chord("right")
    shows("one Right from there is 0.525x", 0.525, 26, False, "slider-small")

    # An open Preset list owns the window's input.
    g.field(1)
    g.at(LEFT + 60, g.look()["list"][0] + 40)
    g.wheel(1)
    g.field(0)
    shows("a press on the selector only closes Preset's list", 0.525, 26, False)
    g.check("and opens no other", g.seen["list"] is None)
    g.said("nothing switched")

    # Each view keeps its own value and its own reset.
    g.chord("ctrl", "three")
    g.drain()
    g.look("slider-settings")
    g.press(*track(g, 1, 0.25))
    g.check("a press on Volume's track gives 25", near(g.look()["slider"], 0.25), slider=g.seen["slider"])
    before = readout(1)
    g.at(*track(g, 1, 0.9))
    notch(True, "alt")
    g.check("an Alt notch moves Volume a tenth of a percent: the readout changes and the thumb all but stays",
            readout(1) != before and near(g.seen["thumbs"][1], 0.25), thumb=g.seen["thumbs"][1])
    g.look("slider-volume")
    g.chord("ctrl", "r")
    g.check("Ctrl+R in Settings restores 50", near(g.look()["slider"], 0.5), slider=g.seen["slider"])
    g.chord("ctrl", "two")
    shows("and leaves Viewer's 0.525x", 0.525, 26, False)
    g.chord("ctrl", "three")
    g.look()
    g.press(*track(g, 1, 0.25))
    g.chord("ctrl", "two")
    g.chord("ctrl", "r")
    shows("Ctrl+R in Viewer restores 1x", 1, 50, True)
    g.chord("ctrl", "three")
    g.check("and leaves Volume at 25", near(g.look()["slider"], 0.25), slider=g.seen["slider"])
    g.said("each shortcut is one switch", SWITCH(s, v), SWITCH(v, s), SWITCH(s, v), SWITCH(v, s))
    g.idle("a settled window is idle")
    g.chord("ctrl", "q")
    g.finish("Ctrl+Q")


def canvas(g):
    """Stage 7.4: Viewer's squares are one canvas in a scroll area under Preset and Zoom."""
    e, v = "editor", "viewer"

    def preset(row):
        g.field(1)
        if row == "end":
            g.chord("end")
            g.chord("enter")
        else:
            g.row(row)

    def drawn():
        """The squares as they stand: the red one's left edge, the drawing's width and the side."""
        sq = g.look()["squares"]
        return dict(left=sq[0][0] if sq[0] else None, width=sq[3][2] - sq[0][0] if sq[0] and sq[3] else None, side=g.seen["side"])

    g.chord("ctrl", "two")
    g.drain()
    # The side and the total width at each of decision 8's zooms, with all four squares showing.
    for row, zoom, side, width in ((0, 50, 25, 130), (2, 100, 50, 230), (4, 150, 75, 330), ("end", 300, 150, 630)):
        preset(row)
        g.sees(f"{zoom}% draws {side}-unit squares", f"canvas-{zoom}", side=side, list=None)
        got = drawn()
        g.check(f"at {zoom}% the drawing is {width} wide from the left edge", got == dict(left=LEFT, width=width, side=side),
                saw=got, want=dict(left=LEFT, width=width, side=side))

    # A narrow window: the drawing overflows at 300% and would fit at 100%.
    g.shell.on_window(TITLE, "w.move_resize_frame(true, 40, 80, 500, 600);")
    time.sleep(1)
    before = g.look("canvas-narrow")
    width = before["size"][0]
    g.check("the narrow window cuts the 300% drawing", 2 * LEFT + 230 < width < 2 * LEFT + 630, size=before["size"])
    g.check("narrowing leaves the drawing at the left edge", drawn()["left"] == LEFT, saw=drawn())
    controls = before["fields"], before["thumbs"]
    # Shift turns the wheel sideways, down meaning right: two notches of 70.
    y = g.seen["squares"][0][1] + 20
    g.at(LEFT + 100, y)
    g.notch(False, "shift")
    g.notch(False, "shift")
    scrolled = g.look("canvas-scrolled")
    green = scrolled["squares"][1]
    offset = LEFT + 160 - green[0] if green else None
    g.check("two sideways notches scroll the drawing 140 toward yellow", offset == 140, offset=offset, green=green)
    g.check("the controls stay put", (scrolled["fields"], scrolled["thumbs"]) == controls,
            saw=(scrolled["fields"], scrolled["thumbs"]), want=controls)
    g.check("the side is unchanged", scrolled["side"] == 150, side=scrolled["side"])
    g.chord("ctrl", "one")
    g.chord("ctrl", "two")
    back = g.look("canvas-returned")["squares"][1]
    g.check("switching away and back keeps the place", back == green, saw=back, want=green)
    g.chord("ctrl", "r")
    got = drawn()
    g.check("Ctrl+R restores 100% at the scroll origin", got == dict(left=LEFT, width=230, side=50) and g.drawing() is None,
            saw=got, drawing=g.drawing())
    preset("end")
    got = drawn()
    g.look("canvas-reset-300")
    g.check("back at 300% in the narrow window, the red square starts at the left edge again", got["left"] == LEFT
            and got["side"] == 150 and g.seen["squares"][1][0] == LEFT + 160, saw=got, green=g.seen["squares"][1])
    g.said("each shortcut is one switch", SWITCH(v, e), SWITCH(e, v))
    g.idle("a settled window is idle")
    g.chord("ctrl", "q")
    g.finish("Ctrl+Q")


def under(g, i):
    """Whether the lit row holds the point that row(i) pointed at, whatever the scroll."""
    hover, y = g.look()["hover"], g.seen["list"][0] + 1 + i * ROW + ROW // 2
    return bool(hover) and hover[0] <= y < hover[1] and hover[1] - hover[0] <= ROW


def near(position, want, within=0.006):
    """A thumb's position, read to a pixel, against the one a value gives."""
    return position is not None and abs(position - want) <= within


def thumb_middle(g, i):
    """The middle of the i-th field's thumb, from the last look."""
    top, bottom = g.seen["fields"][i]
    return LEFT + START + g.seen["thumbs"][i] * TRAVEL, (top + bottom) // 2


def track(g, i, position):
    """The point on the i-th field's track where the thumb's center sits at a position."""
    top, bottom = g.seen["fields"][i]
    return LEFT + START + position * TRAVEL, (top + bottom) // 2


SAMPLE = """// a sample to edit: your changes stay when you switch views
package main

import "fmt"

func main() {
\tfmt.Println("oh, wow!")
}
"""
PASTED = "func caf\u00e9() {\n\tprintln(\"\u65e5\u672c, wow\")\n\n" + "\t// " + "a long comment " * 12 + "\n}\n"


def editing(g):
    e, v, s = "editor", "viewer", "settings"

    def holds(name, want):
        """The focused field's text, through Ctrl+A and Ctrl+C."""
        g.offer("stale")
        g.burst(("ctrl", "a"), ("ctrl", "c"))
        got = g.offered()
        return g.check(name, got == want, text=got, want=want)

    g.chord("ctrl", "three")
    g.drain()
    g.burst("tab", "tab", "tab", "tab", "tab")  # selector, Dark mode, Volume, Reset, Username
    holds("Tab reaches Username", "user")
    g.look("username")
    g.burst("z", "o", ("ctrl", "two"), ("ctrl", "r"), ("ctrl", "q"), "e")
    g.said("Ctrl+2, Ctrl+R and Ctrl+Q wait while it is edited")
    holds("and the name is typed whole", "zoe")
    g.offer("No\u00eblle\n\u65e5\u672c")
    g.burst(("ctrl", "v"), "x", "enter", ("ctrl", "two"))
    g.said("a pasted name, the letter after it and Enter are in order, and Ctrl+2 follows", SWITCH(s, v))
    g.chord("ctrl", "three")
    g.drain()
    g.look("submitted")
    g.field(3)
    holds("the pasted name kept its one line", "No\u00eblle \u65e5\u672cx")
    g.field(2)
    g.burst("tab", ("ctrl", "z"))
    holds("after Reset there is nothing to undo", "user")
    g.look("reset-name")
    g.burst("esc", ("ctrl", "one"))
    g.said("Escape gives the shortcuts back", SWITCH(s, e))

    g.burst("tab", "tab", "tab")  # selector, Show statistics, the text
    holds("Editor starts with the sample", SAMPLE)
    g.offer(PASTED)
    g.burst(("ctrl", "a"), ("ctrl", "v"))
    time.sleep(0.5)
    g.look("pasted")
    holds("a paste of several lines replaces it", PASTED)
    g.burst(("ctrl", "home"), ("ctrl", "right"), ("ctrl", "shift", "right"))
    g.text("tea ")
    edited = PASTED.replace("caf\u00e9() {", "tea () {", 1)
    time.sleep(0.5)
    got = holds("one word is edited", edited)
    if not got:
        edited = g.checks[-1]["text"]
    g.burst("esc", ("ctrl", "two"), ("ctrl", "one"), ("ctrl", "r"))
    g.said("Escape, away, back and a reset", SWITCH(e, v), SWITCH(v, e))
    g.burst("tab", "tab", "tab")
    holds("change no byte, tab and final newline included", edited)

    # Scrolling to read, and typing to come back.
    g.offer("".join(f"line {i}\n" for i in range(80)))
    g.burst(("ctrl", "v"), ("ctrl", "home"))
    time.sleep(0.5)
    g.look("long")
    g.at(LEFT + 200, 300)
    g.wheel(6)
    down = g.look("scrolled")["img"]
    g.burst("x")
    back = g.look("typed-back")["img"]
    g.check("typing returns from scrolling away", list(down.getdata()) != list(back.getdata()))
    g.burst(("ctrl", "z"), ("ctrl", "end"), "q")
    holds("Ctrl+End and a letter land after the last newline", "".join(f"line {i}\n" for i in range(80)) + "q")
    g.burst(("ctrl", "home"))
    top, bottom = g.look()["fields"][1]
    g.at(LEFT + 12, top + 14)
    g.shell.button(PRESSED)
    for i in range(1, 6):  # out of the window, as a stream: GDK holds back a lone last motion
        g.at(LEFT + 200 + i, bottom + 20 * i)
    time.sleep(5)
    g.look("drag-selected")
    g.shell.button(RELEASED)
    g.burst(("ctrl", "c"))
    got = g.offered()
    g.check("a drag past the edge selects to the end", got == "".join(f"line {i}\n" for i in range(80)) + "q", lines=got.count("\n"))
    g.idle("a selection and a caret are idle")
    g.burst(("ctrl", "home"))
    g.at(LEFT + 20, top + 14)
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    g.burst("y")
    time.sleep(0.5)
    g.burst(("shift", "end"), ("ctrl", "x"))
    g.check("a double-click selects a word, and typing replaces it", g.offered() == " 0", cut=g.offered())
    g.burst("esc", ("ctrl", "q"))
    g.finish("Ctrl+Q after Escape", lambda line: "IBUS-WARNING" in line)


def closing(g):
    g.shell.on_window(TITLE, "w.delete(global.get_current_time());")
    g.finish("closing the window")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    parser.add_argument("--out", required=True)
    parser.add_argument("--gdk-backend", default="wayland", choices=("wayland", "x11"))
    args = parser.parse_args()
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, GDK_BACKEND=args.gdk_backend)
    Workspace.backend = args.gdk_backend
    shell = Shell()
    summary = dict(gdk_backend=args.gdk_backend, checks=[])
    for name, body in (("workspace", audition), ("editing", editing), ("slider", sliders), ("canvas", canvas), ("close", closing)):
        g = None
        try:
            g = Workspace(shell, args.binary, out, env, (), name)
            body(g)
        except (Failure, OSError, ValueError, KeyError, IndexError, TypeError, subprocess.SubprocessError) as err:
            summary.setdefault("failures", []).append(f"{name}: {type(err).__name__}: {err}")
        finally:
            if g:
                summary["checks"] += [dict(c, run=name) for c in g.checks]
                if g.process.poll() is None:
                    g.process.kill()
                    g.process.wait()
    (out / "workspace-last.png").unlink(missing_ok=True)
    summary["passed"] = "failures" not in summary and all(c["ok"] for c in summary["checks"])
    (out / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(dict(passed=summary["passed"], failures=summary.get("failures"),
                          checks=[(c["run"], c["check"], c["ok"]) for c in summary["checks"]]), indent=1))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
