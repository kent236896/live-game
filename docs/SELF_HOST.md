# games.kaiwu.host 单机部署

在 Linux 主机安装 rootful Docker Engine（无用户命名空间重映射）、Compose v2、Git、Python 3 和 curl。使用独立的 MySQL、Redis 数据卷。2 核 4 GB 主机建议逐个构建镜像。将域名 A 记录指向主机，使用直连 DNS，放行 TCP 80、443，限制 SSH 来源。仅在主机和 Docker 均支持 IPv6 时配置 AAAA。

| 入口 | 实际服务 |
| --- | --- |
| https://games.kaiwu.host/admin/ | Nginx 提供 admin-web 编译产物，根路径跳转至此 |
| /admin/api/ | admin:8788，保留原路径与登录 Cookie，限制登录频率 |
| /v1/、/healthz、/readyz | game:8000，生产服务 cmd/prod |
| /douyin/apps/{官方AppID}/live_data、/team/query、/team/select（同一应用前缀） | game:8000，签名回调 |

仅 Nginx 发布端口。80 跳转 HTTPS，TLS 在 Nginx 终止。管理员、游戏服务通过容器网络访问同一数据库。Windows 客户端通过 HTTPS 轮询，服务器无需 Electron。5173、5174、8787 和模拟 WebSocket 仅用于本地开发，公网不提供 /api/。本方案使用自建服务签名模式，不适用于抖音云内网免签回调。

## 1. 代码和证书

已有旧版部署请先读第 4 节。在新主机执行以下命令。将 /secure 下两个源路径换成你的文件位置。

~~~bash
git clone -b codex/douyin-team-spout https://github.com/kent236896/live-game.git
cd live-game
sudo install -m 644 /secure/certificate.pem deploy/certs/certificate.pem
sudo install -m 600 /secure/private.key deploy/certs/private.key
~~~

仓库中的两个 .example 只是文件名提示。请直接放入以下两个文件，去掉 .example 后缀，不要把内容写进受 Git 跟踪的示例。私钥仅允许 root 读取。

- `deploy/certs/certificate.pem` 为覆盖 games.kaiwu.host 的 PEM 完整链，域名证书在前，随后是中间证书。可使用 fullchain.pem。
- `deploy/certs/private.key` 为匹配的无口令 PEM 私钥，可使用 privkey.pem。不要提交到 Git、写入 .env 或打进客户端。

Nginx 只读挂载整个目录。缺少证书或私钥不匹配时 HTTPS 入口无法启动。没有自动签发或续期。

## 2. 首次配置和启动

以下命令均在仓库根目录执行。configure.py 只用于新安装，仅生成数据库、Redis 密码和运行开关，创建 /etc/live-game/keys 目录。根目录 .env 无需 APP_ID。不要输出完整 Compose 配置。已有配置请保留。

~~~bash
sudo python3 deploy/configure.py
sudo docker compose config -q
sudo docker compose build game
sudo docker compose build admin
sudo docker compose build nginx
sudo docker compose run --rm --no-deps nginx nginx -t
sudo python3 deploy/create-admin.py
sudo docker compose up -d --wait mysql redis
sudo docker compose run --rm game -migrate status
sudo docker compose run --rm game -migrate up
sudo docker compose up -d
bash deploy/check-https.sh --admin
~~~

create-admin.py 使用 admin 镜像生成 bcrypt 摘要，账号为 owner，密码 12 至 72 字节，保存在仓库外的 /etc/live-game/admin/users.json 中的只有摘要和账号信息。现有文件不会被覆盖。其他角色见[后台说明](ADMIN.md)。

### 在后台绑定应用

用 owner 登录 https://games.kaiwu.host/admin/ ，新建应用，别名填 arena，选择五行擂台（wuxing），填写官方 AppID 并启用。已有应用直接编辑。密钥引用可留空，该字段仅用于环境变量引用，不能填写明文密钥。

Compose 通过 LG_APP_SOURCE=admin 在 game 启动时读取所有已启用且有官方 AppID 的后台应用。旧 .env 的 APP_ID 已忽略。LG_ALLOW_PLATFORM=0 或没有绑定应用时，game 进入待命，/healthz 返回 200，/readyz 和业务请求返回 503，后台可用。

下面的脚本按别名从 MySQL 读取官方 AppID，交互录入 AppSecret 和推送签名密钥，更新 /etc/live-game/keys 下的 app.json、push.json，保留其他应用。已有匹配密钥的应用跳过录入。每个启用并绑定的应用都要有两份密钥，缺少任何一份会导致 game 启动失败。可先停用尚未配置完成的应用。

