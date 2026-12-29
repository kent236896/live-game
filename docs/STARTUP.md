# 服务启动说明

除特别注明外，命令都在项目根目录执行。Windows PowerShell 中建议使用 `npm.cmd`。

## 先选启动方式

**云主机部署**请按 [Nginx + Docker Compose 部署说明](SELF_HOST.md) 操作。证书放在 `deploy/certs/certificate.pem` 和 `deploy/certs/private.key`。管理后台 https://games.kaiwu.host/admin/ 与生产游戏服务共用 443。Compose 不要求 APP_ID。先启动后台，填写官方 AppID，按别名配置服务端密钥，再启用平台访问并重建 game。第 9 节的 DOUYIN_APP_IDS 仅针对独立进程部署。

| 目的 | 从哪里开始 | 是否访问抖音 |
| --- | --- | --- |
| 本机体验五行擂台 | 第 1、2 节，运行 `npm.cmd run start:demo` | 否 |
| 本地开发并保存数据 | 第 1、3 节，运行 `npm.cmd start` | 否 |
| 管理应用和发布配置 | 第 4 节，分别启动后台服务和网页 | 否 |
| 直播伴侣联调 | 第 9 节，启动 `cmd/prod` 并打包 `client-prod` | 可以访问真实平台 |

第 2～8 节讲本地开发。即使连上数据库、发布后台配置，5173 工作台中的观众和礼物仍是模拟数据。只看游戏效果无需平台凭据、Spout 或数据库。

## 服务一览

| 服务 | 地址 | 作用 |
| --- | --- | --- |
| 玩法服务 `server/cmd/api` | `127.0.0.1:8787` | 接收主播操作和模拟观众事件，裁决对局结果，推进回合计时，并通过 WebSocket 推送房间状态 |
| 主播工作台 `web` | `http://127.0.0.1:5173/` | 展示擂台画面，提供开擂、模拟互动、特效回放和渲染器切换 |
| 桌面窗口 `electron` | 本机窗口 | 用桌面应用打开主播工作台，可选 |
| 后台服务 `server/cmd/admin` | `127.0.0.1:8788` | 管理应用、查看房间和对局、发布配置、处理履约异常，并记录操作审计 |
| 运营后台 `admin-web` | `http://127.0.0.1:5174/` | 后台服务的网页界面 |
| 生产玩法服务 `server/cmd/prod` | `LG_LISTEN` 默认 `:8000` | 为生产客户端提供 `/v1/` 接口，接收平台回调并处理上报 |
| 生产客户端 `client-prod` | `release/livegame-win-x64/livegame.exe` | 由直播伴侣启动，可打包 Spout 输出 |
| MySQL | 本地用 `server/.env`，生产用进程环境变量 | 持久保存房间快照、事件记录、履约数据和后台配置 |
| Redis | 本地用 `server/.env`，生产用进程环境变量 | 在房间状态变化后通知服务刷新，不作为账本 |

只体验擂台时，启动玩法服务和主播工作台即可。运营后台是独立的，需要时再启动。

## 1. 准备环境

需要 Go 1.24.4 或更高版本，Node.js 22.12 或更高版本（建议 24）。

```powershell
go version
node --version
npm.cmd ci
```

## 2. 快速体验：内存模式

内存模式不需要 MySQL 和 Redis，停止后数据会清空。

桌面窗口版：

```powershell
npm.cmd run start:demo
```

浏览器版：

```powershell
npm.cmd run start:web-demo
```

浏览器版启动后打开 http://127.0.0.1:5173/ 。

## 3. 日常开发：数据库模式

### 3.1 配置连接

如果还没有 `server/.env`，运行配置助手并输入密码：

```powershell
npm.cmd run configure
```

也可以复制 `server/.env.example` 为 `server/.env` 后手动填写。主要字段：

| 字段 | 说明 |
| --- | --- |
| `MYSQL_ADDR`、`MYSQL_DB`、`MYSQL_USER`、`MYSQL_PASSWORD` | MySQL 连接信息，数据库需要事先创建 |
| `REDIS_ADDR`、`REDIS_DB`、`REDIS_PASSWORD` | Redis 连接信息 |
| `APP_BINDINGS` | 应用别名与玩法的对应关系，默认 `arena=wuxing,vote=poll` |
| `DB_AUTO_MIGRATE` | 设为 `0` 时关闭启动阶段的自动建表和迁移 |
| `ADMIN_USERS_FILE` | 运营后台管理员配置文件路径 |

