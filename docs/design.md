# HookHub 设计文档

HookHub 是一个编译期插件式 Webhook 中枢：从任意服务接收 Webhook，按规则解析、过滤、渲染并转发到任意目标。

运行说明见 [README.md](../README.md)，配置示例见 [config.example.yaml](../config.example.yaml)。

---

## 1. 定位

### 1.1 要解决的问题

各类 SaaS / 自建服务推送的 Webhook 结构不一，直接进 IM 可读性差，也经常需要扇出到多个目标。仅靠事件类型无法表达「某个项目 / 某个 nickname」这类字段级规则；若把条件写进 Source 代码，每次改规则都要发版。

### 1.2 目标

- 统一入口 `POST /hook/{name}`，按 Source 实例接入多来源
- 统一 `Event` → 配置化路由（含可选字段条件）→ `Message` → Target
- 编译期注册驱动，单二进制
- 尽力投递、结构化日志；入站 dry-run 与出站连通性探测分开
- 内置一组常用 Source / Target；冷门出站用 `http` 逃生

### 1.3 非目标

- Web UI、多租户、集群
- 通用入站 Source（JSON 透传万能解析）
- 运行时热插拔插件、独立插件仓库
- CEL 动态选择 Target、改写出站 URL、替代模板
- 持久化队列、死信、跨进程去重、自动重试
- `http` Target 的任意 body 模板，以及 Discord / Slack 专用 schema
- 配置热加载

---

## 2. 总体架构

```text
POST /hook/{name}
       │
       ▼
  Source 实例（按 sources[].name 查找）
  Verify → Parse → Event
  handler 写入 Event.Source = name
       │
       ├─ ?debug=1 → 日志预览，200，结束
       │
       ├─ 立即 200 ACK
       │
       └─ goroutine → Pipeline
              匹配 Route（source + type + match.when）
              对每个 Action：
                actions[].when
                渲染已编译模板 {Event, Vars}
                Target.Send(ctx, msg)

POST /test/target/{name}   同步向 Target 发测试消息
GET  /healthz | /readyz    存活 / 就绪（不探测外部 Target）
```

三层解耦：Source 产出 `Event`，路由层做匹配 / 条件 / 模板，Target 只接收渲染后的 `Message`。

启动时把配置编译成运行时对象：Source / Target 实例、CEL `when`、action 模板。热路径只做查找、求值和发送。

---

## 3. 目录结构

```text
hookhub/
├── cmd/hookhub/              进程入口：读配置、建 logger、启动 App
├── config.example.yaml
├── docs/design.md            本文
└── internal/
    ├── app/                  配置、装配、HTTP、pipeline、运行时编译
    ├── model/                Event / Message / Route、匹配、CEL、模板
    ├── source/               Source 接口与各入站驱动
    └── target/               Target 接口、共用出站 HTTP、各出站驱动
```

| 包 | 职责 |
| --- | --- |
| `cmd/hookhub` | 解析 `-config` / `-version`，处理信号，调用 `app.LoadConfig` → `app.New` → `app.Run` |
| `internal/app` | 进程 composition root：加载 YAML、装配插件、HTTP 服务、路由流水线 |
| `internal/model` | 与驱动无关的数据模型和纯函数：匹配、CEL、模板 |
| `internal/source` | `Source` 接口；`vikunja` / `ech0` / `ech0-next` / `mox` |
| `internal/target` | `Target` 接口；`ntfy` / `gotify` / `http` / `astrbot`；`httpx` 统一出站请求 |

`internal/app` 按文件切开职责，仍是一个包：

| 文件 | 职责 |
| --- | --- |
| `config.go` / `size.go` | YAML 加载、校验、`max_body` 解析 |
| `log.go` | 按 `server.log_level` 建 JSON slog |
| `registry.go` | 按 `driver` 装配 Source / Target |
| `app.go` | `App`、启动编译、HTTP 生命周期 |
| `handler.go` | HTTP 入口、ACK、异步处理 |
| `pipeline.go` | 匹配、渲染、发送 |

只有 `cmd/hookhub` 引用 `internal/app`。配置类型、HTTP handler、流水线都围着同一个 `App` 转，当前体量下保持单包。

---

## 4. 核心数据模型

### 4.1 Event

Source 把上游 payload 解析成统一事件：

| 字段 | 含义 |
| --- | --- |
| `ID` | 事件标识。优先用上游 ID；否则 `driver:type:payload-hash` |
| `Source` | 配置实例名。由 HTTP handler 写入，等于 `sources[].name` |
| `Type` | 事件种类，如 `task.reminder.fired`、`comment.created` |
| `Time` | 事件时间。优先取 payload，否则由 handler 填接收时间 |
| `Subject` | 可选摘要，供模板 `{{ .Event.Subject }}` |
| `Data` | 解析后的结构化数据，供模板和 CEL |
| `Raw` | 原始 body |
| `Headers` | 入站请求头。handler 在缺失时补上 |

