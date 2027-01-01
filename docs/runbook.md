# 运维手册

面向部署在 `43.248.184.131` 的 `devour-authd`。所有路径以服务器为准，本地开发见第 9 节。

## 1. 环境

| 项 | 值 |
|---|---|
| 入口 | `http://43.248.184.131:6760`（同源，无域名 / TLS） |
| 服务器 | `43.248.184.131` |
| 监听 | `0.0.0.0:6760` |
| 程序 | `/opt/devour-auth/devour-authd` |
| 数据 | `/var/lib/devour/app.db` |
| 备份 | `/var/backups/devour/` |
| 静态前端 | 已 embed 进二进制，无独立目录 |
| 运行用户 | `devour`（无登录 shell） |

首次部署前确认：

| 项 | 结果 |
|---|---|
| 架构 | `x86_64`，交叉编译目标 amd64 |
| 6760 | 对外放行（云防火墙 / 安全组 TCP 6760） |
| Go 运行时 | 不需要，服务器只接收交叉编译好的二进制 |

复核命令：

```bash
uname -m
ss -lntp | grep 6760
```

## 2. 首次部署

### 2.1 用户与目录

```bash
useradd -r -s /usr/sbin/nologin devour
install -d -o devour -g devour -m 700 /var/lib/devour /var/backups/devour
install -d -m 755 /opt/devour-auth
```

### 2.2 安装二进制

本地构建后上传：

```bash
make build-linux-amd64        # 或 build-linux-arm64
scp bin/devour-authd root@43.248.184.131:/opt/devour-auth/devour-authd
ssh root@43.248.184.131 'chmod 755 /opt/devour-auth/devour-authd'
```

### 2.3 环境变量

`/etc/devour-authd.env`，权限 `600`，属主 `root`：

```
DEVOUR_LISTEN=0.0.0.0:6760
DEVOUR_DB=/var/lib/devour/app.db
DEVOUR_ENV=prod
DEVOUR_BASE_URL=http://43.248.184.131:6760
DEVOUR_AUDIT_KEY=/etc/devour-authd/audit_ed25519.key
# 同源部署不需要子域：四个 Host 全部留空 = hostGuard 不按 Host 限制
DEVOUR_ADMIN_HOST=
DEVOUR_AGENT_HOST=
DEVOUR_NET_HOST=
DEVOUR_UNBIND_HOST=
```

- 同源入口：管理端 `/login?role=admin`、代理端 `/login?role=agent`、解绑页 `/?role=unbind`、
  官网 `/`、查卡 `/query`；三端靠路径和 role 区分。
- cookie 按请求 scheme 分支：HTTPS（含本机反代 `X-Forwarded-Proto: https`）才用 `__Host-` 前缀 + `Secure`；
  纯 HTTP 直连用普通 cookie 名且不带 `Secure`。否则浏览器会拒收，登录态直接坏。
- 审计私钥首次启动自动生成（0600，64 字节 Ed25519），也可靠 `DEVOUR_AUDIT_KEY` 指定路径。
- 尚未实现：管理 IP 白名单、日志级别开关。

**密钥与 `.env` 永不入库。** 仓库只保留 `.env.example`。

### 2.4 systemd

`/etc/systemd/system/devour-authd.service`：

```ini
[Unit]
Description=Devour Auth
After=network.target

[Service]
Type=simple
User=devour
Group=devour
EnvironmentFile=/etc/devour-authd.env
ExecStart=/opt/devour-auth/devour-authd
Restart=always
RestartSec=3
LimitNOFILE=65535
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ReadWritePaths=/var/lib/devour /var/backups/devour
ProtectHome=true

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload
systemctl enable --now devour-authd
```

### 2.5 初始管理员

```bash
printf '%s\n' '新密码' | \
  sudo -u devour /opt/devour-auth/devour-authd init-admin
```

密码至少 12 位，直接从 stdin 读取；后台不生成随机密码、TOTP 或恢复码。

