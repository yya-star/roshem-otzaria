"""בניית התוסף "מקורות מאוצריא": helper.exe (Go), קובץ הרישיונות של הספריות, והמתקין (NSIS).
python build.py [--out <תיקייה>] [--nsis <makensis.exe>]
"""

import argparse
import json
import os
import shutil
import subprocess
from pathlib import Path

here = Path(__file__).resolve().parent
version = json.loads((here / "plugin.json").read_text(encoding="utf-8"))["version"]
p = argparse.ArgumentParser()
p.add_argument("--out", type=Path, default=here / "dist")
p.add_argument("--nsis", default=shutil.which("makensis") or r"C:\Program Files (x86)\NSIS\makensis.exe")
args = p.parse_args()
args.out = args.out.resolve()

host = dict(os.environ, GOWORK="off", CGO_ENABLED="0")
env = dict(host, GOOS="windows", GOARCH="amd64")
helper = here / "helper"
subprocess.run(["go", "test", "-buildvcs=false", "-count=1", "./..."], cwd=helper, env=host, check=True)
subprocess.run(
    [
        "go",
        "build",
        "-buildvcs=false",
        "-trimpath",
        "-ldflags",
        "-s -w",
        "-o",
        str(here / "helper.exe"),
        ".",
    ],
    cwd=helper,
    env=env,
    check=True,
)

# רישיונות הספריות שנכנסו ל־helper.exe
mods = subprocess.run(
    [
        "go",
        "list",
        "-buildvcs=false",
        "-deps",
        "-f",
        "{{if .Module}}{{.Module.Path}}\t{{.Module.Dir}}{{end}}",
        ".",
    ],
    cwd=helper,
    env=env,
    check=True,
    capture_output=True,
    text=True,
    encoding="utf-8",
).stdout.split("\n")
seen, notices = set(), []
for line in sorted(set(mods)):
    if not line.strip() or line.startswith("otzaria\t"):
        continue
    path, folder = line.split("\t")
    if path in seen:
        continue
    seen.add(path)
    lic = next((f for f in sorted(Path(folder).glob("LICENSE*")) if f.is_file()), None)
    if lic:
        notices.append(
            "=== " + path + " ===\n\n" + lic.read_text(encoding="utf-8", errors="replace").strip() + "\n"
        )
third = "רכיבים של צד שלישי ב־helper.exe ורישיונותיהם\n\n" + "\n".join(notices)

files = here / "installer" / "files"
shutil.rmtree(files, ignore_errors=True)
files.mkdir(parents=True)
for name in (
    "plugin.json",
    "index.html",
    "pane.js",
    "logic.js",
    "lookup.js",
    "comments.js",
    "scan.js",
    "sanitize.js",
    "style.css",
    "icon.svg",
    "helper.exe",
):
    shutil.copyfile(here / name, files / name)
(files / "THIRD-PARTY.txt").write_text(third, encoding="utf-8")
# הרישיון מחייב לצרף אותו ואת הקרדיט לכל עותק של התוסף
for name in ("LICENSE", "NOTICE"):
    shutil.copyfile(here / name, files / (name + ".txt"))

args.out.mkdir(parents=True, exist_ok=True)
setup = args.out / f"Roshem-Otzaria-Setup-{version}.exe"
subprocess.run(
    [
        args.nsis,
        "-V2",
        f"-DVERSION={version}",
        f"-DOUTPUT={setup}",
        str(here / "installer" / "otzaria.nsi"),
    ],
    check=True,
)
shutil.rmtree(files)
print(setup, setup.stat().st_size)
print("modules:", ", ".join(sorted(seen)))
