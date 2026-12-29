# 直播互动平台 · 五行擂台

本地开发版 0.1。用 Cursor 打开包含 package.json、server、web 的 live-game 目录。按 docs/CURSOR_PROMPTS.md 顺序开发。本地模拟工作台的礼物、关注、身份均为模拟，未连接抖音。
生产版五行擂台接入与验证请先看 [抖音互动与 Spout](docs/INTEGRATION.md)。
生产部署见 [Nginx + Docker Compose 启动、迁移与换证](docs/SELF_HOST.md)。管理后台 https://games.kaiwu.host/admin/ 和游戏服务共用 HTTPS 入口。

完整的启动步骤和各服务作用见 docs/STARTUP.md。

## 先在 Windows 11 看效果

安装 Go 1.24.4 或更高版本、Node.js 22.12+（建议 24）、npm。在项目根目录运行以下命令。首次安装需要访问 npm、Electron 二进制下载源和 Go 模块代理。

~~~powershell
go version
node --version
npm.cmd ci
npm.cmd run start:demo
~~~

此模式启动 Go 内存服务、Vite 和 Electron，无需 MySQL、Redis。关掉桌面窗口后状态清空。若 Electron 下载受限，可以先用以下方式看浏览器版。

~~~powershell
npm.cmd ci --ignore-scripts
npm.cmd run start:web-demo
~~~

打开 http://127.0.0.1:5173/ 。日后要启动 Electron，先正常运行 npm.cmd ci 安装完整依赖。不要同时运行两种模式，端口固定为 5173 和 8787。退出浏览器版时在启动终端按 Ctrl+C。

1. 点击「开擂」和「模拟 6 人入伍出招」。选择逐风，点「赞 +100」三次，再送「能量电池」。查看满格合击与前三气泡。
2. 送「神秘空投」，等公告后点「提前结算」。攻防后手动点「下一回合」，再次模拟出招，观察红队增伤。每局两次加时，回合之间保留主播操作。
3. 「七项特效回放」是本地独立分镜。真实服务时钟继续走，退出后跟上当前进度。「单机试玩」打开原版页面，含分项回放和完整机器人演示，返回工作台请用浏览器后退或重新打开根地址。纯净画面双击或按 Esc 返回。
4. 应用菜单换成 vote，试 A/B 投票。相同房间名在两个应用中相互隔离。再开一个浏览器标签进入同房，验证快照同步。切换房间时使用小写字母、数字、下划线或短横线。

## 使用你的 MySQL 和 Redis

模板 server/.env.example 已填 MySQL 192.168.0.176:30306、库 live-game、用户名 root，以及 Redis 192.168.0.170:30379、逻辑库 2。Go 服务在你本机访问，要求能路由到这两个内网地址。请使用现有开发库；启动器不创建数据库。两个密码由你在本地输入，无回显。日常开发建议另建只允许操作该库业务表的账号，开发密码不要带到云端。

~~~powershell
npm.cmd run configure
npm.cmd run check
~~~

配置助手只首次写入 server/.env。先输入 MySQL 密码，Redis 密码相同可直接回车。若 PowerShell 脚本受限，复制模板后在本地编辑器填写两个空白密码字段，保存为 UTF-8。已存在的环境变量优先于文件。不要把密码发送给 Cursor 或粘贴到终端参数。

~~~powershell
Copy-Item server/.env.example server/.env
~~~

check 仅连接并 Ping，不建表、不换库、不回退内存。失败时日志会区分端口不可达、认证失败、库不存在、Redis DB 不可用或连接失败。确认选中正确开发库后，执行以下命令。db:status 只查看待更新项，db:update 会补齐缺失的基础表并执行未应用的迁移。start 启动时也会自动更新数据库，并读写对局和事件；在 server/.env 中设置 DB_AUTO_MIGRATE=0 可关闭自动更新。可改用 npm.cmd run start:web 在浏览器运行。

~~~powershell
npm.cmd run db:status
npm.cmd run db:update
npm.cmd start
~~~

## 开发命令

| 位置 | 命令 | 说明 |
| --- | --- | --- |
| 根目录 | npm run server / npm run demo | 仅启动数据库版 / 内存版 Go 服务 |
| 根目录 | npm run dev | 仅启动 Vite，开发时另开终端启动 Go |
| 根目录 | npm run desktop | 仅启动桌面窗口，要求 Vite 已启动 |
| 根目录 | npm run sync | 规则脚本变更后同步到静态目录并重启 Go |
| 根目录 | npm run build | 构建前端到 web/dist，不生成安装包 |
| server | go test ./... | 规则测试，不依赖中间件。未设置 `LG_TEST_*` 时跳过存储集成测试 |
| 根目录 | npm test | 启动默认双应用后运行，约 10 秒，向 8787 写入随机测试房间，默认仅允许内存模式。隔离库需额外设置 LG_ALLOW_TEST_WRITES=1 |

