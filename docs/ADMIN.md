# 运营后台

运营后台是独立的 `admin-web` 前端和 `server/cmd/admin` 服务。主播工作台和 `npm run start:demo` 不受影响。

## 云主机部署

按 [Compose 部署说明](SELF_HOST.md) 构建并创建 owner。Nginx 提供 `/admin/` 静态页面并转发 `/admin/api/`，为会话 Cookie 添加 Secure 标志。Compose 通过 `ADMIN_HTTPS_HOST=games.kaiwu.host` 启用容器监听并限制 Host 和 Origin，禁止直接发布 8788 端口。编辑 `/etc/live-game/admin/users.json` 后使用 `sudo docker compose restart admin` 重载，所有会话失效。Compose 版由 owner 在应用管理中保存官方 AppID、AppSecret 和推送签名密钥。接口只返回密钥配置状态，不回显原文。更改绑定或密钥后重启 game，详见部署说明。以下命令用于本地开发。

## 管理员

后台没有默认账号。先生成密码摘要：

~~~powershell
cd server
$pw = Read-Host '管理员密码' -AsSecureString
[Net.NetworkCredential]::new('', $pw).Password | go run ./cmd/admin -hash
~~~

把管理员配置保存到仓库之外的文件，并通过 `ADMIN_USERS_FILE` 指定路径：

~~~json
[
  {"name": "owner", "password_hash": "<bcrypt 摘要>", "owner": true},
  {"name": "ops", "password_hash": "<bcrypt 摘要>", "apps": {"arena": "editor", "vote": "viewer"}}
]
~~~

| 角色 | 权限 |
| --- | --- |
| owner | 全部应用，可新建应用、修改官方应用标识和密钥 |
| editor | 指定应用的启停、配置草稿与发布、履约异常处理 |
| viewer | 指定应用只读 |

登录、越权访问和所有修改都会写入审计。会话保存在进程内存中，8 小时后失效。

## 启动

~~~powershell
# 内存预览，房间和履约数据显示未接入
npm.cmd run admin:demo
# 使用 MySQL，启动时自动执行 server/migrations 中未应用的迁移
npm.cmd run admin:server
# 另开终端
npm.cmd run admin:dev
~~~

打开 http://127.0.0.1:5174/ 。管理接口只监听 127.0.0.1:8788。

## 应用与配置

- 应用别名创建后不可修改。后台新建应用默认使用五行擂台，页面不再选择玩法。多个应用的数据按应用别名隔离。
- 玩法仍由服务端 Go Registry 注册。新增玩法需要在 Registry 注册，并按需在 `admin.DefaultSpecs` 中声明可配置项。
- owner 在创建或编辑应用时填写 AppSecret 和推送签名密钥。编辑时留空表示保持原值。接口只返回未配置、已配置或未配齐。
- 礼物映射和规则配置作为同一份声明式配置管理，支持草稿、发布、历史和回滚。回滚会生成一个新版本。
- 发布和回滚都校验预期版本，并发操作只有一个成功。

## 让玩法服务使用后台配置

在 `server` 目录以 `go run ./cmd/api -admin-config` 启动。此时应用列表来自后台表，开局时把当前发布配置冻结到对局状态的 `_config` 字段，之后的配置变更只影响新局。没有 `_config` 的旧对局沿用原规则。

停用应用后不能开新局，进行中的对局可以继续。新建的应用需要重启玩法服务才会加载。平台事件入账使用 `admin.Runtime.FulfillmentGame`，按对局冻结的礼物映射处理。
