# Changelog

本项目的重要变更记录于此。格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

All notable changes to this project are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.2.0] - 2026-12-28

从 1.1.1 升级时，按文档和 [`config.example.yaml`](config.example.yaml) 书写的配置仍可直接加载。下列项会让部分旧配置无法启动，或改变已有行为。

### 破坏性变更

- 配置改为按 YAML 类型解码，不再做弱类型转换。`max_skew: "60"` 这类带引号的整数会被拒绝；`sources[].vars`、`extra` 的值以及 `server.addr` 等字符串字段也不再接受未加引号的数字。`max_skew: "${MAX_SKEW}"` 在环境变量展开后会变成带引号的整数，同样失败；应写成 `max_skew: ${MAX_SKEW}`
- 未知字段改为启动失败：顶层、route / match / action / template，以及各插件 `config`。1.1.1 会忽略这些字段
- 启动校验收紧：至少一条 route；每条 route 至少一个 action；`match.source` 若填写必须对应已有 source。1.1.1 允许空 routes、空 actions，以及指向不存在 source 的 `match.source`（进程能启动，但对应路由不会投递）
- ntfy / gotify 的 `url` 必须是带 host 的 `http` / `https` 地址。1.1.1 只要求非空
- 启动时编译全部 action 模板；语法错误会拒绝启动。1.1.1 能启动，首次渲染该 action 时才失败
- `extra`、`sources[].vars` 等 map 键名保持 YAML 原文大小写，不再被 Viper 小写化。依赖小写键名的 `http` Target 出站 JSON 可能变化；gotify 的 `bigImageUrl` 等驼峰键现在会按书写生效

### 新增

- Source 驱动：Ech0-Next（`ech0-next`；Standard Webhooks：`webhook-id` / `webhook-timestamp` / `webhook-signature`；`whsec_` 密钥；事件 `echo.*`、`comment.*`、`webhook.test`）

### 变更

- 配置改为 YAML 原文解码，去掉 Viper 与 mapstructure
- 同一 route 允许重复 action target
- 进程退出时等待进行中的异步投递结束

---

### Breaking

Upgrading from 1.1.1: configs written like the docs and [`config.example.yaml`](config.example.yaml) still load. The items below can prevent some older configs from starting, or change existing behavior.

- Config is decoded with YAML types; weak typing is gone. Quoted integers such as `max_skew: "60"` are rejected; string fields such as `sources[].vars`, `extra` values, and `server.addr` no longer accept unquoted numbers. `max_skew: "${MAX_SKEW}"` becomes a quoted integer after env expansion and also fails; write `max_skew: ${MAX_SKEW}`
- Unknown fields now fail startup: top-level keys, route / match / action / template, and plugin `config`. 1.1.1 ignored them
- Stricter startup checks: at least one route; each route needs at least one action; `match.source` must name an existing source when set. 1.1.1 allowed empty routes, empty actions, and `match.source` values that matched no source (the process started, but those routes never delivered)
- ntfy / gotify `url` must be an `http` / `https` address with a host. 1.1.1 only required a non-empty value
- Action templates are compiled at startup; syntax errors refuse to start. 1.1.1 started, and failed later when that action was first rendered
- Map keys in `extra`, `sources[].vars`, and similar fields keep the original YAML case instead of being lowercased by Viper. `http` Target JSON may change if it relied on lowercased extra keys; camelCase keys such as gotify `bigImageUrl` now take effect as written

### Added

- Source driver: Ech0-Next (`ech0-next`; Standard Webhooks: `webhook-id` / `webhook-timestamp` / `webhook-signature`; `whsec_` secret; events `echo.*`, `comment.*`, `webhook.test`)

### Changed

- Config is decoded from YAML as written; Viper and mapstructure removed
- A route may send to the same action target more than once
- Shutdown waits for in-flight async deliveries to finish

## [1.1.1] - 2026-11-20

### 新增

- `server.max_body`：可读入站 body 上限（如 `512k` / `1m` / `2g`；空默认 `1m`）

---

### Added

- `server.max_body`: human-readable inbound body limit (e.g. `512k` / `1m` / `2g`; empty defaults to `1m`)

## [1.1.0] - 2026-11-20

### 新增

- Source 驱动：mox（`kind` incoming/outgoing；Authorization / none；事件 `incoming`、`outgoing.*`）

---

### Added

- Source driver: mox (`kind` incoming/outgoing; Authorization / none; events `incoming`, `outgoing.*`)

## [1.0.2] - 2026-11-16

### 修复

- Docker 镜像构建注入 `main.version`，`-version` 不再恒为 `dev`

---

### Fixed

- Inject `main.version` into Docker image builds so `-version` is no longer always `dev`

## [1.0.1] - 2026-11-16

### 变更

- AstrBot 鉴权：`Authorization: Bearer` 改为 `X-API-Key`（对齐 OpenAPI）

---

### Changed

- AstrBot auth: send `X-API-Key` instead of `Authorization: Bearer` (matches OpenAPI)

## [1.0.0] - 2026-11-16

### 新增

- 可选 CEL 条件：`match.when` / `actions[].when`（`cel-go`；启动时编译；变量 `source`/`type`/`subject`/`data`/`vars`）

### 变更

- 同一配置内 `routes[].name` 不可重复；同一 route 内 `actions[].target` 不可重复

---

### Added

- Optional CEL conditions: `match.when` / `actions[].when` (`cel-go`; compile at startup; vars `source`/`type`/`subject`/`data`/`vars`)

### Changed

