# 服务启动说明

本文说明如何在本机启动直播互动平台，以及每个服务负责什么。除特别注明外，命令都在项目根目录执行。Windows PowerShell 中建议使用 `npm.cmd`。

当前版本只用于本地开发，所有服务都监听 `127.0.0.1`。工作台里的礼物、关注和观众身份都是模拟数据，没有连接真实抖音。

## 服务一览

| 服务 | 地址 | 作用 |
| --- | --- | --- |
| 玩法服务 `server/cmd/api` | `127.0.0.1:8787` | 接收主播操作和模拟观众事件，裁决对局结果，推进回合计时，并通过 WebSocket 推送房间状态 |
| 主播工作台 `web` | `http://127.0.0.1:5173/` | 展示擂台画面，提供开擂、模拟互动、特效回放和渲染器切换 |
| 桌面窗口 `electron` | 本机窗口 | 用桌面应用打开主播工作台，可选 |
| 后台服务 `server/cmd/admin` | `127.0.0.1:8788` | 管理应用、查看房间和对局、发布配置、处理履约异常，并记录操作审计 |
| 运营后台 `admin-web` | `http://127.0.0.1:5174/` | 后台服务的网页界面 |
| MySQL | 由 `server/.env` 配置 | 持久保存房间快照、事件记录、履约数据和后台配置 |
| Redis | 由 `server/.env` 配置 | 在房间状态变化后通知服务刷新，不作为账本 |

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
npm.cmd run db:update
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

这两个命令会依次启动玩法服务和主播工作台，并在启动时自动更新数据库。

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
[Net.NetworkCredential]::new('', $pw).Password | go run ./cmd/admin -hash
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
```

然后另开终端运行 `npm.cmd run dev`。角色权限和配置发布规则见 `docs/ADMIN.md`。

## 5. 确认启动成功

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
| 数据库更新提示某张表已存在 | 说明上次迁移可能中断，按 `server/migrations/README.md` 人工核对 |
| 后台服务无法启动 | 检查 `ADMIN_USERS_FILE` 路径和 JSON 内容 |
| 提示“后台尚未创建应用” | 先在运营后台创建应用，再用 `-admin-config` 启动玩法服务 |

## 9. 默认未启用的能力

抖音推送回调、官方接口凭据和礼物履约投递目前默认关闭，启动上述服务不会连接真实平台。相关说明见 `docs/DOUYIN.md`、`docs/DOUYIN_CREDENTIALS.md` 和 `docs/FULFILLMENT.md`。
