# 证枢 SSL 平台

用一个 Go 二进制管理 Let's Encrypt 证书：申请、替换服务器上的旧证书，然后重启 Nginx。Vue 3 管理台被打包进同一个文件。

## 目录

```text
cmd/server/main.go                 只调用 app.Run()
internal/app                       组合根、迁移和初始化
internal/platform                  配置、数据库、日志、认证、HTTP
internal/modules/datasource        ACME 账户、DNS 与 Nginx 目标
internal/modules/acme              ACME 注册与 DNS-01 适配
internal/modules/certificate       证书、流水线和仪表盘
internal/modules/monitor           公网 HTTPS 证书检查与到期提醒
internal/modules/notify            企业微信、钉钉、Webhook 和邮件通知
internal/modules/remote            SSH 服务器管理与远程 Nginx 部署
internal/modules/task              签发任务
internal/modules/schedule          Cron 续期
internal/modules/query             白名单通用查询
internal/modules/process           nginx / systemctl / service 白名单
web                                Vue 源码与嵌入的 dist
configs                            application.yaml 与 dev/pro
scripts                            多平台构建和 Linux 安装
```

## Fx 模块

`cmd/server/main.go` 调用 `app.Run()`。启动顺序是配置校验、迁移与初始化、调度器，然后 HTTP 开始监听。构造函数不迁移数据、也不启动后台循环。业务入口是各模块的 Resource：一个请求进，一个 `Response` 或 `PageResponse` 出。

## 数据库

SQLite 文件默认是 `data/sslplatform.db`，权限 `0600`。启动时自动迁移这些表：

| 表 | 用途 |
| --- | --- |
| tenants, users, roles, permissions, user_roles, role_permissions | 租户和 RBAC |
| datasources | `acme` 账户（可绑定云厂商 DNS）或 `nginx` 部署目标 |
| certificates, etl_jobs | 证书申请和签发流水线 |
| tasks | 每次执行的阶段和结果 |
| schedules | 续期计划 |
| monitors | HTTPS 监控配置和最近一次检查结果 |
| channels, deliveries | 通知渠道及待投递事件 |
| versions | 证书历史版本和加密私钥 |
| remote_servers | 远程站点、SSH 指纹和加密密钥 |
| entries | 操作审计和通知发送结果 |
| login_logs | 按租户隔离的账号登录记录 |

证书私钥不会出现在列表、详情和通用查询中。下载和部署会使用解密后的私钥。Nginx 证书目录中按域名写入权限为 `0600` 的私钥文件。

首次启动会创建租户 `default`、角色 `admin` / `operator` / `viewer`，以及管理员。默认账号 `admin`，密码来自 `SSL_ADMIN_PASSWORD`，未设置时是 `Admin@123456`。请立刻修改。

## RBAC 角色权限

1. 在「系统管理 → 角色权限」新建角色，填写唯一编码、名称及说明。新角色起初没有业务权限。按模块或操作码搜索，勾选所需权限后保存。模块内的全选仅影响当前搜索结果。
2. 在「用户管理 → 分配角色」选择一个或多个角色，展开查看合并后的有效权限。移除某个角色时，其他角色授予的相同权限仍会保留。
3. 例如，只查看任务的账号可单独授予 `task:list`。登录会进入首个有权限的页面。没有菜单权限时显示提示，仍可修改密码和退出。接口每次请求重新检查权限，页面切换或刷新时同步菜单。
4. 管理角色通常需要 `role:list`、`role:permissionList` 和 `role:grant`。创建、编辑、删除有独立权限。分配角色需要 `user:assignRole`，管理台还需要 `user:list` 和 `role:list`。创建用户时若同时指定角色也需要分配权限。
5. 管理员始终拥有本租户的全部权限。内置角色和仍有成员的角色无法删除。保留至少一名启用的管理员。手动修改运维或只读角色的权限后，后续启动不再自动补充默认权限。自定义角色也不会自动获得新权限。
6. 非管理员只能管理本人权限范围内的账号和角色。通用查询需要对应的 `query` 权限及目标资源的列表权限，例如查询证书列表需要 `query:list` 和 `certificate:list`。角色授权与用户角色分配会写入操作审计。

## HTTPS 监控

在「证书管理 → HTTPS 监控」添加你管理的完整公网域名，例如 `www.example.com`。不需要先在平台签发证书。管理员和运维可以配置、暂停、删除和立即检查，查看者只能读取结果。删除监控不会删除证书。

