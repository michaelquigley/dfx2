#!/usr/bin/env python3
"""Example ports stages 8.1 and 8.2: drive dfx2_example_nodecanvas with real compositor
input inside the nested GNOME Shell that the synthetic mixer's controls_drive.py
provides (--exec).

The example has no audition hooks. Pins are found in the compositor's own pixels
by their color and size. Links are checked by sampling dfx's cubic between the
pins found, computed here and not taken from the framework. A slider's value is
read from where its thumb shows. Selections, completed moves, connections and the
reset are the example's own stdout lines, so a picture that moves without a line is
a preview. The middle button is the shell's virtual pointer's,
not a physical one.

    python3 controls_drive.py NODECANVAS --out DIR --no-text --exec \\
        python3 nodecanvas_drive.py NODECANVAS --out DIR [--gdk-backend x11]
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import time

from PIL import ImageChops

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("actions_drive", HERE / "actions_drive.py")
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)
base.TITLE = TITLE = "Node canvas"
base.EV.update(esc=1, right=106, end=107, pagedown=109)
Failure, Shell, PRESSED, RELEASED = base.Failure, base.Shell, base.PRESSED, base.RELEASED
MIDDLE = 2  # Clutter's numbering in this shell, where left is 1
ACCENT = base.ACCENT
BACKGROUND, FOREGROUND = (30, 31, 36), (232, 230, 227)
BLUE = (82, 140, 217)


def mix(t):
    return tuple(int(a + (b - a) * t + 0.5) for a, b in zip(BACKGROUND, FOREGROUND))


def blend(a, b, t):
    return tuple(int(x + (y - x) * t + 0.5) for x, y in zip(a, b))


PIN, LINK, FACE, FIELD = mix(0.75), mix(0.55), mix(0.08), mix(0.16)
THUMBS = (blend(FIELD, ACCENT, 0.55), blend(FIELD, ACCENT, 0.85))  # at rest and held


def close(a, b, by=12):
    return max(abs(x - y) for x, y in zip(a, b)) <= by


def cubic(a, b, zoom=1.0, steps=40):
    """dfx's curve between an output and an input."""
    d = 50 * zoom
    for i in range(steps + 1):
        t = i / steps
        u = 1 - t
        w = (u**3, 3 * u * u * t, 3 * u * t * t, t**3)
        yield (w[0] * a[0] + w[1] * (a[0] + d) + w[2] * (b[0] - d) + w[3] * b[0],
               w[0] * a[1] + w[1] * a[1] + w[2] * b[1] + w[3] * b[1])


