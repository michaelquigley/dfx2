#!/usr/bin/env python3
"""Example ports stage 6: drive dfx2_example_filetree with real compositor
input inside the nested GNOME Shell that the synthetic mixer's
controls_drive.py provides (--exec).

The example has no audition hooks. It prints each selection, activation and
finished reload, so stdout says what a press or a key did, and silence that it
did nothing. The compositor's pixels say where: the selected row by its
highlight, whose color also tells whether the tree takes the keys, and the
scroll positions by their bars. The folder it shows is generated here. Input
comes from the shell's virtual devices, not physical ones.

    python3 controls_drive.py FILETREE --out DIR --no-text --exec \\
        python3 filetree_drive.py FILETREE --out DIR [--gdk-backend x11]
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

from PIL import Image

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("actions_drive", HERE / "actions_drive.py")
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)
base.TITLE = TITLE = "File tree"
base.EV.update(up=103, down=108, left=105, right=106, pageup=104, pagedown=109, home=102, end=107, enter=28, kpenter=96)
Failure, Shell, PRESSED, RELEASED = base.Failure, base.Shell, base.PRESSED, base.RELEASED
BACKGROUND, ACCENT = base.drive.BACKGROUND, base.ACCENT
ACTIVE, INACTIVE = (47, 77, 110), (62, 63, 67)  # ui's treeHighlight and buttonFace
THUMB = (81, 81, 84)                            # ui's scrollColor
ROOT, GAP, ROW, INDENT, ARROW, LANE = 16, 10, 22, 16, 20, 12
UP, DOWN, WHEEL = 0, 1, 1

LONG = "a very long file name " * 8 + ".md"
TOP = ["a-deep", "b-empty", "c-other", "d-closed", "e-wide", "z-long", "broken.go", "gone.md", "keep.md", "main.go"]


def generate(root):
    def file(name):
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("")

    for name in ("a-deep/one/two/three/leaf.go", "c-other/notes.txt", ".hidden/x.go", ".hidden.go", "readme.txt",
                 "gone.md", "keep.md", "main.go", "z-long/" + LONG):
        file(name)
    for i in range(80):
        file(f"e-wide/file-{i:02d}.go")
    (root / "b-empty").mkdir()
    (root / "d-closed").mkdir(mode=0)
    (root / "a-deep" / "loop").symlink_to(root)
    (root / "linked").symlink_to(root / "e-wide")
    (root / "broken.go").symlink_to(root / "nowhere.go")


class Tree(base.Example):
    backend = "wayland"

    def look(self, name=None):
        """Measure a screenshot: the drawing area, the tree's selected row and
        bars, and the Opened list's buttons, relative to the window's frame."""
        path = self.out / (f"filetree-{name}.png" if name else "filetree-last.png")
        frame = self.frame()
        self.shell.screenshot(path, frame)
        img = Image.open(path).convert("RGB")
        px = img.load()
        mask = lambda color, box: [(x, y) for y in range(box[1], box[3]) for x in range(box[0], box[2]) if px[x, y] == color]
        # The drawing area's corners are background; the decorations are not.
        ys = [y for y in range(img.height) if px[img.width // 2, y] == BACKGROUND]
        xs = [x for x in range(img.width) if px[x, max(ys) - 4] == BACKGROUND]
        x0, y0, x1, y1 = min(xs), min(ys), max(xs) + 1, max(ys) + 1
        panes = x1 - x0 - 2 * ROOT - GAP
        split = x0 + ROOT + panes * 2 // 3  # the tree takes two thirds
        edge = split - LANE // 2            # the middle of the tree's vertical lane
        below = y0 + ROOT + 36              # past the Reload button
        row = {}
        for color in (ACTIVE, INACTIVE):
            band = [y for y in range(below, y1) if px[x0 + ROOT + 1, y] == color]
            if len(band) >= ROW // 2:  # more than the edge of a letter
                row = dict(top=min(band), bottom=max(band) + 1, active=color == ACTIVE)
        thumb = [y for y in range(y0, y1) if px[edge, y] == THUMB]
        opened, start = [], None
        for y in range(below, y1 + 1):
            face = y < y1 and px[split + GAP + 4, y] in (INACTIVE, ACCENT)
            if face and start is None:
                start = y
            elif not face and start is not None:
                opened.append((start, y))
                start = None
        self.seen = dict(frame=frame, img=img, client=(x0, y0, x1, y1), row=row, split=split, opened=opened,
                         thumb=(min(thumb), max(thumb) + 1) if len(thumb) >= 20 else None)
        return self.seen

    def at(self, x, y):
        """Move the pointer to a point in the drawing area."""
        f, c = self.seen["frame"], self.seen["client"]
        self.shell.pointer(f["x"] + c[0] + x, f["y"] + c[1] + y)
        self.moved = True
        time.sleep(0.05)

    def press(self, x, y, times=1, button=1):
        """Press and release in one compositor turn, so a pair is quick."""
        self.at(x, y)
        self.shell.eval("".join(f"__p.notify_button(0, {button}, {s});" for _ in range(times) for s in (PRESSED, RELEASED)) + "1")
        time.sleep(0.25)

    def row(self, i, x=60, times=1, button=1):
        """Press the i-th row of the tree as it stands on screen."""
        self.press(ROOT + x, self.top + i * ROW + ROW // 2, times, button)

    def wheel(self, direction, times, shift=False):
        if shift:
            self.key("shift", PRESSED)
        # Accepted limit: under XWayland the first scroll after pointer motion
        # arrives as zero on each axis, so this sends one to be lost.
        for _ in range(times + (self.backend == "x11" and self.moved)):
            self.shell.eval(f"__p.notify_discrete_scroll(0, {direction}, {WHEEL}); 1")
            time.sleep(0.1)
        if shift:
            self.key("shift", RELEASED)
        else:
            self.moved = False
        time.sleep(0.3)

    def said(self, name, want, wait=0.4):
        out = self.drain(wait)
        return self.check(name, out == want, stdout=out, want=want)

    def selected_at(self):
        """The row index of the highlight, or None."""
        row = self.look()["row"]
        return (row["top"] - self.seen["client"][1] - self.top) / ROW if row else None


def audition(g, folder):
    path = lambda name: str(folder / name)
    file, opened = lambda name: f"activated {path(name)} (file)", lambda name: f"activated {path(name)} (folder)"
    g.look("start")
    g.check("nothing is selected and everything fits", not g.seen["row"] and not g.seen["thumb"] and not g.seen["opened"])

    # The first row's highlight says where the tree starts.
    g.press(ROOT + 60, ROOT + 60)
    g.drain()
    for _ in range(3):
        g.chord("up")
    row = g.look()["row"]
    g.top = row["top"] - g.seen["client"][1]
    g.check("a row is 22 pixels high", row["bottom"] - row["top"] == ROW and row["active"], row=row)
    g.drain()
    g.chord("end")
    g.drain()

    # Every kind of press.
    out = []
    for i in range(len(TOP)):
        g.row(i)
        out += g.drain(0.1)
    g.check("the rows are the filtered folder in order", out == [f"selected {n}" for n in TOP], stdout=out)
    time.sleep(0.6)  # past the double-click time
    g.row(9)
    g.said("pressing the selected row again says nothing", [])
    g.check("the highlight is on it", g.selected_at() == 9)
    g.press(ROOT + 60, g.top + 12 * ROW)
    g.said("blank space does nothing", [])
    g.row(0, 10)
    g.said("an arrow opens its folder without selecting", [])
    g.look("a-folder-open")
    g.check("the rows below made room", g.selected_at() == 10)
    g.row(1)
    g.said("its first child follows it", ["selected a-deep/one"])
    g.row(0, 10)
    g.said("the arrow closes it over the selection", [])
    g.check("the highlight is gone and the tree keeps a focus ring", not g.look("closed-over-the-selection")["row"]
            and g.seen["img"].getpixel((g.seen["client"][0] + ROOT + 100, g.seen["client"][1] + g.top)) == ACCENT)
    g.row(0, 10, 2)
    g.said("a double-click on an arrow toggles twice", [])
    g.check("so it is still closed", g.look()["row"] == {})
    g.row(8, 60, 2)
    g.said("a double-click on a file selects and activates it", ["selected keep.md", file("keep.md")])
    g.row(1, 300, 2)
    g.said("beside an empty folder's name it opens it", ["selected b-empty", opened("b-empty")])
    g.row(0, 60, 2)
    g.said("and a full one", ["selected a-deep", opened("a-deep")])
    g.row(1)
    g.said("which is now open", ["selected a-deep/one"])
    g.row(0, 60, 2)
    g.said("double-clicking it again closes it", ["selected a-deep", opened("a-deep")])
    g.row(1)
    g.said("which the next row shows", ["selected b-empty"])
    for names in (("shift",), ("ctrl",)):
        for n in names:
            g.key(n, PRESSED)
        g.row(8 if names == ("shift",) else 9)
        for n in names:
            g.key(n, RELEASED)
    g.said("Shift and Control change no press", ["selected keep.md", "selected main.go"])
    g.row(2, 60, 1, 3)
    g.said("the right button does nothing", [])

    # Keys.
    g.chord("home")
    g.chord("down")
    g.chord("down")
    g.chord("up")
    g.said("Home, Down and Up", ["selected a-deep", "selected b-empty", "selected c-other", "selected b-empty"])
    g.chord("up")
    g.chord("up")
    g.chord("right")
    g.said("Up stops at the top, and Right opens", ["selected a-deep"])
    g.chord("right")
    g.chord("right")
    g.chord("right")
    g.chord("right")
    g.chord("right")
    g.said("Right walks in", ["selected a-deep/one", "selected a-deep/one/two", "selected a-deep/one/two/three"])
    g.chord("left")
    g.chord("left")
    g.chord("left")
    g.chord("left")
    g.said("Left walks out, closing each", ["selected a-deep/one/two", "selected a-deep/one"])
    for _ in range(3):
        g.chord("left")
    g.said("and reaches the top", ["selected a-deep"])
    g.chord("enter")
    g.chord("kpenter")
    g.said("both Enter keys activate", [opened("a-deep")] * 2)
    g.chord("enter", hold=1.5)
    g.said("a held Enter activates once", [opened("a-deep")])
    g.chord("enter")
    g.chord("ctrl", "enter")
    g.chord("shift", "down")
    g.chord("space")
    g.said("modified keys and Space are not the tree's", [opened("a-deep")])

    # A long folder.
    for _ in range(4):
        g.chord("down")
    g.chord("enter")
    g.drain()
    start = g.look("a-long-folder")
    view = start["client"][3] - start["client"][1] - ROOT - g.top  # through the status line below
    rows = None
    g.chord("pagedown")
    out = g.drain()
    if len(out) == 1 and out[0].startswith("selected e-wide/file-"):
        rows = int(out[0][-5:-3]) + 1
    g.check("a vertical bar shows, and Page Down moves one page less a row", start["thumb"] and rows and 20 <= rows <= view // ROW,
            rows=rows, stdout=out)
    g.chord("pageup")
    g.said("Page Up moves back", ["selected e-wide"])
    g.chord("end")
    g.said("End selects the last row", ["selected main.go"])
    end = g.look("end")
    g.check("and shows it in full", end["row"] and end["row"]["bottom"] - end["row"]["top"] == ROW and end["row"]["active"], row=end["row"])
    g.at(200, g.top + 100)
    g.wheel(UP, 30)
    g.check("the wheel scrolls back to the start, leaving the selection", not g.look()["row"] and g.seen["thumb"][0] == start["thumb"][0])
    g.said("without a word", [])
    g.chord("enter", hold=1.5)
    g.said("Enter held for a row scrolled away only brings it back", [])
    g.check("so it shows again", g.look()["row"].get("active") is True)
    g.chord("enter")
    g.said("the next Enter activates it", [file("main.go")])
    g.at(200, g.top + 100)
    g.wheel(UP, 30)
    g.chord("up")
    g.said("Up from out of view moves at once", ["selected keep.md"])
    g.check("and shows the row", g.look()["row"].get("active") is True)

    # Sideways: the highlight still shows when the label does not.
    g.chord("up")
    g.chord("up")
    g.chord("up")
    g.said("up to the last folder", ["selected gone.md", "selected broken.go", "selected z-long"])
    g.chord("right")
    g.chord("down")
    g.said("into a long name", [f"selected z-long/{LONG}"])
    g.chord("up")
    g.said("and out", ["selected z-long"])
    g.at(200, g.top + 100)
    g.wheel(DOWN, 4, shift=True)
    g.check("Shift+wheel moves the labels away, leaving the highlight", g.look("only-the-highlight")["row"].get("active") is True)
    g.chord("enter", hold=1.5)
    g.said("Enter held only brings the label back", [])
    g.look("label-back")
    g.chord("enter")
    g.said("the next one closes the folder", [opened("z-long")])

    # Opened entries, for files in closed folders.
    g.chord("home")
    for name in ("enter", "right", "enter", "right", "enter", "right", "enter", "right", "enter"):
        g.chord(name)
    deep = "a-deep/one/two/three/leaf.go"
    out = g.drain()
    g.check("a nested file opens by keys", out[-1:] == [file(deep)], stdout=out)
    for _ in range(2):  # close three, then the rest up to the top
        g.chord("left")
    for _ in range(8):
        g.chord("left")
    g.drain()
    g.chord("end")
    g.drain()
    listed = g.look("opened")["opened"]
    g.check("Opened lists the three files", len(listed) == 3, entries=listed)
    middle = lambda i: ((listed[i][0] + listed[i][1]) / 2 - g.seen["client"][1])
    g.press(g.seen["split"] - g.seen["client"][0] + GAP + 30, middle(0))
    g.said("pressing an entry is not the tree's selection callback", [])
    g.look("opened-entry-revealed")
    i = g.selected_at()
    g.check("it opens the file's folders and shows its row, gray", i == 4 and g.seen["row"]["active"] is False, row=i)
    g.row(int(i or 0), 300, 2)
    g.said("that row is the file", [file(deep)])
    g.press(g.seen["split"] - g.seen["client"][0] + GAP + 30, middle(1))
    g.press(g.seen["split"] - g.seen["client"][0] + GAP + 30, middle(2))
    g.look()
    g.check("two quick presses end on the second, in view", g.seen["row"].get("active") is False)
    g.chord("shift", "tab")
    g.chord("shift", "tab")
    g.chord("shift", "tab")
    g.check("Shift+Tab returns to the tree", g.look()["row"].get("active") is True)
    g.chord("enter")
    g.said("whose selection that entry set", [file("keep.md")])
    g.chord("tab")
    g.check("and Tab turns the row gray", g.look()["row"].get("active") is False)

    # Reload. The scroll position and the selected row stay, though a new file
    # sorts above it and others go.
    before = g.look("before-reload")
    (folder / "gone.md").unlink()
    (folder / "main.go").rename(folder / "renamed.go")
    (folder / "jot.md").write_text("")
    (folder / "k.md").write_text("")
    g.press(ROOT + 20, ROOT + 12)
    g.said("Reload reads the folder once", ["reloaded"], wait=1.0)
    after = g.look("after-reload")
    g.check("the selected row moves by the one row added above it, and the list is one longer",
            after["row"] and before["row"] and after["row"]["active"] is False
            and after["row"]["top"] - before["row"]["top"] == ROW and after["thumb"] != before["thumb"], before=before["row"], after=after["row"],
            thumbs=(before["thumb"], after["thumb"]))
    g.chord("tab")
    g.chord("enter")
    g.said("the selection survived", [file("keep.md")])
    g.chord("end")
    g.said("the renamed file is last", ["selected renamed.go"])
    for _ in range(4):
        g.chord("up")
    g.said("the others follow the folder", ["selected keep.md", "selected k.md", "selected jot.md", "selected broken.go"])
    g.row(0, 300)
    g.drain()

    time.sleep(1)
    before = g.cpu_ticks()
    time.sleep(3)
    used = g.cpu_ticks() - before
    g.check("a settled window is idle", used <= 1, ticks=used)
    (g.out / "filetree-last.png").unlink()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    parser.add_argument("--out", required=True)
    parser.add_argument("--gdk-backend", default="wayland")
    parser.add_argument("--shots", type=int, help="with --gdk-scale: only capture the tree at this scale")
    args = parser.parse_args()
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    if (out / f"filetree-{args.gdk_backend}.json").exists():
        sys.exit(f"{out} holds an earlier run; use a fresh directory")
    env = dict(os.environ, GDK_BACKEND=args.gdk_backend)
    missing = subprocess.run([args.binary, str(out / "nowhere")], env=env, capture_output=True, text=True, timeout=20)
    shell = Shell()
    shell.devices()
    summary, g = dict(gdk_backend=args.gdk_backend), None
    with tempfile.TemporaryDirectory(prefix="dfx2-filetree-") as tmp:
        folder = Path(tmp).resolve() / "files"
        folder.mkdir()
        generate(folder)
        try:
            g = Tree(shell, args.binary, out, env, (str(folder),), "filetree")
            g.backend = args.gdk_backend
            g.check("a missing directory exits 1 with its error", missing.returncode == 1 and "no such file" in missing.stderr and not missing.stdout,
                    exit=missing.returncode, stderr=missing.stderr)
            if args.shots:
                g.shell.on_window(TITLE, "w.move_frame(true, 0, 0);")
                time.sleep(0.5)
                f = g.frame()
                g.click(f, 100 * args.shots, 150 * args.shots)
                for name in ("home", "right", "down", "right", "down", "right"):
                    g.chord(name)
                time.sleep(0.5)
                g.shell.screenshot(out / f"filetree-scale{args.shots}.png", g.frame())
            else:
                audition(g, folder)
            g.shell.on_window(TITLE, "w.delete(global.get_current_time());")
            code = g.process.wait(timeout=20)
            g.stderr.close()
            lines = Path(g.stderr.name).read_text().splitlines()
            # Each read logs the folder it could not open, and nothing else.
            g.check("closing the window exits 0", code == 0 and lines and all("d-closed: permission denied" in l for l in lines), exit=code, stderr=lines)
        except (Failure, OSError, ValueError, KeyError, IndexError, TypeError, subprocess.SubprocessError) as err:
            summary["failure"] = f"{type(err).__name__}: {err}"
        finally:
            (folder / "d-closed").chmod(0o755)
            if g:
                summary["checks"] = g.checks
                if g.process.poll() is None:
                    g.process.kill()
                    g.process.wait()
    summary["passed"] = "failure" not in summary and all(c["ok"] for c in summary["checks"])
    (out / f"filetree-{args.gdk_backend}.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(dict(passed=summary["passed"], failure=summary.get("failure"), count=len(summary.get("checks", [])),
                          failed=[c for c in summary.get("checks", []) if not c["ok"]]), indent=1))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
