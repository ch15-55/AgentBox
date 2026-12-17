"""Protocol test only. Local scripted model replies; execution goes to the real AgentBox."""
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import json
import os
import secrets
import subprocess
import sys
import threading

from local import call

token=secrets.token_hex(16)
rounds=[]


class Fixture(BaseHTTPRequestHandler):
    def do_POST(self):
        assert self.path=="/v1/chat/completions"
        assert self.headers.get("Authorization")=="Bearer "+token
        request=json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        assert request["model"]=="local-fixture"
        rounds.append(request["messages"])
        if len(rounds)==1:
            answer="print(sum(i*i for i in range(1,101)))"
        else:
            assert json.loads(rounds[-1][-1]["content"])["stdout"]=="338350\n"
            answer="338350"
        body=json.dumps({"choices":[{"message":{"role":"assistant","content":answer}}]}).encode()
        self.send_response(200)
        self.send_header("Content-Type","application/json")
        self.send_header("Content-Length",str(len(body)))
        self.end_headers()
        self.wfile.write(body)


if __name__=="__main__":
    auth=call("api-keys",{"Owner":"agent"+secrets.token_hex(5),"Scope":"execute","Hours":1})
    try:
        with HTTPServer(("127.0.0.1",0),Fixture) as server:
            thread=threading.Thread(target=server.serve_forever,daemon=True)
            thread.start()
            try:
                env={**os.environ,"LLM_BASE_URL":f"http://127.0.0.1:{server.server_port}/v1",
                     "LLM_API_KEY":token,"LLM_MODEL":"local-fixture","NO_PROXY":"127.0.0.1",
                     "ADMIN_KEY":auth["key"],"PYTHONUTF8":"1"}
                result=subprocess.run([sys.executable,str(Path("examples/agent.py"))],input="yes\n",
                       encoding="utf-8",env=env,stdout=subprocess.PIPE,timeout=45,check=True)
                assert result.stdout.strip().endswith("338350") and len(rounds)==2
                assert call("sessions",key=auth["key"])==[]
            finally:
                server.shutdown()
                thread.join(3)
        print("PASS local model protocol fixture, real sandbox, result and cleanup")
    finally:
        call("api-keys/"+auth["id"],method="DELETE")