class Graph(base.Example):
    def middle(self, state):
        self.shell.eval(f"__p.notify_button(0, {MIDDLE}, {state}); 1")

    def at(self, x, y):
        """The pointer to a window position, which may lie outside the window."""
        f = self.where
        self.shell.pointer(f["x"] + x, f["y"] + y)
        time.sleep(0.05)

    def travel(self, a, b, steps=8):
        for i in range(1, steps + 1):
            self.at(a[0] + (b[0] - a[0]) * i / steps, a[1] + (b[1] - a[1]) * i / steps)

    def picture(self, name=None):
        """The window's pixels, kept as a file only under a name."""
        time.sleep(0.3)
        self.where, img = self.shot(name)
        if not name:
            (self.out / f"{self.name}-{self.shots:02d}.png").unlink()
        return img

    def pins(self, img, color=PIN):
        """Centers of the discs of a color, left to right and then downward."""
        px = img.load()
        left = {(x, y) for y in range(80, img.size[1]) for x in range(img.size[0]) if px[x, y] == color}
        found = []
        while left:
            todo, spot = [left.pop()], []
            while todo:
                x, y = todo.pop()
                spot.append((x, y))
                for near in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)):
                    if near in left:
                        left.remove(near)
                        todo.append(near)
            xs, ys = [p[0] for p in spot], [p[1] for p in spot]
            w, h = max(xs) - min(xs) + 1, max(ys) - min(ys) + 1
            if abs(w - h) <= 1 and len(spot) >= 9 and len(spot) > 0.6 * w * h:
                found.append(((min(xs) + max(xs)) / 2, (min(ys) + max(ys)) / 2))
        return sorted(found)

    def on_link(self, img, a, b, color, hidden=(), zoom=1.0):
        """The share of a link's points, away from its pins and from the hidden
        nodes and their pins, that have its color within a pixel."""
        px, w, h = img.load(), *img.size
        hits = total = 0
        for x, y in list(cubic(a, b, zoom))[3:-3]:
            if any(l - 7 <= x <= r + 7 and t - 7 <= y <= u + 7 for l, t, r, u in hidden) or not (17 < x < w - 17 and 84 < y < h - 17):
                continue
            total += 1
            hits += any(close(px[int(x) + i, int(y) + j], color) for i in (-1, 0, 1) for j in (-1, 0, 1))
        return hits / total if total else None

    def band(self, img):
        """Filter's title band: the first run of rows whose blue is thicker than
        a link, above the pins."""
        px, rows = img.load(), []
        blue = lambda x, y: px[x, y] == BLUE and (px[x, y - 5] == BLUE or px[x, y + 5] == BLUE)
        for y in range(84, img.size[1] - 17):
            xs = [x for x in range(img.size[0]) if blue(x, y)]
            if len(xs) > 14:
                rows.append((min(xs), max(xs)))
            elif rows:
                return min(r[0] for r in rows), y - len(rows), max(r[1] for r in rows) + 1, y
        raise Failure("no Filter band")


    def thumb(self, img, box):
        """The bounds of the slider thumb within a box."""
        px = img.load()
        spot = [(x, y) for y in range(int(box[1]), int(box[3])) for x in range(int(box[0]), int(box[2])) if any(close(px[x, y], c, 2) for c in THUMBS)]
        if not spot:
            raise Failure(f"no thumb in {box}")
        xs, ys = [p[0] for p in spot], [p[1] for p in spot]
        return min(xs), min(ys), max(xs) + 1, max(ys) + 1

    def setting(self, img, corner, down, zoom=1.0):
        """The value, as a share of its range, of the slider in a node whose
        corner is given, down canvas units below it. The example's fields are 140
        wide, eight in from the corner."""
        left = corner[0] + 8 * zoom
        l, _, r, _ = self.thumb(img, (left, corner[1] + (down - 14) * zoom, left + 140 * zoom, corner[1] + (down + 14) * zoom))
        return ((l + r) / 2 - left - 9 * zoom) / (122 * zoom)

    def turn(self, direction, *mods):
        """One wheel notch at the pointer, sent again if the picture did not change:
        XWayland may lose the first after pointer motion."""
        before = self.picture()
        for _ in range(2):
            for m in mods:
                self.key(m, PRESSED)
            self.shell.eval(f"__p.notify_discrete_scroll(0, imports.gi.Clutter.ScrollDirection.{direction}, imports.gi.Clutter.ScrollSource.WHEEL); 1")
            time.sleep(0.05)
            for m in mods:
                self.key(m, RELEASED)
            img = self.picture()
            if not same(img, before):
                break
        return img


def same(a, b):
    return ImageChops.difference(a, b).getbbox() is None


def near(a, b, by=1.0):
    return abs(a[0] - b[0]) <= by and abs(a[1] - b[1]) <= by


def moved_by(points, dx, dy):
    return [(x + dx, y + dy) for x, y in points]


