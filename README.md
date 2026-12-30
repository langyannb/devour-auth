# Devour Auth

自托管的网络验证服务：卡密、设备绑定、在线心跳、功能权限、代理分销、审计。

替换原有第三方验证，服务端权威、可吊销、可审计。当前只有服务端与管理端，
客户端协议已预留。

> **这是可自托管的服务端，不是在线服务。** 需要你自己的服务器才能跑起来；
> 当前公开入口为 IP + 端口 HTTPS，由 nginx 终止 TLS 后反代到本机服务。
> 不提供托管、不代运营卡密、不承诺响应时间。

- **适合**：要把第三方网络验证换成自建、能自己运维一台 Linux 的人。
- **不适合**：想开箱即用、不想碰服务器和证书的人。

## 状态

已部署在 `https://43.248.184.131:6760`：卡密/卡类型/权限/设备/会话、审计链与锚定、代理体系
（价格模板/额度/返点/账单）、管理端与代理端、数据看板（含省份来源）、客户端协议、
开放 API、多应用与账号-应用隔离。管理端 `/login?role=admin`、代理端 `/login?role=agent`、
解绑页 `/?role=unbind`、官网与查卡 `/`、`/query`，全部同源。

## 技术栈

- 服务端：Go 1.26，标准库 `net/http`，SQLite（WAL），前端产物 `embed`
- 管理端 / 代理端：Vue 3 + TypeScript + Vite + Naive UI（图表页再引入 ECharts；状态用模块级 ref，暂不引 Pinia）
- 部署：单二进制 + systemd 监听本机 16760，nginx 对外提供 6760 HTTPS

## 快速开始

```bash
make dev          # 后端 http://0.0.0.0:6760（本机开 http://127.0.0.1:6760）
make web          # 前端 http://127.0.0.1:5173
make seed         # 测试数据
make check        # gofmt + go vet + go test + vue-tsc + 前端单测
```

首次运行创建管理员：

```bash
./bin/devour-authd init-admin   # 或 make dev-init
```

## 文档

| 文件 | 内容 |
|---|---|
| `docs/design.md` | 完整设计：数据模型、卡类型、权限、代理、协议、安全 |
| `docs/runbook.md` | 部署、发布、回滚、备份、故障处理 |
| `docs/integration.md` | **对接文档**：客户端协议、开放 API、错误码、示例代码 |
| `docs/openapi.yaml` | 接口定义（客户端协议 + 开放 API） |

## 约定

- 所有时间戳为 Unix 秒（UTC）。
- 所有金额以「分」存储与传输。
- 卡密、令牌、设备指纹永不写入日志。
- 密钥只通过环境变量或服务器本地文件提供，不入库。

## 许可

AGPL-3.0，见 `LICENSE`。
