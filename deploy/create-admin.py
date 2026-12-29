"""Initialize the first owner without putting a password in argv or .env."""
import getpass
import json
import os
from pathlib import Path
import subprocess
import sys

directory = Path("/etc/live-game/admin")
target = directory / "users.json"
if os.geteuid() or not sys.stdin.isatty() or not Path("compose.yaml").is_file():
    sys.exit("在仓库根目录使用 sudo 和交互终端运行")
if target.exists():
    sys.exit("管理员配置已存在，未覆盖")
password = getpass.getpass("owner 密码（12 至 72 字节）: ")
if password != getpass.getpass("再次输入密码: "):
    sys.exit("两次密码不一致")
digest = subprocess.run(
    ["docker", "compose", "run", "--rm", "--no-deps", "-T", "admin", "-hash"],
    input=password + "\n", text=True, stdout=subprocess.PIPE, check=True,
).stdout.strip()
if not digest.startswith("$2") or len(digest) != 60:
    sys.exit("未得到有效的 bcrypt 摘要")
os.umask(0o077)
directory.mkdir(parents=True, exist_ok=True)
os.chown(directory, 0, 65532)
os.chmod(directory, 0o750)
with target.open("x") as output:
    json.dump([{"name": "owner", "password_hash": digest, "owner": True}], output)
    os.fchown(output.fileno(), 0, 65532)
    os.fchmod(output.fileno(), 0o640)
print("已创建 owner，配置文件位于", target)