def audition(g):
    start = g.picture("start")
    source_out, gain_in, gain_side, gain_out, meter_in = g.pins(start)
    filter_out, = g.pins(start, BLUE)
    # Filter's input runs into its link, which is the same blue: a row above, on the other edge.
    filter_in = (g.band(start)[0], filter_out[1] - 24)
    # Node rectangles from the band and the pins just found, for covering links.
    source = (source_out[0] - 93, source_out[1] - 78, source_out[0], source_out[1] + 17)
    filt = (filter_in[0], g.band(start)[1], filter_out[0], filter_out[1] + 17)
    links = dict(source_filter=(source_out, filter_in, BLUE), filter_gain=(filter_out, gain_in, LINK),
                 source_side=(source_out, gain_side, LINK), gain_meter=(gain_out, meter_in, LINK))
    shares = {k: g.on_link(start, a, b, c, hidden=[filt] if k == "source_side" else ()) for k, (a, b, c) in links.items()}
    # The gray link from the same pin lies over the first of the blue one.
    g.check("four links start where the pins are", all(s >= (0.8 if k == "source_filter" else 0.9) for k, s in shares.items()), shares=shares)
    g.drain()

    # Selection.
    x, y = next(p for p in cubic(source_out, gain_side) if p[0] > filt[2] + 20)  # it comes out from behind Filter
    g.at(x, y + 3)
    g.shell.button(PRESSED)
    out = g.drain()
    g.shell.button(RELEASED)
    img = g.picture("link")
    g.check("a press 3 from the sidechain link selects it alone",
            out == ["selected: nodes=[] links=[source-side]"] and g.on_link(img, source_out, gain_side, ACCENT, [filt]) >= 0.9, stdout=out)
    notes = (filt[0] + 60, filt[1] + 290)
    g.click(g.where, *notes)
    out = g.drain()
    img = g.picture("node")
    g.check("a click on Notes selects it alone", out == ["selected: nodes=[notes] links=[]"]
            and g.on_link(img, source_out, gain_side, LINK, [filt]) >= 0.9, stdout=out)
    empty = (900, 650)
    g.at(*empty)
    g.shell.button(PRESSED)
    held = g.drain()
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("a click on empty space clears on release", held == [] and out == ["selected: nodes=[] links=[]"], held=held, stdout=out)
    g.click(g.where, *gain_in)
    out = g.drain()
    g.check("a click on a pin selects nothing", out == [], stdout=out)
    g.check("and the picture is the opening one", same(g.picture(), start))

    # Gain, which starts behind Source, dragged across Filter and over Source.
    grab, by = (gain_in[0] + 64, filt[1] + 70), (-520, 20)
    g.at(*grab)
    g.shell.button(PRESSED)
    out = g.drain()
    g.check("a press on Gain selects it", out == ["selected: nodes=[gain] links=[]"], stdout=out)
    g.at(grab[0] - 4, grab[1] + 3)
    img = g.picture()
    g.check("travel within six leaves Gain in place", near(g.pins(img)[1], gain_in, 0))
    over = (-290, -30)
    g.travel(grab, (grab[0] + over[0], grab[1] + over[1]))
    img = g.picture("held-over-filter")
    got = g.pins(img)
    want = moved_by([gain_in, gain_side], *over)
    g.check("held over Filter, Gain is in front and keeps the grab", all(any(near(p, q, 0) for q in got) for p in want), pins=got, want=want)
    g.travel((grab[0] + over[0], grab[1] + over[1]), (grab[0] + by[0], grab[1] + by[1]))
    held = g.picture("held-over-source")
    got = g.pins(held)
    ins, side, away = moved_by([gain_in, gain_side, gain_out], *by)
    face = (ins[0], filt[1] + 80, away[0], away[1] + 17)
    g.check("held over Source, Gain covers its pin", len(got) == 4 and all(any(near(p, q, 0) for q in got) for p in (ins, side, away, meter_in))
            and face[0] < source_out[0] < face[2], pins=got)
    g.check("all three of Gain's links follow the held node",
            (shares := [g.on_link(held, filter_out, ins, LINK, [face, source, filt]),
                        g.on_link(held, source_out, side, LINK, [face, source, filt]),
                        g.on_link(held, away, meter_in, LINK, [face, source, filt])]) and all(s is None or s >= 0.9 for s in shares)
            and shares[2] is not None, shares=shares)
    out = g.drain()
    g.check("the held drag reports no move", out == [], stdout=out)
    g.shell.button(RELEASED)
    out = g.drain()
    placed = g.picture("placed")
    g.check("the release reports one move", out == ["moved: gain from (620, 140) to (100, 160)"], stdout=out)
    g.check("and the picture stays as it was held", same(placed, held))

    # A small excursion and back is not a move; Escape cancels one.
    grab = (meter_in[0] + 40, meter_in[1] - 60)
    g.at(*grab)
    g.shell.button(PRESSED)
    g.travel(grab, (grab[0] + 40, grab[1] + 40))
    g.travel((grab[0] + 40, grab[1] + 40), grab)
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("a drag back to its start reports no move", out == ["selected: nodes=[meter] links=[]"], stdout=out)
    before = g.picture()
    g.shell.button(PRESSED)
    g.travel(grab, (grab[0] - 200, grab[1] + 200))
    preview = g.picture("before-escape")
    g.chord("esc")
    after = g.picture("after-escape")
    g.at(grab[0] - 300, grab[1] + 100)
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("Escape puts the dragged node back", not same(preview, before) and same(after, before))
    g.check("and its later motion and release do nothing", out == [] and same(g.picture(), before), stdout=out)
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    g.drain()

    # Released outside the window: past its left edge.
    grab = notes
    g.at(*grab)
    g.shell.button(PRESSED)
    g.travel(grab, (-25, grab[1] + 120), 12)
    g.shell.button(RELEASED)
    out = g.drain()
    dx = -25 - grab[0]
    g.check("a node released outside the window reports one move there",
            out == ["selected: nodes=[notes] links=[]", f"moved: notes from (320, 340) to ({320 + dx:g}, 460)"], stdout=out)
    outside = g.picture("released-outside")
    g.at(300, 600)
    g.at(500, 500)
    out = g.drain()
    g.check("the unpressed pointer coming back moves nothing", out == [] and same(g.picture(), outside), stdout=out)

    # The other button during a drag.
    grab = (meter_in[0] + 40, meter_in[1] - 60)
    g.at(*grab)
    g.shell.button(PRESSED)
    g.travel(grab, (grab[0] + 50, grab[1]))
    g.middle(PRESSED)
    g.at(grab[0] + 60, grab[1] + 10)
    g.middle(RELEASED)
    g.travel((grab[0] + 60, grab[1] + 10), (grab[0] + 80, grab[1] + 60))
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("a middle click during a node drag neither ends nor changes it",
            out == ["selected: nodes=[meter] links=[]", "moved: meter from (880, 180) to (960, 240)"], stdout=out)
    meter_in = (meter_in[0] + 80, meter_in[1] + 60)
    home = g.picture("rearranged")

    # Pan with the middle button, from over Filter's Cutoff slider. Meter's pin is the
    # rightmost.
    grab = (filt[0] + 60, filt[1] + 60)
    shift = lambda img: tuple(p - q for p, q in zip(max(g.pins(img)), meter_in))
    g.at(*grab)
    g.middle(PRESSED)
    g.travel(grab, (grab[0] + 90, grab[1] + 70))
    img = g.picture("panned")
    out = g.drain()
    g.check("a middle drag from a slider pans and edits nothing", shift(img) == (90, 70) and out == [], moved=shift(img), stdout=out)
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    g.travel((grab[0] + 90, grab[1] + 70), (-25, grab[1] + 100))
    img = g.picture("pan-outside")
    want = (-25 - grab[0], 100)
    out = g.drain()
    g.check("the pan goes on outside the window, past a left click", shift(img) == want and out == [], moved=shift(img), want=want, stdout=out)
    g.middle(RELEASED)
    g.travel((-25, grab[1] + 100), (600, 500))
    out = g.drain()
    g.check("released outside, it stays where it was", same(g.picture(), img) and out == [], stdout=out)
    g.middle(PRESSED)
    g.travel((600, 500), (700, 400))
    g.chord("esc")
    kept = g.picture()
    g.at(300, 300)
    g.middle(RELEASED)
    g.check("Escape ends a pan and keeps what it showed", shift(kept) == (want[0] + 100, 0) and same(g.picture(), kept), moved=shift(kept))
    g.chord("ctrl", "zero")
    out = g.drain()
    g.check("Ctrl+0 restores the view and keeps the moved nodes", out == ["view: reset"] and same(g.picture("reset"), home), stdout=out)

    # Zoom around Filter's top left, which is not at the canvas's center. A
    # node's corner is a canvas point; an output pin is not one, because it
    # follows text whose width does not scale exactly.
    corner = g.band(home)[:2]
    g.at(*corner)
    time.sleep(0.2)
    # A first notch after pointer motion may be lost under XWayland, the
    # accepted limit in docs/current/ui.md, so count notches by their effect.
    levels, wide = [1, 1.1, 1.2, 1.3, 1.4, 1.5], g.band(home)
    lost, steps, last = 0, [], home
    labels = 0  # Filter's width in canvas units below 100%, where it shows labels

    def notch(direction):
        g.key("ctrl", PRESSED)
        g.shell.eval(f"__p.notify_discrete_scroll(0, imports.gi.Clutter.ScrollDirection.{direction}, imports.gi.Clutter.ScrollSource.WHEEL); 1")
        time.sleep(0.05)
        g.key("ctrl", RELEASED)
        return g.picture()

    def zoom(direction, levels):
        nonlocal lost, last, labels
        for z in levels:
            img = notch(direction)
            if same(img, last) and not steps:
                lost += 1
                img = notch(direction)
            l, t, r, _ = g.band(img)
            edge = max((p[0] for p in g.pins(img)), default=None)  # Meter's left edge, unless it is off the canvas
            if z < 1 and not labels:
                labels = (r - l) / z
            steps.append(dict(zoom=z, ratio=round((r - l) / (labels if z < 1 else wide[2] - wide[0]), 3), corner=(l, t), meter=edge))
            last = img
        return last

    top = zoom("UP", levels[1:])
    g.picture("zoom-150")
    g.check("up at 150% does nothing more", same(notch("UP"), top))
    zoom("DOWN", [1.4, 1.3, 1.2, 1.1, 1, 0.9, 0.8, 0.7, 0.6, 0.5, 0.4, 0.25])
    g.picture("zoom-25")
    low = last
    g.check("down at 25% does nothing more", same(notch("DOWN"), low))
    zoom("UP", [0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1])
    g.check("each notch is one level", all(abs(s["ratio"] - s["zoom"]) <= 0.05 for s in steps), steps=steps)
    g.check("Filter's corner stays under the pointer at every level", all(near(s["corner"], corner, 1) for s in steps), corner=corner,
            lost_first_notch=lost)
    reach = [(s["zoom"], s["meter"], corner[0] + (meter_in[0] - corner[0]) * s["zoom"]) for s in steps if 0.5 <= s["zoom"] <= 1.4]  # smaller pins are too few pixels to find
    g.check("and Meter's edge lies in proportion", all(x is not None and abs(x - want) <= 1.5 for _, x, want in reach), reach=reach)
    g.check("zooming in and out returns to the same picture", same(last, home))
    g.check("the wheel reports nothing", (out := g.drain()) == [], stdout=out)
    for _ in range(2):
        g.shell.eval("__p.notify_discrete_scroll(0, imports.gi.Clutter.ScrollDirection.UP, imports.gi.Clutter.ScrollSource.WHEEL); 1")
        time.sleep(0.1)
    g.check("the plain wheel does nothing", same(g.picture(), home))

    # A node dragged while zoomed moves by the travel over the zoom.
    for _ in range(5):
        notch("DOWN")
    img = g.picture("zoom-50")
    pin50 = max(g.pins(img))  # Meter's input, the rightmost
    grab = (pin50[0] + 20, pin50[1] - 30)
    g.at(*grab)
    g.shell.button(PRESSED)
    g.travel(grab, (grab[0] + 60, grab[1] - 40))
    g.shell.button(RELEASED)
    out = g.drain()
    img = g.picture()
    g.check("at 50% Meter moves twice the pointer's travel", out == ["moved: meter from (960, 240) to (1080, 160)"]
            and near(max(g.pins(img)), (pin50[0] + 60, pin50[1] - 40), 0), stdout=out)
    g.chord("ctrl", "zero")
    g.drain()

    # The reset ends a drag that is still held.
    settled = g.picture()
    grab = (meter_in[0] + 160, meter_in[1] - 140)
    g.at(*grab)
    g.shell.button(PRESSED)
    g.travel(grab, (grab[0] - 300, grab[1] + 200))
    g.chord("ctrl", "zero")
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("Ctrl+0 during a drag cancels it", out == ["view: reset"] and same(g.picture(), settled), stdout=out)

    g.at(700, 650)
    time.sleep(1)
    before = g.cpu_ticks()
    time.sleep(3)
    used = g.cpu_ticks() - before
    g.check("a settled window is idle", used <= 1, ticks=used)
    g.chord("ctrl", "q")
    out = g.drain()
    g.check("Ctrl+Q quits", out == ["window: quit"], stdout=out)
    g.finish("Ctrl+Q")


