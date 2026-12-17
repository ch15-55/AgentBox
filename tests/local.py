import pathlib,sys,os
sys.path.insert(0,"examples")
for line in pathlib.Path(".env").read_text().splitlines():
    if line.startswith("ADMIN_KEY="):
        os.environ.setdefault("ADMIN_KEY",line.split("=",1)[1])
from client import call
