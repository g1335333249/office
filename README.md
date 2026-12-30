# 蓝信 LanChat

支持内网单聊和群聊。Go 服务端同时提供 Vue 网页、HTTP API 和 WebSocket。Windows x64 客户端用 Tauri 2 和 WebView2 加载同一服务，启动时填写服务地址。服务器运行在 Linux amd64 Docker 中，复用已有 MySQL 和可选 Redis。仅运行一个服务实例，在线状态和 WebRTC 信令由该进程管理。

## v0.4 版本管理与 Windows 内网更新

每次 GitHub Actions 构建使用同一个版本号。前两段来自仓库的 `VERSION`，第三段取工作流运行编号。例如第 18 次运行生成 `0.4.18`。重试同一次运行沿用版本号，正式重新发版请发起新的运行。制品名、镜像标签、网页、服务和客户端均使用该版本。部署包中的 `VERSION` 为完整版本号。单段上限 65535。

1. 先按下文升级服务端，启动时自动执行 `0005_windows_updates.sql`。旧客户端没有内置更新器，首次请从托盘退出并手动安装新版 `-setup.exe`。独立 EXE 请改用安装版，旧的独立文件不会被替换。
2. 在 GitHub Actions 下载 **main 分支**的 Windows 制品。把同一包的 `LanChat-v0.4.18-windows-x64-setup.exe` 和 `LanChat-v0.4.18-windows-x64-setup.exe.sig` 一起导入 JFrog Generic 本地仓库同一目录，示例版本号换成实际值。两者均需允许内网匿名读取，仅发布人员可写。不要覆盖已发布的版本。安装包上限 128 MiB。
3. 用网页登录管理后台，在“Windows 客户端更新”填入 `0.4.18` 和安装包直链，例如 `https://jfrog.lan/artifactory/office-local/lanchat/0.4.18/LanChat-v0.4.18-windows-x64-setup.exe`。使用文件下载地址，避开 JFrog 浏览页面、账号密码和临时令牌。客户端直接在文件路径后追加 `.sig` 获取签名。两个地址都应直接返回原文件。推荐 HTTPS，内部 CA 需在 Windows 受信任。
4. 建议先发布可选更新，用一台较低版本的安装版验证。点登录页或左侧栏“检查更新” → “立即更新”，确认后自动下载、校验签名和版本并启动安装。确认正常后可勾选“强制更新后才能使用客户端”再次发布。客户端下载只需访问蓝信和 JFrog，服务器不代理安装包。
5. 强制发布会中断低版本客户端的会话和文件传输，未发送的草稿会丢失。低版本无法登录或继续聊天，更新失败可重试。若配置有误，通过网页版修正或“撤回发布”，客户端点“重新检查”即可恢复。撤回不降级已安装的版本。仅对报告版本的 Windows 客户端生效，网页不受限。旧网页需重新加载，版本判断不能替代身份认证。

签名私钥保存在仓库 Actions Secret `LANCHAT_UPDATE_PRIVATE_KEY`，公钥在 `desktop/tauri.conf.json`。请保管好离线备份并限制仓库写入和工作流变更权限。仅 main 分支的非 PR 构建执行签名，工作流还会使用内置公钥验证安装包与版本。此签名供蓝信更新器校验，未配置 Windows Authenticode 证书。更换密钥前需通过旧密钥签发过渡版本或手工重装。

右键会话可打开、置顶、复制账号或进入群聊设置。置顶按当前设备和账号保留。右键消息可复制、引用回复、查看原图、下载或取消下载文件、查看群回执。输入框保留系统编辑菜单。

## 桌面、通讯录与图文消息

- 服务端和客户端请一起升级。备份后按下文更新镜像，将自动执行 `0004_directory.sql`。从托盘彻底退出旧客户端再安装新版本，原应用标识和服务器地址沿用。新启动会跳过已保存的地址页，进入登录页。需要更改地址时右键托盘，选择“更换服务器”。切换服务器会关闭原页面和文件分享。
- 同一用户只运行一个客户端。重复启动唤起已有窗口。单击或双击托盘图标恢复窗口。安装版客户端运行时，单击新消息通知会恢复对应单聊或群聊。同一会话短期内的提醒合并，通知不展示正文。重新登录、刷新或退出后旧通知不会切换新会话。
- 管理员默认不在普通聊天列表。后台“成员管理 → 管理员 → 编辑”可启用显示。隐藏期间仍能主动发消息，已有会话的接收者通过“管理消息”查看和回复。
- 后台可按上下级维护多层部门、编辑姓名和登录账号、分配部门、更换头像或重置密码。上级部门过滤包含下级。重置密码会使原登录失效。头像更换立即生效，用户也可点左侧个人头像自行更换。头像按中心裁成正方形并缩放至 256 像素，存入专用 MySQL 库。
- 单聊和群聊中，选择或粘贴图片会在光标位置生成可移除的本地预览。继续输入文字后点击发送，整条图文共用一份回执。纯文字 Enter 发送，含图时 Enter 换行。每条至多 9 张图片、4000 字，含上传格式在内的请求上限为 10 MiB。回形针仍直接发布文件的点对点分享信息。

