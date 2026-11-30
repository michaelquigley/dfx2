#!/usr/bin/env python3
"""Example ports stage 1: drive dfx2_example_counter and
dfx2_example_composition with real compositor input inside the nested GNOME
Shell that the synthetic mixer's controls_drive.py provides (--exec).

The examples are public-API programs with no audition hooks, so this driver
reads only the compositor's own pixels: button faces are found by their fill
color, and outcomes are judged by comparing screenshot regions. Each check
records what it compared. Screenshots stay in --out for visual review.

    python3 controls_drive.py COUNTER --out DIR --no-text --exec \\
        python3 ports_drive.py --counter COUNTER --composition COMPOSITION --out DIR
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
Failure, Shell, PRESSED, RELEASED = drive.Failure, drive.Shell, drive.PRESSED, drive.RELEASED

BACKGROUND = (0x1e, 0x1f, 0x24)
FACE = (62, 63, 67)  # ui's buttonFace: render.Mix(background, foreground, 0.16)
SETTLE = 0.6         # no frame-completion barrier without hooks; generous wall time


class Example:
    def __init__(self, shell, binary, title, out, env, case=""):
        self.shell, self.title, self.out, self.case = shell, title, out, case
        self.stderr = open(out / f"{Path(binary).name}.stderr", "w")
        self.process = subprocess.Popen([binary], env=env, stdout=self.stderr, stderr=self.stderr)
        shell.find(title, timeout=60)
        time.sleep(1)
        shell.move_window(title, 40, 80)
        shell.activate(title)
        time.sleep(SETTLE)
        self.checks = []
        self.shots = 0

    def shot(self, name=None):
        frame = self.shell.find(self.title)
        self.shots += 1
        path = self.out / f"{self.title.lower()}{'-' + self.case if self.case else ''}-{self.shots:02d}{'-' + name if name else ''}.png"
        self.shell.screenshot(path, frame)
        img = Image.open(path).convert("RGB")
        return frame, img

    def client(self, img):
        """The drawing area: the bounding box of the content background."""
        mask = Image.eval(ImageChops.difference(img, Image.new("RGB", img.size, BACKGROUND)).convert("L"), lambda v: 255 if v == 0 else 0)
        return mask.getbbox()

    def buttons(self, img):
        """Button faces, as bounding boxes in screen-frame coordinates, top to bottom then left to right."""
        w, h = img.size
        px = img.load()
        seen, boxes = set(), []
        for y in range(h):
            for x in range(w):
                if (x, y) in seen or px[x, y] != FACE:
                    continue
                stack, box = [(x, y)], [x, y, x, y]
                seen.add((x, y))
                while stack:
                    cx, cy = stack.pop()
                    box = [min(box[0], cx), min(box[1], cy), max(box[2], cx), max(box[3], cy)]
                    for nx, ny in ((cx + 1, cy), (cx - 1, cy), (cx, cy + 1), (cx, cy - 1)):
                        if 0 <= nx < w and 0 <= ny < h and (nx, ny) not in seen and px[nx, ny] == FACE:
                            seen.add((nx, ny))
                            stack.append((nx, ny))
                if box[2] - box[0] > 16 and box[3] - box[1] > 12:
                    boxes.append(tuple(box))
        return sorted(boxes, key=lambda b: (b[1], b[0]))

    def click(self, frame, box):
        x, y = frame["x"] + (box[0] + box[2]) / 2, frame["y"] + (box[1] + box[3]) / 2
        self.shell.pointer(x, y)
        self.shell.button(PRESSED)
        self.shell.button(RELEASED)
        time.sleep(SETTLE)

    def hold_space_across(self, moves, hold=1.2):
        """Press Space, traverse while held, wait beyond the repeat delay, release."""
        self.shell.key("space", PRESSED)
        time.sleep(0.3)
        for move in moves:
            if move == "shift-tab":
                self.shell.key("shift", PRESSED)
                self.shell.tap("tab")
                self.shell.key("shift", RELEASED)
            else:
                self.shell.tap("tab")
        time.sleep(hold)  # beyond the repeat delay; the driver does not observe repeats
        self.shell.key("space", RELEASED)
        time.sleep(SETTLE)

    def check(self, name, ok, **detail):
        self.checks.append(dict(check=name, ok=bool(ok), **detail))

    def cpu_ticks(self):
        fields = Path(f"/proc/{self.process.pid}/stat").read_text().rsplit(")", 1)[1].split()
        return int(fields[11]) + int(fields[12])

    def idle(self, seconds=3):
        time.sleep(SETTLE)
        before = self.cpu_ticks()
        time.sleep(seconds)
        used = self.cpu_ticks() - before
        self.check("idle", used <= 1, ticks=used, seconds=seconds)

    def close(self):
        self.shell.on_window(self.title, "w.delete(global.get_current_time());")
        try:
            code = self.process.wait(timeout=20)
        except subprocess.TimeoutExpired:
            self.process.kill()
            code = None
        self.stderr.close()
        stderr = Path(self.stderr.name).read_text()
        self.check("close", code == 0 and not stderr, exit=code, stderr=stderr)


def same(a, b, box):
    return ImageChops.difference(a.crop(box), b.crop(box)).getbbox() is None


def region(client, top, bottom=None):
    return (client[0], top, client[2], bottom if bottom is not None else client[3])


def counter(shell, binary, out, env):
    ex = Example(shell, binary, "Counter", out, env)
    frame, start = ex.shot("start")
    client = ex.client(start)
    buttons = ex.buttons(start)
    ex.check("one button", len(buttons) == 1, buttons=buttons)
    button = buttons[0]
    below = region(client, button[3] + 4)  # the count label and the hint
    ex.idle()

    ex.click(frame, button)
    _, one = ex.shot("one")
    ex.check("count region differs after one click", not same(start, one, below))
    _, later = ex.shot()
    ex.check("count region matches the next screenshot", same(one, later, below))

    for _ in range(2):
        ex.click(frame, button)
    _, three = ex.shot("three")
    ex.check("count region differs after two further clicks", not same(one, three, below))

    # Compare the count region after Tab and after holding/releasing Space.
    shell.tap("tab")
    time.sleep(SETTLE)
    _, focused = ex.shot()
    ex.check("count region is unchanged after Tab", same(three, focused, below))
    ex.hold_space_across([], hold=1.5)
    _, space = ex.shot("space")
    ex.check("count region differs after held Space is released", not same(focused, space, below))
    # Tab during a hold cancels it, even with only one control to land on.
    ex.hold_space_across(["tab"])
    _, cancelled = ex.shot("tab-cancel")
    ex.check("count region is unchanged after Space held across Tab", same(space, cancelled, below))
    ex.idle()
    ex.close()
    return ex.checks


def composition(shell, binary, out, env, case):
    ex = Example(shell, binary, "Composition", out, env, case)
    frame, start = ex.shot("start")
    client = ex.client(start)
    buttons = ex.buttons(start)
    # Sidebar: Alpha, Beta, Gamma, Up/Down, Remove, Restore. Panels: Add/Reset each.
    sidebar = [b for b in buttons if b[0] < client[0] + 200]
    panels = [b for b in buttons if b[0] >= client[0] + 200]
    ex.check(f"{case}: buttons found", len(sidebar) == 7 and len(panels) == 6, sidebar=sidebar, panels=panels)
    select = sidebar[:3]
    area = (client[0] + 200, client[1], client[2], client[3])

    if case == "actions":
        ex.idle()
        by_x = sorted(panels, key=lambda b: b[0])  # Alpha Add, Alpha Reset, Beta Add, ...
        for _ in range(3):
            ex.click(frame, by_x[0])
        ex.click(frame, by_x[2])  # Beta's count, kept while Beta is removed
        _, counted = ex.shot("counted")
        ex.check("panel region differs after Add clicks", not same(start, counted, area))
        ex.click(frame, select[1])  # Beta
        _, selected = ex.shot("selected-beta")
        ex.check("panel region differs after selecting Beta", not same(counted, selected, area))

        # Compare delayed samples; these checks do not identify frame boundaries.
        for name in ("up", "remove", "restore"):
            frame, before = ex.shot()
            actions = [b for b in ex.buttons(before) if b[0] < client[0] + 200][-4:]  # positions move with the list
            box = {"up": min(actions[:2]), "remove": actions[2], "restore": actions[3]}[name]
            ex.click(frame, box)
            frame, after = ex.shot(name)
            time.sleep(1.5)
            _, stable = ex.shot()
            now = ex.buttons(after)
            listed = [b for b in now if b[0] < client[0] + 200]
            ex.check(f"{name}: panel region differs at first sample and client is stable at later sample", not same(before, after, area) and same(after, stable, (client[0], client[1], client[2], client[3])),
                     sidebar=len(listed), panels=len(now) - len(listed))
            if name == "up":
                # Beta's select button, unfocused in both images, is now first.
                b0, s1 = listed[0], select[1]
                ex.check("up: first sidebar button matches original Beta at sampled time", b0[2] - b0[0] == s1[2] - s1[0] and
                         same_box(after, b0, start, s1))
            if name == "remove":
                ex.check("remove: sampled sidebar and panel button counts are 6 and 4", len(listed) == 6 and len(now) - len(listed) == 4)
            if name == "restore":
                ex.check("restore: sampled sidebar and panel button counts are 7 and 6", len(listed) == 7 and len(now) - len(listed) == 6)

        # Narrow and wide resizes for wrapping and clipping, judged by eye.
        shell.on_window("Composition", "w.move_resize_frame(true, 40, 80, 460, 420);")
        time.sleep(1)
        ex.shot("narrow")
        shell.on_window("Composition", "w.move_resize_frame(true, 40, 80, 1100, 420);")
        time.sleep(1)
        ex.shot("wide")
        ex.idle()
    else:
        # Compare panel pixels after held-Space traversal and a fresh press,
        # starting with and without a focused control.
        if case == "space-focused":
            shell.tap("tab")  # Alpha's select button
            time.sleep(SETTLE)
        _, before = ex.shot()
        ex.hold_space_across(["tab"] if case == "space-focused" else ["tab", "tab"])
        _, held = ex.shot("held")
        ex.check(f"{case}: panel region is unchanged after held-Space traversal", same(before, held, area))
        shell.tap("space")
        time.sleep(SETTLE)
        _, fresh = ex.shot("fresh")
        ex.check(f"{case}: panel region differs after a fresh Space press", not same(held, fresh, area))
    ex.close()
    return ex.checks


def same_box(a, abox, b, bbox):
    return ImageChops.difference(a.crop(abox), b.crop(bbox)).getbbox() is None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--counter")
    parser.add_argument("--composition", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--cases", default="actions,space-focused,space-unfocused")
    args = parser.parse_args()
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, GDK_BACKEND="wayland")
    shell = Shell()
    summary = dict(checks=[])
    try:
        if args.counter:
            summary["checks"] += counter(shell, args.counter, out, env)
        for case in args.cases.split(","):
            summary["checks"] += composition(shell, args.composition, out, env, case)
    except (Failure, OSError, ValueError, KeyError, IndexError, subprocess.SubprocessError) as err:
        summary["failure"] = f"{type(err).__name__}: {err}"
    summary["passed"] = "failure" not in summary and all(c["ok"] for c in summary["checks"])
    (out / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(dict(passed=summary["passed"], failure=summary.get("failure"),
                          checks=[(c["check"], c["ok"]) for c in summary["checks"]]), indent=1))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
