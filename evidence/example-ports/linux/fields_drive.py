#!/usr/bin/env python3
"""Example ports stage 7.2: drive the temporary two-field window (../fields)
with real compositor input inside the nested GNOME Shell that the synthetic
mixer's controls_drive.py provides (--exec).

A burst is one script in the shell, so nothing can run between its keys. The
shell itself is the other application for the clipboard.

    python3 controls_drive.py FIELDS --out DIR --no-text --exec \\
        python3 fields_drive.py FIELDS --out DIR [--gdk-backend x11]
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import time
from urllib.parse import quote, unquote

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("actions_drive", HERE / "actions_drive.py")
base = importlib.util.module_from_spec(spec)
spec.loader.exec_module(base)
base.TITLE = TITLE = "Fields"
base.EV.update(esc=1, enter=28, left=105, right=106, home=102, end=107, back=14, delete=111, altgr=100, quote=40,
               **{c: k for c, k in zip("qwertyuiop", range(16, 26))}, **{c: k for c, k in zip("asdfghjkl", range(30, 39))},
               **{c: k for c, k in zip("zxcvbnm", range(44, 51))}, **{c: k for c, k in zip("1234567890", range(2, 12))})
Failure, Shell = base.Failure, base.Shell
X, FIRST, SECOND = 60, 30, 66  # inside each field, in client coordinates


class Keys(base.Example):
    """Typing in bursts, and the clipboard as another application sees it."""

    def burst(self, *steps):
        """Keys pressed and released in turn; a tuple is a chord."""
        script = []
        for step in steps:
            names = step if isinstance(step, tuple) else (step,)
            script += [f"__k.notify_key(0, {base.EV[n]}, 1);" for n in names]
            script += [f"__k.notify_key(0, {base.EV[n]}, 0);" for n in reversed(names)]
        self.shell.eval(" ".join(script) + " 1")

    def text(self, text):
        self.burst(*("space" if c == " " else c for c in text))

    def offer(self, text):
        self.shell.eval("{ const St = imports.gi.St; St.Clipboard.get_default().set_text(St.ClipboardType.CLIPBOARD, "
                        f"decodeURIComponent('{quote(text)}')); }} 1")
        time.sleep(0.3)

    def offered(self):
        time.sleep(0.4)  # the window copies in its own time
        self.shell.eval("{ const St = imports.gi.St; globalThis.__t = null; St.Clipboard.get_default().get_text(St.ClipboardType.CLIPBOARD, "
                        "(c, t) => { globalThis.__t = t ?? ''; }); } 1")
        for _ in range(20):
            time.sleep(0.1)
            if self.shell.eval("globalThis.__t !== null") == "true":
                return unquote(json.loads(self.shell.eval("encodeURIComponent(globalThis.__t)")))
        raise Failure("the clipboard never answered")

    def said(self, name, *want):
        got = self.drain()
        self.check(name, got == list(want), stdout=got, want=list(want))

    def at(self, y, x=X):
        frame = self.frame()
        top = frame["h"] - self.height
        self.click(frame, x, top + y)

    def idle(self, name, seconds=3):
        time.sleep(1)
        before = self.cpu_ticks()
        time.sleep(seconds)
        used = self.cpu_ticks() - before
        self.check(name, used <= 1, ticks=used)


def audition(g):
    g.height = 200
    g.drain()
    g.burst("tab")
    g.text("one")
    got = g.drain()
    g.check("Tab and typing without a registry", got and got[-1] == 'first "one"', stdout=got)
    g.burst("tab", "g", "o", "space", "n", "o", "w")
    got = g.drain()
    g.check("Tab then a burst goes to the second field, whole", got and got[-1] == 'second "go now"' and not any(l.startswith("first") for l in got), stdout=got)
    g.burst(("ctrl", "a"), "x")
    g.said("Ctrl+A and a letter replace it", 'second "x"')
    g.burst(("ctrl", "z"))
    g.said("Ctrl+Z restores it", 'second "go now"')
    g.shot("restored")
    g.burst(("ctrl", "c"))
    g.check("selected again, so Ctrl+C copies it all", g.offered() == "go now", clipboard=g.offered())

    g.offer("café 日本\n\tend")
    g.burst("end", "space", ("ctrl", "v"), "q")
    got = g.drain(1)
    g.check("a paste lands before the key that waited for it", got and got[-1] == 'second "go now café 日本  endq"', stdout=got)
    g.shot("pasted")
    g.burst(("ctrl", "z"), ("ctrl", "z"))
    got = g.drain()
    g.check("undo takes the paste back whole", got and got[-1] == 'second "go now "', stdout=got)
    g.burst(("ctrl", "a"), ("ctrl", "x"))
    g.said("cut empties the field", 'second ""')
    g.check("and fills the clipboard", g.offered() == "go now ", clipboard=g.offered())

    # Composition, through GTK's own Ctrl+Shift+U entry.
    g.burst(("ctrl", "shift", "u"), "e", "9", "enter")
    got = g.drain(1)
    g.check("a composition confirmed with Enter is one edit, and the field keeps focus", got == ['second "é"'], stdout=got)
    g.burst("a")
    g.said("typing continues", 'second "éa"')
    g.burst("home", ("shift", "end"), ("ctrl", "c"))
    g.burst(("ctrl", "shift", "u"), "e")
    g.shot("composing")
    g.at(FIRST)
    g.burst(("ctrl", "a"), "z")
    got = g.drain(1)
    g.check("a click ends a composition, whose text goes nowhere", got == ['first "z"'], stdout=got)
    g.burst("tab")
    time.sleep(0.5)  # a composition needs focus to be established
    g.burst(("ctrl", "shift", "u"), "e", "esc")
    time.sleep(0.5)
    g.burst("y")
    got = g.drain(1)
    g.check("Escape cancels a composition and stays in the field", got == ['second "y"'], stdout=got)

    base.set_layout(g.shell, "us+intl")
    g.burst("quote")
    time.sleep(0.3)
    g.burst("e")
    got = g.drain(1)
    g.check("a dead key composes", got == ['second "yé"'], stdout=got)
    g.burst("quote")
    g.at(FIRST)
    g.burst("end", "e")
    got = g.drain(1)
    g.check("a dead key does not follow a click", got == ['first "ze"'], stdout=got)
    base.set_layout(g.shell, "de+nodeadkeys")
    g.burst(("altgr", "q"))
    got = g.drain(1)
    g.check("AltGr types a symbol", got and got[-1].endswith('e@"'), stdout=got)
    base.set_layout(g.shell, "us")

    g.chord("b", hold=1.2)
    got = g.drain()
    g.check("a held letter repeats", got and got[-1].count("b") > 4, stdout=got)
    g.idle("a focused caret is idle")
    g.shell.on_window(TITLE, "w.delete(global.get_current_time());")
    g.finish("closing the window", lambda line: "IBUS-WARNING" in line)  # the library's own, about surrounding text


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
    summary = dict(gdk_backend=args.gdk_backend)
    g = Keys(shell, args.binary, out, env, (), "fields")
    try:
        audition(g)
    except (Failure, OSError, ValueError, KeyError, IndexError, TypeError, subprocess.SubprocessError) as err:
        summary["failures"] = [f"{type(err).__name__}: {err}"]
    finally:
        if g.process.poll() is None:
            g.process.kill()
            g.process.wait()
    summary["checks"] = g.checks
    summary["passed"] = "failures" not in summary and all(c["ok"] for c in g.checks)
    (out / "summary.json").write_text(json.dumps(summary, indent=2, ensure_ascii=False) + "\n")
    print(json.dumps(summary if not summary["passed"] else dict(passed=True, checks=[c["check"] for c in g.checks]), indent=1, ensure_ascii=False))
    return 0 if summary["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