## 群聊与桌面提醒

- 在消息列表右上角点“创建群聊”，填写群名并至少选择一名同事。邀请成员后直接入群，无需另行接受。群聊支持文字、图片和点对点文件。每位下载者会单独占用发送端带宽。
- 聊天窗口右上角打开“群聊设置”。群主和群管理员可修改群名、邀请成员、移除普通成员。群主还可任免管理员、移除管理员、转让群主或解散群聊。其余成员可自行退出。系统管理员身份不自动获得其他群的管理权限。停用群主账号前建议先在群内转让所有权。
- 每条群消息下方可打开回执，查看已读名单、首次阅读时间和未读名单。以发送时有效的接收账号为准，不含本人（发送者）。退出或被移除不改变此前的回执。新加入和重新加入的成员只能访问本次加入后的消息。离群后不能发起新下载，已下载副本和已经建立的直连不会被远程撤销。解散群聊不清除服务端历史数据。
- Windows 请安装最新版客户端。最小化或关闭主窗口会保留进程和原分享窗口。左键单击托盘图标恢复，右键菜单可开关消息提醒或彻底退出。托盘红点和悬停提示反映总未读数。未读数增加时合并短时间内的提醒，系统弹窗不显示聊天正文。请使用安装版并在 Windows 通知设置中允许蓝信提醒，免安装 EXE 的系统弹窗不保证可用。提醒开关在本次运行中有效。
- 从 v0.1 升级时，先备份数据并确认数据库授权，再按下文载入新版镜像。启动时自动运行 `0003_groups.sql`，无需手工导入。旧网页刷新后生效，托盘和系统提醒需升级 Windows 客户端。

## 获取程序