~~~bash
sudo python3 deploy/app-secrets.py arena
sudoedit .env
~~~

确认已获准访问平台后，将根目录 .env 的 LG_ALLOW_PLATFORM 改成 1。LG_CAPABILITIES 默认仅 comment，按实际权限修改。礼物履约默认关闭，先核对[履约说明](FULFILLMENT.md)和[上线清单](LAUNCH_CHECKLIST.md)。选队见[互动接入](INTEGRATION.md)，LG_TEAM_GROUPS 的 JSON 用单引号包裹。

首次启用或修改 .env 后重建 game。此后仅调整后台应用绑定、启停或更新密钥时，先结束活动对局，再执行 `sudo docker compose restart game`。日常启动全部服务使用 `sudo docker compose up -d`。

~~~bash
sudo docker compose up -d --force-recreate game
sudo docker compose ps
sudo docker compose exec nginx nginx -t
bash deploy/check-https.sh
~~~

检查通过后访问 https://games.kaiwu.host/admin/ ，使用 owner 登录，刷新确认应用列表可用，退出后重新登录。检查脚本不会提交账号、创建会话或发起真实平台请求。出现 502 时检查 `sudo docker compose logs --tail=60 nginx admin game`。403 请核对访问域名与 HTTPS 来源，401 请检查会话，429 请稍后再登录。请勿公开日志、凭据或完整配置。

## 3. 抖音回调与 Windows 客户端

在平台填入以下 POST 地址，将 APP_ID 换成官方 ID，不能填 arena。

~~~text
https://games.kaiwu.host/douyin/apps/APP_ID/live_data
https://games.kaiwu.host/douyin/apps/APP_ID/team/query
https://games.kaiwu.host/douyin/apps/APP_ID/team/select
~~~

Windows 仓库根目录执行 `npm.cmd ci` 后，按[启动说明第 9.4 节](STARTUP.md#94-windows-x64-打包与启动)准备 Spout。打包默认连接 https://games.kaiwu.host，可用 --server 覆盖。普通窗口联调可省略 --spout-addon 和其路径。

~~~powershell
npm.cmd run package:client -- --app arena --spout-addon client-prod/native/build/Release/sender.node
~~~

由直播伴侣拉起客户端，实际登录、推送、选队与 Spout 需单独联调。HTTPS 正常不代表平台权限已开通。

## 4. 旧 Caddy 部署迁移与后续更新

在无活动对局时操作。先保存 .env、/etc/live-game、证书和旧版本号。旧版首次切换时，在拉取新代码前执行 `sudo docker compose stop caddy`，再执行 `sudo docker compose rm -f caddy` 释放端口，保留原证书卷。之后更新无需这两条命令。

拉取后按第 1 节安装证书，保留原有数据库和平台配置。首次增加后台时在 admin 构建完成后执行一次 `sudo python3 deploy/create-admin.py`。已配置管理员时跳过。保留原有密钥文件，检查所有启用的应用是否配齐密钥。不要重新运行 configure.py。

~~~bash
git pull --ff-only
sudo docker compose config -q
sudo docker compose build game
sudo docker compose build admin
sudo docker compose build nginx
sudo docker compose run --rm --no-deps nginx nginx -t
sudo docker compose stop nginx admin game
sudo docker compose up -d --wait mysql redis
umask 077
sudo docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump -u livegame --single-transaction --no-tablespaces livegame' > "$HOME/livegame-$(date +%Y%m%d-%H%M%S).sql"
~~~

确认备份成功并异机保存后再迁移。不要执行 docker compose down -v，避免删除数据卷。

~~~bash
sudo docker compose run --rm game -migrate status
sudo docker compose run --rm game -migrate up
sudo docker compose up -d
bash deploy/check-https.sh
~~~

## 5. 更换证书与停机

备份旧证书对，用第 1 节的 install 命令替换两个文件。测试成功后重载，失败时恢复旧文件。无需重建镜像。

~~~bash
sudo docker compose exec nginx nginx -t && sudo docker compose exec nginx nginx -s reload
bash deploy/check-https.sh
~~~

停机前先关闭生产客户端，再执行 `sudo docker compose stop`。使用 `sudo docker compose up -d` 恢复。用 `sudo docker stats` 观察内存，Redis 达到 160 MiB 数据上限后会拒绝新增写入。
