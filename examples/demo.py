from pathlib import Path
import os,runpy
for line in Path(".env").read_text().splitlines():
    if line.startswith("ADMIN_KEY="):
        os.environ.setdefault("ADMIN_KEY",line.partition("=")[2])
runpy.run_path("examples/client.py",run_name="__main__")