- 启用后进入待检查队列。服务启动时和运行中每 15 秒调度到期项，每轮最多 20 项，最多同时检查 4 项。默认每 60 分钟检查一次，可设 5–1440 分钟。
- 服务需要 DNS 解析、出站 TCP 443 和可信系统根证书。拒绝 IP、通配符、内网及特殊地址。使用域名进行 SNI 和证书验证，仅建立 TLS 1.2 及以上连接，不发送 HTTP 请求。多个地址取首个完成握手的站点证书。
- 监控页面显示最近结果。默认提前 30 天标记即将到期，可设 1–365 天。检查失败时查看失败原因。可通过通知渠道发送提醒。检查不会触发续期或部署。总览原有的证书到期提醒仍统计平台管理的证书。

## 通知渠道

1. 管理员进入「系统管理 → 通知渠道」，新增一个或多个渠道。自定义角色需要 `notification:manage` 权限，此权限允许修改通知目标和发送测试消息。
2. 保存后点击「测试」并确认。即使渠道已停用，手动测试也会向保存的目标发送一条真实消息。点击「刷新」查看最近投递结果。
3. 在「证书管理 → HTTPS 监控」启用监控。初次正常不发通知。首次发现即将到期、已过期、检查失败，异常状态变化，以及异常恢复正常时，系统向当前租户已启用的渠道发送消息。通知渠道不会补发配置前的事件。登录日志不参与通知。

| 类型 | 配置 |
| --- | --- |
| 企业微信 | 群机器人完整 HTTPS Webhook 地址，保留 `key` 参数。 |
| 钉钉 | 自定义机器人 HTTPS 地址，保留 `access_token`。支持 HMAC-SHA256 加签，使用关键词校验时添加“证枢”。 |
| 自定义 Webhook | 使用公网域名的 HTTPS 443 地址。接收 JSON POST，返回 2xx 表示成功，不跟随重定向。 |
| 邮件 | 公网 SMTP 域名、账号、密码或授权码、发件邮箱和最多 20 个英文逗号分隔的收件邮箱。使用 465 隐式 TLS 或 587 STARTTLS，服务端需支持 AUTH PLAIN。 |

自定义 Webhook 请求体示例

```json
{"host":"www.example.com","status":"warning","message":"","notAfter":"2027-01-15T00:00:00Z","checkedAt":"2027-01-01T00:00:00Z"}
```

状态值为 `warning`、`expired`、`error`、`healthy`（恢复）或 `test`。时间使用 RFC 3339，无法取得证书时 `notAfter` 为空值。投递失败后分别等待 1 分钟、5 分钟重试，最多投递 3 次。新状态取代尚未发送的旧状态。接收端应能处理网络超时或进程重启产生的重复消息。

**备份与迁移**　首次保存渠道时，在 SQLite 文件旁生成权限为 0600 的 `<数据库文件名>.notify-key`。完整 URL、加签密钥和邮件密码使用 AES-256-GCM 加密，页面不回显。请单独安全备份密钥，恢复数据库时把对应密钥放回相同的相对位置。丢失密钥后无法解密已有凭据。保留原连接时，编辑渠道可留空凭据。更改 SMTP 主机、端口或账号时需重新输入授权码。

## 登录日志

在「系统管理 → 登录日志」按用户名、结果、起止日期筛选本租户的账号登录记录。仅管理员默认拥有 `loginLog:list`。来源 IP 取自 Gin 的可信代理配置，客户端信息由浏览器提供。记录包含登录时间、账号、结果和分类原因，不保存密码及登录令牌。未知账号、无效请求及认证前被限流的请求无法归属到已认证的租户账号，不进入该列表。日志从升级后开始累积，当前无自动清理策略。

## 自动续期、导入与版本

