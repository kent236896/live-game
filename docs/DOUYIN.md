# 抖音直播玩法接入依据

检索日期：2026-12-28。本文只记录抖音开放平台公开文档，不代替控制台开通结果、提案评估或提审结论。本仓库当前产品形态按 **直播玩法（直播小玩法）** 准备接入，客户端是 Electron + Go，对应非 Unity 的 exe 包体路径。未经授权不向 `webcast.bytedance.com` 发请求，不提交审核。

## 产品边界

三者不能混用事件类型、启动方式或履约接口。

| 产品 | 定位 | 本仓库是否采用 | 依据 |
| --- | --- | --- | --- |
| 直播玩法 / 直播小玩法 | 直播间实时互动玩法。主播挂载后，观众用评论、礼物、点赞参与。需独立玩法客户端 exe，提案评估后才能申请开放能力。 | 是 | [直播玩法简介](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/introduction/live-play/1) |
| 直播互动工具 | 以主播为展示主体的助播工具（投票助理、计数挑战等）。文档写明暂不准入新插件；互动数据走 JS API，后端需部署抖音云。 | 否 | [互动工具接入指南](https://developer.open-douyin.com/docs/resource/zh-CN/live-interactive-tools/introduction/interactive-tools-guide) |
| 小游戏 | 独立轻量游戏，短视频挂载、直播小摇杆等入口，含广告与内购。 | 否 | [了解抖音小游戏](https://developer.open-douyin.com/docs/resource/zh-CN/mini-game/guide/minigame/introduction/) |

直播玩法数据推送的 `msg_type` 以直播玩法「启动任务 / 数据开放」文档为准：`live_comment`、`live_gift`、`live_like`、`live_fansclub`。不得把互动工具的关注推送、小游戏支付回调或 Unity SDK 字段拼进本接入层。

常见问题写明：开发配置下若看不到礼物/评论/点赞能力，需自查玩法分类是否为【直播玩法】。[常见问题](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/access-faq)

## 检索过的官方页面

| 主题 | URL | 页面更新时间（文档所载） |
| --- | --- | --- |
| 服务端 SDK 总览 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/sdk-overview | 检索当日页面未给出独立更新日期 |
| 服务端 API 介绍 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/server-api-introduction | 未给出 |
| 签名及验签指南（OpenAPI RSA） | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/ | 2025-12-29 |
| 数据开放说明 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/ | 2026-01-16 |
| 数据开放说明（旧路径） | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/data-open-desc | 变更记录至 2024-09-22 |
| 启动任务 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/start-task | 2025-08-03 |
| 停止任务 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/stop-task | 2025-05-23 |
| 查询任务状态 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/query-task-status | 2025-07-31 |
| 失败数据回查 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/page-query-failure | 2025-07-31 |
| 直播信息 / 客户端启动后换 room | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/live-info | 2025-07-31 |
| 玩法客户端 exe | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/introduction/capabilities/jierushuoming/pingtaijichu/ | 2025-10-20 |
| 评论能力 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/hudongshuju/pinglunshuju | 2025-10-28 |
| 点赞能力 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/hudongshuju/dianzanshuju | 未给出 |
| 礼物能力与礼物 ID | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/hudongshuju/liwushuju | 2025-10-28 |
| 粉丝团能力 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/hudongshuju/fensituan | 2025-10-20 |
| 幸运魔方 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/hudongshuju/lucky-cube-guide | 未给出 |
| 履约上报说明 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/pingtaijichu/msg-ack-ability | 2025-04-14 |
| 非 Unity 履约接口 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live/ack-ability | 2025-07-31 |
| 履约接口（同内容另一路径） | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/ack-data-report | 检索所得 |
| 开放能力概述 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/introduction/introduction/capabilitieslist | 2025-10-28 |
| 常见问题 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/access-faq | 未给出 |
| 抖音云接入指南 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/douyincloud/guide | 未给出 |
| 接口调用凭证 | https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/interface-request-credential/ | 检索所得 |
| 抖音云云调用 | https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/cloud-call | 检索所得 |
| 抖音云资源复用 | https://developer.open-douyin.com/docs/resource/zh-CN/developer/tools/cloud/function-service/resource-commons | 检索所得 |

关注互动数据详情页 `.../jierushuoming/yonghuxinxi/followinteractiondata` 于检索日返回 404，关注推送字段未采信。

## 能力申请前置条件

1. 入驻认证，创建分类为【直播玩法】的应用。见常见问题 1.1、5.1。
2. 先通过「创意投稿」提案评估，再按已通过方案申请开放能力。[开放能力概述](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/introduction/introduction/capabilitieslist)
3. 评论：控制台「能力 > 互动数据 > 直播间评论互动数据」。
4. 点赞：控制台「能力 > 用户信息 > 获取点赞互动数据」。文档写明低概率丢包。
5. 礼物：控制台「能力 > 基础互动能力 > 直播间礼物互动能力」，最多配置 8 种礼物；进阶效果需与包体一致。
6. 粉丝团：控制台「能力 > 用户信息 > 获取粉丝团互动数据」。本阶段默认关闭。
7. 关注、用户头像展示：能力概述列出「直播间观众关注状态」「直播间用户信息 / 用户授权信息」。关注详情页 404；头像在推送 payload 中出现，但展示能力需单独确认。本阶段默认关闭，不把这两项当已开通能力。
8. 获取直播信息需要申请包体管理 / 玩法客户端能力。exe 由直播伴侣以 `-token=xxx` 拉起，token 有效期 30 分钟。[玩法客户端](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/introduction/capabilities/jierushuoming/pingtaijichu/)、[直播信息](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/live-info)
9. 启动推送前：玩法已被挂载；调试需主播身份扫码。每种 `msg_type` 单独启动任务。单 `app_id` 任务类接口 10 次/秒。
10. 履约上报自 2025-04-15 起为上线玩法必接。非 Unity：服务端在确认客户端收到后报 `ack_type=1`，确认处理完成后报 `ack_type=2`。本阶段只记录该语义，不向平台上报。

Go SDK 包名为 `github.com/bytedance/douyin-openapi-sdk-go`，见 SDK 总览。已引入 v1.0.3，封装在 `server/internal/douyin/openapi`，默认不启用。

## SDK 与调用凭据

抖音云环境：云调用免 `access_token`，把 `webcast.bytedance.com` 替换为 `webcast-bytedance-com.openapi.dyc.ivolces.com` 并使用 HTTP。托管模式因此不申请也不刷新 Token。SDK 各方法固定使用 HTTPS 和公网主机，托管模式改用标准库 HTTP 客户端。

自建环境：使用 `POST https://developer.toutiao.com/api/apps/v2/token`，响应 `data.access_token` 与 `data.expires_in`（秒）。

对 v1.0.3 及其依赖源码的核实结果（未修改依赖源码）：

| 项目 | 源码行为 | 处理 |
| --- | --- | --- |
| `DefaultCredential.GetClientToken` | 请求 `https://open.douyin.com/oauth/client_token/` | 不使用 |
| `DefaultCredential.GetAccessToken` | 请求 `/api/apps/v2/token`，但 `CommonToken.Expire()` 在有效期内返回 true，且无并发保护 | 替换为禁用实现 |
| `V2Token` | `POST developer.toutiao.com/api/apps/v2/token` | 作为自管模式 Token 上游 |
| `AppsV2Token` | `/mgplatform/api/apps/v2/token`，属于小游戏 | 不使用 |
| `TaskStart`、`TaskGet`、`LiveDataAck` | `webcast.bytedance.com`，`access-token` 头 | 由注入的凭据填入 |
| `WebcastmateInfo` | `x-token` 头，`room_id` 为 int64 | 转为十进制字符串 |
| 停止任务 | 无专用方法 | 通过 `CommonOpenAPI` 调用 `/api/live_data/task/stop` |
| `FailDataGet` | 响应条目字段为 `room_id`，文档写 `roomid` | 暂不封装 |
| 客户端默认值 | `IgnoreSSL=true`、`Autoretry=true` | 开启证书校验并关闭自动重试 |
| 调试输出 | `DEBUG=tea` 打印请求头；SDK 结构体的 `String()` 含敏感字段 | 拒绝 `DEBUG=tea`，错误只保留错误码 |

两种模式的配置见 [DOUYIN_CREDENTIALS.md](DOUYIN_CREDENTIALS.md)。

## 两套签名，禁止混用

### 互动数据 HTTP 推送

来源：数据开放说明。推送为 POST，`content-type: application/json`。参与签名的头：`x-nonce-str`、`x-timestamp`、`x-roomid`、`x-msg-type`。`x-signature` 与 `content-type` 不参与拼接。

规则：上述头按 key 字典序拼成 `key=value&...`，再直接拼接 **原始 body 字符串** 和推送 secret，UTF-8 后 MD5（16 字节）再 Standard Base64。必须使用 HTTP 读到的原始 body，禁止先反序列化再重新序列化。

官方样例（本仓库已复算一致）：

- header：`x-nonce-str=123456`，`x-timestamp=456789`，`x-roomid=268`，`x-msg-type=live_gift`
- body：`abc123你好`
- secret：`123abc`
- signature：`PDcKhdlsrKEJif6uMKD2dw==`

推送 secret 由开发者生成，长度小于 100 的 ASCII 字符串，配置到开放平台推送设置。见常见问题 3.3。

### 开发者调用 OpenAPI

来源：签名及验签指南。请求使用应用私钥做 `SHA256-RSA2048`，头为 `Byte-Authorization`。成功应答用平台公钥验 `Byte-Timestamp`、`Byte-Nonce-Str`、`Byte-Signature`。该机制用于调用平台 OpenAPI 及「能力回调通知」，**不是** 直播间评论/礼物/点赞数据推送的 `x-signature`。本阶段不实现 RSA 请求签名，避免把两套算法用错。

「服务端 API 介绍」页文案仍写「字节小程序、小游戏」，只采信其中与直播玩法任务接口一致的 token 描述：`access_token` 最长 2 小时；重复获取会使旧 token 在约 5 分钟后失效。

## 客户端启动与直播会话

1. 直播伴侣或移动端云启动向玩法传入 token。exe 启动参数格式：`-token=xxx`。
2. 玩法客户端把 token 交给开发者服务端。
3. 服务端调用获取直播信息：`POST https://webcast.bytedance.com/api/webcastmate/info`，scope `webcastmate_info`，头 `x-token` 为 access_token，body `token` 为启动 token。
4. 响应示例字段：`data.info.room_id`（示例为数字）、`anchor_open_id`、`avatar_url`、`nick_name`。`ack_cfg`、`linker_info` 文档写明开发者目前不用感知。
5. 只有该应用下仍有效的直播会话，才允许接收对应 `x-roomid` 的推送。关播或取消挂载后平台会停止推送；本地会话必须同步失效。

本阶段用内存会话表做绑定校验，不调用直播信息接口。`room_id` 一律按原始字符串保存，不把数字示例改写成另一种格式。

## 数据任务与推送字段

任务唯一键：`(roomid, appid, msg_type)`。接口：

| 动作 | 方法与 URL | 文档 |
| --- | --- | --- |
| 启动 | `POST /api/live_data/task/start` | start-task |
| 停止 | `POST /api/live_data/task/stop` | stop-task |
| 查询 | `GET /api/live_data/task/get`，status：1 不存在 / 2 未启动 / 3 运行中 | query-task-status |
| 失败回查 | `GET /api/live_data/task/fail_data/get`，仅 `live_gift`、`live_fansclub`；`page_num` 从 1 开始，`page_size` 最大 100 | page-query-failure |

以上 URL 主机均为 `https://webcast.bytedance.com`。本阶段不调用。

### 推送头

| 头 | 说明 |
| --- | --- |
| `x-nonce-str` | 签名随机串 |
| `x-timestamp` | 发送毫秒时间戳 |
| `x-signature` | 推送签名 |
| `x-roomid` | 房间 id，字符串 |
| `x-msg-type` | 数据开放「推送参数」表列出 `live_comment` / `live_gift` / `live_like`。启动任务与粉丝团 payload 另有 `live_fansclub`。表未列出粉丝团时，以启动任务枚举为准，但仍须开通对应能力。 |
| `content-type` | `application/json` |

body 是对应类型对象数组的 JSON。FAQ 3.2：payload 即 HTTP body，不会再包一层 `payload` 字段。

### 评论 `live_comment`

`msg_id`（string）、`sec_openid`、`content`、`avatar_url`、`nickname`、`timestamp`（文档称毫秒级）。

### 礼物 `live_gift`

`msg_id`、`sec_openid`、`sec_gift_id`、`gift_num`、`gift_value`（分）、`avatar_url`、`nickname`、`timestamp`、`test`、`audience_sec_open_id`、可选 `sec_magic_gift_id`。

- `gift_num` 不能用来判断单刷还是组刷。
- `test=true` 为平台测试数据，统计场景应过滤；调试工具下发的数据可能没有该字段。
- 幸运魔方：数据开放说明与幸运魔方指南对 `sec_magic_gift_id` / `sec_gift_id` 的表述不完全一致。接入层只保留原始字符串，不在本阶段解释随机结果。幸运魔方默认关闭。
- 本玩法提案用到的官方礼物 ID（礼物互动能力页，保持原串）：
  - 仙女棒 `n1/Dg1905sj1FyoBlQBvmbaDZFBNaKuKZH6zxHkv8Lg5x2cRfrKUTb8gzMs=`
  - 甜甜圈 `PJ0FFeaDzXUreuUBZH6Hs+b56Jh0tQjrq0bIrrlZmv13GSAL9Q1hf59fjGk=`
  - 能量电池 `IkkadLfz7O/a5UR45p/OOCCG6ewAWVbsuzR/Z+v1v76CBU+mTG/wPjqdpfg=`
  - 派对话筒 `YbLESoUj053FWVYPWUNOAtp4FYnb+/eZbyrLi7ndArVFz14rivgxf0cFrKs=`
  - 神秘空投 `pGLo7HKNk1i4djkicmJXf6iWEyd+pfPBjbsHmd3WcX0Ierm2UdnRR7UINvI=`

这些 ID 含 `/`、`+`、`=`，禁止套用本地模拟接口的 `^[a-z0-9_-]{1,48}$`。

### 点赞 `live_like`

`msg_id`、`sec_openid`、`like_num`（上游约 2 秒合并一次）、`avatar_url`、`nickname`、`timestamp`。

### 粉丝团 `live_fansclub`

`msg_id`、`sec_openid`、`avatar_url`、`nickname`、`timestamp`、`fansclub_reason_type`（1 升级 / 2 加团）、`fansclub_level`。默认不接收。粉丝团能力页导语写成「特定礼物」，与 payload 字段不一致，以数据开放 payload 为准，并列入待确认。

### 时间字段疑点

数据开放说明把 payload `timestamp` 写成毫秒级，示例值却是 `1649068964`（10 位，更像秒）。接入层按 JSON 数字原样保存，不在本阶段换算或参与本地裁决。客户端时钟不参与玩法裁决。

## 重试、重复与乱序

依据数据开放「可靠性协议」与推送限制：

- 评论、礼物、点赞、粉丝团都可能重复，必须按消息 id 去重。
- 不保证绝对时序，只保证时间段内相对时序大体成立。接入层按到达顺序接收，不因 `timestamp` 较小而丢弃；排序留给后续玩法层，且不得用客户端时钟裁决。
- 评论、点赞不保证不丢；礼物、粉丝团可有限回查（文档：约 10 万条、一天；FAQ 写礼物回查 24 小时）。回查无 ack，需自管分页。本阶段不回查。
- 开发者响应超过 2 秒（礼物 3 秒）或非 2XX，平台视为推送失败；连续 10 次失败会熔断并丢弃一段时间。
- 因此：验签失败、字段非法、应用或会话不匹配返回非 2XX；已经成功接收的重复消息返回 2XX 且不再次入库；存储暂时失败返回 5XX，让平台重试。
- 同一 `msg_id` 再次到达但正文不同：视为冲突，返回 409，不覆盖首次记录。
- 处理成功但回 2XX 超时，平台可能重推，仍靠 `msg_id` 幂等。

本地 `/api/rooms/{app}/{room}/events` 仍只接受模拟指令，禁止转发抖音原始回调。真实推送预留独立路径 `/douyin/apps/{app}/live_data`，默认不挂到 `127.0.0.1:8787` 本地模拟服务。

## 履约语义（本阶段不调用）

`POST https://webcast.bytedance.com/api/live_data/ack`，scope `live_data_ack`。

- `ack_type`：1 收到推送；2 完成处理。
- `data` 为 JSON 字符串，元素含 `msg_id`、`msg_type`、`client_time`。
- 履约接口文档列举的 `msg_type` 为 `live_gift`、`live_comment`、`live_like`，未写粉丝团。粉丝团是否履约上报待补充。
- HTTP 回调返回 2XX 只表示开发者服务收到推送，不等于客户端渲染完成，也不等于平台履约成功。现有 WebSocket 快照不能当付费凭证。

## 本阶段实现范围

`server/internal/douyin` 提供：

- 配置校验（应用 ID、推送 secret、能力开关；关注 / 粉丝团 / 头像 / 幸运魔方默认关闭）
- 原始 body 验签
- 应用与有效直播会话绑定
- 解析 `msg_id`、`sec_openid`、数量、时间、`sec_gift_id`
- 内存收件箱幂等
- 脱敏样例与测试适配器（不访问外网）
- 独立 HTTP 回调处理函数

`server/internal/douyin/credential` 与 `server/internal/douyin/openapi` 提供凭据管理，以及任务启停、状态查询、履约上报和直播信息的调用封装。这些封装尚未接入 `server/cmd/api`，也未对真实平台调用。

`server/internal/fulfillment` 提供事务发件箱、官方事件入账、逐事件投递和双阶段履约上报，见 [FULFILLMENT.md](FULFILLMENT.md)。

`server/cmd/prod` 装配了生产入口、会话认证和回调鉴权，见 [PRODUCTION.md](PRODUCTION.md)。尚未做失败回查，也未对真实平台联调。

## 需补充的材料

1. 本玩法是否已通过创意投稿，以及控制台已开通能力清单（评论 / 点赞 / 礼物 / 粉丝团 / 关注 / 用户信息）。
2. 关注互动数据的现行官方 URL 与推送或回调字段（检索日详情页 404）。
3. 用户头像：推送里的 `avatar_url` 是否可直接展示，还是必须走「直播间用户信息」加密组件或用户授权。
4. payload `timestamp` 的实际单位（文档写毫秒，示例像秒）。
5. 推送 `x-msg-type` 在粉丝团任务下的实际取值是否为 `live_fansclub`。
6. 粉丝团消息是否需要履约上报。
7. 幸运魔方推送里 `sec_gift_id` 与 `sec_magic_gift_id` 的最终官方口径。
8. 获取直播信息响应里 `room_id` 的实际 JSON 类型（文档示例为数字，推送头为字符串）。
9. 生产回调 URL、推送 secret、是否走抖音云内网专线，以及抖音云回调头 `x-tt-source` 的校验要求（云指南提及，数据开放推送表未列该头）。
10. 失败回查响应条目的房间字段实际是 `roomid` 还是 `room_id`，以及抖音云云调用在本应用上的实际可用性。
11. 开放平台控制台中本应用的真实 `app_id`、礼物配置与评论关键词（不要发到聊天或写入仓库）。
