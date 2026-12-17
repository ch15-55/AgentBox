"""Disposable integration stack. Never connect the test reconciler to the development DB."""
import contextlib
import os
from pathlib import Path
import secrets
import subprocess
import time
import socket


def docker(*args, env=None):
    return subprocess.check_output(["docker", *args], env=env, text=True).strip()


@contextlib.contextmanager
def stack():
    env = os.environ.copy()
    env.update(ADMIN_KEY=secrets.token_hex(32), INSTANCE_SECRET=secrets.token_hex(32),
               MYSQL_DATABASE="agentbox", MYSQL_USER="agentbox",
               MYSQL_PASSWORD=secrets.token_hex(32), MYSQL_ROOT_PASSWORD=secrets.token_hex(32))
    env["DB_PASSWORD"] = env["MYSQL_PASSWORD"]
    env["AGENTBOX_HTTP_TEST"] = env["AGENTBOX_DOCKER_TEST"] = "1"
    env["AGENTBOX_BOOT_TEST"] = "1"
    cfg = dict(line.split("=", 1) for line in Path(".env").read_text().splitlines() if "=" in line)
    with contextlib.ExitStack() as cleanup:
        for key, image, port in [("DB_HOST", cfg.get("MYSQL_IMAGE", "mysql:8.4"), "3306"),
                                 ("REDIS", "redis:7-alpine", "6379")]:
            options = []
            if key == "DB_HOST":
                for name in ["MYSQL_DATABASE", "MYSQL_USER", "MYSQL_PASSWORD", "MYSQL_ROOT_PASSWORD"]:
                    options.extend(["-e", name])
            cid = docker("run", "--rm", "-d", "--label", "agentbox.test="+secrets.token_hex(8),
                         "-p", "127.0.0.1::"+port, *options, image, env=env)
            cleanup.callback(docker, "stop", "-t", "10", cid)
            env[key] = docker("port", cid, port+"/tcp")
            if key == "DB_HOST":
                for _ in range(90):
                    if not subprocess.run(["docker","exec",cid,"sh","-c",
                        'MYSQL_PWD="$MYSQL_PASSWORD" mysql -h127.0.0.1 -uagentbox agentbox -e "SELECT 1"'],
                        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode:
                        break
                    time.sleep(1)
                else:
                    raise TimeoutError("Test MySQL did not become ready")
        with socket.socket() as sock:
            sock.bind(("127.0.0.1",0))
            env["LISTEN"] = "127.0.0.1:"+str(sock.getsockname()[1])
        yield env
