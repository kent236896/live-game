"""Initialize infrastructure only. Register Douyin apps in admin-web."""
import os
from pathlib import Path
import secrets
import sys

env = Path(".env")
if not Path("compose.yaml").is_file() or os.geteuid() != 0:
    sys.exit("请在仓库根目录用 sudo 执行")
if env.exists():
    sys.exit("根目录 .env 已存在，未覆盖")
os.umask(0o077)
keys = Path("/etc/live-game/keys")
if not keys.exists():
    keys.mkdir(parents=True)
    os.chown(keys, 65532, 65532)
with env.open("x") as out:
    for name in ("DB_PASSWORD", "DB_ROOT_PASSWORD", "CACHE_PASSWORD"):
        print(f"{name}={secrets.token_hex(24)}", file=out)
    print("LG_ALLOW_PLATFORM=0\nLG_CAPABILITIES=comment\nLG_FULFILLMENT_REPORT=0", file=out)
