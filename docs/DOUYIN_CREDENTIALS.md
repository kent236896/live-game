# 抖音直播玩法调用凭据配置

默认关闭。本地 demo 和 `server/cmd/api` 不加载这些配置，也不会访问抖音。`server/internal/douyin/openapi` 只有在调用方显式传入 `allowNetwork=true` 时才会创建客户端。

| 变量 | 说明 |
| --- | --- |
| `DOUYIN_CREDENTIAL_MODE` | `disabled`（默认）、`managed`、`self` |
| `DOUYIN_ENVIRONMENT` | 环境名，例如 `dev`、`prod`。参与隔离键 `environment + platform + app_id` |
| `DOUYIN_APP_IDS` | 逗号分隔的官方应用 ID |

两种模式只能选一种。同一应用不要同时在抖音云和其他自建服务里各自刷新 Token，重复获取会让旧 Token 约 5 分钟后失效。

## 平台托管模式（managed）

适用于部署在抖音云容器服务内的服务端。抖音云云调用免 `access_token`：把 `https://webcast.bytedance.com` 换成 `http://webcast-bytedance-com.openapi.dyc.ivolces.com`，只支持 HTTP。见 [云调用](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/cloud-call) 和 [抖音云接入指南](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/douyincloud/guide)。

~~~dotenv
DOUYIN_CREDENTIAL_MODE=managed
DOUYIN_ENVIRONMENT=prod
DOUYIN_APP_IDS=tt_example
~~~

- 不配置 `DOUYIN_APP_SECRET` 和 `DOUYIN_SECRETS_FILE`，混配会拒绝启动。
- 不需要凭据 Redis，不创建 Token 上游，不申请、缓存或刷新 Token。
- 请求不带 `access-token` 或 `x-token`，不走代理，不跟随重定向。
- 多个应用复用同一抖音云服务时，按 [资源复用](https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/resource-commons) 配置 `DOUYIN_CLOUD_SERVICE_ID`。配置后每次请求附带 `X-DYC-FROM-APP`（当前应用 ID）和 `X-DYC-SERVICE`。多应用缺少该值会拒绝启动。
- 云指南中的 `X-TT-AppID`、`X-Room-ID`、`X-Anchor-OpenID` 来自 Unity SDK 的 callContainer。Electron 客户端仍把启动 token 交给服务端，由服务端调用 `/api/webcastmate/info`。

~~~dotenv
DOUYIN_CREDENTIAL_MODE=managed
DOUYIN_ENVIRONMENT=prod
DOUYIN_APP_IDS=tt_example_a,tt_example_b
DOUYIN_CLOUD_SERVICE_ID=service_example
~~~

## 自管模式（self）

适用于自建服务器。服务端通过官方 SDK 的 `V2Token` 调用 `POST https://developer.toutiao.com/api/apps/v2/token`，`grant_type=client_credential`。见 [接口调用凭证](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/interface-request-credential/)。

Compose 后台托管时设置 `LG_APP_SOURCE=admin`，由运营后台写入数据库中的 AppSecret，不要再配置 `DOUYIN_SECRETS_FILE`。其他自建环境推荐用挂载的密钥文件，多应用必须使用这种方式：

~~~dotenv
DOUYIN_CREDENTIAL_MODE=self
DOUYIN_ENVIRONMENT=prod
DOUYIN_APP_IDS=tt_example_a,tt_example_b
DOUYIN_SECRETS_FILE=/run/secrets/douyin.json
~~~

密钥文件是 `app_id -> AppSecret` 的 JSON 对象，必须覆盖 `DOUYIN_APP_IDS` 中的每个应用。文件放在仓库之外，只允许服务进程读取。

单应用也可以由部署平台的密钥管理注入 `DOUYIN_APP_SECRET`。两种来源只能选一种。自管模式不能配置 `DOUYIN_CLOUD_SERVICE_ID`。

~~~go
cfg, err := credential.LoadConfig(nil)
client, err := openapi.Open(cfg, rdb, true) // 仅在已授权的生产入口传 true
~~~

需要自定义实现时，用 `openapi.New(cfg, provider, true)` 注入 `credential.CredentialProvider`。

### 刷新行为

- 同一进程内对同一隔离键的并发刷新合并为一次。
- 所有实例共享 Redis。键为 `lg:cred:v1:{隔离键摘要}:token|lock|version`。
- 刷新锁默认 15 秒，单次上游请求默认 8 秒，等待其他实例默认最多 20 秒。锁时长必须大于刷新超时。
- 拿到锁后再次读取缓存，已有新凭据就直接复用。
- 过期时间取上游返回的 `expires_in`。刷新时间在过期前 5 到 10 分钟内随机，且不超过有效期的一半。刷新在下一次取用凭据时触发。
- 写入使用 Lua 原子校验锁持有者和版本号。超时或失去锁的旧持有者不能覆盖新版本，也不能释放他人的锁。
- Redis 不可用时直接失败，不绕过协调去刷新。刷新失败会释放锁并保留原缓存，下次取用再重试。

### 安全要求

- Redis 中保存的是可用 Token，应使用仅服务端可访问、带认证的实例，并禁止导出或展示这些键。
- 不要设置 `DEBUG=tea`，SDK 底层会打印请求头，检测到该设置时拒绝创建客户端。
- SDK 底层会读取 `HTTPS_PROXY`。生产环境不要配置不可信代理。
- `credential.Secret` 在格式化、JSON 和 slog 中只输出 `[redacted]`。不要把 `Reveal()` 的返回值交给客户端、管理后台、日志或测试快照。
- 上游错误只保留数字错误码。

## 测试

默认使用进程内 miniredis 作为独立 Redis，上游为假实现。设置 `LG_TEST_REDIS_ADDR`、`LG_TEST_REDIS_DB` 和可选的 `LG_TEST_REDIS_PASSWORD` 后，大部分用例改用该独立 Redis。缓存故障恢复用例固定使用 miniredis。

~~~powershell
cd server
go test ./internal/douyin/... -count=1 -v
~~~
