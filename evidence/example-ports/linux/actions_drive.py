#!/usr/bin/env python3
"""Example ports stage 4: drive dfx2_example_actions with real compositor input
inside the nested GNOME Shell that the synthetic mixer's controls_drive.py
provides (--exec).

The example has no audition hooks. Its regions are found in the compositor's
own pixels by their panel color, and the focused region by its outline. Each
operation the example runs prints one line on stdout, which is how this driver
observes shortcuts, buttons and routing. Keys are sent as evdev codes through
the shell's virtual keyboard, so the active XKB layout decides their symbols;
none of this is a physical device.

    python3 controls_drive.py ACTIONS --out DIR --no-text --exec \\
        python3 actions_drive.py ACTIONS --out DIR [--gdk-backend x11]
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import queue
import subprocess
import sys
import threading
import time

from PIL import Image

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("controls_drive", HERE.parents[1] / "synthetic-mixer/linux/controls_drive.py")
drive = importlib.util.module_from_spec(spec)
spec.loader.exec_module(drive)
Failure, Shell, PRESSED, RELEASED = drive.Failure, drive.Shell, drive.PRESSED, drive.RELEASED

TITLE = "Actions"
PANEL = (40, 41, 46)     # ui's regionFace: render.Mix(background, foreground, 0.05)
ACCENT = (79, 163, 247)  # the active region's outline while the window has focus
SETTLE = 0.5
# evdev key codes (linux/input-event-codes.h)
EV = dict(ctrl=29, shift=42, alt=56, tab=15, space=57, equal=13, minus=12, zero=11, e=18, h=35, r=19, s=31, q=16, f4=62)


class Example:
    def __init__(self, shell, binary, out, env, flags=(), name="actions"):
        self.shell, self.out, self.name = shell, out, name
        self.stderr = open(out / f"{name}.stderr", "w")
        self.process = subprocess.Popen([binary, *flags], env=env, stdout=subprocess.PIPE, stderr=self.stderr, text=True)
        self.lines = queue.Queue()
        threading.Thread(target=self._read, daemon=True).start()
        shell.find(TITLE, timeout=60)
        time.sleep(1)
        shell.move_window(TITLE, 40, 80)
        shell.activate(TITLE)
        time.sleep(1)
        self.checks, self.shots = [], 0
        self.keyboard()

    def _read(self):
        for line in self.process.stdout:
            self.lines.put(line.rstrip("\n"))

    def keyboard(self):
        self.shell.eval("globalThis.__k = global.stage.context.get_backend().get_default_seat()"
                        ".create_virtual_device(imports.gi.Clutter.InputDeviceType.KEYBOARD_DEVICE); 1")

    def key(self, name, state):
        self.shell.eval(f"__k.notify_key(0, {EV[name]}, {state}); 1")

    def chord(self, *names, hold=0.0):
        for n in names:
            self.key(n, PRESSED)
        if hold:
            time.sleep(hold)
        for n in reversed(names):
            self.key(n, RELEASED)

    def drain(self, wait=SETTLE):
        time.sleep(wait)
        got = []
        while True:
            try:
                got.append(self.lines.get_nowait())
            except queue.Empty:
                return got

    def check(self, name, ok, **detail):
        self.checks.append(dict(check=name, ok=bool(ok), **detail))
        return ok

    def frame(self):
        return self.shell.find(TITLE)

    def shot(self, name=None):
        self.shots += 1
        path = self.out / f"{self.name}-{self.shots:02d}{'-' + name if name else ''}.png"
        frame = self.frame()
        self.shell.screenshot(path, frame)
        return frame, Image.open(path).convert("RGB")

    def regions(self, img):
        """Region panels as (left, top, right, bottom), left to right: the
        bounding boxes of the panel color, split where a column has none."""
        w, h = img.size
        px = img.load()
        cols = [x for x in range(w) if sum(1 for y in range(0, h, 3) if px[x, y] == PANEL) > 20]
        spans, start, last = [], None, None
        for x in cols + [None]:
            if start is not None and (x is None or x != last + 1):
                spans.append((start, last))
                start = None
            if x is not None and start is None:
                start = x
            last = x
        boxes = []
        for left, right in spans:
            if right - left < 40:
                continue
            ys = [y for y in range(h) if px[(left + right) // 2, y] == PANEL or px[left + 4, y] == PANEL]
            boxes.append((left, min(ys), right + 1, max(ys) + 1))
        return boxes

    def outlined(self, img, box):
        """Whether the region's outermost pixels show the accent outline."""
        px = img.load()
        left, top, right, bottom = box
        ring = [px[x, top] for x in range(left, right, 7)] + [px[left, y] for y in range(top, bottom, 7)]
        return sum(1 for p in ring if p == ACCENT) > len(ring) // 2

    def fader(self, img, box):
        """The center column of the region's fader: where its accent fill runs
        vertically, away from the region's outline."""
        px = img.load()
        left, top, right, bottom = box
        xs = [x for x in range(left + 4, right - 4) if sum(1 for y in range(top, bottom) if px[x, y] == ACCENT) > 20]
        if not xs:
            raise Failure(f"no fader in region {box}")
        x = (min(xs) + max(xs)) // 2
        ys = [y for y in range(top, bottom) if px[x, y] == ACCENT]
        return x, min(ys), max(ys)  # the fill runs from the thumb down to the track's bottom

    def click(self, frame, x, y):
        self.shell.pointer(frame["x"] + x, frame["y"] + y)
        time.sleep(0.05)
        self.shell.button(PRESSED)
        self.shell.button(RELEASED)
        time.sleep(0.2)

    def cpu_ticks(self):
        fields = Path(f"/proc/{self.process.pid}/stat").read_text().rsplit(")", 1)[1].split()
        return int(fields[11]) + int(fields[12])

    def finish(self, how, ignore=lambda line: not line):
        try:
            code = self.process.wait(timeout=20)
        except subprocess.TimeoutExpired:
            self.process.kill()
            code = None
        self.stderr.close()
        stderr = Path(self.stderr.name).read_text()
        self.check(f"{how} exits cleanly", code == 0 and all(not l or ignore(l) for l in stderr.splitlines()), exit=code, stderr=stderr)


