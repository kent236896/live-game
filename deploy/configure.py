"""Run once from the repository root on a rootful Docker host."""
import getpass
import json
import os
from pathlib import Path
import re
import secrets
import sys

keys = Path("/etc/live-game/keys")
env = Path(".env")
if not Path("compose.yaml").is_file() or os.geteuid() != 0 or not sys.stdin.isatty():
    sys.exit("请在仓库根目录用 sudo 和交互式终端执行")
if env.exists() or keys.exists():
    sys.exit("配置已存在，请手动检查，避免覆盖")
app = input("官方 App ID: ").strip()
if not re.fullmatch(r"[A-Za-z0-9_-]{1,64}", app):
    sys.exit("应用 ID 无效")
values = {"app": getpass.getpass("App Secret: "), "push": getpass.getpass("推送签名密钥: ")}
if not all(v.strip() for v in values.values()):
    sys.exit("密钥不能为空")

os.umask(0o077)
keys.mkdir(parents=True)
for name, value in values.items():
    path = keys / (name + ".json")
    with path.open("x") as out:
        json.dump({app: value}, out)
    os.chown(path, 65532, 65532)
os.chown(keys, 65532, 65532)
with env.open("x") as out:
    for name in ("DB_PASSWORD", "DB_ROOT_PASSWORD", "CACHE_PASSWORD"):
        print(f"{name}={secrets.token_hex(24)}", file=out)
    print(f"APP_ID={app}\nLG_ALLOW_PLATFORM=0\nLG_CAPABILITIES=comment\nLG_FULFILLMENT_REPORT=0", file=out)
