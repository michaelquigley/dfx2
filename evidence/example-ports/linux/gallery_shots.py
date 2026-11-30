#!/usr/bin/env python3
"""Example ports stage 2: compositor screenshots of fader galleries for visual
comparison, inside the nested GNOME Shell from controls_drive.py (--exec).
Each argument is BINARY=TITLE; a binary may carry arguments after spaces.
Nothing is judged automatically.

    python3 controls_drive.py BINARY --out DIR --no-text [--gdk-scale 2] --exec \\
        python3 gallery_shots.py --out DIR [--gdk-backend x11] "dfx2_example_faders=Faders"
"""
import argparse
import importlib.util
import os
from pathlib import Path
import shlex
import subprocess
import sys
import time

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("controls_drive", HERE.parents[1] / "synthetic-mixer/linux/controls_drive.py")
drive = importlib.util.module_from_spec(spec)
spec.loader.exec_module(drive)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", required=True)
    parser.add_argument("--tag", default="")
    parser.add_argument("--gdk-backend", default="wayland", help="x11 for GDK_SCALE, which Wayland ignores")
    parser.add_argument("programs", nargs="+")
    args = parser.parse_args()
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    shell = drive.Shell()
    status = 0
    for program in args.programs:
        command, title = program.rsplit("=", 1)
        argv = shlex.split(command)
        name = Path(argv[0]).name + (f"-{args.tag}" if args.tag else "")
        with open(out / f"{name}.stderr", "w") as stderr:
            process = subprocess.Popen(argv, env=dict(os.environ, GDK_BACKEND=args.gdk_backend), stdout=stderr, stderr=stderr)
            try:
                shell.find(title, timeout=60)
                time.sleep(1)
                shell.move_window(title, 40, 80)
                time.sleep(2)
                shell.screenshot(out / f"{name}.png", shell.find(title))
            except drive.Failure as err:
                print(f"{program}: {err}", file=sys.stderr)
                status = 1
            finally:
                process.terminate()
                process.wait(timeout=20)
    return status


if __name__ == "__main__":
    sys.exit(main())