def controls(g):
    """Sliders inside nodes, the wheel's two uses, and drawing connections."""
    start = g.picture("start")
    source_out, gain_in, gain_side, gain_out, meter_in = g.pins(start)
    filter_out, = g.pins(start, BLUE)
    filt = g.band(start)
    gain = (filt[0] + 300, filt[1] + 60)  # node corners, by the example's positions
    row, y = 59, gain[1] + 59             # Level's row, below Gain's corner
    at = lambda value: gain[0] + 17 + 122 * value
    level = lambda img: g.setting(img, gain, row)
    g.check("Level starts at 0.8", abs(level(start) - 0.8) < 0.01, level=level(start))
    g.drain()

    # Notes over the right of Level's field, thumb and all.
    grab = (filt[0] + 60, filt[1] + 290)
    to = (gain[0] + 70 + 60, y - 30 + 30)
    g.at(*grab)
    g.shell.button(PRESSED)
    g.travel(grab, to)
    g.shell.button(RELEASED)
    out = g.drain()
    covered = g.picture("covered")
    g.check("Notes lies over Level", len(out) == 2 and out[0] == "selected: nodes=[notes] links=[]", stdout=out)
    g.at(at(0.8), y)
    g.shell.button(PRESSED)
    g.at(at(0.8) + 5, y)
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("a press on the covered part changes nothing", out == [] and same(g.picture(), covered), stdout=out)
    g.at(at(0.2), y)
    g.shell.button(PRESSED)
    img = g.picture("raised")
    g.check("a press on the exposed track sets Level and raises Gain", abs(level(img) - 0.2) < 0.01, level=level(img))
    g.check("without moving Gain", all(any(near(p, q, 0) for q in g.pins(img)) for p in (gain_in, gain_side, gain_out)), pins=g.pins(img))
    g.travel((at(0.2), y), (at(0.5), y + 250))
    img = g.picture("dragged-below")
    g.check("the drag goes on outside the node", abs(level(img) - 0.5) < 0.01, level=level(img))
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("and selects and moves nothing", out == [], stdout=out)

    # The keyboard, then the wheel.
    g.chord("right")
    a = level(g.picture())
    g.chord("pagedown")
    b = level(g.picture())
    g.check("an arrow and Page Down step Level", abs(a - 0.51) < 0.01 and abs(b - 0.41) < 0.01, levels=(a, b))
    g.chord("tab")
    g.chord("end")
    img = g.picture("cutoff")
    cutoff = g.setting(img, filt, row)
    g.check("Tab and End take Cutoff to its end", abs(cutoff - 1) < 0.01 and abs(level(img) - b) < 0.001, cutoff=cutoff)
    g.at(at(0.6), y)
    a = level(g.turn("UP"))
    b = level(g.turn("UP", "ctrl"))
    img = g.turn("DOWN", "ctrl", "alt")
    c = level(img)
    g.check("the wheel steps Level finely and Ctrl coarsely", abs(a - 0.42) < 0.01 and abs(b - 0.52) < 0.01 and abs(c - 0.51) < 0.01, levels=(a, b, c))
    g.check("and zooms nothing", g.band(img) == filt)
    out = g.drain()
    g.check("none of it reports an edit of the graph", out == [], stdout=out)

    # Zooming in over the value's label brings the slider up under the pointer.
    g.at(gain[0] + 30, gain[1] + 400)
    g.turn("DOWN", "ctrl")
    img = g.turn("DOWN", "ctrl")
    pin = [p for p in g.pins(img) if p[0] > filt[0] + 100][0]  # Gain's Input, its first pin past Filter's corner
    spot = (int(pin[0] + 40), int(pin[1] - 24 * 0.8))
    g.picture("label-80")
    g.at(*spot)
    g.turn("UP", "ctrl")
    img = g.turn("UP", "ctrl")
    g.picture("slider-100")
    pin = [p for p in g.pins(img) if p[0] > filt[0] + 100][0]
    corner = (pin[0], pin[1] - (gain_in[1] - gain[1]))
    box = (corner[0] + 8, corner[1] + 44, corner[0] + 148, corner[1] + 74)
    px = img.load()
    under = sum(px[spot[0] + i, spot[1]] == FIELD for i in range(-15, 16))
    g.check("at 100% the pointer is inside Level's field", box[0] < spot[0] < box[2] and box[1] < spot[1] < box[3] and under > 10,
            pointer=spot, field=box, face=under)
    value = g.setting(img, corner, row)
    img = g.turn("UP", "ctrl")
    g.picture("held-110")
    pin = [p for p in g.pins(img) if p[0] > filt[0] + 100][0]
    corner = (pin[0], pin[1] - 1.1 * (gain_in[1] - gain[1]))
    kept = g.setting(img, corner, row, 1.1)
    wide = g.band(img)
    g.check("the next notch goes on to 110% and leaves Level alone", abs((wide[2] - wide[0]) / (filt[2] - filt[0]) - 1.1) < 0.02
            and abs(kept - value) < 0.01, band=wide, level=(value, kept))
    g.at(spot[0] + 8, spot[1])
    img = g.turn("UP", "ctrl")
    got = g.setting(img, corner, row, 1.1)
    g.check("eight along the field, a notch is a coarse edit and no zoom", abs(got - kept - 0.1) < 0.01 and g.band(img) == wide, level=got)
    g.chord("ctrl", "zero")
    g.drain()
    home = g.picture("reset")
    g.check("Level keeps its value through the reset", abs(level(home) - got) < 0.015, level=level(home))

    # Connections, from either side.
    def halo(img, pin):
        px = img.load()
        return all(px[int(pin[0]) + dx, int(pin[1]) + dy] == ACCENT for dx, dy in ((7, 0), (-7, 0), (0, 7), (0, -7)))

    loose = (filter_out[0] + 14, filter_out[1] + 9)
    g.at(gain_side[0] - 8, gain_side[1])  # off the pin and outside its node
    g.shell.button(PRESSED)
    g.travel(gain_side, loose)
    img = g.picture("snapped")
    g.check("a drag from Sidechain snaps to Filter's output", halo(img, filter_out) and g.on_link(img, filter_out, gain_side, FOREGROUND) >= 0.9,
            share=g.on_link(img, filter_out, gain_side, FOREGROUND))
    g.chord("esc")
    g.check("Escape takes the preview away", same(g.picture(), home))
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("and the release asks for nothing", out == [] and same(g.picture(), home), stdout=out)
    g.at(*filter_out)
    g.shell.button(PRESSED)
    g.travel(filter_out, (loose[0] + 20, loose[1] + 90))
    free = g.picture("loose")
    g.check("away from any input the preview follows the pointer", not halo(free, gain_side) and g.on_link(free, filter_out, (loose[0] + 20, loose[1] + 90), FOREGROUND) >= 0.9)
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("released there it asks for nothing", out == [], stdout=out)
    g.at(*gain_side)
    g.shell.button(PRESSED)
    g.travel(gain_side, loose)
    g.shell.button(RELEASED)
    out = g.drain()
    img = g.picture("connected")
    g.check("released on the output, one link appears", out == ["connected: filter.out to gain.side as link-1"]
            and g.on_link(img, filter_out, gain_side, LINK) >= 0.9, stdout=out)
    g.at(*filter_out)
    g.shell.button(PRESSED)
    g.travel(filter_out, (gain_side[0] - 10, gain_side[1] + 8))
    snapped = g.picture("snapped-reverse")
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("the same pair from the other side snaps and is rejected", halo(snapped, gain_side)
            and out == ["rejected: filter.out to gain.side is already connected"] and same(g.picture(), img), stdout=out)

    middle = list(cubic(filter_out, gain_side))[20]
    g.click(g.where, *middle)
    out = g.drain()
    grab, by = (gain[0] + 60, gain[1] + 14), (60, 170)
    g.at(*grab)
    g.shell.button(PRESSED)
    g.travel(grab, (grab[0] + by[0], grab[1] + by[1]))
    g.shell.button(RELEASED)
    moved = g.drain()
    img = g.picture("followed")
    end, = moved_by([gain_side], *by)
    g.check("the new link selects like the others", out == ["selected: nodes=[] links=[link-1]"], stdout=out)
    g.check("and follows Gain at one end and Filter at the other", moved == ["selected: nodes=[gain] links=[]", "moved: gain from (620, 140) to (680, 310)"]
            and g.on_link(img, filter_out, end, LINK) >= 0.9, stdout=moved)

    g.at(700, 700)
    time.sleep(1)
    before = g.cpu_ticks()
    time.sleep(3)
    used = g.cpu_ticks() - before
    g.check("a settled window is idle", used <= 1, ticks=used)
    g.chord("ctrl", "q")
    g.drain()
    g.finish("Ctrl+Q")


def close_window(g):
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
    if any(out.glob("*.png")) or (out / "summary.json").exists():
        parser.error(f"{out} holds an earlier run; use a fresh directory")
    env = dict(os.environ, GDK_BACKEND=args.gdk_backend)
    shell = Shell()
    shell.devices()
    summary = dict(gdk_backend=args.gdk_backend, checks=[])
    for name, body in (("nodecanvas", audition), ("controls", controls), ("close", close_window)):
        g = None
        try:
            g = Graph(shell, args.binary, out, env, (), name)
            body(g)
        except (Failure, OSError, ValueError, KeyError, IndexError, subprocess.SubprocessError) as err:
            summary.setdefault("failures", []).append(f"{name}: {type(err).__name__}: {err}")
        finally:
            if g:
                summary["checks"] += [dict(c, run=name) for c in g.checks]
                if g.process.poll() is None:
                    g.process.kill()
                    g.process.wait()
    summary["passed"] = "failures" not in summary and all(c["ok"] for c in summary["checks"])
    (out / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(dict(passed=summary["passed"], failures=summary.get("failures"), count=len(summary["checks"]),
                          failed=[c for c in summary["checks"] if not c["ok"]]), indent=1))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