- 新建 ACME 证书时开启自动续期，会同时创建流水线和每天 03:15 的计划，使用服务进程所在时区。调度器每 30 秒刷新。尚未签发的证书也可能在首次调度时申请。升级至 0004 时，为已有材料、已开启自动续期且有流水线的证书补建缺失计划。已有计划保持原样。
- 在「自动化 → 定时调度」调整运行时间或暂停计划。调度任务在准备或签发阶段失败，约 5 分钟后首次重试，仍失败再等 30 分钟。关闭调度或已有更新任务会取消对应重试。部署失败后可直接部署刚签发的版本。
- 在「证书列表 → 导入证书」上传 PEM 格式的站点证书、证书链和未加密私钥，也可以上传 PFX/P12 或单站点 ZIP。每个文件最多 2 MiB。证书必须在有效期内，带有 DNS 域名并匹配私钥。导入时会检查已提供的链，但只有部署后 TLS 验证才检查系统信任链。导入证书不通过 ACME 续期。
- 「更新证书」要求域名列表与原导入版本一致。「版本」支持下载 Nginx 包、恢复同一证书的未过期版本。回滚只改变平台保存的当前版本，确认后另行部署。删除证书会一并删除其历史版本。

## 操作审计和通知

「系统管理 → 操作审计」记录当前租户已认证的管理操作、敏感下载和权限拒绝，包含操作人、接口、提交的对象编号、来源 IP、时间和结果。异步任务的审计成功表示请求已受理，最终结果查看「任务记录」。默认仅管理员可查看审计和发送记录，权限分别为 `audit:list` 和 `delivery:list`。

申请、续期和部署任务失败时，向本租户启用的渠道投递 `issue_failed`、`renew_failed` 或 `deploy_failed` 事件。「发送记录」展示测试、首次发送和重试的结果，可按目标、渠道、事件和结果查询。队列和审计保存在 SQLite 中。

## Nginx 验证与远程部署

本机 Nginx 数据源可填写「验证域名」。正常写入并重载后，服务通过本机 `127.0.0.1:443` 发起 TLS 握手，用该域名发送 SNI，检查系统信任链、域名、有效期和实际叶证书。验证失败会恢复旧文件并尝试重新加载。演练模式跳过重载和验证。此检查覆盖目标机上的 Nginx，公网入口、CDN 和负载均衡后的证书可另外配置 HTTPS 监控。

远程部署由管理员在「服务器管理」手动触发。仅将 `remote:manage` 授予可向外部服务器分发本租户私钥的人员。

1. 目标机安装同一版本的二进制到 `/usr/local/bin/sslplatform`，确保部署账号可运行 `nginx -t`、`nginx -s reload` 和写入指定目录。事先配置 Nginx 使用 `站点域名.pem` 与 `站点域名.key`，并在本机 443 端口提供服务。
2. 为每个站点使用专用 SSH 密钥。将下方示例中的域名、目录和公钥替换为实际值，在目标账号的 `authorized_keys` 中限制命令和转发。目录和程序路径由目标机管理员指定。

```text
restrict,command="/usr/bin/env PATH=/usr/sbin:/usr/bin:/sbin:/bin SSL_RECEIVE_HOST=www.example.com SSL_RECEIVE_DIR=/etc/nginx/certs /usr/local/bin/sslplatform receive-nginx" ssh-ed25519 REPLACE_WITH_PUBLIC_KEY
```

3. 从目标机可信控制台通过 `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` 等方式核对实际协商的主机指纹。在管理台填写公网 IP、SSH 端口、用户、站点、SHA256 主机指纹和专用私钥。更改连接参数需重新输入私钥。
4. 「测试」仅验证 SSH 身份。选择「部署」后，证书与私钥通过 SSH 标准输入发送。接收端要求站点一致，强制检查 Nginx 配置并执行重载和 TLS 验证。仅收到成功回执且退出码为零才显示成功。连接中断时需到目标机核实实际结果。

## 数据库加密、备份与恢复

本版本按单实例 SQLite 运行。服务重启后会把未完成的任务标为中断，请勿让多个服务进程共用一个库。升级前停服并保存一致的数据库副本和密钥。首次升级会将证书私钥和数据源配置迁移为 AES-256-GCM 密文。历史版本私钥和 SSH 私钥也用此方式存储。旧备份和旧数据库日志可能包含明文，应按敏感数据保管。

启动后生成当天快照，此后每小时检查，按服务本地日期保留最近 7 份。目录为 `<数据库路径>.backups`，文件名为 `sslgo-YYYY-MM-DD.db`。快照通过 SQLite 完整性检查后才会发布。备份错误写入服务日志。请另存异机副本，**单独安全保管对应的 .material-key 和启用通知后生成的 .notify-key**。数据库备份不含这些密钥、已部署的 Nginx 文件和服务配置。

