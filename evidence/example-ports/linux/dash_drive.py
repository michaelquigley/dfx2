#!/usr/bin/env python3
"""Example ports stage 5: drive dfx2_example_dash with real compositor input
inside the nested GNOME Shell that the synthetic mixer's controls_drive.py
provides (--exec).

The example has no audition hooks. Panels, gutters and the dash itself are
measured in the compositor's own pixels, so window decorations, root padding,
the toolbar and the status line never count. Operations and stored sizes are
read from the example's stdout. The cursor is the compositor's own: its sprite's
hot spot, at a corner for the arrow and central for a resize cursor. Input comes
from the shell's virtual devices, not a physical one.

    python3 controls_drive.py DASH --out DIR --no-text --exec \\
        python3 dash_drive.py DASH --out DIR [--gdk-backend x11]
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import time

from PIL import Image

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("actions_drive", HERE / "actions_drive.py")
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)
base.TITLE = TITLE = "Dash"
base.EV.update(l=38, t=20, b=48, p=25, d=32)
Failure, Shell, PRESSED, RELEASED = base.Failure, base.Shell, base.PRESSED, base.RELEASED
PANEL, ACCENT = base.PANEL, base.ACCENT
BACKGROUND = (30, 31, 36)
PADDING, GUTTER = 16, 6
START = [300, 250, 200, 150]  # stored left, right, top, bottom
DEFAULT_LABEL = ("shift", "alt", "d")


def sizes(left, right, top, bottom):
    return f"sizes: left {left} right {right} top {top} bottom {bottom}"


def runs(values):
    """Spans between background runs, as (start, end)."""
    spans, start = [], None
    for i, v in enumerate(list(values) + [BACKGROUND]):
        if v != BACKGROUND and start is None:
            start = i
        elif v == BACKGROUND and start is not None:
            spans.append((start, i))
            start = None
    return spans


class Dash(base.Example):
    def bounds(self, img):
        """The dash's rectangle: the extent of the panel color."""
        w, h = img.size
        px = img.load()
        xs = [x for x in range(w) if sum(px[x, y] == PANEL for y in range(h)) >= 12]
        ys = [y for y in range(h) if sum(px[x, y] == PANEL for x in range(w)) >= 12]
        if not xs or not ys:
            raise Failure("no panels on screen")
        # Skip the outline a focused part draws over its outermost pixels.
        x0, x1, y0, y1 = min(xs), max(xs) + 1, min(ys), max(ys) + 1
        edge = lambda x, y: 0 <= x < w and 0 <= y < h and px[x, y] == ACCENT
        x0 -= edge(x0 - 1, y1 - 8)
        x1 += edge(x1, y1 - 8)
        y0 -= edge(x0 + 8, y0 - 1)
        y1 += edge(x0 + 8, y1)
        return x0, y0, x1, y1

    def row(self, img, box, y):
        px = img.load()
        return [(box[0] + a, box[0] + b) for a, b in runs(px[x, y] for x in range(box[0], box[2]))]

    def column(self, img, box, x):
        px = img.load()
        return [(box[1] + a, box[1] + b) for a, b in runs(px[x, y] for y in range(box[1], box[3]))]

    def measure(self, name=None):
        """The dash's rectangle and, along each axis, the spans of its parts,
        read on lines that cross only panel faces and gutters."""
        frame, img = self.shot(name)
        box = self.bounds(img)
        bands = self.column(img, box, box[0] + 2)
        middle = bands[1] if len(bands) == 3 else bands[0]
        across = self.row(img, box, middle[1] - 3)
        self.last = dict(frame=frame, img=img, box=box, bands=bands, across=across)
        return self.last

    def parts(self):
        """Interior points and gutter centers under horizontal precedence with every panel shown."""
        m = self.last
        (tt, tb), (mt, mb), (bt, bb) = m["bands"]
        left, center, right = m["across"]
        x0, _, x1, _ = m["box"]
        return dict(left=(left[0] + 8, mb - 8), center=(center[0] + 8, mb - 8), right=(right[0] + 8, mb - 8),
                    top=(x0 + 8, tb - 8), bottom=(x0 + 8, bb - 8),
                    g_left=(left[1] + 3, mt + 20), g_right=(right[0] - 3, mt + 20), g_top=(x0 + 60, tb + 3), g_bottom=(x0 + 60, bt - 3))

    def at(self, x, y):
        f = self.last["frame"]
        self.shell.pointer(f["x"] + x, f["y"] + y)
        time.sleep(0.05)

    def press(self, x, y):
        self.click(self.last["frame"], x, y)

    def drag(self, x, y, *steps):
        self.at(x, y)
        self.shell.button(PRESSED)
        for dx, dy in steps:
            time.sleep(0.05)
            self.at(x + dx, y + dy)
        self.shell.button(RELEASED)

    def toolbar(self):
        """Centers of the toolbar's checked boxes, left to right."""
        m = self.last
        px, (x0, y0, x1, _) = m["img"].load(), m["box"]
        xs = [x for x in range(x0, x1) if sum(px[x, y] == ACCENT for y in range(y0 - 45, y0 - 6)) >= 5]
        groups = []
        for x in xs:
            if groups and x - groups[-1][-1] <= 4:
                groups[-1].append(x)
            else:
                groups.append([x])
        ys = [y for y in range(y0 - 45, y0 - 6) if any(px[x, y] == ACCENT for x in xs)]
        return [((g[0] + g[-1]) // 2, (min(ys) + max(ys)) // 2) for g in groups]

    def cursor(self):
        """arrow or resize, from the compositor's cursor sprite."""
        time.sleep(0.3)
        x, y, w = json.loads(json.loads(self.shell.eval(
            "(() => { const t = global.backend.get_cursor_tracker(); const [x, y] = t.get_hot(); "
            "return JSON.stringify([x, y, t.get_sprite().get_width()]); })()")))
        return "resize" if abs(x - w / 2) <= 2 and abs(y - w / 2) <= 2 else "arrow"

    def burst(self, name, keys, times):
        """Press a chord and capture the window at times in milliseconds after
        it, all from inside the shell."""
        f = self.frame()
        self.shell.eval("globalThis.__captured = []; 1")
        paths = [self.out / f"{self.name}-{name}-{t:03d}ms.png" for t in times]
        events = "".join(f"__k.notify_key(0, {base.EV[k]}, {PRESSED});" for k in keys)
        events += "".join(f"__k.notify_key(0, {base.EV[k]}, {RELEASED});" for k in reversed(keys))
        shots = "".join(
            f"GLib.timeout_add(0, {t}, () => {{ const s = Gio.File.new_for_path({json.dumps(str(p))}).replace(null, false, 0, null); "
            f"new Shell.Screenshot().screenshot_area({f['x']}, {f['y']}, {f['w']}, {f['h']}, s, (o, r) => {{ "
            f"try {{ o.screenshot_area_finish(r); s.close(null); globalThis.__captured.push({t}); }} catch (e) {{ logError(e); }} }}); "
            f"return false; }});" for t, p in zip(times, paths))
        self.shell.eval(f"(() => {{ const {{GLib, Gio, Shell}} = imports.gi; {events} {shots} return 1; }})()")
        deadline = time.monotonic() + 10
        while (done := sorted(json.loads(self.shell.eval("globalThis.__captured")))) != sorted(times):
            if time.monotonic() > deadline:
                raise Failure(f"{name}: captures completed at {done} of {list(times)} ms")
            time.sleep(0.1)
        images = [Image.open(p).convert("RGB") for p in paths]
        if any(i.size != (f["w"], f["h"]) for i in images):
            raise Failure(f"{name}: captures of {[i.size for i in images]}, window {f['w']}x{f['h']}")
        return images

    def resize_dash(self, width=None, height=None, name=None):
        """Size the window until the measured dash has the wanted extent. The
        status line wraps in a narrow window, so the height is measured again."""
        for _ in range(3):
            f, box = self.last["frame"], self.last["box"]
            w = f["w"] + (width - (box[2] - box[0]) if width else 0)
            h = f["h"] + (height - (box[3] - box[1]) if height else 0)
            if (w, h) == (f["w"], f["h"]):
                break
            self.shell.on_window(TITLE, f"w.move_resize_frame(true, 40, 80, {w}, {h});")
            time.sleep(0.8)
            self.measure(name)
        return self.last


def lengths(spans):
    return [b - a for a, b in spans]


def audition(g):
    out = g.drain()
    g.check("the stored sizes are printed at the start", out == [sizes(*START)], stdout=out)
    m = g.measure("start")
    x0, y0, x1, y1 = m["box"]
    g.check("start: horizontal precedence at the stored sizes",
            lengths(m["across"]) == [300, x1 - x0 - 562, 250] and lengths(m["bands"]) == [200, y1 - y0 - 362, 150],
            dash=m["box"], across=m["across"], bands=m["bands"])
    boxes = g.toolbar()
    if len(boxes) != 4:
        raise Failure(f"toolbar boxes {boxes}")
    at = g.parts()
    center = (m["across"][1][0], m["bands"][1][0], m["across"][1][1], m["bands"][1][1])
    g.check("the default center is outlined", g.outlined(m["img"], center))

    # Routing.
    g.chord(*DEFAULT_LABEL)
    out = g.drain()
    g.check("nothing focused: Shift+Alt+D is the center's", out == ["center: size label off"], stdout=out)
    g.chord(*DEFAULT_LABEL)
    g.drain()
    for part in ("left", "right", "top", "bottom"):
        g.press(*at[part])
        g.chord(*DEFAULT_LABEL)
        g.chord(*DEFAULT_LABEL)
        out = g.drain()
        g.check(f"{part} focused: only its label toggles", out == [f"{part}: size label off", f"{part}: size label on"], stdout=out)
    g.press(*at["left"])
    m = g.measure("left-focused")
    left = (m["across"][0][0], m["bands"][1][0], m["across"][0][1], m["bands"][1][1])
    g.check("left is outlined and the center is not", g.outlined(m["img"], left) and not g.outlined(m["img"], center))
    g.press(*boxes[1])
    g.chord(*DEFAULT_LABEL)
    out = g.drain()
    m = g.measure("toolbar-focus")
    g.check("toolbar focus returns the default to the center, with left still shown",
            out == ["right: hidden", "center: size label off"] and lengths(m["across"])[0] == 300 and len(m["across"]) == 2, stdout=out)
    g.chord(*DEFAULT_LABEL)
    g.press(*boxes[1])
    out = g.drain()
    g.check("the checkbox shows right again", out == ["center: size label on", "right: shown"] and lengths(g.measure()["across"])[2] == 250,
            stdout=out)
    g.press(*at["left"])
    g.chord("alt", "l")
    g.chord(*DEFAULT_LABEL)
    g.chord(*DEFAULT_LABEL)
    g.chord("alt", "l")
    out = g.drain()
    g.check("hiding the focused edge returns the default to the center",
            out == ["left: hidden", "center: size label off", "center: size label on", "left: shown"], stdout=out)
    for key, edge in (("t", "top"), ("b", "bottom")):
        g.chord("alt", key)
        hidden = g.drain()
        bands = lengths(g.measure()["bands"])
        g.chord("alt", key)
        out = hidden + g.drain()
        g.check(f"Alt+{key.upper()} toggles {edge}", out == [f"{edge}: hidden", f"{edge}: shown"] and len(bands) == 2, stdout=out, bands=bands)

    # A transition after an idle gap.
    g.measure()
    time.sleep(3)
    g.drain()
    for name, settled in (("hide-right", False), ("show-right", True)):
        widths = []
        for img in g.burst(name, ("alt", "r"), (20, 50, 80, 110, 400)):
            box = g.last["box"]
            spans = g.row(img, box, g.last["bands"][1][1] - 3)
            widths.append(spans[2][1] - spans[2][0] if len(spans) == 3 else 0)
            if len(spans) == 3 and 0 < widths[-1] < 250:
                px = img.load()
                (a, b), (top, bottom) = spans[2], g.last["bands"][1]
                empty = all(px[x, y] == PANEL for x in range(a, b) for y in range(top, bottom, 5))
                g.check(f"{name}: the moving panel is an empty face at {widths[-1]}", empty)
        want = sorted(widths, reverse=not settled)
        g.check(f"{name}: after an idle gap the panel moves and settles",
                widths == want and widths[-1] == (250 if settled else 0) and any(0 < w < 250 for w in widths), widths=widths)
    g.drain()

    # Precedence.
    g.press(*at["left"])
    g.chord("alt", "p")
    g.chord(*DEFAULT_LABEL)
    g.chord(*DEFAULT_LABEL)
    out = g.drain()
    frame, img = g.shot("vertical")
    box = g.bounds(img)
    middle = g.row(img, box, box[1] + 2)
    g.check("Alt+P gives left and right the corners and keeps left's focus",
            out == ["precedence: vertical", "left: size label off", "left: size label on"] and box == (x0, y0, x1, y1)
            and len(g.column(img, box, box[0] + 2)) == 1 and lengths(middle) == [300, x1 - x0 - 562, 250]
            and lengths(g.column(img, box, middle[1][0] + 2)) == [200, y1 - y0 - 362, 150], stdout=out)
    g.press(boxes[3][0] + 200, boxes[3][1])  # the Swap precedence button
    out = g.drain()
    m = g.measure("swapped-back")
    g.check("the toolbar button swaps back", out == ["precedence: horizontal"] and len(m["bands"]) == 3, stdout=out)

    # Resizing, with the compositor's cursor.
    at = g.parts()
    for i, (edge, dx, dy) in enumerate((("left", -1, 0), ("right", 1, 0), ("top", 0, -1), ("bottom", 0, 1))):
        x, y = at[f"g_{edge}"]
        g.at(*at["center"])
        before = g.cursor()
        g.at(x, y)
        over = g.cursor()
        g.shell.button(PRESSED)
        g.at(x + 20 * dx, y + 20 * dy)
        g.at(x + 40 * dx, y + 40 * dy)
        g.at(x + 40 * dx + 90 * abs(dy), y + 40 * dy + 60 * abs(dx))  # along the gutter's own axis: no change
        shown = g.measure(f"drag-{edge}")
        g.shell.button(RELEASED)
        out = g.drain()
        want = list(START)
        want[i] -= 40
        spans = lengths(shown["across"] if dx else shown["bands"])
        g.check(f"dragging {edge}'s gutter out shrinks it by the pointer's travel",
                out and out[-1] == sizes(*want) and spans[0 if edge in ("left", "top") else 2] == want[i], stdout=out, spans=spans)
        px = shown["img"].load()
        gx = shown["across"][0][1] if edge == "left" else shown["across"][2][0] - GUTTER
        gy = shown["bands"][0][1] if edge == "top" else shown["bands"][2][0] - GUTTER
        lit = any(px[a, b] == ACCENT for a in (range(gx + 1, gx + 5) if dx else range((x0 + x1) // 2 - 8, (x0 + x1) // 2 + 8))
                  for b in (range(shown["bands"][1][0] + 20, shown["bands"][1][1] - 20) if dx else range(gy + 1, gy + 5)))
        g.check(f"{edge}'s grip mark lights during the drag", lit)
        g.check(f"{edge}: arrow off the gutter, resize over it", [before, over] == ["arrow", "resize"], cursors=[before, over])
        g.drag(x + 40 * dx, y + 40 * dy, (0, 0), (-40 * dx, -40 * dy))
        out = g.drain()
        g.check(f"{edge} drags back", out and out[-1] == sizes(*START), stdout=out)

        # Past the panel's minimum the gutter stops and the pointer goes on, so
        # only the held press can show a resize cursor there. The release comes
        # at that same point, and nothing moves before the next sample.
        minimum = 120 if dx else 80
        travel = START[i] - minimum
        g.at(x, y)
        g.shell.button(PRESSED)
        for step in (travel // 2, travel, travel + 40):
            g.at(x + step * dx, y + step * dy)
        held = g.cursor()
        m = g.measure(f"past-limit-{edge}")
        px, py = x + (travel + 40) * dx, y + (travel + 40) * dy
        spans = m["across"] if dx else m["bands"]
        inside = [s for s in spans if s[0] <= (px if dx else py) < s[1]]
        clear = min(px - inside[0][0], inside[0][1] - px) if dx and inside else min(py - inside[0][0], inside[0][1] - py) if inside else 0
        g.shell.button(RELEASED)
        released = g.cursor()
        want = list(START)
        want[i] = minimum
        out = g.drain()
        stopped = lengths(spans)[0 if edge in ("left", "top") else 2]
        g.check(f"{edge}: past its minimum the cursor holds off the gutter, and the release alone restores the arrow",
                [held, released] == ["resize", "arrow"] and clear >= 10 and stopped == minimum and out[-1:] == [sizes(*want)],
                cursors=[held, released], pointer=[px, py], spans=spans, clear_of_gutters=clear, stdout=out)
        g.drag(x + travel * dx, y + travel * dy, (-travel // 2 * dx, -travel // 2 * dy), (-travel * dx, -travel * dy))
        out = g.drain()
        g.check(f"{edge} returns from its minimum", out[-1:] == [sizes(*START)], stdout=out)

    # A held press is canceled by hiding its panel. The pointer never moves.
    x, y = at["g_left"]
    g.at(x, y)
    g.shell.button(PRESSED)
    held = g.cursor()
    g.chord("alt", "l")
    out = g.drain()
    canceled = g.cursor()
    g.at(x - 40, y)
    g.shell.button(RELEASED)
    out += g.drain()
    g.check("Alt+L cancels left's drag and restores the arrow under a still pointer",
            [held, canceled] == ["resize", "arrow"] and out == ["left: hidden"], cursors=[held, canceled], stdout=out)
    g.at(x, y)
    g.chord("alt", "l")
    g.drain()
    g.check("showing left again puts the cursor back under a still pointer", g.cursor() == "resize")
    g.press(x, y)
    out = g.drain()
    g.check("a click on a gutter changes nothing", out == [], stdout=out)

    # Hover does no frame work: the same number of moves in a drag, each of
    # which renders, is the yardstick.
    g.measure()

    def moves(step):
        time.sleep(0.5)
        before = g.cpu_ticks()
        for i in range(40):
            g.at(x, y + i % 20)
            g.at(x + step, y)
        time.sleep(0.3)
        return g.cpu_ticks() - before

    hover = moves(30)
    g.at(x, y)
    g.shell.button(PRESSED)
    dragged = moves(-30)
    g.at(x, y)
    g.shell.button(RELEASED)
    out = g.drain()
    g.check("hovering in and out of a gutter renders nothing", out[-1:] == [sizes(*START)] and hover * 5 < dragged,
            hover_ticks=hover, drag_ticks=dragged, moves=80)

    # Constrained widths and heights, measured on the dash itself.
    rows = [(1000, [300, 438, 250]), (642, [300, 80, 250]), (600, [300, 80, 208]), (512, [300, 80, 120]), (450, [238, 80, 120]),
            (332, [120, 80, 120]), (252, [120, 120]), (200, [120, 68])]
    for width, want in rows + rows[-2::-1]:
        m = g.resize_dash(width=width, name=f"width-{width}")
        g.check(f"dash width {width}", lengths(m["across"]) == want and m["box"][2] - m["box"][0] == width,
                dash=m["box"], across=lengths(m["across"]))
    out = g.drain()
    g.check("widths changed no stored size", out == [], stdout=out)
    for height, want in ((442, [200, 80, 150]), (372, [200, 80, 80]), (252, [80, 80, 80])):
        m = g.resize_dash(height=height, name=f"height-{height}")
        g.check(f"dash height {height}", lengths(m["bands"]) == want, dash=m["box"], bands=lengths(m["bands"]))
    m = g.resize_dash(height=709)
    g.check("heights come back", lengths(m["bands"]) == [200, 347, 150] and g.drain() == [], dash=m["box"], bands=lengths(m["bands"]))

    # The reversal at width 600.
    m = g.resize_dash(width=600)
    x, y = g.parts()["g_left"]
    g.at(x, y)
    g.shell.button(PRESSED)
    g.at(x - 5, y)
    g.at(x - 10, y)
    inward = g.drain()
    m1 = lengths(g.measure("reversal-in")["across"])
    g.at(x - 5, y)
    g.at(x, y)
    g.shell.button(RELEASED)
    back = g.drain()
    m = g.measure("reversal-back")
    g.check("at 600, left in by 10 lets right recover, and back restores both",
            inward[-1:] == [sizes(290, 250, 200, 150)] and back[-1:] == [sizes(*START)] and m1 == [290, 80, 218]
            and lengths(m["across"]) == [300, 80, 208], dash=m["box"], preferences=sizes(*START), inward=m1, back=lengths(m["across"]))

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
    for name, body in (("dash", audition), ("close", close_window)):
        g = None
        try:
            g = Dash(shell, args.binary, out, env, (), name)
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