`Event.ID` 目前只用于日志，不做去重。

### 4.2 Message

Target 只吃渠道无关的消息：

| 字段 | 含义 |
| --- | --- |
| `Title` / `Body` | 标题与正文 |
| `Format` | `text` / `markdown`；各 Target 自行映射或忽略 |
| `Priority` | 渠道无关紧急度提示，如 `high`；各 Target 自行映射 |
| `Extra` | 渠道附加项，如 ntfy `click`、gotify `bigImageUrl` |

### 4.3 Route / Match / Action

配置 DTO 在 `internal/model`：

```go
type Route struct {
    Name    string
    Match   Match
    Actions []Action
}

type Match struct {
    Source string // 精确实例名；空 = 任意
    Type   string // '.' 分段通配，'*' 恰好一段；空 = 任意
    When   string // 可选 CEL；空 = true
}

type Action struct {
    Target   string
    When     string // 可选 CEL；空 = true
    Template Template
}
```

同一配置内 `routes[].name` 不可重复。同一 route 可以多次指向同一个 target。

### 4.4 模板上下文

```go
type RenderContext struct {
    Event *Event
    Vars  map[string]string // 来自该 Source 实例的 sources[].vars
}
```

`sources[].vars` 只进入模板和 CEL，不传给驱动。`vars.base_url`（深链）和 Target `config.url`（推送地址）是两件事。

---

## 5. 配置

### 5.1 加载

1. 读取文件
2. 对全文做 `os.ExpandEnv`，密钥用 `${ENV}` 占位
3. `go.yaml.in/yaml/v3` 解码，顶层 `KnownFields`
4. 解析 `server.max_body`，校验 sources / targets / routes
5. 插件 `config` 先保留为 `yaml.Node`，装配时再按驱动类型解码

插件解码会把 node 重新编码后再 `KnownFields`，因此未知字段失败。YAML 按书写类型解码：`max_skew: "60"` 这种带引号的整数会被拒绝。`extra` 等 map 键名保持原文大小写。

### 5.2 顶层结构

| 字段 | 含义 |
| --- | --- |
| `server.addr` | 监听地址，空则 `:8080` |
| `server.log_level` | `debug` / `info` / `warn` / `error`，空则 `info` |
| `server.max_body` | 入站 body 上限。支持裸字节或 `b`/`k`/`m`/`g`（1024 进制），空则 `1m` |
| `sources[]` | `name` + `driver` + 可选 `vars` + 驱动 `config` |
| `targets[]` | `name` + `driver` + 驱动 `config` |
| `routes[]` | 匹配规则与扇出动作 |

启动校验：

- sources、targets、routes 都至少各一条
- 实例名、route 名不重复
- `match.source` 若填写，必须对应已有 source
- 每条 route 至少一个 action
- `actions[].target` 必须对应已有 target

配置变更需要重启进程。

---

## 6. 运行时对象

`App` 持有编译后的运行时状态，而不是在热路径上反复查配置、编译表达式。

```text
App
├── sources  map[name]runtimeSource     插件实例 + 该实例 vars
├── targets  map[name]Target
└── routes   []compiledRoute
      ├── model.Route
      ├── when          已编译的 match.when
      └── actions []compiledAction
            ├── model.Action
            ├── when      已编译的 action.when
            └── template  已编译的模板
```

`compiledRoute` / `compiledAction` 分别嵌入 `model.Route` / `model.Action`，流水线直接读 `route.Name`、`action.Target`。

`New` 的顺序：

1. 装配全部 Source，并挂上该实例的 `vars`
2. 装配全部 Target
3. 编译全部 route / action 的 `when` 和模板

任一驱动未知、配置非法、CEL 非 bool、模板语法错误，进程拒绝启动。

`targets` 保持 `name → Target` 映射即可：Target 没有 per-instance 的模板变量，handler 和测试接口也按名字查找。

---

## 7. HTTP 面

| 端点 | 语义 |
| --- | --- |
| `POST /hook/{name}` | 业务入站。`{name}` 是 Source 实例名，不是 driver |
| `POST /hook/{name}?debug=1` | 验签并解析，记录 payload 预览（最多 512 字节），不转发 |
| `POST /test/target/{name}` | 同步向 Target 实例发送测试消息，会真实投递。可选 JSON `{"title","body"}` |
| `GET /healthz` / `GET /readyz` | 存活 / 就绪。两者目前行为相同，都不探测外部 Target |

启动日志打印具体路由列表，例如 `POST /hook/vikunja`、`POST /test/target/ntfy`。

