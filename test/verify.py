"""Run portable tests in a temporary directory, never against the user's actual data."""

from pathlib import Path
from tempfile import TemporaryDirectory
from hashlib import sha256
from fixture import create
import os
import subprocess
import argparse

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument("--chromium", action="store_true", help="Run the Linux headless browser tests too")
parser.add_argument("--race", action="store_true", help="Requires a working local C compiler")
options = parser.parse_args()


def run(*args, cwd=root):
    subprocess.run(args, check=True, cwd=cwd)


with TemporaryDirectory() as folder:
    temp = Path(folder)
    os.environ["APPDATA"] = str(temp)
    os.environ["OTZARIA_DB"] = str(temp / "no-real-library")
    exe = temp / ("test-helper.exe" if os.name == "nt" else "test-helper")
    run(
        "go",
        "test",
        "-v",
        "-buildvcs=false",
        "-count=1",
        *(["-race"] if options.race else []),
        "./...",
        cwd=root / "helper"
    )
    run("go", "vet", "-buildvcs=false", "./...", cwd=root / "helper")
    run("go", "build", "-buildvcs=false", "-o", exe, ".", cwd=root / "helper")
    for script in ("logic.test", "host", "notes"):
        # the editor-side tests are not part of the public source package
        if (root / "test" / (script + ".cjs")).exists():
            run("node", "test/" + script + ".cjs")
    for compressed, name in [(False, "plain"), (True, "אוצריא עם רווחים")]:
        db = temp / name / "books" / "seforim.db"
        create(db, compressed)
        before = sha256(db.read_bytes()).digest()
        run("node", "test/connected.cjs", exe, db)
        if options.chromium:
            run("node", "test/browser.cjs", exe, db)
        if before != sha256(db.read_bytes()).digest():
            raise AssertionError("Test database was modified")
        print("PASS unchanged database", name, flush=True)