构建在 [GitHub Actions](https://github.com/g1335333249/office/actions/workflows/build.yml) 完成。推送代码或手动运行 LanChat 工作流，成功后在对应运行的 Artifacts 下载以下文件。

| 制品 | 用途 |
| --- | --- |
| LanChat-vX.Y.N-Docker-linux-amd64 | 离线镜像、校验文件、Compose、配置模板和本说明 |
| LanChat-vX.Y.N-Windows-x64 | NSIS 安装程序、更新签名（main）和独立 EXE，目标电脑需提前安装 Microsoft Edge WebView2 Runtime |
| LanChat-vX.Y.N-Web | 同版本静态网页。镜像已内置，通常不需要另外部署 |

工作流在 Linux 上执行 Vue 类型检查、Go 测试、MySQL 初始化与重复启动测试，以及多用户 Chromium 测试。Windows 任务构建 EXE 和安装包，并启动独立程序检查最小化和关闭行为。实际内网的网络隔离策略和 Windows 端互通需在部署环境验收。

## 首次部署

1. 在现有 MySQL 8 上创建专用空库和专用账号，字符集使用 utf8mb4。账号只授权此库，需要 SELECT、INSERT、UPDATE、DELETE、CREATE、INDEX、REFERENCES、ALTER。升级前确认账号具备 ALTER 权限。建议限制账号允许连接的来源。不要使用其他系统的业务库。
2. 解压 Docker 制品，在解压目录执行下列命令。镜像和前端均已构建好。

```sh
sha256sum -c SHA256SUMS
docker load -i "lanchat-v$(cat VERSION)-linux-amd64.tar.gz"
cp .env.example .env
chmod 600 .env
```

3. 修改 `.env`，用单引号包围含特殊字符的密码。不得将实际凭据提交到 Git。

| 变量 | 说明 |
| --- | --- |
| PUBLIC_ORIGIN | 客户端使用的唯一完整来源，如 https://chat.example.lan 。省略默认端口，不含路径。登录和 WebSocket 校验 Origin |
| BIND_ADDR / HTTP_PORT | 默认 127.0.0.1 / 8080，适合宿主机反向代理。隔离测试网直连时将 BIND_ADDR 改为内网网卡地址，PUBLIC_ORIGIN 对应改为 http://内网地址:8080 |
| MYSQL_ADDR | 可从容器到达的主机和端口。同宿主机服务可用 host.docker.internal:3306，服务需监听 Docker 网桥可达地址。容器内的 127.0.0.1 指向容器本身 |
| MYSQL_DATABASE / MYSQL_USER / MYSQL_PASSWORD | MySQL 库名、账号和密码。MYSQL_TLS=true 需要数据库证书受信任且主机名匹配 |
| ADMIN_PASSWORD | 首次启动为 admin 初始化的密码，10–72 字节。用户表有记录后该变量不再修改密码，首次登录成功后可清空变量并重建容器 |
| REDIS_ADDR / REDIS_USER / REDIS_PASSWORD | 可选，独立 Redis 实例地址和凭据。用于登录限流，使用 lanchat:login: 前缀和 60 秒过期时间。配置后启动时检查连接。未配置或运行中限流调用失败时使用进程内计数 |

4. 启动并检查日志。

```sh
docker compose up -d
docker compose ps
docker compose logs --tail=100 lanchat
```

反向代理应转发整个站点、支持 WebSocket 升级并允许 10 MiB 图片。正式环境请在网关配置受信任的 HTTPS，明文 HTTP 会暴露凭据和消息。以下片段放入同宿主机现有的 Nginx HTTPS 虚拟主机。

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_read_timeout 90s;
    client_max_body_size 11m;
}
```

5. 浏览器打开 PUBLIC_ORIGIN，使用 admin 登录，从左侧管理后台添加成员。Windows 用户打开客户端并连接同一地址。服务健康检查地址为 /healthz。

## 升级与自动 SQL 迁移

升级前备份专用数据库和 Docker 卷 `lanchat-data`，保留旧镜像。将新版部署包解压到单独目录，核对配置变更，在原 Compose 项目目录载入新镜像并更新 Compose 配置，保留原有 .env 和数据卷。

```sh
(cd /path/to/new && sha256sum -c SHA256SUMS && docker load -i "lanchat-v$(cat VERSION)-linux-amd64.tar.gz")
docker compose up -d --force-recreate
docker compose logs --tail=100 lanchat
```

- SQL 编译进服务端。在 `migrations/` 下新增如 `0006_next_change.sql` 的四位递增编号脚本，采用 UTF-8、LF 换行。支持多条 MySQL 语句，不支持命令行客户端的 DELIMITER、SOURCE 等指令。不要修改、删除或在历史版本间插入已发布脚本。
- 每次启动先用 MySQL 命名锁串行执行检查。逐项比较 `lanchat_migrations` 中的文件名、SHA-256 和完成时间，只执行新增脚本，再开放 HTTP 服务。可用以下查询审计。

```sql
SELECT name, checksum, started_at, applied_at
FROM lanchat_migrations ORDER BY name;
```

- MySQL 部分 DDL 会隐式提交。脚本执行前写入开始记录，成功后写入完成时间。若中断、校验不一致或程序版本落后，服务会拒绝启动。先停容器并检查日志。推荐恢复升级前备份和对应镜像再处理问题，勿直接删除历史记录或假定 DDL 自动回滚。未使用本迁移系统管理的旧库不能按表名自动推断版本。
- 图片保存在 /data/images，MySQL 保存消息和图片索引。恢复时使用同一时间点的数据库和图片卷。普通文件只存在发送者设备，服务端没有副本。

## 验收与限制

- 账号 A 给 B 发送文字，B 未打开会话时显示未读。B 将会话置于前台并看到消息后 A 收到已读回执。已读状态按接收人和消息保存，表示已展示，不能证明本人阅读。点击图片可预览原图，支持 PNG、JPEG、GIF，单张最大 10 MiB 和 3200 万像素。
- 通过回形针选择文件，服务器只接收文件名、大小和会话信息，下载时用 WebRTC 分块直传。双方需允许点对点网络连接。没有公网 STUN、TURN、服务器中转、离线缓存或断点续传。跨 VLAN 或终端隔离可能导致连接失败。
- **原发送窗口必须保持打开**。关闭、刷新、退出登录、原文件失效后，需要重新发送。在线状态表示账号在线，不保证原分享仍存在。支持直接写盘时使用系统文件选择器，否则只接收 128 MiB 以内的文件。接收端检查传输长度，取消后重新下载。
- 建议在实际内网分别测试 Windows 互传、网页互传和两端互传，包括跨网段场景。对比源文件和下载文件的 SHA-256，验证非会话成员无法查看图片或下载文件。
- 管理页面展示进程 CPU（每核 100%）、RSS、容器非回环接口累计收发量、图片字节数、MySQL 表和索引估算、用户与连接数。流量取自容器网络命名空间，使用 host 网络会包含宿主机流量。共享数据库和 Redis 的其他负载不计入资源统计。
- 暂未提供远程控制。