### 3.2 检查连接并更新数据库

```powershell
npm.cmd run check
npm.cmd run db:status
# 确认目标库正确且已备份后，再执行写入
npm.cmd run db:update
npm.cmd run db:status
```

- `check` 只测试 MySQL 和 Redis 能否连通。
- `db:status` 只列出待更新的表和迁移。
- `db:update` 补齐缺失的基础表，并按顺序执行尚未应用的迁移。执行前建议先备份数据库。

### 3.3 启动

桌面窗口版：

```powershell
npm.cmd start
```

浏览器版：

```powershell
npm.cmd run start:web
```

这两个命令会依次启动玩法服务和主播工作台，默认在启动时更新数据库。设为 `DB_AUTO_MIGRATE=0` 后需手动执行第 3.2 节的更新。

### 3.4 分开启动

调试时可以把各服务放在不同终端：

```powershell
# 终端 1：玩法服务（数据库模式）
npm.cmd run server

# 终端 2：主播工作台
npm.cmd run dev

# 终端 3：可选的桌面窗口
npm.cmd run desktop
```

如果只想用内存模式分开启动，把终端 1 的命令换成 `npm.cmd run demo`。

## 4. 启动运营后台

### 4.1 创建管理员

后台没有默认账号。先生成密码摘要：

```powershell
cd server
$pw = Read-Host '管理员密码' -AsSecureString
[Net.NetworkCredential]::new('', $pw).Password | go run -buildvcs=false ./cmd/admin -hash
cd ..
```

在仓库之外新建一个 JSON 文件，例如 `D:\live-game-config\admin-users.json`：

```json
[
  {"name": "owner", "password_hash": "<上一步生成的摘要>", "owner": true}
]
```

然后在 `server/.env` 中填写这个文件的路径：

```
ADMIN_USERS_FILE=D:/live-game-config/admin-users.json
```

### 4.2 启动后台

```powershell
# 终端 1：后台服务（数据库模式）
npm.cmd run admin:server

# 终端 2：后台页面
npm.cmd run admin:dev
```

打开 http://127.0.0.1:5174/ ，用上面配置的管理员登录。

只预览后台界面时，可以用 `npm.cmd run admin:demo` 代替 `admin:server`。内存预览同样需要管理员配置，房间和履约数据会显示未接入。

### 4.3 让玩法服务使用后台配置

默认情况下，玩法服务读取 `APP_BINDINGS`。要改为使用后台创建的应用和已发布的配置，先在后台创建应用，再在 `server` 目录启动：

```powershell
cd server
go run -buildvcs=false ./cmd/api -auto-migrate -admin-config
# 按 Ctrl+C 停止后，执行 cd .. 返回根目录
```

然后另开终端运行 `npm.cmd run dev`。角色权限和配置发布规则见 [后台说明](ADMIN.md)。

## 5. 确认本地工作台启动成功

1. 打开 http://127.0.0.1:8787/api/info ，能看到应用列表和存储模式。
2. 主播工作台右上角显示“房间已连接”。
3. 点击“开擂”，再点击“模拟 6 人入伍出招”，画面进入出招阶段。

## 6. 停止服务

- 桌面窗口版：关闭窗口即可。
- 浏览器版和分开启动的服务：在对应终端按 `Ctrl+C`。

## 7. 常用辅助命令

| 命令 | 作用 |
| --- | --- |
| `npm.cmd run build` | 构建主播工作台到 `web/dist` |
| `npm.cmd run admin:build` | 检查并构建运营后台 |
| `npm.cmd run sync` | 修改 `server/internal/wuxing/rules.js` 后同步规则到前端，之后重启玩法服务 |
| `npm.cmd test` | 运行前端规则和联调测试，需要先在另一终端运行 `npm.cmd run demo` |
| `cd server; go test ./...` | 运行服务端测试 |
| `npm.cmd run capture:slice` | 采集三维切片的逐镜头截图和帧耗时 |

## 8. 常见问题

