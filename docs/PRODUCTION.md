# 生产构建与抖音云约束

本文记录公开文档的查验结果和生产构建方式。尚未部署，尚未连接真实抖音。上线状态见 [LAUNCH_CHECKLIST.md](LAUNCH_CHECKLIST.md)。
五行擂台新增迁移、选队配置、关注贴纸和 GPU 输出详见 [互动接入](INTEGRATION.md)。

## 抖音云约束

检索日期 2026-12-28。以下来自公开文档，控制台中的实际配置需要另行确认。

### 网络

- 外网入流量需要开启，并按路径授权。通过域名访问还要打开域名访问开关。
- 默认公网域名仅供测试，限频 10 QPS。生产需要绑定已备案的自定义域名。
- 外网出流量有固定公网 IP、非固定公网 IP、关闭三种模式，变更后需要重新发布。
- 经公网域名进入的请求带 `X-TT-SOURCE=HTTP`，没有抖音端身份信息，服务端必须自行认证。
- 依据：[外网流量](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/guide/server-manage/access-control/public-network)、[自定义域名](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/cloud-service/custom-domain)。

### 回调入口

- 在「服务详情-访问控制-抖音回调」添加回调路径，再在小玩法「直播间数据能力开发配置」中选择该地址。
- 内网专线回调只支持一个回调地址，评论、点赞、礼物都走这里。
- 回调请求的 `x-tt-source` 为 `[douyin-platform,internal-callback]`，免验签。示例代码读取 `X-Anchor-OpenID` 和 `x-msg-type`。
- 单个服务的抖音回调限频 500 QPS。公网数据推送默认 100 次/秒。
- 依据：[抖音回调](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/cloud-service/access-control/call-back)、[内网专线推送](https://partner.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/develop-guide/local-develop/douyincloud-basedon-app/danmu-callback)、[抖音云接入指南](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/douyincloud/guide)。
- 本仓库的内网回调仍要求 `x-roomid` 头。该头在内网专线上是否存在尚未实测。

### 跨应用共享

- 资源复用只支持同主体、且当前用户有管理员权限的小程序或小玩法。
- 复用关系按环境生效，dev 和 prod 需要分别配置。可共享服务和对象存储。
- 复用时调用 OpenAPI 需带 `X-DYC-FROM-APP` 和 `X-DYC-SERVICE`。
- 依据：[资源复用](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/resource-commons)。

### Redis 与 MySQL

- Redis 版本 4.0、5.0、6.0，默认为非分片实例。连接信息注入 `REDIS_USERNAME`、`REDIS_PASSWORD`、`REDIS_ADDRESS`。
- 默认白名单为 `192.168.0.0/24`，默认不开放公网。
- 抖音云 Redis 页面没有列出禁用命令。火山引擎缓存数据库 Redis 版默认禁用 `flushall`、`flushdb`、`keys`。本仓库没有使用这些命令，自管凭据模式使用 `GET`、`SET NX` 和 Lua 脚本。
- MySQL 每天自动备份，默认保留 7 天。回滚或下载备份需要联系抖音云技术支持。
- 依据：[Redis](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/database/redis)、[MySQL](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/database/mysql)、[火山引擎命令限制](https://docs.volcengine.com/docs/cache/supported-command-and-limit?lang=zh)。

### 外网长连接

- 抖音云 WebSocket 由网关承载，网关与开发者服务之间使用 HTTP 回调。
- 客户端连接 `wss://{host}/__dycloud__/ws/connect/`，需要一次性的 `X-TT-WS-CONN-ID` 和 `X-TT-SERVICE-PATH`。
- 自定义域名使用 WebSocket 需要提工单申请白名单。
- 依据：[服务端 WebSocket](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/websocket-guide/websocket)、[自定义域名 WebSocket](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/websocket-guide/custom-domain-ws)。
- 本地模拟器的原生 WebSocket 不适用于这条链路，因此生产客户端使用 HTTP 轮询。

## 与本地模拟器隔离

| | 本地 | 生产 |
| --- | --- | --- |
| 服务端入口 | `server/cmd/api`、`server/internal/transport` | `server/cmd/prod`、`server/internal/prod` |
| 客户端 | `web/`、`electron/main.cjs` | `client-prod/` |
| 配置来源 | `server/.env` | 仅进程环境变量 |

生产二进制不依赖 `internal/transport`、`cmd/api`、`cmd/admin`、`cmd/loadtest` 和 miniredis，由测试检查。生产客户端只复用 `web/src` 中的渲染和回执代码，不包含模拟观众界面。

## 生产接口

| 接口 | 说明 |
| --- | --- |
| `GET /healthz`、`GET /readyz` | 存活与就绪检查 |
| `POST /v1/session` | 用 `{app, token}` 换取会话。服务端调用直播信息接口校验启动 token，并启动推送任务 |
| `DELETE /v1/session` | 停止推送任务并关闭会话 |
| `GET /v1/state?since=` | 当前房间快照，版本未变返回 204 |
| `POST /v1/command` | 只接受主播指令 `start`、`next`、`lock`、`extend` |
| `POST /v1/events/connect` | 取得投递代次，旧代次失效 |
| `GET /v1/events?generation=&replay=1&after=` | 拉取逐事件投递 |
| `POST /v1/events/receipts` | 批量回执，单次最多 200 条 |
| `POST /douyin/apps/{app}/live_data` | 平台回调，`{app}` 为官方应用 ID |

- 会话凭据通过 `Authorization: Bearer` 传递，有效期 12 小时。房间由会话决定，客户端不能指定房间。
- 带 `Origin` 头的请求一律拒绝。请求体有大小限制，未知字段被拒绝。
- 限流按进程计算：登录每 IP 0.5 次/秒、突发 5；会话 20 次/秒、突发 40；未认证请求每 IP 5 次/秒；回调每应用 200 次/秒，内网模式 500 次/秒。
- 日志去除 token、密钥、口令和 DSN 口令，房间标识以摘要记录。下发事件去掉观众平台标识，快照去掉 `_config`。
- 收到 SIGTERM 后先让就绪检查和业务请求返回 503，等待 `LG_DRAIN_DELAY`，再在 20 秒内结束在途请求并停止后台任务。

## 环境变量

| 变量 | 说明 |
| --- | --- |
| `MYSQL_ADDR`、`MYSQL_DB`、`MYSQL_USER`、`MYSQL_PASSWORD` | MySQL |
| `REDIS_ADDR` 或 `REDIS_ADDRESS`、`REDIS_USERNAME`、`REDIS_PASSWORD`、`REDIS_DB` | Redis。使用 `REDIS_ADDRESS` 时 `REDIS_DB` 默认 0 |
| `LG_ALLOW_PLATFORM` | 必须为 `1` 才会创建平台客户端 |
| `DOUYIN_CREDENTIAL_MODE` 等 | 见 [DOUYIN_CREDENTIALS.md](DOUYIN_CREDENTIALS.md) |
| `LG_CAPABILITIES` | `comment,like,gift,follow` 中已开通的能力 |
| `LG_CALLBACK_MODE` | `signature`（默认）或 `cloud`。`cloud` 只能配合 `managed` |
| `DOUYIN_PUSH_SECRETS_FILE` | 非后台托管时，签名模式下 `app_id -> 推送密钥` 的 JSON 文件 |
| `LG_APP_SOURCE` | 为 `admin` 时从后台表读取已启用应用和密钥，不再使用密钥文件 |
| `LG_FULFILLMENT_REPORT` | 为 `1` 时向平台上报履约，默认关闭 |
| `LG_TRUST_PROXY` | 为 `1` 时使用 `X-Forwarded-For` 的最后一项作为客户端 IP |
| `LG_LISTEN` | 默认 `:8000` |
| `LG_DRAIN_DELAY` | 默认 `3s` |

应用来自后台表中已启用、且官方应用标识在 `DOUYIN_APP_IDS` 内的记录。`LG_APP_SOURCE=admin` 时，AppSecret 和推送签名密钥也从后台表读取。新增应用或更换密钥需要重启服务。

使用 `cloud` 回调模式时，外网授权路径只开放 `/v1/`，不要开放 `/douyin/`。

## 容器

~~~sh
docker build -t livegame:0.1.0 server
~~~

`server/.dockerignore` 只放行构建所需源码，排除 `.env`、测试文件和本地模拟传输层。镜像以非 root 用户运行。

## 迁移与回滚

生产服务启动时不会自动迁移，存在待迁移项时拒绝启动。

~~~sh
/livegame -migrate status
/livegame -migrate up
/livegame -migrate down -version 0002_admin -backup-confirmed
~~~

回滚只能逐个撤销最近一次迁移。回滚会删除对应表，执行前先备份，注意事项见 `server/migrations/README.md`。

## 备份恢复演练

在独立测试实例上新建临时库，依次执行迁移、回滚、重新迁移、`mysqldump` 备份和恢复，并校验快照与幂等记录。结束后删除临时库。

~~~powershell
$env:LG_TEST_MYSQL_ADDR='127.0.0.1:3399'
$env:LG_TEST_MYSQL_DB='lg_loadtest'
$env:LG_TEST_MYSQL_USER='root'
npm.cmd run loadtest -- -drill 'C:\Program Files\MySQL\MySQL Server 8.0\bin'
Remove-Item env:LG_TEST_*
~~~

2026-12-28 在本机独立 MySQL 8.0.39 上演练通过。

## Windows 客户端

~~~powershell
npm.cmd run package:client -- --server https://你的域名 --app arena
~~~

输出 `release/livegame-win-x64/livegame.exe`。客户端读取启动参数 `-token=`，会话凭据只保存在主进程。打包时检查并拒绝密钥文件、Go 源码、SQL、后台和测试脚本。当前产物未签名。