### 2.5.1 改管理员账号

密码从 stdin 读（不进 shell 历史），会同时吊销该账号全部旧会话并写审计：

```bash
echo '新密码' | DEVOUR_DB=/var/lib/devour/app.db \
  /opt/devour-auth/devour-authd reset-admin 新用户名
```

只允许在只有一个管理员时直接改；有多个会要求先指定。

### 2.6 直连监听与防火墙

不再使用 nginx：服务直接监听 `0.0.0.0:6760`，浏览器访问 `http://43.248.184.131:6760`。

- 云厂商安全组 / 防火墙放行入站 TCP 6760。
- 服务器本机防火墙（若开启 firewalld / ufw）同样放行：

```bash
firewall-cmd --add-port=6760/tcp --permanent && firewall-cmd --reload   # firewalld
ufw allow 6760/tcp                                                       # ufw
```

- 不需要证书、不需要 80/443。
- 旧 nginx 站点若还在，先停掉，避免它继续占用 80/443 或反代旧域名：

```bash
rm -f /etc/nginx/sites-enabled/devour-auth /etc/nginx/sites-enabled/devour-unbind
nginx -t && systemctl reload nginx
```

### 2.7 TLS（可选，当前未启用）

当前部署是 HTTP 直连，明文传输。若要在公网长期暴露，可在前面加一层 TLS 反代（nginx / caddy），
并把 `X-Forwarded-Proto: https` 传给服务端；cookie 会自动切回 `__Host-` + Secure，无需改代码。
原先 nginx 加的 HSTS / X-Frame-Options / CSP 也要在反代层补回。

## 3. 日常发布

```bash
make check            # fmt + lint + 单测 + 前端类型检查
make deploy HOST=root@43.248.184.131
```

`deploy.sh` 做的事：

1. 本地交叉编译（按 `TARGET_ARCH`，默认当前机器架构）。
2. `rsync` 到 `/opt/devour-auth/devour-authd.new`。
3. 远端 `mv` 当前二进制为 `devour-authd.prev`。
4. 替换、`systemctl restart`。
5. `curl -fsS http://127.0.0.1:6760/healthz`，失败自动回滚并退出非零。

### 热更新存储

1. 准备独立雨云 ROS 公开读桶，允许管理站点跨域 `PUT`、`Content-Type`。只给
   `devour-updates/staging/` 设置一天过期，清除进程重启、放弃上传等留下的临时包。
   发布区 `devour-updates/objects/` 不能自动过期。
2. 将 `.env.example` 中五个 `DEVOUR_ROS_*` 配置项放到 root 专属的
   `EnvironmentFile`（0600）。使用 HTTPS S3 源站根地址，不含桶名，使用桶级密钥，
   不传控制台 PAT。用相同环境运行 `devour-authd check-ros`，在两个前缀分别写入、
   授权回读、验证匿名读取相同内容、确认匿名写入/删除被拒并清理探针。检查首页、
   管理登录页和静态资源后再上线。
3. 后台通过 `/admin/api/update-releases/prepare` 取得 10 分钟有效的临时 PUT 地址，
   直传后向原发布接口提交 `upload_id` 和表单。服务重启或超时后重新上传。
   原 multipart 上传仍兼容，校验时使用 `DEVOUR_UPDATE_DIR` 临时文件，代理上限至少 70 MB。
   云端异常会拒绝新发布，不降级本地存储。下载仍经验证服务器，保留设备权限校验。
4. 所有 ROS 配置均为空才使用本地模式。原本地包默认保留在数据库旁的 `updates/`，
   独立备份数据库、本地文件和云端对象。回退到不支持 ROS 的旧程序前，先停用云端发布，
   确认有可用本地版本。已有云端包时不能直接换桶或清空配置。

真实桶联调使用隔离数据库和模拟 ELF，显式设置 `DEVOUR_ROS_TEST=1`、
`DEVOUR_ROS_TEST_ORIGIN` 为管理站点来源并运行 `go test -count=1 -run TestROSIntegration ./internal/httpapi`。

