#!/usr/bin/env python3
"""Example ports stages 2 and 6: native wheel input inside the nested GNOME
Shell that controls_drive.py provides (--exec).

The mixer cases cover faders. The shell's virtual pointer sends discrete wheel
notches and continuous (touchpad-style) scrolling; the mixer's own JSON edit
records give the exact values the view reported, so they check numbers, not
pixels.

The gallery cases cover scrolling in dfx2_example_faders, which has no hooks.
They read the compositor's pixels: the bars by their color, how far the bank has
scrolled from where its fader tracks lie, and whether any value changed by
scrolling back to the start and comparing the whole bank, readouts included.

    python3 controls_drive.py MIXER --out DIR --no-text --exec \\
        python3 wheel_drive.py MIXER --out DIR --gdk-backend wayland
    python3 controls_drive.py GALLERY --out DIR --no-text --exec \\
        python3 wheel_drive.py --gallery GALLERY --out DIR --gdk-backend wayland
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
spec = importlib.util.spec_from_file_location("controls_drive", HERE.parents[1] / "synthetic-mixer/linux/controls_drive.py")
drive = importlib.util.module_from_spec(spec)
spec.loader.exec_module(drive)
Failure, Shell, Mixer, Audition, PRESSED, RELEASED = drive.Failure, drive.Shell, drive.Mixer, drive.Audition, drive.PRESSED, drive.RELEASED
drive.KEYS.update(control=0xffe3, alt=0xffe9)

UP, DOWN, LEFT, RIGHT = 0, 1, 2, 3    # ClutterScrollDirection
WHEEL, FINGER = 1, 2                  # ClutterScrollSource
FINISH_NONE = 0                       # ClutterScrollFinishFlags


class Wheel(Audition):
    def notch(self, point, direction=UP, modifiers=()):
        self.shell.pointer(*point)
        for m in modifiers:
            self.shell.key(m, PRESSED)
        self.shell.eval(f"__p.notify_discrete_scroll(0, {direction}, {WHEEL}); 1")
        for m in reversed(modifiers):
            self.shell.key(m, RELEASED)
        self.settle()

    def glide(self, point, dx, dy):
        """Continuous scrolling, as a touchpad reports it: one motion, no stop."""
        self.shell.pointer(*point)
        self.shell.eval(f"__p.notify_scroll_continuous(0, {float(dx)}, {float(dy)}, {FINGER}, {FINISH_NONE}); 1")
        self.settle()

    def edits(self, mark):
        return [(e["channel"], round(e["value"], 6)) for e in self.edits_since(mark)]

    def expect(self, mark, want, **detail):
        got = self.edits(mark)
        self.require(got == want, f"edits {got}, want {want}", **detail)
        return dict(edits=got)

    def reset(self, *channels):
        for c in channels:
            self.mixer.external(f"gain {c} 0.5")
        self.settle()

    # The pointer sits on the strip's handle, so the handle moving under it
    # never takes the fader out from under a later notch.
    def discrete(self):
        self.reset("a")
        mark = self.mark()
        at = self.fader("A", 0, 0.5)
        self.notch(at, UP)
        self.notch(at, DOWN)
        self.notch(at, DOWN)
        return self.expect(mark, [("a", 0.51), ("a", 0.5), ("a", 0.49)])

    def modifiers(self):
        self.reset("a")
        mark = self.mark()
        at = self.fader("A", 0, 0.5)
        self.notch(at, UP, ("control",))
        self.notch(at, UP, ("alt",))
        self.notch(at, UP, ("control", "alt"))
        self.notch(at, DOWN, ("shift",))  # sideways since stage 6: no fader edit
        return self.expect(mark, [("a", 0.6), ("a", 0.601), ("a", 0.611)])

    def hovered_keeps_focus(self):
        # Pressing strip a's handle focuses it without an edit; the wheel then
        # edits b under the pointer, and the arrow key still reaches a.
        self.reset("a", "b")
        a = self.fader("A", 0, 0.5)
        self.press_at(a)
        self.release_at(a)
        self.settle()
        mark = self.mark()
        self.notch(self.fader("A", 1, 0.5), UP)
        self.shell.tap("up")
        self.settle()
        return self.expect(mark, [("b", 0.51), ("a", 0.51)])

    def continuous(self):
        """Fractional deltas move in proportion. Mutter passes a Clutter unit of
        continuous scrolling to Wayland clients as one axis unit, and GTK counts
        ten of those to a notch, so -0.5 here is a twentieth of a notch upward.
        That scale is the compositor's and toolkit's, measured here, not ours."""
        self.reset("a")
        mark = self.mark()
        at = self.fader("A", 0, 0.5)
        self.glide(at, 0, -0.5)
        self.glide(at, 0, -0.25)
        self.glide(at, 0, 1.0)
        want = {"wayland": [("a", 0.5005), ("a", 0.50075), ("a", 0.49975)]}.get(self.backend)
        got = self.edits(mark)
        if want is None:  # no expectation recorded yet: require proportion and direction only
            steps = [round(b - a, 6) for a, b in zip([0.5] + [v for _, v in got], [v for _, v in got])]
            self.require(len(got) == 3 and steps[0] > 0 and abs(steps[0] - 2 * steps[1]) < 1e-6 and abs(steps[2] + 4 * steps[1]) < 1e-6,
                         "continuous steps out of proportion", edits=got, steps=steps)
            return dict(edits=got, steps=steps)
        return self.expect(mark, want)

    def horizontal(self):
        self.reset("a")
        mark = self.mark()
        at = self.fader("A", 0, 0.5)
        self.glide(at, 1.0, 0)
        self.notch(at, LEFT)
        time.sleep(0.3)
        return self.expect(mark, [])

    def during_drag(self):
        self.reset("a", "b")
        mark = self.mark()
        a, b = self.fader("A", 0, 0.5), self.fader("A", 1, 0.5)
        self.press_at(a)
        self.settle()
        self.shell.eval(f"__p.notify_discrete_scroll(0, {UP}, {WHEEL}); 1")  # at a, under capture
        self.shell.pointer(*b)
        self.shell.eval(f"__p.notify_discrete_scroll(0, {UP}, {WHEEL}); 1")
        self.settle()
        self.release_at(a)
        self.settle()
        return self.expect(mark, [])

    def clamps(self):
        self.mixer.external("gain a 1")
        self.settle()
        mark = self.mark()
        top = self.fader("A", 0, 1)
        self.notch(top, UP)
        self.notch(top, UP, ("control",))
        self.notch(top, DOWN)
        return self.expect(mark, [("a", 0.99)])

    def idle(self):
        """A settled window does no work: the view is not evaluated again."""
        self.settle()
        first = self.mixer.status()["evaluations"]
        time.sleep(2)
        second = self.mixer.status()["evaluations"]
        self.require(first == second, "evaluations while idle", first=first, second=second)
        return dict(edits=[], evaluations=second)


spec = importlib.util.spec_from_file_location("actions_drive", HERE / "actions_drive.py")
actions = importlib.util.module_from_spec(spec)
spec.loader.exec_module(actions)
actions.TITLE = TITLE = "Faders"
actions.EV.update(up=103)
BACKGROUND, ACCENT = drive.BACKGROUND, actions.ACCENT
THUMB, HELD = (81, 81, 84), (57, 104, 152)  # ui's scrollColor and buttonPressed
ROOT, LANE, STEP, LEAD = 16, 12, 144, 18    # root padding, bar lane, strip pitch, a fader's center in its strip


def mask(img, color):
    return ImageChops.difference(img, Image.new("RGB", img.size, color)).convert("L").point(lambda v: 255 if v == 0 else 0)


class Gallery(actions.Example):
    backend = "wayland"

    def size(self, w, h):
        """Size the drawing area, keeping the window's decorations."""
        for _ in range(3):
            f, (x0, y0, x1, y1) = self.frame(), self.look()["client"]
            if (x1 - x0, y1 - y0) == (w, h):
                break
            self.shell.on_window(TITLE, f"w.move_resize_frame(true, 40, 80, {f['w'] + w - x1 + x0}, {f['h'] + h - y1 + y0});")
            time.sleep(0.7)
        self.require((x1 - x0, y1 - y0) == (w, h), f"the window is {x1 - x0}x{y1 - y0}, want {w}x{h}")

    def require(self, ok, message):
        if not ok:
            raise Failure(message)

    def look(self, name=None):
        """Measure a screenshot: the drawing area, the bars' thumbs and the
        fader tracks, all relative to the window's frame."""
        path = self.out / (f"gallery-{name}.png" if name else "gallery-last.png")
        frame = self.frame()
        self.shell.screenshot(path, frame)
        img = Image.open(path).convert("RGB")
        client = x0, y0, x1, y1 = mask(img, BACKGROUND).getbbox()
        bars, px = {}, img.load()
        # Along the middle of each lane, where a thumb is a long run of one
        # color. The instructions' text reaches the vertical lane's column.
        x, y = x1 - ROOT - LANE // 2, y1 - ROOT - LANE // 2
        for color in (THUMB, HELD):
            ys = [v for v in range(y0, y1) if px[x, v] == color]
            xs = [v for v in range(x0, x1) if px[v, y] == color]
            if len(ys) >= 20:
                bars["y"], bars["y held"] = (x - 4, min(ys), x + 4, max(ys) + 1), color == HELD
            if len(xs) >= 20:
                bars["x"], bars["x held"] = (min(xs), y - 4, max(xs) + 1, y + 4), color == HELD
        tracks = [x for x in range(x0, x1) if sum(px[x, y] == ACCENT for y in range(y0, y1)) >= 12]
        starts = [x for x in tracks if x - 1 not in tracks]
        self.seen = dict(frame=frame, img=img, client=client, bars=bars, tracks=[x + 2 - x0 for x in starts])
        return self.seen

    def at(self, x, y):
        """Move the pointer to a point in the drawing area."""
        f, c = self.frame(), self.seen["client"]
        self.shell.pointer(f["x"] + c[0] + x, f["y"] + c[1] + y)
        self.moved = {"x", "y"}
        time.sleep(0.05)

    def send(self, script, axis):
        # Accepted limit: under XWayland the first scroll after pointer motion
        # arrives as zero on each axis, so this sends one to be lost.
        for _ in range(1 + (self.backend == "x11" and axis in self.moved)):
            self.shell.eval(script + "; 1")
        self.moved.discard(axis)
        time.sleep(0.25)

    def notch(self, direction, times=1):
        for _ in range(times):
            self.send(f"__p.notify_discrete_scroll(0, {direction}, {WHEEL})", "y" if direction < LEFT else "x")

    def shifted(self, direction, times=1):
        self.key("shift", PRESSED)
        self.notch(direction, times)
        self.key("shift", RELEASED)
        time.sleep(0.1)

    def glide(self, dx, dy):
        self.send(f"__p.notify_scroll_continuous(0, {float(dx)}, {float(dy)}, {FINGER}, {FINISH_NONE})", "x" if dx else "y")

    def center(self, axis):
        c, (x0, y0, x1, y1) = self.seen["client"], self.seen["bars"][axis]
        return (x0 + x1) / 2 - c[0], (y0 + y1) / 2 - c[1]

    def drag(self, axis, *path, hold=False):
        """Drag a thumb through offsets from its center."""
        x, y = self.center(axis)
        self.at(x, y)
        self.shell.button(PRESSED)
        for dx, dy in path:
            self.at(x + dx, y + dy)
        time.sleep(0.2)
        if not hold:
            self.shell.button(RELEASED)
            time.sleep(0.2)

    def home(self):
        """Scroll both axes back to their start by their thumbs. The bank's
        pixels then differ from an earlier look only if a value changed."""
        self.look()
        for axis, away in (("y", (0, -2000)), ("x", (-2000, 0))):
            if axis in self.seen["bars"]:
                self.drag(axis, away)
        self.look()
        x0, y0, x1, y1 = self.seen["client"]
        return self.seen["img"].crop((x0, self.bank, x1, y1))

    def unchanged(self, before, name):
        box = ImageChops.difference(before, self.home()).getbbox()
        return self.check(name, box is None, differs=box)

    def measure_bank(self):
        """Where the bank starts: below the instructions, ten units above the
        first strip's name. Its first text row is found by the gap above it."""
        x0, y0, x1, y1 = self.look()["client"]
        img = self.seen["img"].crop((x0 + ROOT, y0, x1 - ROOT - LANE, y1))
        ink = mask(img, BACKGROUND).point(lambda v: 255 - v)
        rows = [y for y in range(img.height) if ink.crop((0, y, img.width, y + 1)).getbbox()]
        gaps = [b for a, b in zip(rows, rows[1:]) if b - a > 10]
        self.bank = y0 + gaps[0] - 4
        return self.bank - y0


