# 五行擂台 · 抖音接入与自测

适用生产服务 server/cmd/prod 和 client-prod。模拟器保持本地隔离。请在测试环境完成验证后再发布。当前未代为配置抖音后台、部署或提审。

## 1. 发布配置

1. 先按 [生产环境说明](PRODUCTION.md) 配置凭据、独立回调入口及数据库。在隔离库检查迁移计划并备份，执行到最新的 0004_app_secrets 或使用仓库的版本升级工具。0003 新增三张表，0004 为后台应用表增加密钥列，都不会自动替你打开新能力。回退时先停服、核对未发任务并备份，按倒序回滚。
2. 在运营后台启用对应应用，绑定平台 AppID，发布评论、礼物 ID 与效果映射、点赞开关及数量限制。别名 arena 只能用于内部路由。直播伴侣启动令牌交给生产客户端。
3. 在测试服务设置下列环境变量，GroupID 替换成控制台配置值。未配置 LG_TEAM_GROUPS 时不开选队。团队回调依赖对应应用的真实签名密钥：Compose 后台托管时从数据库读取，非 Compose 环境仍使用 DOUYIN_PUSH_SECRETS_FILE。云模式同样需要真实密钥，不能使用占位值。密钥只保留在服务端。
   
~~~text
LG_CAPABILITIES=comment,like,gift,follow
LG_TEAM_GROUPS={"arena":{"red":"RED_GROUP_ID","blue":"BLUE_GROUP_ID"}}
~~~

4. 在开发配置登记以下 POST 地址。将 {app} 换成真实 AppID，使用平台认可的回调域名或内网路径。不要把本地模拟端口暴露到外网。

| 路径 | 功能 |
| --- | --- |
| /douyin/apps/{app}/live_data | 评论、点赞、礼物和关注 |
| /douyin/apps/{app}/team/query | user_group，查询本局阵营 |
| /douyin/apps/{app}/team/select | user_group_push，按钮选择阵营 |

5. 评论、点赞及礼物沿用事务投递和两阶段 ACK。测试环境确认两次回执及错误补偿后，在授权环境设置 LG_FULFILLMENT_REPORT=1。默认关闭。关注使用独立关系记录和状态展示，未向 ACK 接口添加未列明类型。不得把模拟数据发到真实平台。

## 2. 业务验收

- 关注指引给出的示例用 live_follow，user_follow_action 分别取 1、2、3。记录发起方 sec_openid、目标 follow_sec_openid 和毫秒时间，检查主播身份。回关兼容主播为发起方。以正式回调验证两种身份方向。过时事件不覆盖新状态，重复消息不再次触发。贴纸放在礼物栏标题位置，关注点亮星火，回关显示双星。观众不必入队，关注不加分。单用户 30 秒、同房提示 2.5 秒限频，提示保留约 3.5 秒。GET /v1/follow 需要客户端会话。只展示最新提示。
- [快捷选队](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/advanced-interaction/quick-select) 将一场 6 或 8 回合的对局映射为一个正整数 round_id。选队只在出招期生效，查询可返回上一场结果。按钮和评论使用同一个游戏引擎与身份映射。检查同账号的 open_id 与 sec_openid 是否一致。如平台返回不同标识，先完成官方映射再开放。测试自动平衡、满员、重复点击、跨局旧请求以及回调签名错误。以平台要求验收每秒 200 次请求和选队 P99 不超过 100 毫秒，当前未做该压测。
- 启用选队后从下一场新局验证。开局和结束写入 sync_status 任务，评论入队写入 upload_user_group_info，按钮返回最终阵营。当前玩法禁止未入队的用户用礼物或点赞直接入队。可查 lg_team_jobs 的 id、attempts、due、done，避免输出 payload。连续失败 8 次将暂停同房后续任务，先核对平台状态再人工处理。当前开局结束限频按单进程计算，建议先单实例联调。数据库中有平台用户标识，需设置访问与保留期限。
- 同局主播连线保持关闭。未新增云同步或云启动。

## 3. Windows 11 x64 打包与联调

使用 Visual Studio 2022 的 C++ 桌面工作负载、Windows SDK、Python、Node.js 22.12+。在项目根目录运行。Spout2 源码放在仓库外，使用官方 SDK，并按其许可保留相应声明。

~~~powershell
npm.cmd ci
git clone https://github.com/leadedge/Spout2.git ..\Spout2
git -C ..\Spout2 checkout 2bd42d21cd1825b2fd61224d914c555e59545ab5
.\scripts\build-spout.ps1 -SpoutRoot ..\Spout2
npm.cmd run package:client -- --server https://games.kaiwu.host --app arena --spout-addon client-prod/native/build/Release/sender.node
~~~

将示例域名换成测试服务地址。省略 --spout-addon 只构建普通窗口版。启动后从已验证会话的 app_id 生成 mate_spout_{AppID}，禁止手动添加后缀。同机只启动一份同 AppID 的玩法。仅五行擂台有独立输出画布。

- 离屏窗口在主进程接收相同的对局状态，固定 1080×1920、30 FPS 上限。离屏窗口不登录、不播放音频、不发回执。原生模块打开 Electron 借出的 NT 句柄，选择可打开纹理的 D3D11 设备，经 GPU 桥接纹理发送给 SpoutDX，最后释放 Electron 帧。主窗口保留操作和预览。
- 先用 OBS 的 Spout2 Capture 检查名称、分辨率、贴纸、颜色与方向，再在直播伴侣测试缩放、最小化、跨显示器、高 DPI、双显卡、断线重连及关闭释放。确认实际捕获的是 Spout 源。失败时主窗口提示，检查显卡、Electron ABI 和 DLL 依赖。
- 原生插件仍需在 Windows 上执行 node-gyp 链接、实际加载及 GPU 性能测试。不要把跨平台编译对象当作可发布的插件。

## 4. 离线检查

~~~powershell
cd server
go test ./...
go vet ./...
go test -race ./internal/prod ./internal/fulfillment ./internal/douyin/...
cd ..
npm.cmd run build
npx.cmd vite build --config client-prod/vite.config.mjs
node --test scripts/client-prod.test.mjs scripts/fulfillment.test.mjs scripts/spout.test.mjs scripts/slice.test.mjs
~~~

竞态检测需要平台支持及 C 编译器。另开终端运行 npm run demo，在本机内存服务上运行 npm test。上述检查不连接抖音。
