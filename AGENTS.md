# AGENTS.md — Devour Auth

> 给所有接手这个仓库的 AI / 协作者。先读这一页，再读 `docs/design.md`。

## 1. 项目

| 项 | 事实 |
|---|---|
| 仓库 | 公开，AGPL-3.0 |
| 形态 | 网络验证服务端 + 管理端 + 代理端，不含客户端 |
| 语言 | Go 1.26（服务端）、TypeScript（前端） |
| 数据库 | SQLite WAL；换 Postgres 只改 `internal/store` |
| 部署 | 单二进制，systemd，监听 `0.0.0.0:6760`，IP 直连（无 nginx / TLS） |
| 入口 | 同源 `http://43.248.184.131:6760`：`/login?role=admin`、`/login?role=agent`、`/?role=unbind`、`/`、`/query` |

## 2. 硬约束

**安全**

- 不把密码学防线放在客户端假设上；所有判定以服务端为准。
- 卡密、令牌、设备指纹、密码、API secret 不得进入日志、错误信息、审计 detail。
- 密钥只从环境变量或本地文件读取，不入库、不入仓库。
- 管理端与代理端是两套独立会话域，交叉访问必须 403。
- 敏感管理操作必须 reauth（5 分钟内有效）。
- `audit_log` append-only，任何绕过触发器的写法都不接受。

**数据**

- 时间统一 Unix 秒；金额统一「分」。
- 发卡时写入 `snapshot_json`，修改卡类型不得改变已生成卡的行为。
- 扣点/扣次必须在事务内完成，且不允许扣成负数。
- 删除一律软删（`recycled`），不物理删卡密。

**代码**

- 依赖最小化。新增第三方库前说明必要性、体积、维护成本。
- 分层：`httpapi` 只做路由/鉴权/序列化，业务在 `auth/card/agent/...`，
  SQL 只在 `store`。
- 业务函数不直接读环境变量，配置从 `main` 注入。
- 所有对外错误用 `code` 枚举，不把内部错误透传。
- SQLite 单连接（`SetMaxOpenConns(1)`）：事务内只能用 `store.*Tx` 方法，
  混用 `*sql.DB` 的查询会把连接锁死（事务等连接、连接等事务）。

**前端**

- 管理端与代理端同一工程，按角色路由，接口层强制数据范围。
- 金额显示统一走格式化函数，不在页面里除以 100。
- 敏感操作二次确认只是体验，服务端校验才是防线。

## 3. 命令

```bash
make dev          # 后端 + 迁移
make web          # Vite
make test         # go test + vue-tsc
make check        # fmt + lint + test
make build        # 当前平台
make deploy HOST=root@43.248.184.131
```

## 4. 验证

声称完成前，按顺序拿证据：

1. `make check` 通过。
2. 本地跑通对应接口或页面。
3. `docs/design.md` 第 19 节的验收项，相关条目已通过。
4. 部署到服务器后 `curl /healthz` 正常，日志无新异常。

## 5. Git

- `main` 受保护，只接受 PR；PR 必须 CI（`check`）通过才能合，main 落后时先 rebase。
- 一个任务 = 一个分支 = 一个 PR。
- Conventional Commits，标题 ≤72 字符。
- 每个可验证节点推分支。
- 不提交 `.env`、`data/`、`*.db`、密钥、备份。

## 6. 状态写在哪里

| 内容 | 位置 |
|---|---|
| 设计、数据模型、协议 | `docs/design.md` |
| 部署与故障处理 | `docs/runbook.md` |
| 接口定义 | `docs/openapi.yaml` |
| 对接说明（客户端 / 开放 API） | `docs/integration.md` |
| 进行中的任务 | 会话 todo / PR |
| 已发生的改动 | git log、PR |

一条事实只写一处；能从代码读出的不写。

## 7. 关键约定

- 代理计费走**价格模板**（每个卡类型一个固定价），不用折扣；旧的 `discount_bp` / `agent_prices` 保留但不参与计算。
- 代理额度是**总余额**：出卡扣减、用完为止；`0` = 不能出卡，`-1` = 不限。月度账单只作记录，不影响能否出卡。
- 发卡参数：天/周/月/永久/自定义时间；「单码卡密」是时长倍数，「卡密数量」是张数。
- 代理权限（能否设设备数量、能否自定义卡密、单批上限）由管理员逐代理配置。
- CSRF token 在 sessionStorage（按标签页隔离）；`GET /admin/api/me` 返回当前会话的 token，前端恢复登录态时写回。
- 同源部署，三端靠路径（`/admin/*`、`/agent/*`、`/v1/*`）与 `?role=` 区分；`DEVOUR_*_HOST` 留空即不按 Host 限制。
- cookie 按请求 scheme 分支：HTTPS（含本机反代 `X-Forwarded-Proto`）才用 `__Host-` 前缀 + `Secure`；
  纯 HTTP 直连用普通名且不带 `Secure`，否则浏览器拒收、登录态直接坏。CSRF 校验两条链路都在。
- 登录后 5 分钟内做敏感操作免二次验证，超过才要 reauth。
- 发卡页自动维护 `_quick_duration` / `_quick_forever` 两个内部策略，界面已隐藏。