**不做自动 CD。** 只有本地验证通过才手动部署。

## 4. 回滚

```bash
ssh root@43.248.184.131 '
  systemctl stop devour-authd
  cp /opt/devour-auth/devour-authd.prev /opt/devour-auth/devour-authd
  systemctl start devour-authd
  curl -fsS http://127.0.0.1:6760/healthz
'
```

数据库迁移只向前兼容：新版本加了列/表，回滚旧二进制不会崩，但旧版本不会使用新字段。
涉及删列或改语义的迁移必须拆成两个版本发布。

## 5. 备份与恢复

### 5.1 自动备份

`deploy/backup.sh` 安装在 `/opt/devour-auth/backup.sh`，由 `devour-backup.timer` 每小时执行：

- 走 SQLite 在线备份 API 导出（不直接拷 WAL 中间态）
- GPG 加密，收件人 `devour-backup`；公钥在服务器 `/etc/devour-authd/backup-public.asc`
- 保留 14 天（`find -mtime +14`）

**私钥不在应用服务器上。** 私钥 `devour-backup-private.asc` 只在运维本地（当前
`/root/devour-backup-private.asc`，0600），务必另存到离线介质：丢了就解不开任何备份。

首次部署生成密钥（在一台有 gpg 的机器上）：

```bash
export GNUPGHOME=/root/.gnupg-backup
gpg --batch --passphrase '' --quick-gen-key 'devour-backup <backup@devour.local>' rsa2048 encr 0
gpg --armor --export-secret-keys devour-backup > devour-backup-private.asc   # 带走，不要留在服务器
gpg --armor --export devour-backup > /etc/devour-authd/backup-public.asc
```

### 5.2 恢复

```bash
systemctl stop devour-authd
gpg --batch -d /var/backups/devour/app-2026112716.db.gpg > /var/lib/devour/app.db
chown devour:devour /var/lib/devour/app.db
chmod 600 /var/lib/devour/app.db
systemctl start devour-authd
```

恢复后进入后台跑一次「审计校验」，确认链完整。

### 5.3 异地

服务器每小时生成加密备份，开发机每 30 分钟用 `scp` 拉一份到 `/root/devour-backups/`：

- 脚本：`/root/backup-pull.sh`（源 `root@43.248.184.131:/var/backups/devour/`）
- 日志：`/var/log/devour-backup-pull.log`

开发机没有 systemd/cron，脚本是常驻循环，**重启后需要手动拉起**：

```bash
setsid nohup /root/backup-pull.sh >/dev/null 2>&1 < /dev/null &
```

这只保证「服务器整机挂了还有一份」。要抵御开发机一起丢，把
`/root/devour-backups/` 与私钥 `/root/devour-backup-private.asc` 再同步到离线介质或对象存储
（两者一起丢等于备份不可用）。

## 6. 审计链

- 进程内每天 00:05 对链尾签名写入 `audit_anchor`；`devour-authd anchor` 可手动补锚（幂等）。
- 私钥默认 `data/audit_ed25519.key`，生产用 `DEVOUR_AUDIT_KEY` 指到
  `/etc/devour-authd/offline-ed25519.key`（0600，首次启动自动生成，不入库不入仓库）。
- 校验：`DEVOUR_DB=... DEVOUR_AUDIT_KEY=... devour-authd verify-audit`
  （重算整链 + 校验每个锚点签名与其指向的链尾记录）。
- 断链处理：立即导出当前 audit_log 与 anchor，停止写入，排查是谁有写权限。
- 私钥单独备份，泄露即轮换。

## 6.1 代理账单

每月 1 日汇总上月出卡流水：

```bash
sudo -u devour env DEVOUR_DB=/var/lib/devour/app.db \
  /opt/devour-auth/devour-authd bills          # 不带参数 = 上月
# 指定月份：... bills 2026-11
```