def gallery(g):
    g.look("start")
    top = g.measure_bank()
    g.check("at its starting size no bar shows", not g.seen["bars"] and len(g.seen["tracks"]) == 4, bars=g.seen["bars"], tracks=g.seen["tracks"])

    # Narrow: only the sideways bar.
    g.size(420, 440)
    g.look("narrow")
    g.measure_bank()
    g.check("narrowing shows only the sideways bar", "x" in g.seen["bars"] and "y" not in g.seen["bars"], bars=g.seen["bars"])
    still, first = g.home(), g.seen["tracks"][0]
    offset = lambda: (first - g.look()["tracks"][0]) % STEP  # strips are alike, one step apart

    g.drag("x", (30, 0), hold=True)
    held = g.look("bar-held")
    travelled = held["bars"]["x"][0] - ROOT - held["client"][0]
    g.check("the sideways thumb follows 30 pixels and is blue", held["bars"]["x held"] and abs(travelled - 30) <= 1, bar=held["bars"]["x"])
    x, y = g.center("x")
    g.at(x + 10, y - 150)
    moved = g.look()["bars"]["x"]
    g.at(x - 30, y)
    g.shell.button(RELEASED)
    time.sleep(0.2)
    g.check("dragging continues off the bar, and returning restores the start",
            moved[0] - held["bars"]["x"][0] in (9, 10, 11) and g.look()["tracks"][0] == first, moved=moved)

    g.look()
    c, b = g.seen["client"], g.seen["bars"]["x"]
    lane = b[1] + 4 - c[1]
    width = c[2] - c[0] - 2 * ROOT
    g.at(c[2] - c[0] - ROOT - 4, lane)
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    time.sleep(0.2)
    paged = g.look()["bars"]["x"]
    g.at(ROOT + 2, lane)
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    time.sleep(0.2)
    g.check("the track pages to the end and back", paged[2] == c[2] - ROOT and g.look()["bars"]["x"] == b, start=b, paged=paged, width=width)

    g.at(first, top + 130)  # over the first fader
    g.shifted(DOWN)
    down = offset()
    g.shifted(UP)
    back = offset()
    g.check("Shift+wheel over a fader moves the bank 70 right, and back", (down, back) == (70, 0), offsets=(down, back))
    g.notch(RIGHT)
    right = offset()
    g.notch(LEFT)
    back = offset()
    g.check("a discrete step right and left moves it too", (right, back) == (70, 0), offsets=(right, back))
    g.glide(4, 0)
    glided = offset()
    g.glide(-4, 0)
    back = offset()
    g.check("continuous scrolling moves it in proportion", 0 < glided < 70 and back == 0, offsets=(glided, back))
    g.unchanged(still, "no fader changed by scrolling sideways")

    # The pointer rests between strips; one notch brings the second fader under it.
    g.at(STEP + LEAD + ROOT - 70, top + 130)
    g.shifted(DOWN)
    g.look("shift-hold")
    under = [t for t in g.seen["tracks"] if abs(t - (STEP + LEAD + ROOT - 70)) <= 2]
    time.sleep(2)
    g.notch(UP, 2)
    g.notch(DOWN, 1)
    g.check("Shift+wheel leaves a fader under the pointer", under, tracks=g.seen["tracks"])
    g.unchanged(still, "releasing Shift and scrolling on changes no fader")
    g.at(STEP + LEAD + ROOT - 70, top + 130)
    g.shifted(DOWN)
    g.at(STEP + LEAD + ROOT - 70, top + 140)
    g.notch(UP)
    edited = ImageChops.difference(still, g.home()).getbbox()
    g.check("moving the pointer 10 units gives the fader the wheel", edited and STEP + ROOT <= edited[0] and edited[2] <= 2 * STEP + ROOT, differs=edited)

    # Keyboard: the fourth fader starts out of view.
    g.home()
    for _ in range(4):
        g.chord("tab")
    time.sleep(0.4)
    tabbed = g.look("tab")
    g.check("Tab brings the fourth fader into view", tabbed["bars"]["x"][0] > b[0], bar=tabbed["bars"]["x"], tracks=tabbed["tracks"])
    g.at(ROOT + 100, top + 130)
    g.shifted(UP, 4)
    away = g.look()["bars"]["x"]
    g.chord("up")
    time.sleep(0.4)
    back = g.look()
    differs = lambda: ImageChops.difference(tabbed["img"], g.look()["img"]).getbbox()
    g.check("Up on the fader scrolled away brings it back unchanged", away == b and back["bars"]["x"] == tabbed["bars"]["x"] and not differs(),
            away=away, back=back["bars"]["x"])
    g.chord("up")
    time.sleep(0.4)
    box = differs()
    g.check("Up again moves it", box and box[0] - g.seen["client"][0] > 2 * STEP + ROOT, differs=box)

    # Short: only the bar down the side. The wheel starts on a strip's name.
    g.size(620, 260)
    g.look("short")
    g.measure_bank()
    g.check("shortening shows only the vertical bar", "y" in g.seen["bars"] and "x" not in g.seen["bars"], bars=g.seen["bars"])
    before = g.seen["bars"]["y"]
    x, y = g.center("y")
    g.drag("y", (-200, 30), hold=True)
    out = g.look("vertical-bar-held")["bars"]
    g.at(x, y)
    g.shell.button(RELEASED)
    time.sleep(0.2)
    g.check("the vertical thumb follows 30 pixels off its bar, and back",
            out["y held"] and abs(out["y"][1] - before[1] - 30) <= 1 and g.look()["bars"]["y"] == before, start=before, bar=out["y"])
    c = g.seen["client"]
    g.at(x, c[3] - c[1] - ROOT - 3)
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    time.sleep(0.2)
    paged = g.look()["bars"]["y"]
    g.at(x, before[1] + 2 - c[1])
    g.shell.button(PRESSED)
    g.shell.button(RELEASED)
    time.sleep(0.2)
    g.check("its track pages to the end and back", paged[3] == c[3] - ROOT and g.look()["bars"]["y"] == before, paged=paged)
    still = g.home()
    top = before[1] - g.seen["client"][1]
    g.at(ROOT + LEAD, top + 8)
    g.notch(DOWN)
    after = g.look("past-a-fader")["bars"]["y"]
    time.sleep(3)
    g.notch(DOWN, 2)
    g.notch(UP)
    g.notch(DOWN)
    end = g.look()["bars"]["y"]
    g.check("the wheel from a strip's name moves the bank to its end", before[1] < after[1] < end[1], bars=(before, after, end))
    g.unchanged(still, "scrolling on after a pause with a fader under the pointer changes none")
    g.at(ROOT + LEAD, top + 8)
    g.notch(DOWN)
    g.at(ROOT + LEAD, top + 18)
    g.notch(DOWN)
    edited = ImageChops.difference(still, g.home()).getbbox()
    g.check("moving the pointer 10 units gives the first fader the wheel", edited and edited[2] <= STEP + ROOT, differs=edited)

    g.size(420, 260)
    g.look("both")
    bars = g.seen["bars"]
    g.check("narrow and short shows both bars, with an empty corner",
            "x" in bars and "y" in bars and bars["x"][2] <= g.seen["client"][2] - ROOT - LANE and bars["y"][3] <= g.seen["client"][3] - ROOT - LANE, bars=bars)
    g.size(620, 400)
    g.look("restored")
    g.check("both go when everything fits again", not g.seen["bars"], bars=g.seen["bars"])

    time.sleep(1)
    before = g.cpu_ticks()
    time.sleep(3)
    used = g.cpu_ticks() - before
    g.check("a settled window is idle", used <= 1, ticks=used)
    (g.out / "gallery-last.png").unlink()
    g.shell.on_window(TITLE, "w.delete(global.get_current_time());")
    g.finish("closing the window")


