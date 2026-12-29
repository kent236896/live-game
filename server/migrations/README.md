# 版本化迁移

升级脚本由 `npm run db:update` 按版本顺序执行，已记录在 `lg_schema_migrations` 中的版本会跳过。回滚脚本可人工执行，也可由生产二进制 `livegame -migrate down -version <版本> -backup-confirmed` 逐级执行。生产服务的迁移方式见 `docs/PRODUCTION.md`。

| 版本 | 内容 |
| --- | --- |
| `0001_fulfillment_outbox` | 履约会话、平台事件去重、逐事件投递、履约上报、人工核对 |
| `0002_admin` | 后台应用绑定、配置草稿、发布历史、操作审计 |
| `0003_interactions` | 关注状态、主播绑定和选队上报队列。降级前停服、备份并先回滚此版本。 |
| `0004_app_secrets` | 后台应用表增加 AppSecret 和推送签名密钥列。回滚会删除已保存的密钥。 |

## 执行

数据库连接读取 `server/.env`。执行前先备份。

- `npm run db:status`：只查看待更新项。
- `npm run db:update`：补齐 `lg_rooms`、`lg_events` 并执行未应用的迁移。
- `npm start`、`npm run start:web`、`npm run server`、`npm run admin:server` 启动时会自动执行同样的更新。在 `server/.env` 中设置 `DB_AUTO_MIGRATE=0` 可关闭。
- `npm run check`、内存演示和测试不会更新数据库。`npm run migrate` 仍只创建两张基础表。

MySQL 的 DDL 会隐式提交。中途失败时，下次更新会因检测到已存在的表而停止，需要人工核对后清理或补齐。

## 回滚

1. 停止平台回调入口、逐事件投递通道和上报任务。
2. 尽量等 `lg_ack_reports` 中 `pending`、`inflight`、`waiting` 的记录处理完。
3. 导出 `lg_platform_events`、`lg_deliveries`、`lg_ack_reports`、`lg_fulfill_reviews`。
4. 执行 `0001_fulfillment_outbox.down.sql`。

回滚不会撤销 `lg_rooms` 中已经入账的玩法结果，也不会删除 `lg_events` 里以 `dy-` 开头的玩法事件。删除去重表后如果重新启用，同一平台消息可能再次入账；同一玩法房间内 `lg_events` 主键会阻止重复写入，但该次回调会失败。因此有真实数据后，优先停用入口并保留表，而不是删表。

## 0002_admin

在 0001 之后执行 `0002_admin.up.sql`。回滚前先停止后台服务，并以不带 `-admin-config` 的方式重启玩法服务，导出四张 `lg_admin_*` 表后执行 `0002_admin.down.sql`。已开局对局中冻结的配置保留在 `lg_rooms` 状态里。回滚 0001 之前必须先回滚 0002。