停服后执行离线恢复，使用新路径以便保留现有库。下例假设已将密钥从安全备份取回到受限目录。将日期、路径及密钥文件名替换为实际值。

```sh
./sslplatform restore-backup data/sslplatform.db.backups/sslgo-YYYY-MM-DD.db data/restored.db
install -m 600 /secure/sslplatform.db.material-key data/restored.db.material-key
# 备份中包含通知渠道时还需执行下一行
install -m 600 /secure/sslplatform.db.notify-key data/restored.db.notify-key
SSL_DATABASE_PATH="$PWD/data/restored.db" ./sslplatform
```

恢复命令会拒绝损坏的快照或已存在的目标库。恢复启动时会继续运行计划和待发送通知，演练时应隔离外部网络。确认健康检查、证书、调度和通知渠道后，再将服务配置持久切换到恢复路径。

## 签发流水线

一次执行是 `y = f(x)`：

1. **Extract**：按登录态里的租户读取证书、ACME 账户和 Nginx 目标。未进入续期窗口则停止。
2. **Transform**：按验证方式申请证书。`http-01` 把挑战文件写到 Nginx webroot。`dns-01` 调用 ACME 账户绑定的云厂商 DNS，写入 `_acme-challenge` TXT 记录，因此可以签发通配符。
3. **Load**：仅在需要部署时执行。按主域名覆盖证书目录里已有的 `域名.pem` 和 `域名.key`（`*.nbsaas.com` 对应 `nbsaas.com.pem` 与 `nbsaas.com.key`），执行 `nginx -t`，再重启或重载 Nginx。不会修改 Nginx 配置文件。检测失败会恢复旧文件。只申请时流水线在 Transform 结束，状态为 `issued`，不写证书目录，也不重启 Nginx。

默认动作是重启。`signal` 模式执行 `nginx -s quit` 后再启动；`systemd` 模式执行 `systemctl restart nginx`。只允许 `nginx`、`systemctl`、`service`，参数按数组传递，不经过 shell。

证书可以不绑定 Nginx。DNS-01 创建时省略 `nginxDataSourceId` 即可单独申请，适合先拿到证书再自行安装。HTTP-01 仍需要 Nginx 的 webroot 完成验证，但可以只申请、不立刻重启。

- `POST /api/v1/certificate/apply`：只向 ACME 申请。
- `POST /api/v1/certificate/issue`：申请并部署，证书必须已绑定 Nginx。
- `POST /api/v1/certificate/download`：按 `nginx`、`httpd` 或 `iis` 打包已申请的证书。
- `POST /api/v1/certificate/deploy`：把已申请的材料写入 Nginx 并重启。库里没有材料时，沿用磁盘上的证书文件只做重启。

调度续期时，没绑定 Nginx 的证书只会重新申请。`POST /api/v1/etlJob/execute` 可以传 `deploy: false`；省略时，已绑定 Nginx 就部署，否则只申请。

HTTP-01 在签发前必须能通过 80 端口提供 `webroot/.well-known/acme-challenge/`。通配符只能使用 DNS-01，并且 ACME 账户要先绑定云厂商 DNS。

创建 ACME 数据源时会生成账户私钥。可以立刻向证书机构注册，也可以稍后调用 `POST /api/v1/datasource/register`。ZeroSSL、Google Trust Services 和 SSL.com 需要外部账号绑定（EAB）。支持的 DNS 包括阿里云、腾讯云 DNS、DNSPod Token、华为云、百度智能云、火山引擎、Amazon Route 53、Azure DNS、Google Cloud DNS、Cloudflare 和 DigitalOcean。`POST /api/v1/datasource/catalog` 返回机构和凭证字段。密钥不会出现在接口响应里，更新时留空表示保留原值。

默认 ACME 目录是 Let's Encrypt 测试环境。生产目录是 `https://acme-v02.api.letsencrypt.org/directory`。DNS-01 会等待解析生效，耗时通常长于 HTTP-01。

## 证书下载

证书列表返回 `notAfter` 和 `daysRemaining`。已签发的证书可以下载三种压缩包：

