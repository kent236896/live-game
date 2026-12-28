# 礼物履约与逐事件投递

实现位于 `server/internal/fulfillment`。本地 demo 和 `server/cmd/api` 不启用这部分，现有快照 WebSocket 保持不变。生产入口 `server/cmd/prod` 通过 HTTP 接口提供投递和回执，见 [PRODUCTION.md](PRODUCTION.md)。

## 官方依据

- [玩法数据履约上报](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/pingtaijichu/msg-ack-ability)
- [互动数据履约上报接口](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live/ack-ability)
- [数据开放说明](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/)

非 Unity 方案要求开发者服务器在确认客户端收到推送数据时做第一次上报（`ack_type=1`），在确认客户端处理完成后做第二次上报（`ack_type=2`）。`client_time` 是客户端毫秒时间戳，分别取指令收到后的时间和渲染成功后的时间。

## 四个阶段

| 阶段 | 判定 |
| --- | --- |
| 平台接收成功 | 回调事务提交，`lg_platform_events` 有记录，回调返回 2XX |
| 业务入账 | `business=applied`，玩法快照在同一事务内更新 |
| 视觉处理完成 | 客户端发来 `processed` 回执 |
| 上游履约成功 | `ack_type=1` 和 `ack_type=2` 都得到上游 `err_no=0` |

`Service.Status` 分别返回这些状态。

## 事务发件箱

`Service` 实现 `douyin.Inbox`。每条平台消息在一个 MySQL 事务中写入：

1. `lg_platform_events` 去重记录
2. `lg_rooms` 与 `lg_events` 玩法变更
3. `lg_deliveries` 待投递事件
4. `lg_ack_reports` 两条待上报记录，初始为 `blocked`

同一应用直播间的写入先锁 `lg_fulfill_rooms`。事务失败时回调返回 503。一次推送含多条消息时逐条提交，重推时已提交的消息按重复处理。

迁移文件和回滚说明见 `server/migrations/README.md`。

## 业务标识与数量

- `business_id` 由平台、`app_id`、`room_id`、`msg_type`、`msg_id` 计算，跨重试和跨会话保持不变。
- 去重比较单条消息内容。同 ID 不同内容返回冲突。
- `gift_num`、`gift_value` 原样保存和投递，玩法按 `gift_num` 逐个生效。
- 官方说明无法根据 `gift_num` 判断单刷或组刷，因此不推断连击类型。连击拆成的多条消息各有自己的 `business_id`。
- 单条礼物超过 1000 个、未映射礼物、幸运魔方或当前无法入账的礼物记为 `rejected` 并转人工核对，不投递、不上报。
- 非玩法指令的评论和无法入账的点赞记为 `ignored`，仍投递给客户端处理。
- `test=true` 的礼物保留标记。榜单等统计需自行过滤。

## 逐事件投递

通道为 `/douyin/client/events`，使用 `Authorization: Bearer <会话凭据>`。会话凭据由 `OpenSession` 签发，库中只存摘要。

服务端下发：

~~~json
{"type":"event","business_id":"…","seq":1,"attempt":1,"received":false,"business":"applied","game_version":3,"event":{"msg_type":"live_gift","msg_id":"…","gift_num":3}}
~~~

客户端回执：

~~~json
{"type":"receipt","business_id":"…","stage":"received","client_time":1705989099973}
~~~

| 回执 | 时机 |
| --- | --- |
| `received` | 客户端收到该事件帧后立即发送，`client_time` 取收到时刻 |
| `processed` | 该事件渲染成功后发送，`client_time` 取渲染成功时刻。渲染失败不发送 |

- 事件按服务端到达顺序编号，平台 `timestamp` 只透传。
- 未确认的事件超时重发并退避。重连后按序号补发本会话全部未完成事件。
- 客户端按 `business_id` 去重播放，参考 `web/src/fulfillment.js`。
- 重复回执幂等，保留首次 `client_time`。`processed` 先于 `received` 到达时返回 `order`。
- 只有事件所属会话的当前连接可以确认。新会话会使旧会话失效，新连接会取代旧连接。
- `client_time` 只转交上游，不参与服务端裁决。

## 上游上报

回执与放行上报在同一事务内完成。`ack_type=2` 等 `ack_type=1` 成功后才发送。上报器默认关闭，生产入口可传入 `openapi.Client.Reporter()`。

上报使用租约领取。进程在上游成功后、落库前崩溃时，租约过期后会再次上报。官方文档没有说明该接口的幂等语义，这里按至少一次处理。

| 分类 | 来源 | 处理 |
| --- | --- | --- |
| `timeout` | 超时 | 退避重试 |
| `transient` | 网络、5xx、429、凭据暂时不可用 | 退避重试 |
| `auth` | 401、403、凭据配置错误 | 退避重试 |
| `upstream_rejected` | `err_no=1` | 退避重试 |
| `unknown` | 其他错误 | 退避重试 |
| `permanent` | `4001015` | 直接转人工 |

超过重试次数转人工核对。

## 人工核对

`lg_fulfill_reviews` 记录入账失败、投递超时、会话结束前未完成和上报失败。`ResolveReview` 只支持 `retry` 和 `close`：

- `retry` 只重试仍在有效会话中的投递，或已有真实客户端回执的上报。
- `close` 结束该记录，不会产生成功状态。

投递超时后，同一会话的迟到真实回执仍可接受。

## 保持关闭

- 粉丝团履约：接口 `msg_type` 枚举未列出 `live_fansclub`。
- 失败数据回查：SDK 与文档的房间字段不一致。
- 生产回调、投递通道和上报任务的装配。