def gallery_main(args, out, env):
    if (out / f"gallery-{args.gdk_backend}.json").exists():
        sys.exit(f"{out} holds an earlier run; use a fresh directory")
    shell = Shell()
    shell.devices()
    summary, g = dict(gdk_backend=args.gdk_backend), None
    try:
        g = Gallery(shell, args.gallery, out, env, (), "gallery")
        g.backend = args.gdk_backend
        if args.shots:  # captures only, at that display scale
            g.size(420 * args.shots, 300 * args.shots)
            g.look(f"both-scale{args.shots}")
            g.shell.on_window(TITLE, "w.delete(global.get_current_time());")
            g.finish("closing the window")
        else:
            gallery(g)
    except (Failure, OSError, ValueError, KeyError, IndexError, TypeError, subprocess.SubprocessError) as err:
        summary["failure"] = f"{type(err).__name__}: {err}"
    finally:
        if g:
            summary["checks"] = g.checks
            if g.process.poll() is None:
                g.process.kill()
                g.process.wait()
    summary["passed"] = "failure" not in summary and all(c["ok"] for c in summary["checks"])
    (out / f"gallery-{args.gdk_backend}.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(dict(passed=summary["passed"], failure=summary.get("failure"), count=len(summary.get("checks", [])),
                          failed=[c for c in summary.get("checks", []) if not c["ok"]]), indent=1))
    return 0 if summary["passed"] else 1


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", nargs="?", help="the synthetic mixer")
    parser.add_argument("--gallery", help="dfx2_example_faders, instead of the mixer")
    parser.add_argument("--shots", type=int, help="with --gallery and --gdk-scale: only capture both bars at this scale")
    parser.add_argument("--out", required=True)
    parser.add_argument("--gdk-backend", default="wayland")
    args = parser.parse_args()
    if bool(args.binary) == bool(args.gallery):
        parser.error("name either the mixer or --gallery")
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, GDK_BACKEND=args.gdk_backend)
    if args.gallery:
        return gallery_main(args, out, env)
    shell = Shell()
    summary = dict(gdk_backend=args.gdk_backend, cases=[])
    mixer = None
    try:
        mixer = Mixer(args.binary, ["-controls", "-paused"], env, out / f"mixer-{args.gdk_backend}.jsonl")
        mixer.expect("opened", match=lambda e: e["window"] == "A", timeout=60)
        mixer.expect("opened", match=lambda e: e["window"] == "B")
        shell.find("dfx2 mixer A")
        shell.find("dfx2 mixer B")
        time.sleep(1)
        shell.move_window("dfx2 mixer A", 40, 80)
        shell.move_window("dfx2 mixer B", 40 + shell.find("dfx2 mixer A")["w"] + 200, 80)
        time.sleep(0.5)
        audition = Wheel(shell, mixer, 1)
        audition.backend = args.gdk_backend
        audition.settle()
        audition.calibrate("A")
        for name in ("discrete", "modifiers", "hovered_keeps_focus", "continuous", "horizontal", "during_drag", "clamps", "idle"):
            try:
                audition.case(name, getattr(audition, name))
            except Failure:
                pass  # recorded by case; the rest still run
        summary["cases"] = audition.results
        mixer.command("quit")
        mixer.expect("drained", timeout=20)
        summary["exit"] = mixer.process.wait(timeout=20)
        summary["stderr"] = Path(str(mixer.log.name) + ".stderr").read_text()
    except (Failure, OSError, ValueError, KeyError, TypeError) as err:
        summary["failure"] = f"{type(err).__name__}: {err}"
    finally:
        if mixer and mixer.process.poll() is None:
            mixer.process.terminate()
            mixer.process.wait(timeout=10)
    summary["passed"] = ("failure" not in summary and summary.get("exit") == 0 and not summary.get("stderr")
                         and summary["cases"] and all(c["ok"] for c in summary["cases"]))
    (out / f"wheel-{args.gdk_backend}.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(dict(backend=args.gdk_backend, passed=summary["passed"], failure=summary.get("failure"),
                          cases=[(c["case"], c["ok"], c.get("error", c.get("edits"))) for c in summary["cases"]]), indent=1))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
