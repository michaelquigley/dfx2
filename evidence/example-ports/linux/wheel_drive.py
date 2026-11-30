#!/usr/bin/env python3
"""Example ports stage 2: native wheel input on the synthetic mixer's faders,
inside the nested GNOME Shell that controls_drive.py provides (--exec).

The shell's virtual pointer sends discrete wheel notches and continuous
(touchpad-style) scrolling; the mixer's own JSON edit records give the exact
values the view reported, so every case checks numbers, not pixels.

    python3 controls_drive.py MIXER --out DIR --no-text --exec \\
        python3 wheel_drive.py MIXER --out DIR --gdk-backend wayland
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import sys
import time

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("controls_drive", HERE.parents[1] / "synthetic-mixer/linux/controls_drive.py")
drive = importlib.util.module_from_spec(spec)
spec.loader.exec_module(drive)
Failure, Shell, Mixer, Audition, PRESSED, RELEASED = drive.Failure, drive.Shell, drive.Mixer, drive.Audition, drive.PRESSED, drive.RELEASED
drive.KEYS.update(control=0xffe3, alt=0xffe9)

UP, DOWN, LEFT = 0, 1, 2              # ClutterScrollDirection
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
        self.notch(at, DOWN, ("shift",))
        return self.expect(mark, [("a", 0.6), ("a", 0.601), ("a", 0.611), ("a", 0.601)])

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


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("binary")
    parser.add_argument("--out", required=True)
    parser.add_argument("--gdk-backend", default="wayland")
    args = parser.parse_args()
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    env = dict(os.environ, GDK_BACKEND=args.gdk_backend)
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
