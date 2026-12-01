#!/usr/bin/env python3
"""Example ports stage 3: drive dfx2_example_meters with real compositor input
inside the nested GNOME Shell that the synthetic mixer's controls_drive.py
provides (--exec).

The example has no audition hooks. Meters are found in the compositor's own
pixels by their track and zone colors, and each meter's level and peak are
read from its middle row: the level as the zone fill's right edge, the peak as
the foreground-colored line. The checkboxes are operated with Tab and Space.
Input is the shell's virtual keyboard, not a physical device.

    python3 controls_drive.py METERS --out DIR --no-text --exec \\
        python3 meters_drive.py METERS --out DIR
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
spec = importlib.util.spec_from_file_location("controls_drive", HERE.parents[1] / "synthetic-mixer/linux/controls_drive.py")
drive = importlib.util.module_from_spec(spec)
spec.loader.exec_module(drive)
Failure, Shell, PRESSED, RELEASED = drive.Failure, drive.Shell, drive.PRESSED, drive.RELEASED

TITLE = "Meters"
TRACK = (54, 55, 59)  # ui's meter track: render.Mix(background, foreground, 0.12)
ZONES = {(0x4c, 0xaf, 0x50), (0xff, 0xb3, 0x00), (0xe5, 0x39, 0x35)}
CHANNELS = 11  # mono, stereo, eight


def near(p, q, tolerance=6):
    return all(abs(a - b) <= tolerance for a, b in zip(p, q))


class Gallery:
    def __init__(self, shell, binary, out, env):
        self.shell, self.out = shell, out
        self.stderr = open(out / "meters.stderr", "w")
        self.process = subprocess.Popen([binary], env=env, stdout=self.stderr, stderr=self.stderr)
        shell.find(TITLE, timeout=60)
        time.sleep(1)
        shell.move_window(TITLE, 40, 80)
        shell.activate(TITLE)
        time.sleep(1)
        self.checks, self.shots = [], 0

    def check(self, name, ok, **detail):
        self.checks.append(dict(check=name, ok=bool(ok), **detail))

    def shot(self, name=None):
        self.shots += 1
        path = self.out / f"meters-{self.shots:02d}{'-' + name if name else ''}.png"
        self.shell.screenshot(path, self.shell.find(TITLE))
        return Image.open(path).convert("RGB")

    def read(self, img):
        """Each meter band, top to bottom: (left, width, level, peak), with level
        and peak as fractions of the width; peak is None when no line is seen."""
        w, h = img.size
        px = img.load()
        rows = [y for y in range(h) if sum(1 for x in range(0, w, 2) if near(px[x, y], TRACK) or px[x, y] in ZONES) > 40]
        bands, start = [], None
        for y in rows + [None]:
            if start is not None and (y is None or y != last + 1):
                bands.append((start, last))
                start = None
            if y is not None and start is None:
                start = y
            last = y
        meters = []
        for top, bottom in bands:
            y = (top + bottom) // 2
            # The meter's extent comes from its own colors: the channel label
            # in the same row is foreground-colored too.
            xs = [x for x in range(w) if near(px[x, y], TRACK) or px[x, y] in ZONES]
            left, right = min(xs), max(xs) + 1
            fill = [x for x in range(left, right) if px[x, y] in ZONES]
            level = (max(fill) + 1 - left) / (right - left) if fill else 0.0
            line = [x for x in range(left, min(right + 2, w)) if min(px[x, y]) > 120]
            peak = (sum(line) / len(line) + 0.5 - left) / (right - left) if line else None
            meters.append((left, right - left, round(level, 3), None if peak is None else round(peak, 3)))
        return meters

    def toggle(self, tabs, shift=False):
        if shift:
            self.shell.key("shift", PRESSED)
        for _ in range(tabs):
            self.shell.tap("tab")
        if shift:
            self.shell.key("shift", RELEASED)
        self.shell.key("space", PRESSED)
        self.shell.key("space", RELEASED)

    def cpu_ticks(self):
        fields = Path(f"/proc/{self.process.pid}/stat").read_text().rsplit(")", 1)[1].split()
        return int(fields[11]) + int(fields[12])

    def close(self):
        self.shell.on_window(TITLE, "w.delete(global.get_current_time());")
        try:
            code = self.process.wait(timeout=20)
        except subprocess.TimeoutExpired:
            self.process.kill()
            code = None
        self.stderr.close()
        stderr = Path(self.stderr.name).read_text()
        self.check("clean close", code == 0 and not stderr, exit=code, stderr=stderr)


def audition(g):
    # Running: eleven meters, each moving on its own.
    samples = []
    for i in range(6):
        samples.append(g.read(g.shot("running" if i == 0 else None)))
        time.sleep(0.25)
    counts = [len(s) for s in samples]
    g.check("eleven meters", all(c == CHANNELS for c in counts), counts=counts)
    series = [[s[i][2] for s in samples] for i in range(CHANNELS)]
    moving = [len(set(v)) > 1 for v in series]
    alike = [(i, j) for i in range(CHANNELS) for j in range(i + 1, CHANNELS) if series[i] == series[j] and len(set(series[i])) > 1]
    g.check("channels move independently", sum(moving) >= CHANNELS - 1 and not alike, moving=sum(moving), alike=alike, levels=series)

    # Drop: levels fall at once; peaks above them fall at about 0.5 a second.
    g.toggle(2)  # Pause, then Drop
    time.sleep(0.2)
    t1 = time.monotonic()
    first = g.read(g.shot("dropped"))
    time.sleep(0.5)
    t2 = time.monotonic()
    second = g.read(g.shot())
    elapsed = t2 - t1  # between shot starts; each shot's own latency is similar
    low = [m[2] for m in first]
    # Only peaks still above their level at the second shot: one that has
    # reached its level stops there, and its fall would read as too slow.
    falling = [(a[3], b[3]) for a, b in zip(first, second)
               if a[3] is not None and b[3] is not None and b[3] > b[2] + 0.03 and a[3] > b[3]]
    rates = [round((a - b) / elapsed, 2) for a, b in falling]
    g.check("drop lowers every level", max(low) <= 0.13, levels=low)
    g.check("raised peaks fall at about 0.5 a second", len(falling) >= 2 and all(0.35 <= r <= 0.7 for r in rates),
            rates=rates, peaks=falling, seconds=round(elapsed, 3))

    # Pause while peaks are still falling: they finish, then nothing moves.
    g.toggle(1, shift=True)  # back to Pause
    time.sleep(0.1)
    a = g.read(g.shot("paused"))
    time.sleep(0.4)
    b = g.read(g.shot())
    # A falling peak line crossing the fill's edge can shade a pixel or two.
    frozen = all(abs(x[2] - y[2]) <= 0.006 for x, y in zip(a, b))
    g.check("levels freeze when paused", frozen, before=[m[2] for m in a], after=[m[2] for m in b])
    still_falling = [(x[3], y[3]) for x, y in zip(a, b) if x[3] is not None and y[3] is not None and x[3] - y[3] > 0.05]
    g.check("peaks finish falling while paused", len(still_falling) >= 1, peaks=still_falling)
    time.sleep(2.5)  # a full-scale peak takes two seconds to fall
    settled = g.shot("settled")
    before = g.cpu_ticks()
    time.sleep(3)
    used = g.cpu_ticks() - before
    later = g.shot()
    g.check("paused window settles idle", used <= 1 and list(settled.getdata()) == list(later.getdata()), ticks=used)

    # Resume: the feed continues; Drop off restores the levels.
    g.toggle(0)
    time.sleep(0.3)
    r1 = g.read(g.shot("resumed"))
    time.sleep(0.4)
    r2 = g.read(g.shot())
    g.check("resume moves the levels again", [m[2] for m in r1] != [m[2] for m in r2])
    g.toggle(1)  # Drop off
    time.sleep(1.0)
    restored = []
    for i in range(3):
        restored.append(g.read(g.shot("restored" if i == 0 else None)))
        time.sleep(0.3)
    g.check("undropping restores full levels", max(m[2] for s in restored for m in s) > 0.4,
            levels=[[m[2] for m in s] for s in restored])
    before = g.cpu_ticks()
    time.sleep(1)
    g.check("running costs CPU, so the idle check can fail", g.cpu_ticks() - before > 1)

    # Resize: meters follow the window's width.
    wide = g.read(g.shot())[0][1]
    g.shell.on_window(TITLE, "w.move_resize_frame(true, 40, 80, 360, 600);")
    time.sleep(1)
    narrow = g.read(g.shot("narrow"))
    g.shell.on_window(TITLE, "w.move_resize_frame(true, 40, 80, 900, 560);")
    time.sleep(1)
    wider = g.read(g.shot("wide"))
    g.check("meters follow the window's width", len(narrow) == CHANNELS and len(wider) == CHANNELS
            and narrow[0][1] < wide < wider[0][1], widths=[narrow[0][1], wide, wider[0][1]])


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    parser.add_argument("--out", required=True)
    args = parser.parse_args()
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, GDK_BACKEND="wayland")
    shell = Shell()
    summary = dict(checks=[])
    g = None
    try:
        g = Gallery(shell, args.binary, out, env)
        audition(g)
        g.close()
    except (Failure, OSError, ValueError, KeyError, IndexError, subprocess.SubprocessError) as err:
        summary["failure"] = f"{type(err).__name__}: {err}"
    finally:
        if g:
            summary["checks"] = g.checks
            if g.process.poll() is None:
                g.process.kill()
    summary["passed"] = "failure" not in summary and all(c["ok"] for c in summary["checks"])
    (out / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(dict(passed=summary["passed"], failure=summary.get("failure"),
                          checks=[(c["check"], c["ok"]) for c in summary["checks"]]), indent=1))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
