# games.kaiwu.host 单机部署

适用于全新 Linux 主机、2 核 4 GB、常规 rootful Docker Engine（无用户命名空间重映射）、Compose v2、Git、Python 3 和 curl。使用一个官方应用、五行擂台和独立数据库。主播客户端在 Windows 运行，服务器不运行 Electron、模拟器或运营后台。根路径可能返回 404。

## 首次上线

1. 将 games.kaiwu.host 的 A 记录指向主机公网 IPv4。仅在 IPv6 可达时配置 AAAA。使用直连 DNS，确保 TCP 80、443 空闲且安全组和防火墙允许访问。SSH 限制来源。Caddy 自动申请和续签证书。主机需能访问镜像仓库、Go 模块源和平台 API。
2. 在云主机逐条执行以下命令。已有仓库可直接切到对应分支。配置脚本会提示输入官方 App ID、App Secret 和推送签名密钥，生成随机数据库密码。密钥保存在仓库外 /etc/live-game/keys，只有容器用户 65532 和 root 可读。根目录 .env 仅 root 可读，已被 Git 忽略。不要将这些文件或完整 Compose 配置输出发给他人。

~~~bash
git clone -b codex/douyin-team-spout https://github.com/kent236896/live-game.git
cd live-game
sudo python3 deploy/configure.py
sudo docker compose config -q
sudo docker compose build game
sudo docker compose up -d --wait mysql redis
sudo docker compose run --rm game -migrate up
sudoedit .env
~~~

3. 确认已授权访问真实平台后，将 LG_ALLOW_PLATFORM 改为 1。LG_CAPABILITIES 默认仅 comment，按实际权限配置。礼物履约上报默认关闭，开通礼物前请先核对 [履约说明](FULFILLMENT.md) 和 [上线清单](LAUNCH_CHECKLIST.md)。选队可按 [互动接入](INTEGRATION.md) 在 .env 中配置 LG_TEAM_GROUPS，用单引号包裹 JSON。
4. 仅首次建库执行初始化，创建并启用 arena，保留默认玩法和配置草稿。已有同名应用或已绑定的官方 ID 会报错，不覆盖。已有数据库请先备份，确认绑定与启用状态，跳过初始化。

~~~bash
sudo docker compose run --rm game -init-arena
sudo docker compose up -d
sudo docker compose ps
curl -fsS https://games.kaiwu.host/readyz
~~~

证书首次签发可能需要等待。若未就绪，检查 sudo docker compose logs --tail=80 game caddy。平台公网签名回调地址为 `https://games.kaiwu.host/douyin/apps/{官方AppID}/live_data`，替换整个占位符。客户端在 Windows 仓库根目录执行以下命令。

~~~bash
npm run package:client -- --server https://games.kaiwu.host --app arena
~~~

## 更新与备份

先确认有足够磁盘空间，在无活动对局时操作。下列命令会停服，备份成功且已妥善保存后再迁移。数据库备份应定期复制到安全的异机存储，单独保管 .env 和密钥。不要执行 docker compose down -v，它会删除数据卷。

~~~bash
git pull --ff-only
sudo docker compose build game
sudo docker compose stop game
umask 077
sudo docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump -u livegame --single-transaction --no-tablespaces livegame' > "$HOME/livegame-$(date +%Y%m%d-%H%M%S).sql"
sudo docker compose run --rm game -migrate status
sudo docker compose run --rm game -migrate up
sudo docker compose up -d --force-recreate game caddy
curl -fsS https://games.kaiwu.host/readyz
~~~

MySQL、Redis、证书使用命名卷，仅 Caddy 发布端口。四个容器内存上限合计 2872 MiB。用 sudo docker stats 观察实际占用，Redis 达到 160 MiB 数据上限后会拒绝新增写入。容量需要按实际直播负载验证。
