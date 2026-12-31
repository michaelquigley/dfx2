#!/usr/bin/env python3
"""Example ports stage 8.1: drive dfx2_example_nodecanvas with real compositor
input inside the nested GNOME Shell that the synthetic mixer's controls_drive.py
provides (--exec).

The example has no audition hooks. Pins are found in the compositor's own pixels
by their color and size. Links are checked by sampling dfx's cubic between the
pins found, computed here and not taken from the framework. Selections, completed
moves and the reset are the example's own stdout lines, so a picture that moves
without a line is a preview. The middle button is the shell's virtual pointer's,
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
base.EV.update(esc=1)
Failure, Shell, PRESSED, RELEASED = base.Failure, base.Shell, base.PRESSED, base.RELEASED
MIDDLE = 2  # Clutter's numbering in this shell, where left is 1
ACCENT = base.ACCENT
BACKGROUND, FOREGROUND = (30, 31, 36), (232, 230, 227)
BLUE = (82, 140, 217)


def mix(t):
    return tuple(int(a + (b - a) * t + 0.5) for a, b in zip(BACKGROUND, FOREGROUND))


PIN, LINK, FACE = mix(0.75), mix(0.55), mix(0.08)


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
    # Node rectangles beside the pins just found, for covering links.
    source = (source_out[0] - 93, source_out[1] - 78, source_out[0], source_out[1] + 17)
    filt = (filter_in[0], filter_in[1] - 101, filter_out[0], filter_out[1] + 17)
    links = dict(source_filter=(source_out, filter_in, BLUE), filter_gain=(filter_out, gain_in, LINK),
                 source_side=(source_out, gain_side, LINK), gain_meter=(gain_out, meter_in, LINK))
    shares = {k: g.on_link(start, a, b, c, hidden=[filt] if k == "source_side" else ()) for k, (a, b, c) in links.items()}
    g.check("four links start where the pins are", all(s >= 0.9 for s in shares.values()), shares=shares)
    g.drain()

    # Selection.
    points = list(cubic(source_out, gain_side))
    x, y = points[30]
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
    grab, by = (gain_in[0] + 64, gain_in[1] - 60), (-520, 20)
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
    face = (ins[0], ins[1] - 78, away[0], away[1] + 17)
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

    # Pan with the middle button, from over Filter. Meter's pin is the rightmost.
    grab = (filt[0] + 60, filt[1] + 60)
    shift = lambda img: tuple(p - q for p, q in zip(max(g.pins(img)), meter_in))
    g.at(*grab)
    g.middle(PRESSED)
    g.travel(grab, (grab[0] + 90, grab[1] + 70))
    img = g.picture("panned")
    out = g.drain()
    g.check("a middle drag from a node pans and edits nothing", shift(img) == (90, 70) and out == [], moved=shift(img), stdout=out)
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

    def notch(direction):
        g.key("ctrl", PRESSED)
        g.shell.eval(f"__p.notify_discrete_scroll(0, imports.gi.Clutter.ScrollDirection.{direction}, imports.gi.Clutter.ScrollSource.WHEEL); 1")
        time.sleep(0.05)
        g.key("ctrl", RELEASED)
        return g.picture()

    def zoom(direction, levels):
        nonlocal lost, last
        for z in levels:
            img = notch(direction)
            if same(img, last) and not steps:
                lost += 1
                img = notch(direction)
            l, t, r, _ = g.band(img)
            edge = max((p[0] for p in g.pins(img)), default=None)  # Meter's left edge, unless it is off the canvas
            steps.append(dict(zoom=z, ratio=round((r - l) / (wide[2] - wide[0]), 3), corner=(l, t), meter=edge))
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
    for name, body in (("nodecanvas", audition), ("close", close_window)):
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
