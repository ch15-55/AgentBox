import json, os, urllib.request

def call(path, data=None, method=None, key=None):
    req=urllib.request.Request("http://127.0.0.1:18080/api/v1/"+path,
        None if data is None else json.dumps(data).encode(),
        {"Authorization":"Bearer "+(key or os.environ["ADMIN_KEY"]),"Content-Type":"application/json"},method=method)
    r=urllib.request.urlopen(req,timeout=35)
    if path.endswith("execute-stream"):
        return r
    with r:
        return json.load(r)

if __name__=="__main__":
    s="sessions/"+call("sessions",{})["ID"]
    try:
        print(call(s+"/executions",{"code":"x=100"}))
        with call(s+"/execute-stream",{"code":"print(x + 50)"}) as response:
            for line in response:
                print(line.decode(),end="")
    finally:
        call(s,method="DELETE")
