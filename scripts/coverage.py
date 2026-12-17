import pathlib
import subprocess
from check_stack import stack

pathlib.Path(".tools").mkdir(exist_ok=True)
with stack() as env:
    subprocess.run(["go","test","-race","-count=1","-covermode=atomic","-coverprofile=.tools/profile","./..."],check=True,env=env)
subprocess.run(["go","tool","cover","-func=.tools/profile"],check=True)
from gate import check
check('.tools/profile')