| format | 内容 |
| --- | --- |
| `nginx` | `域名.pem`、`域名.key`，以及一份仅供对照的 `nginx.conf`。`*.nbsaas.com` 写成 `nbsaas.com.pem` 和 `nbsaas.com.key`。自动部署不会把这份配置写到服务器上 |
| `httpd` | `server.crt`、`server.key`、`chain.crt`、`httpd.conf`。没有中间证书时省略证书链 |
| `iis` | `certificate.pfx`、`iis.txt`。请求体要带 8 到 64 位 `password`，PFX 使用 IIS 可导入的传统 PKCS#12 |

`apache` 与 `httpd` 相同。尚未签发时下载会返回 400。

## 接口

全部业务接口都是 `POST /api/v1/{resource}/{action}`，请求和响应为 JSON。

```json
{ "code": 200, "msg": "success", "data": {} }
```

分页：

```json
{ "code": 200, "msg": "success", "data": [], "page": 1, "size": 20, "total": 100, "responseType": "page" }
```

通用查询接受 `certificate`、`etlJob`、`task`、`datasource`、`user`、`schedule`、`role`，以及 `pageETLJob` 这类别名：

- `POST /api/v1/query/search`
- `POST /api/v1/query/list`
- `POST /api/v1/query/one`

`POST /api/v1/system/catalog` 返回资源、动作和字段说明。请求体里出现 `tenantId` 会被拒绝，租户只从 JWT 解析。

## 前端与 embed

在 GoLand 中可以直接运行 `cmd/server/main.go`。没有生成 `web/dist/index.html` 时，后端 API 仍然可用，浏览器会显示内置的前端构建指引。要显示完整管理台，请在项目根目录执行以下命令，然后重新编译运行 Go 程序。

```sh
npm --prefix web ci
npm --prefix web run build
```

开发时也可以在安装依赖后运行 `npm --prefix web run dev`，打开 Vite 输出的本地地址。开发服务器默认把 `/api` 代理到 `http://127.0.0.1:8080`。

`web` 目录嵌入 `dist`。Gin 托管静态文件，未知的页面路径回退到 `index.html`，因此 Vue Router 的 history 模式可用。缺失的 JS、CSS 和图片返回 404。`/api` 只接受 POST。`GET /health/live` 与 `GET /health/ready` 返回真实的 200 或 503。

```sh
make build
./sslplatform
```

浏览器打开 `http://127.0.0.1:8080`。

## SQLite 初始化

配置见 `configs/application.yaml`。`APP_PROFILE=dev` 或 `pro` 会再加载对应文件，文件缺失则启动失败。环境变量和命令行在文件之后生效。旧的 `SSL_CONFIG` 仍可指向单独的配置文件。常用变量：

| 变量 | 含义 |
| --- | --- |
| `SSL_DATABASE_PATH` | SQLite 路径 |
| `SSL_JWT_SECRET` | 至少 16 位的签名密钥 |
| `SSL_ADMIN_USER` / `SSL_ADMIN_PASSWORD` | 初始管理员，只在空库生效 |
| `SSL_ACME_DIRECTORY` | 默认 ACME 目录 |
| `SSL_BOOTSTRAP_NGINX` | 为 `true` 时写入容器内的 ACME 和 Nginx 数据源 |

## Docker

```sh
docker compose up --build
```

容器内同时运行 Nginx 和平台。80 端口提供 HTTP-01 目录，8080 是控制台。初始化后的 Nginx 数据源指向：

- 程序 `/usr/sbin/nginx`
- webroot `/var/www/acme`
- 证书目录 `/usr/local/nginx/conf/certs`
- 动作 `restart`

把域名解析到这台机器，在页面上选择生产 ACME 目录并签发。部署只覆盖该目录中的 `域名.pem` 与 `域名.key`，例如 `nbsaas.com.pem` 和 `nbsaas.com.key`，然后重启 Nginx。Nginx 配置需要事先写好这两个文件的路径，平台不会改配置。

## 各平台发布

从 Git 工作区执行构建，需 Git、Go 1.24.6 或更高版本、与 Vite 兼容的 Node.js 和 npm。Windows 可使用 CMD 入口，两个入口都支持指定目标和版本。

```bat
scripts\build-platforms.cmd
scripts\build-platforms.cmd -Version 1.2.0 -Platform linux/amd64,windows/amd64
```

Linux CI 使用 PowerShell 7。以下命令生成 Windows amd64、Linux amd64 和 Linux arm64 三个平台的发布包。

```sh
pwsh -NoProfile -File scripts/build-platforms.ps1
(cd release && sha256sum -c SHA256SUMS.txt)
```

