import secrets, pathlib
path = pathlib.Path(".env")
if not path.exists():
    with path.open("x") as f:
        for k in "DB_PASSWORD ROOT_PASSWORD INSTANCE_SECRET ADMIN_KEY GRAFANA_PASSWORD".split():
            print(k, secrets.token_hex(32), sep="=", file=f)
    path.chmod(0o600)

pathlib.Path(".tools").mkdir(exist_ok=True)
