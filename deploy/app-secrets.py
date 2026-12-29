"""Bind credentials to the official ID already saved in admin-web."""
import fcntl
import getpass
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

if os.geteuid() or not sys.stdin.isatty() or not Path("compose.yaml").is_file():
    sys.exit("请在仓库根目录使用 sudo 和交互终端运行")
if len(sys.argv) != 2:
    sys.exit("用法：sudo python3 deploy/app-secrets.py arena")
alias = sys.argv[1]
rows = subprocess.run(
    ["docker", "compose", "exec", "-T", "mysql", "sh", "-ec",
     'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u livegame -N -B livegame'],
    input="SELECT alias, official_app_id FROM lg_admin_apps WHERE official_app_id <> '';\n",
    capture_output=True, text=True, check=True,
).stdout.splitlines()
app = dict(row.split("\t", 1) for row in rows).get(alias, "")
if not re.fullmatch(r"[A-Za-z0-9_-]{1,64}", app):
    sys.exit("请先在运营后台为该别名保存官方 AppID")
print(f"应用 {alias}，官方 AppID {app}")
os.umask(0o077)
keys = Path("/etc/live-game/keys")
keys.mkdir(parents=True, exist_ok=True)
with (keys.parent / ".keys.lock").open("a") as lock:
    fcntl.flock(lock, fcntl.LOCK_EX)
    data = {}
    for name in ("app", "push"):
        path = keys / (name + ".json")
        try:
            obj = json.loads(path.read_text()) if path.exists() else {}
        except ValueError:
            sys.exit("密钥文件格式无效，未写入")
        if not isinstance(obj, dict):
            sys.exit("密钥文件应为对象，未写入")
        data[name] = obj
    if any(app in obj for obj in data.values()):
        if input("已存在密钥，输入 YES 确认替换：") != "YES":
            sys.exit("未修改")
    for name, label in (("app", "App Secret"), ("push", "推送签名密钥")):
        value = getpass.getpass(label + ": ")
        if not value.strip():
            sys.exit("密钥不能为空，未写入")
        data[name][app] = value
    os.chown(keys, 0, 65532)
    os.chmod(keys, 0o750)
    with tempfile.TemporaryDirectory(dir=keys) as tmp:
        for name, obj in data.items():
            path = Path(tmp) / (name + ".json")
            path.write_text(json.dumps(obj))
            os.chown(path, 0, 65532)
            os.chmod(path, 0o640)
        for path in Path(tmp).iterdir():
            path.replace(keys / path.name)
print("密钥已保存。确认平台访问开关后重建 game 容器。")