脚本按锁文件安装依赖，执行 Web 工程的检查、测试和构建，再复用同一份前端产物交叉编译。当前启用 `web/`，若有 `web-admin/` 也会执行。默认版本取当前 Git 提交的前 12 位。用 `-Output` 改变发布目录，使用 `-SkipZip` 时在新目录生成解压布局，已有同名目录会阻止覆盖。

每个 ZIP 顶层包含程序、三份 `configs/` 模板、`VERSION.txt` 和 `SHA256SUMS.txt`。配置来源为 HEAD 中的模板，会移除密码与 JWT 密钥字段。数据库迁移编译在程序中。Linux 包附带安装脚本和运行脚本，Windows 包附带 `start.cmd`。分发前应核对可信来源提供的包校验值。

## Linux 运行与安装

解压到独立目录并以同一账号管理。直接运行前通过环境设置 `SSL_JWT_SECRET` 和 `SSL_ADMIN_PASSWORD`，重启时保持 JWT 密钥一致。源码目录执行 `make build` 后可用 `sh scripts/sslplatform.sh start`。

```sh
sha256sum -c SHA256SUMS.txt
chmod +x sslplatform
./sslplatform --version
APP_PROFILE=pro ./sslplatform --check-config
sh sslplatform.sh start
sh sslplatform.sh status
curl -fsS http://127.0.0.1:8080/health/ready
sh sslplatform.sh logs
sh sslplatform.sh restart
sh sslplatform.sh stop
```

`status` 运行中返回 0，停止时返回 3。无参数或参数错误返回 2。独立模式使用 Linux /proc、flock 和 `run/sslplatform.pid`。停止等待最多 30 秒，超时保留记录并中止重启。日志追加到 `logs/sslplatform.log`，建议用 logrotate 按 50 MiB 轮转，保留 7 份并启用 copytruncate。`logs` 从最近 100 行开始跟踪，Ctrl+C 只退出查看。

安装到使用 systemd 的主机时，在可信的解压目录执行下列命令。首次安装会先以原账号停止该目录的独立实例。安装不会自动迁移解压目录的本地数据，如需沿用，请先按备份恢复流程迁移数据库和配套密钥。

```sh
sudo sh install-linux.sh --addr 127.0.0.1:8080
sudo sh /opt/sslplatform/sslplatform.sh status
sudo sh /opt/sslplatform/sslplatform.sh logs
```

服务默认以专用账号 `sslplatform` 和 `pro` 环境运行。程序和管理入口位于 `/opt/sslplatform`，配置在其 `configs/` 下，数据在 `/var/lib/sslplatform`。初次安装生成的管理员密码和 JWT 密钥保存在权限为 0600 的 `configs/sslplatform.env` 中。首次登录后修改密码。按实际需要单独授予 Nginx 目录写入和重载权限。安装后的五个运行命令使用 systemctl 和 journalctl。

更新前保存一致的数据库、密钥与配置备份。解压新包到新目录，执行 `sudo sh install-linux.sh`。已有配置会保留，监听地址以环境文件中的 `SSL_SERVER_ADDR` 为准。旧版 root 服务升级时将原 `/etc/sslplatform` 配置复制到新位置，并把原数据目录的所有者改为专用账号。检查旧配置中使用的绝对路径和权限。安装器检查服务状态及 `/health/ready` 的 HTTP 200，失败时返回非零。旧程序和 Unit 的恢复步骤见 `/opt/sslplatform/backups/*/RESTORE.txt`。回切前必须验证数据库兼容性。

源码目录可使用 `sudo sh scripts/install-linux.sh --bin ./sslplatform`，或在构建好 Web 后使用 `--build`。从发布包执行 `sudo sh install-linux.sh uninstall` 保留配置、备份和数据。仅在确认要清除整个安装目录和数据目录时追加 `--purge`。

## 测试

前端产物 `web/dist/` 不纳入 Git。直接运行 Go 测试无需 Node.js。使用 `make test` 可自动补建缺失的前端资源。

```sh
go vet ./...
go test ./...
go test -race ./...
(cd web && node --test src/*.test.js && npm run build)
```

集成测试使用内存签发器替换真实 ACME，并检查证书文件、Nginx 重启参数、RBAC、租户隔离和 SPA。

## 开源协议

本项目采用 [MIT License](LICENSE)。