def set_layout(shell, name):
    """Switch the nested shell's keyboard layout through its own input-source
    setting, which the shell applies to the keymap."""
    shell.eval("const Gio = imports.gi.Gio, GLib = imports.gi.GLib; "
               "new Gio.Settings({schema_id: 'org.gnome.desktop.input-sources'})"
               f".set_value('sources', new GLib.Variant('a(ss)', [['xkb', '{name}']])); 1")
    time.sleep(1)


def audition(g):
    layout = lambda name: set_layout(g.shell, name)
    frame, img = g.shot("start")
    img_start = img
    boxes = g.regions(img)
    if len(boxes) != 2:
        raise Failure(f"found {len(boxes)} region panels: {boxes}")
    a, b = boxes
    bg = lambda box: (box[0] + 6, box[1] + 6)  # inside the 12-unit padding, beside no control

    g.drain()
    g.chord("ctrl", "r")
    out = g.drain()
    g.check("no local focus: Ctrl+R is the window's", out == ["window: reset both"], stdout=out)
    g.chord("ctrl", "equal")
    out = g.drain()
    g.check("no local focus: a local-only chord does nothing", out == [], stdout=out)

    g.click(frame, *bg(a))
    g.chord("ctrl", "equal")
    out = g.drain()
    _, img = g.shot("a-background")
    g.check("region A background routes Ctrl+=", out == ["Region A: count 1"], stdout=out)
    g.check("A's outline shows background focus", g.outlined(img, a) and not g.outlined(img, b))

    g.click(frame, *bg(b))
    g.chord("ctrl", "equal")
    g.chord("ctrl", "minus")
    g.chord("ctrl", "minus")
    out = g.drain()
    _, img = g.shot("b-background")
    g.check("region B routes the same chords to its own counter", out == ["Region B: count 1", "Region B: count 0", "Region B: count -1"],
            stdout=out)
    g.check("B's outline moves with focus", g.outlined(img, b) and not g.outlined(img, a))

    g.chord("ctrl", "equal", hold=1.6)
    out = g.drain()
    g.check("held Ctrl+= repeats", len(out) >= 4 and all(l.startswith("Region B: count") for l in out), presses=len(out), stdout=out)
    g.chord("ctrl", "e", hold=1.6)
    out = g.drain()
    g.check("held Ctrl+E toggles once", out == ["Region B: extra button shown"], stdout=out)
    g.chord("ctrl", "e")
    g.drain()

    g.chord("ctrl", "r")
    out = g.drain()
    g.check("disabled local Ctrl+R falls through to the window", out == ["window: reset both"], stdout=out)
    # Enable B's local reset with keyboard: Tab enters B's first control; the
    # checkbox is the fifth (-, +, Extra, Hide, checkbox).
    g.click(frame, *bg(b))
    for _ in range(5):
        g.chord("tab")
    g.chord("space")
    g.chord("ctrl", "equal")
    g.chord("ctrl", "r")
    out = g.drain()
    g.check("enabled local Ctrl+R overrides the window's, with child focus", out == ["Region B: count 1", "Region B: reset"], stdout=out)

    # Tab from A's background enters A; a button there runs the same operation.
    g.click(frame, *bg(a))
    g.chord("tab")
    g.chord("space")
    g.chord("ctrl", "equal")
    out = g.drain()
    g.check("Tab enters A; Space activates its first button (-); Ctrl+= follows", out == ["Region A: count -1", "Region A: count 0"],
            stdout=out)

    # Alt+H hides B (focused by its background), then wheel and Tab still work.
    g.click(frame, *bg(b))
    g.chord("alt", "h")
    out = g.drain()
    frame, hidden = g.shot("b-hidden")
    g.check("Alt+H runs B's local action", out == ["Region B: hidden"], stdout=out)
    g.check("hidden B leaves one region", len(g.regions(hidden)) == 1)
    fx, fill_top, fill_bottom = g.fader(img_start, a)
    fader = (fx, fill_top)  # the thumb's middle
    before = hidden.crop((fader[0] - 20, a[1], fader[0] + 20, a[3]))
    g.shell.pointer(frame["x"] + fader[0], frame["y"] + fader[1] + 20)  # over the fader, below the thumb
    time.sleep(0.1)
    # Two notches: under XWayland the first notch after pointer motion arrives
    # with a zero delta, the accepted limit recorded in docs/current/ui.md.
    for _ in range(2):
        g.shell.eval("__p.notify_discrete_scroll(0, imports.gi.Clutter.ScrollDirection.UP, imports.gi.Clutter.ScrollSource.WHEEL); 1")
        time.sleep(0.1)
    time.sleep(SETTLE)
    _, img = g.shot("after-wheel")
    after = img.crop((fader[0] - 20, a[1], fader[0] + 20, a[3]))
    g.check("the wheel still edits a fader after the Alt shortcut", list(before.getdata()) != list(after.getdata()))
    g.chord("tab")  # nothing focused: Tab starts at the window's first control, A's "-"
    g.chord("space")
    out = g.drain()
    g.check("Tab still traverses after the Alt shortcut", out == ["Region A: count -1"], stdout=out)
    g.chord("alt", "s")
    out = g.drain()
    _, img = g.shot("restored")
    g.check("window Alt+S restores B", out == ["window: shown both"] and len(g.regions(img)) == 2, stdout=out)

    # Check the panel pixels before any further input can trigger a redraw.
    # These points are inside B's Hide and Show buttons at the initial size.
    g.click(frame, b[0] + 170, b[1] + 96)
    out = g.drain()
    _, img = g.shot("button-hide")
    g.check("Hide button removes B without further input",
            out == ["Region B: hidden"] and len(g.regions(img)) == 1, stdout=out)
    # After recording Hide, give even a stale view a frame to draw Show.
    g.chord("tab")
    g.drain()
    g.click(frame, b[0] + 60, b[1] + 44)
    out = g.drain()
    _, img = g.shot("button-show")
    g.check("Show button restores B without further input",
            out == ["Region B: shown"] and len(g.regions(img)) == 2, stdout=out)

    # A fader-track press focuses the region without an edit.
    track = (fader[0], fill_bottom - 6)
    g.click(frame, *bg(b))
    _, img = g.shot()
    before = img.crop((fader[0] - 20, a[1], fader[0] + 20, a[3]))
    g.click(frame, *track)
    g.chord("ctrl", "equal")
    out = g.drain()
    _, img = g.shot("track-press")
    after = img.crop((fader[0] - 20, a[1] + 8, fader[0] + 20, a[3] - 8))
    before = before.crop((0, 8, 40, before.size[1] - 8))
    g.check("a fader-track press activates region A", out == ["Region A: count 0"], stdout=out)
    g.check("a fader-track press edits nothing", list(before.getdata()) == list(after.getdata()))

    # Logical symbols: on a German layout Ctrl+Shift+0 types "=", so it is Ctrl+=.
    layout("de")
    g.chord("ctrl", "shift", "zero")
    g.chord("ctrl", "shift", "equal")  # de: the acute dead key's position, not =
    out = g.drain()
    g.check("German Ctrl+Shift+0 matches Ctrl+=", out == ["Region A: count 1"], stdout=out)
    layout("us")
    g.chord("ctrl", "shift", "equal")  # us: +, not =
    g.chord("ctrl", "equal")
    out = g.drain()
    g.check("US Ctrl+Shift on the =/+ key does not match Ctrl+=", out == ["Region A: count 2"], stdout=out)

    # Resize: regions follow the window; a settled window is idle.
    g.shell.on_window(TITLE, "w.move_resize_frame(true, 40, 80, 520, 520);")
    time.sleep(1)
    _, narrow = g.shot("narrow")
    g.shell.on_window(TITLE, "w.move_resize_frame(true, 40, 80, 1000, 560);")
    time.sleep(1)
    _, wide = g.shot("wide")
    nb, wb = g.regions(narrow), g.regions(wide)
    g.check("regions follow the window's width", len(nb) == 2 and len(wb) == 2 and nb[0][2] - nb[0][0] < wb[0][2] - wb[0][0],
            narrow=nb, wide=wb)
    time.sleep(1)
    before = g.cpu_ticks()
    time.sleep(3)
    used = g.cpu_ticks() - before
    g.check("a settled window is idle", used <= 1, ticks=used)

    g.chord("ctrl", "q")
    out = g.drain()
    g.check("window Ctrl+Q quits", out == ["window: quit"], stdout=out)
    g.finish("Ctrl+Q")