生成后账单为 `open`，线下收款后管理员在后台标记 `settled`。已结算账单不会被重跑覆盖。

## 7. 密钥轮换

| 密钥 | 轮换方式 | 影响 |
|---|---|---|
| 离线票据 Ed25519 | 生成新钥，旧钥保留 7 天双签 | 无感 |
| 开放 API secret | 后台轮换，旧钥保留 24 小时 | 调用方需更新 |
| 数据库备份 GPG | 新收件人 + 重新加密历史备份 | 无 |

轮换全部写审计；后台不做 TOTP、恢复码或敏感操作二次验证。

## 8. 常见故障

| 现象 | 排查 |
|---|---|
| 连接被拒 / 页面打不开 | `systemctl status devour-authd`、`journalctl -u devour-authd -n 100`、`ss -lntp \| grep 6760`；确认云安全组放行 TCP 6760 |
| 全部登录失败 | 检查 `DEVOUR_DB` 权限、磁盘满、`sqlite3 app.db 'PRAGMA integrity_check'` |
| `database is locked` | 是否有第二个进程打开 DB；确认 WAL 与 `busy_timeout` |
| 审计链断 | 见第 6 节 |
| 在线数异常高 | 检查是否有伪造心跳；看 `sessions.last_heartbeat` 分布与 IP |
| 登录被限流误伤 | 检查应用层计数（`internal/auth/limiter.go`）；临时提高阈值需审计 |

## 9. 本地开发

```bash
make dev        # 后端 127.0.0.1:6760，SQLite ./data/app.db，自动迁移
make web        # Vite 5173，代理 /api /admin/api /open 到 6760
make seed       # 生成测试数据：卡类型、卡密、代理、权限
make test       # go test ./... + 前端 vue-tsc
```

本地全部走 HTTP，不需要域名或证书。重置环境：`rm -rf data/`。

管理员（密码直接从 stdin 输入，不生成随机密码）：

```bash
make dev-init          # 等价于 go run ./cmd/devour-authd init-admin
```

`make dev-init` 会读取密码；登录时只填用户名和密码，不要求动态码或恢复码。

### 用 Server Browser 看前端

OpenChamber 的 Server Browser 扩展默认拦截本地与私有地址，页面会显示 `Blocked: http://127.0.0.1:5173`。
在扩展目录的 `config.json` 里放行：

```bash
# ~/.config/openchamber/extensions/server-browser/config.json
{
  "chromePath": "/usr/local/bin/chrome-no-sandbox",
  "allowedOrigins": ["http://127.0.0.1:5173", "http://127.0.0.1:6760"]
}
```

改完重启扩展：`pkill -f 'server-browser/service/main.js'`，OpenChamber 会自动拉起。
缺 Chrome 时按 README 把 `chromePath` 指到本机 `chrome` 二进制。

## 10. 监控

- `GET /healthz`：进程存活 + DB 可读。
- `GET /metrics`：Prometheus 文本（在线数、登录成功率、QPS、错误码计数、DB 大小）。
- 日志：`slog` JSON 到 stdout，由 journald 收集。卡密、令牌、设备指纹不落日志。

## 11. 应急

| 场景 | 操作 |
|---|---|
| 被大规模攻击 | 后台开维护模式，防火墙 / 安全组临时封网段 |
| 某张卡被共享 | 后台封卡 + 拉黑设备指纹 |
| 代理违规 | 冻结代理（不能出卡），保留账单 |
| 密钥泄露 | 轮换对应密钥 + 吊销全部会话 |
| 数据库损坏 | 停服务 → 用最近备份恢复 → 校验审计链 |

## 解绑页（同源 `/?role=unbind`）

- 入口：`http://43.248.184.131:6760/?role=unbind`，与官网/查卡同源。
- 应用：`DEVOUR_UNBIND_HOST` 留空即可（不按 Host 限制）；页面只挂解绑路由与 `/v1/query*`。
- 不需要 DNS、证书或额外的 nginx 站点。