`/test/target` 与 `/hook?debug=1` 对称：一个测出站连通，一个测入站解析。探测有副作用，所以用 POST，并且不并入 healthz。当前假定管理面处于可信网络边界，接口本身没有额外鉴权。

### 7.1 入站处理

```text
handleHook
  1. 按 name 取 Source；未知 → 404
  2. 读 body，上限 server.max_body；超限 → 413
  3. Verify 失败 → 401；Parse 失败 → 400
  4. 写入 Event.Source；Time / Headers 缺省时补齐
  5. debug=1 → 预览日志，200，结束
  6. 立即 200 并 Flush
  7. go Process，超时 30s
```

业务路径采用 **at-most-once**：校验和解析成功后立刻 ACK，再异步处理。进程崩溃或发送失败可能丢消息。当前没有持久化队列，也没有自动重试。

进程收到退出信号后先 `Shutdown` HTTP，再等待进行中的异步投递结束。

### 7.2 出站测试

```text
handleTestTarget
  1. 按 name 取 Target；未知 → 404
  2. 组装测试 Message，可用 JSON 覆盖 title / body
  3. 同步 Send，超时 10s → 200 或 502
```

---

## 8. 路由与流水线

单条 Route 的匹配顺序：

1. `match.source` 精确匹配（若配置）
2. `match.type` 分段通配（若配置）
3. `match.when` 求值为 `true`
4. 进入 Actions；每个 Action 再求 `actions[].when`，为 `true` 才渲染并发送

`type` 通配按 `.` 分段，段数必须相同，`*` 只匹配恰好一段。因此 `task.reminder.*` 匹配 `task.reminder.fired`，不匹配 `task.reminder`。

多条 Route 可以同时命中同一事件，按配置顺序依次执行。单条 Action 的渲染或发送失败只记日志，同 route 的其它 Action、以及其它 Route 继续执行。没有任何 Route 命中时记一条 `no matching routes`。

CEL 运行时求值失败视为该 Route / Action 跳过，不影响已经返回的 HTTP ACK。

---

## 9. CEL `when`

`match.when` 与 `actions[].when` 使用 `cel-go`，只做布尔过滤。`source` + `type` 仍是廉价预过滤。

| 变量 | 类型 | 含义 |
| --- | --- | --- |
| `source` | string | `Event.Source` |
| `type` | string | `Event.Type` |
| `subject` | string | `Event.Subject` |
| `data` | map | `Event.Data` |
| `vars` | map[string]string | 该 Source 实例的 `vars` |

```yaml
when: 'data.project.id == 2'
when: 'data.payload_raw.Comment.nickname != "bot"'
```

编译发生在启动时，表达式必须返回 bool。JSON 进入 `map[string]any` 后，整数值常变成 `float64`；求值前会把整值 `float64` 规范成 `int64`，因此 `data.project.id == 2` 可以按整数比较。

CEL 的边界：

- 计算结果不能当作 `actions[].target`
- 不能改写 Target URL / topic / UMO
- 不能写进各驱动 `config`
- 不能替代 `text/template` 做正文渲染

---

## 10. 模板

模板使用 `text/template`，选项 `missingkey=error`。`Title` / `Body` / `Priority` / `Extra` 的每个值都可以是模板；`Format` 原样拷贝。

启动时编译全部 action 模板。运行时缺键只导致该 Action 失败。

内置函数：

```text
{{ formatTime .Event.Data.reminder.reminder .Vars.timezone }}
{{ formatTime .Event.Time "Asia/Shanghai" "2006-01-02 15:04:05" }}
```

`formatTime` 接受 `time.Time` 或 RFC3339 / RFC3339Nano 字符串，转到指定 IANA 时区。默认布局 `2006-01-02 15:04`；空时区视为 UTC。进程嵌入 `time/tzdata`，精简镜像也能加载时区。时区建议放在 `sources[].vars.timezone`。

---

## 11. 插件接口

```go
type Source interface {
    Driver() string
    Verify(req *http.Request, body []byte) error
    Parse(req *http.Request, body []byte) (*model.Event, error)
}

type Target interface {
    Driver() string
    Send(ctx context.Context, msg *model.Message) error
}
```

`driver` 是插件 ID，`name` 是实例 ID。同一 driver 可以配多个实例，例如 mox 的 incoming / outgoing 各一个 URL。

装配在 `internal/app/registry.go`：按 `driver` 做 switch，把 `yaml.Node` 解码成该驱动的 `Config`，调用 `Validate` 和 `New`。`Driver()` 必须与配置中的 `driver` 一致。

扩展策略：主仓库增加专用驱动是默认路径；出站字段不合先试 `http`；入站优先专用 Source。不做 `.so` 热加载，也不拆插件仓。

### 11.1 Source 驱动

