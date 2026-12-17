from pathlib import Path
import requests
password=next(l.split("=",1)[1] for l in Path(".env").read_text().splitlines() if l.startswith("GRAFANA_PASSWORD="))
s=requests.Session()
s.trust_env=False
r=s.get("http://127.0.0.1:19090/api/v1/query",params={"query":'up{job="agentbox"}'},timeout=5)
assert r.json()["data"]["result"][0]["value"][1]=="1"
s.auth=("admin", password)
r=s.get("http://127.0.0.1:13000/api/dashboards/uid/agentbox",timeout=5)
panels=r.json()["dashboard"]["panels"]
assert len(panels)==12
with requests.Session() as probe:
    probe.trust_env=False
    for panel in panels:
        expr=panel["targets"][0]["expr"]
        result=probe.get("http://127.0.0.1:19090/api/v1/query",params={"query":expr},timeout=6)
        assert result.json()["status"]=="success",panel["title"]
r=s.get("http://127.0.0.1:13000/api/datasources/uid/agentbox/health",timeout=10)
assert r.json()["status"]=="OK",r.status_code
print("PASS Prometheus up, Grafana dashboard and datasource")
