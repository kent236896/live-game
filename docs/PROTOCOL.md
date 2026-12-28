# 联调协议 v0.1

工作台通过 Vite 同源代理 /api 和 WebSocket 到 127.0.0.1:8787。仅本机开发，未实现身份认证。禁止向这些接口转发抖音原始回调。直播玩法官方推送使用独立路径 `/douyin/apps/{app}/live_data`，字段与验签见 docs/DOUYIN.md，默认不挂到本机模拟服务。

| 请求 | 用途 |
| --- | --- |
| GET /api/info | apps 应用映射、mode 存储模式、healthy 连接状态、simulator 本地标识 |
| GET /api/rooms/{app}/{room}/state | 当前快照。不存在的房间版本 0，state 为 null |
| POST /api/rooms/{app}/{room}/events | 接收单条 JSON 命令，上限 4096 字节 |
| WS /api/rooms/{app}/{room}/ws | 只读。首次连接和版本变化发送最新完整快照，漏通知时约 5 秒校准 |

默认 app 为 arena 或 vote，room 示例 studio。每次请求使用独立 id，小写英文、数字、短横线或下划线，最长 48，保留 tick- 前缀。同一应用、玩法、房间下相同 id 和内容重试返回当前快照及 duplicate=true。相同 id 不同内容返回 409。错误请求返回 error，400 为格式问题，404 为路由问题，409 是状态冲突，503 为服务异常。HTTP 和 WS 返回的版本有可能乱序，只接受更高版本。

## 示例

向 /api/rooms/arena/demo/events 发送以下各行，每个 JSON 单独一次请求，Content-Type 为 application/json。请更换测试房名，确保在 20 秒内完成。

~~~jsonl
{"id":"m1","kind":"start","rounds":6,"boost":10}
{"id":"a1","kind":"comment","match":"m1","round":1,"uid":"u1","name":"逐风","text":"红"}
{"id":"a2","kind":"comment","match":"m1","round":1,"uid":"u1","name":"逐风","text":"火"}
{"id":"a3","kind":"like","match":"m1","round":1,"uid":"u1","name":"逐风","count":300}
{"id":"a4","kind":"gift","match":"m1","round":1,"uid":"u1","name":"逐风","text":"能量电池"}
{"id":"a5","kind":"lock","match":"m1","round":1}
~~~

start 的 id 成为 match，回合从 1 开始。后续按 room.state.match、room.state.round 回传。用户标识和昵称分开。阵营指令红蓝，红队火雷金风，蓝队水土冰木。gift.text 接受仙女棒、甜甜圈、能量电池、派对话筒、神秘空投。follow 模拟首次关注，fan 切换灯牌。主播命令有 start、extend、lock、next。投票示例使用 start、comment A/B、lock。客户端不能发 tick。

## 时间和一致性

返回包包含 now、duplicate 和 room。room 包含 key、version、at、due 和 state。now、at、due 单位为 Unix 毫秒，due=0 表示没有待执行的系统定时器。state.t、end、since 使用玩法内部秒数。ready → pick → fight → rest / over，合击未播完时推迟攻防，rest 需手动 next。定时器每 250 毫秒查到期记录，锁内复核版本。服务暂停恢复后逐阶段推进，不会自动开下一回合。

MySQL 主键为 lg_rooms.room_key 及 lg_events.(room,id)。相同名字的房间由内部 app/game/room 隔离。事件日志用于幂等，不代表履约成功。当前 WS 只保证最终状态更新，快速事件可能合并。正式礼物走独立的逐事件投递通道 `/douyin/client/events`，见 docs/FULFILLMENT.md，默认不挂载。快照不能作为付费凭证。暂无过期清理策略，长时间压测请用隔离库。

生产客户端使用 `/v1/` 接口，见 docs/PRODUCTION.md。