存储集成测试只使用独立库，禁止指向开发库 `live-game` 或开发 Redis `192.168.0.170:30379` 逻辑库 2。先自建空库，测试不会创建数据库。在 `server` 目录执行：

~~~powershell
$env:LG_TEST_MYSQL_ADDR='127.0.0.1:3306'
$env:LG_TEST_MYSQL_DB='live-game-test'
$env:LG_TEST_MYSQL_USER='lgtest'
$env:LG_TEST_MYSQL_PASSWORD='在本地填写'
$env:LG_TEST_REDIS_ADDR='127.0.0.1:6379'
$env:LG_TEST_REDIS_DB='15'
$env:LG_TEST_REDIS_PASSWORD='在本地填写'
go test ./internal/storage -count=1
~~~

未设置上述必填 `LG_TEST_*` 时，这些用例跳过。只设置了部分变量会失败。测试会在已存在的隔离库中创建缺失的 `lg_rooms`、`lg_events`，并写入带随机后缀的房间；不要对开发库执行。重复验证：

~~~powershell
cd server
go test ./internal/storage -count=1 -v
go test ./...
~~~

如果在 Git 工程以外开发时遇到 VCS stamping 异常，可运行 go build -buildvcs=false ./cmd/api。所有 npm 启动脚本已经加了这项参数。

## 模块和边界

- server/cmd/api 读取配置并绑定应用。APP_BINDINGS=arena=wuxing,vote=poll，逗号分隔，还能加 arena2=wuxing。这里是内部别名，未绑定官方 App ID。多个同规则应用可以复用一个引擎。
- server/internal/platform 定义游戏协议和最小投票模块。server/internal/wuxing 使用 go:embed 和 goja 运行随二进制发布的规则。脚本只消费 JSON，客户端只发意图。为保持提案 Demo 的判定一致，首版先复用原 JS 算法。满足性能要求前请先测量 JS VM、房间 JSON 和数据库耗时。
- server/internal/storage 将事件和最新房间快照放入同一事务。MySQL 行锁串行化同房写入，Redis Pub/Sub 通知实例刷新。Redis DB 2 只控制键空间，发布订阅频道不区分 DB，本版频道为 lg:local:v1:refresh。不同环境需独立命名。未引入 Streams 或 Room Actor。
- web/src/App.vue 是联调工作台和模拟器。web/public/arena 保留七项增强版画布、美术及音频。角色为程序化三维网格投影至 Canvas，web/src/field.js 使用 Three.js 实例化晶片增强演出，WebGL2 不可用时保留底层。尚未接入 GLB 骨骼人物。原版目录里的 README 仅说明单机玩法。
- web/src/three 是可切换的三维渲染切片，目前只覆盖红火对蓝木。原画布仍是默认渲染器，其他招式或 WebGL2 不可用时自动回退。说明见 docs/RENDER_SLICE.md。
- 工作台用八个模拟身份；点赞单次最多 400，单条礼物计一次。关注按应用和房间快照内 UID 去重，模拟房间没有真实直播会话边界。音效是客户端演示反馈。没有付费逻辑、真实日榜、云端身份或平台履约。单机日榜只存在浏览器。
- server/internal/douyin 提供直播玩法推送的配置校验、原始体验签、应用与直播会话绑定、消息解析和脱敏样例测试。真实回调路径为 `/douyin/apps/{app}/live_data`，与本地 `/api/rooms/{app}/{room}/events` 分离，默认不挂到 8787 模拟服务。官方字段、产品边界和待补材料见 docs/DOUYIN.md。关注、粉丝团、头像默认关闭。
- server/internal/douyin/credential 与 server/internal/douyin/openapi 封装官方 Go SDK 和调用凭据，支持平台托管与自管两种模式，配置见 docs/DOUYIN_CREDENTIALS.md。默认关闭，本地 demo 不加载。
- server/internal/fulfillment 提供礼物事务发件箱、逐事件投递和双阶段履约，见 docs/FULFILLMENT.md。迁移脚本在 server/migrations，可用 npm run db:update 执行，本地启动命令也会自动更新。
- admin-web 与 server/cmd/admin 是独立的运营后台，启动和权限说明见 docs/ADMIN.md。
- server/cmd/prod 与 client-prod 是独立的生产构建，容器、客户端打包和抖音云约束见 docs/PRODUCTION.md。容量测量见 docs/CAPACITY.md，上线状态见 docs/LAUNCH_CHECKLIST.md。尚未部署或提审。
- 本地模拟服务仅监听回环地址。请勿通过公网代理直接暴露本地模拟接口。

