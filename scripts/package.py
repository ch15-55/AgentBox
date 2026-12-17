"""Package project sources and public evidence. Refuse local credentials."""
from pathlib import Path
import subprocess
import zipfile

def package():
    files=subprocess.check_output(["git","ls-files","-z","--cached","--others","--exclude-standard"]).decode().split("\0")
    secrets=[v.encode() for k,v in (line.split("=",1) for line in Path(".env").read_text().splitlines() if "=" in line) if len(v)>20 and k!="MYSQL_IMAGE"]
    destination=Path("AgentBox-source.zip")
    with zipfile.ZipFile(destination,"w",zipfile.ZIP_DEFLATED) as archive:
        for name in sorted(set(files)-{""}):
            f=Path(name)
            if not f.is_file():
                continue
            if f.is_symlink() or f.name==".env" or set(f.parts)&{".tools","node_modules","dist","__pycache__"} or f.suffix in {".zip",".exe"}:
                raise ValueError(name)
            data=f.read_bytes()
            if any(s in data for s in secrets):
                raise ValueError("private value in "+name)
            archive.writestr("AgentBox/"+name,data)
    with zipfile.ZipFile(destination) as archive:
        assert archive.testzip() is None
        print("verified",len(archive.namelist()),"files",destination.stat().st_size,"bytes")

if __name__=="__main__":
    package()