def region_only(g):
    """Without window actions, hiding both regions detaches every registry.
    Ctrl+Q then does nothing, and Alt+F4 still closes natively."""
    frame, img = g.shot("start")
    a, b = g.regions(img)
    g.click(frame, a[0] + 6, a[1] + 6)
    g.chord("alt", "h", hold=1.2)
    g.click(frame, b[0] + 6, b[1] + 6)  # B keeps its place: A's placeholder holds its column
    g.chord("alt", "h")
    out = g.drain()
    g.check("each region hides itself, once per press", out == ["Region A: hidden", "Region B: hidden"], stdout=out)
    g.chord("ctrl", "q")
    g.chord("alt", "s")
    out = g.drain()
    g.check("with every registry detached, shortcuts do nothing", out == [] and g.process.poll() is None, stdout=out)
    g.chord("alt", "f4")
    g.finish("Alt+F4")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    parser.add_argument("--out", required=True)
    parser.add_argument("--gdk-backend", default="wayland", choices=("wayland", "x11"))
    args = parser.parse_args()
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, GDK_BACKEND=args.gdk_backend)
    shell = Shell()
    summary = dict(gdk_backend=args.gdk_backend, checks=[])
    for name, flags, body in (("actions", (), audition), ("region-only", ("-region-only",), region_only)):
        g = None
        try:
            g = Example(shell, args.binary, out, env, flags, name)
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
    print(json.dumps(dict(passed=summary["passed"], failures=summary.get("failures"),
                          checks=[(c["run"], c["check"], c["ok"]) for c in summary["checks"]]), indent=1))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