| 现象 | 处理 |
| --- | --- |
| 端口被占用 | 关闭之前启动的实例。5173、8787、5174、8788 都是固定端口 |
| 提示缺少 `MYSQL_ADDR` 等配置 | 检查 `server/.env` 是否存在且字段完整 |
| `check` 报端口不可达或认证失败 | 检查网络、地址、账号和密码 |
| 提示库不存在 | 先在 MySQL 中创建 `MYSQL_DB` 指定的数据库 |
| 工作台一直显示“连接中” | 确认玩法服务已经在 8787 启动 |
| 提示缺少后台表 | 运行 `npm.cmd run db:update` |
| 数据库更新提示某张表已存在 | 说明上次迁移可能中断，按 [迁移说明](../server/migrations/README.md) 人工核对 |
| 后台服务无法启动 | 检查 `ADMIN_USERS_FILE` 路径和 JSON 内容 |
| 提示“后台尚未创建应用” | 先在运营后台创建应用，再用 `-admin-config` 启动玩法服务 |

## 9. 抖音联调与生产启动

### 9.1 准备数据库和应用

1. 准备独立的测试库和 Redis。生产服务启动时检查迁移版本，**即使关闭关注和选队，也要应用 `0003_interactions` 和 `0004_app_secrets`**。前者新增 `lg_follow_state`、`lg_team_rooms`、`lg_team_jobs`，后者为后台应用表增加密钥列。历史库先备份，按版本顺序升级。
2. 如果尚未完成迁移，先按第 9.2、9.3 节配置数据库并执行迁移，再回到这里。按第 4 节启动数据库模式的运营后台，创建并启用五行擂台应用。下文示例用别名 `arena`、玩法 `wuxing`。绑定官方 AppID，发布礼物映射、点赞开关和游戏规则。后台与生产服务须指向同一目标库。内存预览中的配置不会保存到目标库。
3. 确认抖音后台已经开通所需能力，并登记评论关键词、礼物、红蓝两队的 GroupID 和回调地址。新增应用或变更环境变量后重启生产服务。纯联调运行期间无需启动 5173、8787，也无需保持后台网页打开。

### 9.2 给生产进程配置环境变量

**`cmd/prod` 不会自动加载 `server/.env`。** 在服务所在终端或部署平台注入数据库配置。下列示例使用 Windows PowerShell、自建测试服务和签名回调。将占位值换成实际测试配置，密码由部署环境注入。不要将密钥写入脚本、客户端或 Git。

~~~powershell
$env:MYSQL_ADDR = '<MySQL主机>:<端口>'
$env:MYSQL_DB = '<测试库名>'
$env:MYSQL_USER = '<测试库用户>'
$env:REDIS_ADDR = '<Redis主机>:<端口>'
$env:REDIS_DB = '0'   # 按实际分配的逻辑库修改
# 按需注入 MYSQL_PASSWORD、REDIS_USERNAME、REDIS_PASSWORD

$env:DOUYIN_CREDENTIAL_MODE = 'self'
$env:DOUYIN_ENVIRONMENT = 'dev'
$env:DOUYIN_APP_IDS = '<官方AppID>'
$env:DOUYIN_SECRETS_FILE = 'D:/live-game-config/app-secrets.json'
$env:DOUYIN_PUSH_SECRETS_FILE = 'D:/live-game-config/push-secrets.json'
$env:LG_CALLBACK_MODE = 'signature'
$env:LG_CAPABILITIES = 'comment,like,gift,follow'
$env:LG_TEAM_GROUPS = '{"arena":{"red":"<红队GroupID>","blue":"<蓝队GroupID>"}}'
$env:LG_FULFILLMENT_REPORT = '0'
$env:LG_LISTEN = '127.0.0.1:8000'
~~~

