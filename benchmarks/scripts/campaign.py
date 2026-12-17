"""Run a bounded, disposable local Compose campaign. No access to production DB."""
import argparse
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import time

import requests
import yaml


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("phase",choices=["soak","compare","mixed","all"])
    parser.add_argument("--image",default="agentbox-review:local")
    args = parser.parse_args()
    project="agentbox-review-"+secrets.token_hex(6)
    root=Path.cwd()
    work=root/".tools"/project
    work.mkdir(parents=True)
    path=work/"compose.json"
    source=yaml.safe_load(Path("compose.yaml").read_text())["services"]
    services={k:source[k] for k in ["api","redis","mysql"]}
    api=services["api"]
    api.pop("build")
    image=subprocess.check_output(["docker","image","inspect",args.image,"--format","{{.Id}}"], text=True).strip()
    api.update(image=image,ports=["127.0.0.1::8080"],pull_policy="never")
    for k in ["mysql","redis"]:
        services[k].pop("ports")
    services["mysql"].pop("volumes")
    services["mysql"]["tmpfs"]=["/var/lib/mysql:size=1g"]
    path.write_text(json.dumps({"services":services}))
    env=os.environ.copy()
    env.update({k:secrets.token_hex(32) for k in ["ADMIN_KEY","INSTANCE_SECRET","DB_PASSWORD","ROOT_PASSWORD"]})
    env.update(AB_TEST_IMAGE=image,AB_PROFILE="0")
    def compose(*args):
        return subprocess.check_output(["docker","compose","--project-directory",str(root),"-f",str(path),"-p",project,*args],env=env,text=True).strip()
    session=requests.Session()
    session.trust_env=False
    def start(warm):
        env["AB_ENABLED"]="true" if warm else "false"
        compose("up","-d","--no-build")
        port=compose("port","api","8080").split(":")[-1]
        env["AGENTBOX_BENCH_PORT"]=port
        for _ in range(100):
            try:
                r=session.get("http://127.0.0.1:"+port+"/readyz",timeout=3,allow_redirects=False)
                if r.ok and all(r.json().values()):
                    return
            except requests.RequestException:
                pass
            time.sleep(1)
        raise TimeoutError("controller unavailable")
    def measure(case,repeat,n,pause):
        subprocess.run([sys.executable,"-u","benchmarks/scripts/run.py",case,"--repeat",str(repeat),
                "--cycles",str(n),"--batch-size",str(n),"--interval",str(pause)],env=env,check=True)
    try:
        if args.phase in ("all","soak"):
            start(True)
            measure("F",12,200,1500)
        if args.phase in ("all","compare"):
            for case in "ABBAAB":
                start(case=="B")
                measure(case,1,100,450)
        if args.phase in ("all","mixed"):
            start(True)
            for case,n,pause in [("C",15,800),("D",100,250),("E",12,850),("G",3,250)]:
                measure(case,3 if case!="G" else 10,n,pause)
    finally:
        compose("down")


if __name__=="__main__":
    main()