- Duplicate `routes[].name` and duplicate `actions[].target` within a route are rejected

## [0.7.0] - 2026-10-24

### 新增

- Target 驱动：AstrBot（`POST /api/v1/im/messages`；Bearer API Key；纯文本 `message`；配置项 `umo`）
- `POST /test/target/{name}`：同步探测 Target 连通性（真实投递测试消息；可选覆盖 title/body）

---

### Added

- Target driver: AstrBot (`POST /api/v1/im/messages`; Bearer API Key; plain-text `message`; config `umo`)
- `POST /test/target/{name}`: synchronous Target connectivity probe (sends a real test message; optional title/body override)

## [0.6.1] - 2026-10-23

### 新增

- 模板函数 `formatTime`：将 RFC3339 / `time.Time` 格式化为指定 IANA 时区（默认布局 `2006-01-02 15:04`）
- 嵌入 `time/tzdata`，保证精简镜像中亦可加载 IANA 时区

---

### Added

- Template function `formatTime`: format RFC3339 / `time.Time` in an IANA timezone (default layout `2006-01-02 15:04`)
- Embed `time/tzdata` so IANA timezones work in slim images

## [0.6.0] - 2026-10-22

### 新增

- Target 驱动：`http` 通用出站（配置固定 URL；`body_format` plain/json；鉴权 none/bearer/basic/header；默认不跟随重定向）

---

### Added

- Target driver: `http` generic outbound (fixed config URL; `body_format` plain/json; auth none/bearer/basic/header; redirects not followed by default)

## [0.5.0] - 2026-10-22

### 新增

- Target 驱动：Gotify（`POST /message`、`X-Gotify-Key`；priority 0–10；extras 映射 format / click / big_image / intent）

### 变更

- `Target.Send` 移除未使用的 `cfg` 参数，签名改为 `Send(ctx, msg)`

---

### Added

- Target driver: Gotify (`POST /message`, `X-Gotify-Key`; priority 0–10; extras for format / click / big_image / intent)

### Changed

- `Target.Send` drops unused `cfg`; signature is now `Send(ctx, msg)`

## [0.4.1] - 2026-10-22

### 新增

- 可配置日志级别：`server.log_level`（`debug` / `info` / `warn` / `error`）
- 启动时打印具体 HTTP 路由列表（如 `POST /hook/vikunja`）
- HTTP 错误路径补充 Warn 日志，避免 `http.Error` 静默返回

---

### Added

- Configurable log level via `server.log_level` (`debug` / `info` / `warn` / `error`)
- Startup log of concrete HTTP routes (e.g. `POST /hook/vikunja`)
- Warn logs on HTTP error paths so `http.Error` responses are not silent

## [0.4.0] - 2026-10-22

### 新增

- Source 驱动：Ech0（对照 [Webhook 文档](https://ech0.app/docs/guide/webhook)：HMAC 验签、`X-Ech0-Timestamp` 防重放、topic 白名单）

---

### Added

- Source driver: Ech0 (per [Webhook docs](https://ech0.app/docs/guide/webhook): HMAC verify, `X-Ech0-Timestamp` skew check, topic allowlist)

## [0.3.0] - 2026-10-22

### 新增

- Webhook 核心：YAML 驱动路由，`text/template` 以 `{ Event, Vars }` 为上下文渲染
- Source 驱动：Vikunja（HMAC / none 验签，提醒与逾期事件）
- Target 驱动：ntfy（Header 发布，none / basic / token 鉴权，Extra 头白名单）
- HTTP 接口：`POST /hook/{name}`、`GET /healthz`、`GET /readyz`、`?debug=1`
- 配置：Viper + `${ENV}` 插值；`sources[].vars` 作为模板变量（如 `base_url`）
- 投递语义：at-most-once——先 HTTP 200 ACK，再异步处理
- Docker 镜像 `jinvic/hookhub`，含 Dockerfile 与 docker-compose.yml
- CI：推送 `v*` 标签时构建多架构镜像至 Docker Hub，并发布二进制到 GitHub Release

### 变更

- 插件接口以 `Driver()` 替代 `Name()`；路径 `{name}` 为配置实例名
- 配置用 `driver` 字段选择插件（不再使用 `type`）

---

### Added

- Webhook hub core: YAML-driven routes, `text/template` rendering with `{ Event, Vars }` context
- Source driver: Vikunja (HMAC / none verify, reminder and overdue events)
- Target driver: ntfy (Header publish, auth none/basic/token, Extra header whitelist)
- HTTP API: `POST /hook/{name}`, `GET /healthz`, `GET /readyz`, `?debug=1`
- Config via Viper + `${ENV}` expansion; `sources[].vars` for template variables (e.g. `base_url`)
- At-most-once delivery: ACK HTTP 200 then process asynchronously
- Docker image `jinvic/hookhub`, with `Dockerfile` and `docker-compose.yml`
- CI: push `v*` tags builds multi-arch image to Docker Hub and GitHub Release binaries

### Changed

- Plugin interface uses `Driver()` instead of `Name()`; path `{name}` is config instance id
- Config selects plugins with `driver` field (not `type`)

## [0.2.0] - 2026-10-21

### 新增

- 设计草案 v0.2：明确 at-most-once、扁平 `internal/app` 布局，v0.x 不做 CEL

---

### Added

- Design draft v0.2: at-most-once semantics, flat `internal/app` layout, no CEL for v0.x

## [0.1.0] - 2026-10-21

### 新增

- 初始设计草案与项目骨架

---

### Added

- Initial design draft and project scaffold