- 两个 JSON 文件都以官方 AppID 为键，分别保存 AppSecret 和回调签名密钥。每个文件都要覆盖 `DOUYIN_APP_IDS` 中的所有应用。详见[凭据配置](DOUYIN_CREDENTIALS.md)。
- `LG_TEAM_GROUPS` 的键是应用别名。红蓝 GroupID 必须不同。暂不测试选队时执行 `Remove-Item Env:LG_TEAM_GROUPS -ErrorAction SilentlyContinue`，不要填空对象。启用后从下一场新局验证。
- 抖音云使用 `managed` 时不配置 AppSecret。多应用需设置 `DOUYIN_CLOUD_SERVICE_ID`。仅受信任的云内网回调使用 `LG_CALLBACK_MODE=cloud`，公网仅开放 `/v1/`。当前选队接口在云模式下仍校验签名，需要真实推送密钥。网络与托管要求见[生产说明](PRODUCTION.md)。
- `dev` 用于区分凭据环境，不能阻止真实平台调用。关闭履约上报也不会关闭推送任务或选队上报。

### 9.3 检查迁移并启动服务

在配置好环境变量的同一个 PowerShell 窗口，从项目根目录执行。若已用第 3.2 节更新同一数据库，检查状态即可。

~~~powershell
cd server
go run -buildvcs=false ./cmd/prod -migrate status
~~~

有待执行项时，核对目标库并备份，在 `server` 目录执行以下两行。迁移命令会退出，不会启动常驻服务。

~~~powershell
go run -buildvcs=false ./cmd/prod -migrate up
go run -buildvcs=false ./cmd/prod -migrate status
~~~

确认无待执行项且已获准访问平台后，在 `server` 目录启动。只做本地演示请跳过此步骤。

~~~powershell
$env:LG_ALLOW_PLATFORM = '1'
go run -buildvcs=false ./cmd/prod
~~~

另开终端执行以下检查。两个接口均返回 HTTP 200 只说明服务可用，平台链路要单独验收。

~~~powershell
(Invoke-WebRequest -UseBasicParsing http://127.0.0.1:8000/healthz).StatusCode
(Invoke-WebRequest -UseBasicParsing http://127.0.0.1:8000/readyz).StatusCode
~~~

示例只监听本机。自建服务需通过可达的 HTTPS 网关转发客户端 `/v1/` 与以下三个签名回调地址。将 `{app}` 换成官方 AppID。不要转发到 8787。

| POST 路径 | 平台配置 |
| --- | --- |
| `/douyin/apps/{app}/live_data` | 评论、点赞、礼物、关注推送 |
| `/douyin/apps/{app}/team/query` | 查询观众阵营 |
| `/douyin/apps/{app}/team/select` | 观众快捷选队 |

### 9.4 Windows x64 打包与启动

另开终端回到项目根目录。先按[接入说明第 3 节](INTEGRATION.md)准备 Visual Studio C++ 工具、Windows SDK、Python 和匹配版本的 Spout2 源码。下例假定源码在项目同级的 `Spout2` 目录。默认连接 https://games.kaiwu.host，其他环境可用 --server 指定根地址。打包会重建 `release/livegame-win-x64`，请提前移走需要保留的旧包。

~~~powershell
.\scripts\build-spout.ps1 -SpoutRoot ..\Spout2
npm.cmd run package:client -- --server https://games.kaiwu.host --app arena --spout-addon client-prod/native/build/Release/sender.node
~~~

只排查普通窗口登录时可跳过原生编译并省略 `--spout-addon` 及其参数。该包不输出 Spout。生产包由直播伴侣使用 `-token=` 参数拉起 `release/livegame-win-x64/livegame.exe`，直接双击会提示从直播伴侣启动。不要手工保存或分享启动令牌。

### 9.5 验收与停止

- 用测试账号核对评论入队、点赞、礼物和关注贴纸。验证取关、回关、重复点击和小摇杆最终阵营。检查开局、结束与弹幕入队上报。
- 在 OBS 和直播伴侣中确认 `mate_spout_{AppID}` 输出为 1080×1920，调整窗口大小后分辨率不变，画面不包含操作面板。
- 默认 `LG_FULFILLMENT_REPORT=0`。确认测试应用和目标环境获准上报后，在服务终端停止进程，设置 `$env:LG_FULFILLMENT_REPORT = '1'` 并重启，检查评论、点赞、礼物两阶段履约。不要向真实平台发送模拟履约。详见[履约说明](FULFILLMENT.md)和[上线清单](LAUNCH_CHECKLIST.md)。
- 停止时先正常关闭生产客户端，让它请求结束会话和停止推送，再在服务终端按 `Ctrl+C`。异常退出后检查是否有残留推送任务。