| driver | 验签 | 事件 | 要点 |
| --- | --- | --- | --- |
| `vikunja` | HMAC-SHA256（`X-Vikunja-Signature`）或 none | `task.overdue`、`task.reminder.fired`、`tasks.overdue` | 未知 `event_name` 拒绝 |
| `ech0` | HMAC-SHA256（`X-Ech0-Signature: sha256=...`）或 none | 用户 / 动态 / 评论 / 资源 / 系统 / `webhook.test` | `X-Ech0-Timestamp` 时间窗；body `topic` 与 `X-Ech0-Event` 必须一致；未知 topic 拒绝 |
| `ech0-next` | Standard Webhooks v1（`webhook-id` / `webhook-timestamp` / `webhook-signature`）或 none | `echo.*`、`comment.*`、`webhook.test` | 密钥为 `whsec_` + base64；与旧版 `ech0` 不通用；信封字段为 protojson camelCase |
| `mox` | `Authorization` 全等比较，或 none | `incoming`、`outgoing.*` | `kind` 必须与 payload 形态一致；未知 outgoing 事件名接受，类型为 `outgoing.<Event>` |

`ech0` 与 `ech0-next` 共用 `source.CheckUnixSkew`。hmac 下 `max_skew` 默认 300 秒，`0` 表示默认值，负值关闭检查。

Vikunja / Ech0 / Ech0-Next 会为已知事件生成中文 `Subject`；mox 使用邮件主题。

### 11.2 Target 驱动

出站请求走 `internal/target/httpx`：非 2xx 视为失败，响应体最多读 1MiB。

| driver | 投递方式 | 要点 |
| --- | --- | --- |
| `ntfy` | `POST {url}/{topic}`，body 为纯文本 | Header 发布；`none` / `basic` / `token`；`format: markdown` 设 `Markdown: yes`；Extra 只转发白名单头 |
| `gotify` | `POST {url}/message`，`X-Gotify-Key` | priority 映射到 0–10；`format` 写入 `client::display`；Extra 支持 `click`、`bigImageUrl`、Android intent |
| `http` | 配置中的固定 URL；默认 POST | `plain` 只发 body；`json` 发送固定字段 `{title,message,priority,format,extra}`；`none` / `bearer` / `basic` / `header`；默认不跟随重定向 |
| `astrbot` | `POST {url}/api/v1/im/messages`，`X-API-Key` | 纯文本 `message`（title 与 body 拼接）+ 配置中的 `umo` |

约束：

- 出站 URL（以及 AstrBot `umo`、ntfy `topic`）只来自配置，不从 Event / Message 取值
- ntfy / gotify / http / astrbot 的 URL 必须是 http(s)
- `http` 的 json 体不是 Discord / Slack schema；字段不合时加专用 Target
- ntfy Extra 白名单：`tags`、`delay`、`timezone`、`click`、`icon`、`attach`、`filename`、`actions`、`email`、`call`、`cache`（含文档中的别名）

---

## 12. 可靠性与安全

- Source 负责验签；入站 body 受 `server.max_body` 限制
- 模板没有任意代码执行；CEL 在沙箱中求值，且必须返回 bool
- 出站 URL 固定；`http` Target 不跟随重定向，避免被带到内网地址
- 密钥通过环境变量展开，不写进示例配置的真实值
- 日志为 JSON slog；HTTP 错误路径和发送失败都会记录
- `/test/target` 会发送真实消息

当前未做：持久化队列、自动重试、跨进程去重、Prometheus 指标、管理面强制 Token。

---

## 13. 技术选型

| 项 | 选型 |
| --- | --- |
| 语言 | Go |
| 配置 | 文件读取 + `os.ExpandEnv` + `go.yaml.in/yaml/v3` |
| 模板 | `text/template` + `formatTime` |
| 粗匹配 | 自研 `.` 分段通配 |
| 细条件 | `cel.dev/cel-go` |
| 日志 | `log/slog` JSON |
| HTTP | `net/http` ServeMux |
| 时区数据 | 嵌入 `time/tzdata` |
| 分发 | Docker 多架构镜像 + GitHub Release 二进制 |

直接依赖只有 `cel-go` 和 `yaml/v3`。

---

## 14. 投递语义

业务入站是 at-most-once：

- ACK 发生在 Process 之前，上游通常不会因为下游失败而重试
- 单次发送失败不会重试
- `Event.ID` 已生成，但当前没有去重存储
- 退出时会等待已经 ACK、仍在处理中的投递；这只覆盖优雅退出，不覆盖崩溃

`POST /test/target/{name}` 是同步路径：发送结果直接反映为 HTTP 状态。

若以后要改成至少一次或引入队列，需要单独立项，因为这会改变 ACK 时机和失败处理。
