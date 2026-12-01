# 影策外部 CLI 与创作 Skill 详细设计

> 状态：已进入实施，个人空间 CLI、授权、画布操作和部分短剧能力已有代码及本机验收。第 0 节记录当前交付；第 1–14 节保留完整目标设计，不能把其中尚未完成的能力当作现状。
> 范围：Codex 等外部 Agent 通过独立 CLI 和 Skill 操作影策。当前部署验证为本机隔离环境，不代表已发布到生产或官方 Release。
> 背景依据：[即梦 CLI 对标分析](external-cli-jimeng-benchmark.md)。使用入口见[外部创作 CLI](../content/docs/backend/external-cli.mdx)，复验步骤见[本机隔离验证](external-cli-local-verification.md)。

## 0. 当前实施状态与验收边界

### 0.1 分阶段对照

| 设计步骤 | 当前实现 | 当前验证及剩余范围 |
| --- | --- | --- |
| M0-1/2：合同、身份、回执与事务边界 | 独立 `cli/`、外部 Principal、typed 命令、操作回执、费用定点字符串；保留 Web 原有 `http` 调用面 | CLI/后端协议测试已建立；`schema` 提供实际参数示例，尚未建成覆盖所有命令的共享 JSON Schema/fixture 库 |
| M1-1：授权 | device challenge、网页批准、opaque token、刷新及撤销、授权客户端管理页面 | 本机真实网页批准后，CLI exchange 与身份读取成功；刷新并发/响应恢复等由专项测试覆盖。默认系统安全存储的实际读写尚未验收，本机测试显式使用私有文件凭据 |
| M1-2：CLI 与安装 | 机器输出、退出码、profile/目录绑定、journal、合同握手、doctor；Web `/cli`、三处入口、原生安装器、镜像分发及 Release 流水线 | CLI 专项与五平台交叉构建通过；macOS arm64、Linux arm64 容器安装、升级、失败回滚与篡改拒绝通过，真实 HTTP 下载与网页授权链路通过。Windows 原生、其他架构实机及正式发布待验收，见 [分发验收](cli-distribution-local-verification.md) |
| M1-3：语义画布操作 | 画布/节点读写、稳定 key、tombstone、字段 CAS、连线发现/连接/断开、布局、操作回执 | 本机 CLI 真实创建、更新、同字段冲突、布局、删除与 key 不可静默复用通过；浏览器未刷新时即时看到 CLI 改名。多用户租约完整验收仍待补充 |
| M1-4：资源 | 持久上传会话/分片、资源登记、独立原子导入、Range 下载 | 上传重放不重复、源文件与下载 SHA-256 一致通过；原上传 operation 跨后端重启后恢复完成。多实例共享存储/生产 OSS 链路仍待验收 |
| M1-5：报价与生成 | quote、受预算约束的 generation 准入、task/generation 绑定及独立回写状态 | 本机零费用协议服务的三媒体链路 28 次命令通过，含幂等提交、视频等待超时后续等、真实 Worker 存储、Asset 回写、下载摘要及普通编辑；浏览器图片预览、视频与音频播放通过。真实付费模型效果和账务仍待验收 |
| M1-6：任务恢复与 Skill | task show/wait/cancel、operation show/list/resume、两套自有 Skill | CLI 响应丢失后的原身份重放、等待超时不取消等专项通过；本机工作流中途重启后端后沿原 taskId 继续，无重复上游请求。收费供应商闭环仍待验收 |
| M2-1：团队 | 外部空间当前只允许 personal | 未实现团队授权、成员撤销及团队账务，服务明确拒绝未支持范围 |
| M2-2：短剧 adapter | 未开拍草稿创建、作品/对象读取、cast 新增修改、chapter/episode 修改、暂停及导出入口 | 真实草稿创建、chapter 版本冲突、cast 修改、暂停、assets ZIP 导出通过；计费放行/自动制作未开放，剪映格式导出未完成本轮真实验收 |
| M2-3：本地同步 | `syncMode=canvas` 的 text 节点整文件三方 diff/push/pull，私有基线、逐批 CAS 回执、显式 hash 冲突解决 | 真实本地推送、远端拉取、双边冲突及选择 remote 解决通过；尚无制作台业务对象同步、sectionId 分段同步或服务端 `/sync/plans`、`/sync/commits` |
| M3-1：工作流 | 已冻结 quote 的依赖排序、plan/run/status/resume/cancel、持久 item 与 operation/task 关联 | 本机两项 DAG 23 次命令通过，中途重启后端后原视频任务继续、下游图片完成，分别只有一次上游请求；不支持未来生成资源的 outputBindings，不自动重新报价或扩大预算 |
| M3-2：本地媒体与世界引擎 | `media tools/probe/frames/compose`，固定 ffmpeg/ffprobe argv 与本地文件协议 | 实际探测、抽帧、兼容编码流复制合成与成片时长检查通过；世界引擎 preview/export 和受控渲染会话未实现 |
| M4：入站 MCP | 无新增入站 MCP adapter | 未实施；当前入口为 CLI/HTTP，不通过内置云端 Agent 冒充 MCP |

### 0.2 当前合同与原设计的具体差异

- 以 `yingce --help`、`yingce schema`、`GET /api/external/capabilities` 和对应实际 handler 为当前调用合同。能力存在不等于该账号可执行，写入仍在 service 校验授权。
- 新增 `node connections` 和 `GET /api/external/canvases/:id/connections`，返回连线 ID 与 hash，供断开已有连线；暂停短剧使用独立 `POST /api/external/dramas/:id/pause`。
- 当前 quote 金额字段为 `estimatedChargeMicrocredits`、`maxChargeMicrocredits`，均为整数十进制字符串；workflow 计划使用 `estimatedMicrocredits`、`maxChargeMicrocredits`。CLI 的 `--max-cost` 仍是积分，最多六位小数。
- 本地同步暂由 CLI 保存基线并调用现有 commands CAS，单批最多 20 项；原设计的服务端 sync plan/commit 仍是后续目标。`--resolution-file` 精确绑定 key 与 base/local/remote hash，不提供全局强制覆盖。
- 默认安全存储使用系统 credential helper，凭据通过 stdin 传入；缺 helper 时拒绝保存。`--credential-store file` 是显式替代，状态目录及文件分别为 0700/0600。未提供后台常驻进程或自动升级。
- 安装器验证已解压发行包的 SHA256SUMS，原子替换二进制和已标记为自身管理的 Skill；不覆盖用户自建 Skill。当前交付含本地包，没有新增指向未发布 Release 的在线安装地址。
- 当前下载在支持时校验服务端 SHA-256，并检查长度/ETag；服务端未提供 SHA-256 时输出 `verifiedServerHash: false`，仍返回本地实际摘要。完成文件通过同目录原子发布避免覆盖已有内容。
- 本地媒体工具实际执行 `-version` 检查依赖可运行性。`compose` 仅为兼容编码的顺序流复制，不包含精剪、字幕、音轨混合或世界引擎渲染。
- 全量命令 JSON Schema、`mandatory_web_approval` 站点策略、所有平台原生安装验证等仍保留在目标设计中，未作为已验收能力交付。

### 0.3 已留存证据

以下为本机 Git 忽略目录中的复验报告，不包含可公开复制的登录凭据；报告路径只用于开发者定位，不要求随发行包分发。

| 证据 | 结论 |
| --- | --- |
| `.local/cache/external-cli/cli-smoke.json` | 31 步主流程通过：授权身份、画布、节点、上传下载、操作恢复、同步与本地媒体 |
| `.local/cache/external-cli/cli-extra-smoke.json` | 15 步补充流程通过：明确冲突解决、断开连线、短剧草稿/对象/暂停/素材包 |
| `.local/cache/external-cli/upload-restart-smoke.json` | 原文件、原 operation ID 跨后端重启恢复上传与导入成功 |
| `.local/cache/external-cli/installer-smoke.json` | macOS arm64 校验安装、同版本升级、篡改包拒绝且目标未写入 |
| `.local/cache/external-cli/media-smoke.json` | 真实媒体探测与合成后检查；两段 1 秒视频合成为 2 秒 |
| `.local/cache/external-cli/generation-smoke.json` | 三媒体协议链路 28 次 CLI 操作通过，重复 submit 不重复调用上游 |
| `.local/cache/external-cli/workflow-smoke.json` | 两项冻结输入 DAG 23 次 CLI 操作通过，后端重启保持原 taskId |
| `.local/cache/external-cli/browser-smoke.json` | 真实授权页、客户端管理、图片预览、音视频播放与未刷新时 CLI 改名同步通过 |
| `go -C cli test -race ./...`、`bash scripts/build-cli.sh` | 专项测试及 macOS/Linux 双架构、Windows amd64 交叉构建通过 |

基础 46 步、三媒体 28 步、DAG 23 步均指 CLI 命令次数，包含查询和预期拒绝场景；不是收费模型任务数，也不是所有里程碑均已完成。PostgreSQL、多实例与真实供应商仍未覆盖。本机三媒体与工作流使用返回固定 PNG/MP4/MP3 的回环协议服务，未调用真实付费模型。

## 1. 目标与首版边界

交付一个跨平台 `yingce` CLI，以及 `yingce-canvas`、`yingce-drama` 两个 Skill。身份、服务地址、模型目录、资源上传、任务恢复共用一套实现。

M1 必须完成：浏览器授权、选择个人空间及画布、上传参考素材并落到画布、创建/修改/连接节点、图片/视频/音频生成、费用上限、重启续等、下载、网页实时同步。团队支持在 M2 开放，服务端从 M1 就必须拒绝未支持或未授权的团队范围。

M2 提供短剧业务命令和文件同步；M3 提供通用依赖工作流、媒体工具与世界引擎导出；入站 MCP 是后续可选适配。首版只使用服务端托管的逻辑模型，不接收渠道密钥和任意上游地址。

CLI 不调用另一个 LLM：外部 Agent 负责规划和编写内容，后端负责校验、持久化、执行、计费和结果回写。已有云端 Agent 继续存在，二者共享业务服务。

## 2. 当前代码依据与必须补齐的合同

| 已确认实现 | 代码 | 使用方式 |
| --- | --- | --- |
| 无路径版本前缀的 `/api` 注册 | `backend/internal/handler/api.go` | 新增 `/api/external`，通过能力握手协商合同，不新增 `/v1` 路径 |
| 常规业务读取 Cookie 身份 | `backend/internal/handler/auth.go` | 新外部路由独立校验 Bearer；不修改所有旧路由的认证语义 |
| 生成草稿 `GenerationSpec` | `backend/internal/canvas/contract/generation.go` | 复用 mode、modelSelection、options、referenceBindings、textInputMode |
| 画布操作与租约 | `backend/internal/canvas/operations.go`、`edit_leases.go` | 复用 mutationId、baseRevision、before 与编辑证明 |
| 节点能力目录 | `backend/internal/canvas/capability/` | 按真实可执行动作裁剪为外部目录 |
| 上传与分片 | `backend/internal/handler/user_data.go`、`resource_upload_session.go` | 外部 handler 调用相同服务；不由后端 HTTP 调自身接口 |
| 任务准入与计费 | `backend/internal/app/task_creation.go` | 提取可在统一事务中落任务/订单的入口 |
| 内部 Agent 批次 | `backend/internal/app/cloud_agent_media_batch.go` | 参考逐项准入和回写；不直接复用绑定 Agent run 的持久状态 |
| 短剧及导出 | `backend/internal/handler/drama_routes.go`、`app/drama_export.go` | 复用作品、分集、剧情段、精修画布、剪映草稿/素材包 |

设计阶段风险：`CreateTaskRequest` 虽声明 `IdempotencyKey`、`MaxChargeMicrocredits`，不能仅凭字段存在认定通用任务入口已保证去重和费用上限。原有 `task_creation.go` 的上限检查依赖内部 `admission`；实施新增外部准入与回执后，仍须以事务和并发测试核实完整调用链，不能只检查 DTO 字段。

CLI Go module 不允许 import 后端 `internal` 包。wire DTO 在 CLI 小型 adapter 内定义，以共享 JSON Schema/契约 fixtures 校验漂移；网页仍使用 `services/api/request.ts`，不生成替代客户端。

## 3. 模块与依赖方向

```mermaid
flowchart TD
  A[外部 Agent 与两个 Skill] --> B[yingce CLI]
  B --> C[external HTTP handler]
  C --> D[service 别名]
  D --> E[app 跨域组合]
  E --> F[clientaccess 身份与授权]
  E --> G[authoring 语义计划与操作回执]
  E --> H[canvas / assets / generation / drama]
  H --> I[repository / 数据库 / 资源存储]
  I --> J[worker 执行及结果回写]
  I --> K[已有画布 realtime]
  K --> L[影策 Web]
```

拟新增目录：

```text
cli/                         独立 Go module
  cmd/yingce/main.go
  internal/command/          参数解析、输出、退出码
  internal/client/           HTTP 信封、取消、分页、下载
  internal/auth/             设备授权、凭据存储、跨进程刷新锁
  internal/state/            profile、目录绑定、操作 journal
  internal/sync/             Markdown 分段、基线比较、冲突
  internal/media/            可选本地 ffmpeg/ffprobe 适配
skills/yingce-canvas/         SKILL.md 与命令/创作参考
skills/yingce-drama/          SKILL.md、剧本/角色/分镜模板
backend/internal/clientaccess/ 授权生命周期与有效权限
backend/internal/authoring/   可复用语义校验、计划、回执
backend/internal/app/external_*.go  组合既有领域服务
backend/internal/handler/external_*.go
backend/internal/service/aliases_external.go
web/src/pages/settings/authorized-clients/
web/src/pages/auth/device-authorization/
```

域包不得 import app/service；跨域编排放 app。authoring 不再实现一套 provider、价格计算或画布存储。新增 repository/model/database 文件承载持久化，所有新表追加正式迁移。

## 4. CLI 命令合同

### 4.1 全局规则

- 全局参数：`--profile`、`--server`、`--space`、`--canvas`、`--json`、`--non-interactive`、`--timeout`。
- 优先级：显式参数 → 当前目录绑定 → profile 默认。显式 server 与目录绑定不一致时拒绝写入，必须显式 `workspace bind`，不能静默串站点。
- `--server` 为规范化 HTTPS origin；明确的 localhost 开发模式才允许 HTTP，不提供生产 `--insecure` 默认路径。
- `--input-file` 接收 UTF-8 JSON，`--prompt-file file.md#section-id` 接收稳定段落。禁止 eval、拼 Shell 命令或读取任意隐藏文件补充上下文。
- 非交互模式缺必填项直接结构化报错，不挂起等待 stdin；`--yes` 仅用于已展示的普通确认，不绕过费用、权限及冲突。
- 所有写入先生成并原子保存 `operationId` 和规范化请求摘要。用户可通过 `--operation-id` 恢复同一操作，同 ID 异参数拒绝。

### 4.2 命令清单

| 命令 | 主要输入 | 返回/副作用 | 阶段 |
| --- | --- | --- | --- |
| `version`、`doctor` | profile/server | 本机版本、网络、凭据后端、服务合同、可选媒体依赖；脱敏 | M1 |
| `auth login` | server、requested scopes | 打开授权页，输出 challenge，支持 `--no-browser` | M1 |
| `auth wait`、`status`、`logout` | challenge/profile | 等待换证、在线检查、服务端撤销并清本地凭据 | M1 |
| `auth grants list/revoke` | grant ID | 列出/撤销自己的客户端授权 | M1 |
| `schema`、`capabilities` | command/当前空间 | 本地参数 schema / 服务端有效能力 | M1 |
| `workspace bind/show` | server、space、project/canvas/drama | 管理当前目录绑定；不隐式创建远端对象 | M1 |
| `canvas list/create/show/use` | 标题、ID、可选项目 | 分页列表、创建、读取、选择 | M1 |
| `node list/show/create/update/delete` | ID 或 key、type、input-file、expected hash | typed 节点读写；媒体草稿与产出分开 | M1 |
| `node connect/disconnect/arrange` | 来源/目标、布局范围 | 校验引用类型、连线、明确范围内排布 | M1 |
| `asset upload` | file、canvas、key、可选项目资产类型 | 上传、登记、节点落点，返回逐阶段结果 | M1 |
| `asset list/download` | ID、output | 分页、校验下载；不同内容不覆盖已有文件 | M1 |
| `model list/describe` | mode、intent、references | 有效逻辑模型和约束；不返回密钥 | M1 |
| `generation quote` | node/key 或 input-file | 冻结输入、参考与报价，不创建生成任务 | M1 |
| `generation submit` | quote-id、max-cost、operation-id | 验证费用授权并创建任务 | M1 |
| `task show/wait/cancel` | task-id、timeout、output | 查状态、续等下载、请求取消 | M1 |
| `operation show/list/resume` | operation-id | 查完整回执、恢复未完成本地步骤 | M1 |
| `drama init/status` | 创建/绑定作品、设置文件 | 复用作品服务；创建不隐式开始计费 | M2 |
| `drama episode/cast/shot` | list/show/create/update 等子命令 | 映射真实业务 ID；章节原文与分镜分开 | M2 |
| `drama plan/quote/release/pause` | 范围、模型、预算 | 规划、报价、受预算约束的放行 | M2 |
| `drama pull/diff/push` | manifest、resolution-file | 文件与业务对象三方同步 | M2 |
| `drama export` | episode、format=jianying/assets | 剪映草稿/素材包 | M2 |
| `workflow plan/quote/run/status/resume/cancel` | graph 文件 | 持久化依赖图和逐项回执 | M3 |
| `media tools/frames/compose` | resource/file、受约束选项 | 能力发现、本地审片/合成 | M3 |
| `previs show/apply/preview/export` | scene、expected hash、输出规格 | 世界引擎编辑、受控渲染、资源登记 | M3 |

M1 暂不提供 `create --run` 的隐式组合；先保存草稿、报价再提交，减少费用与创建结果混淆。后续快捷命令必须复用同一协议。

示例（拟议命令，变量为示意）：

```bash
yingce auth login --server https://studio.example.com
yingce canvas create --title '短片样片' --json
yingce workspace bind --canvas CANVAS_ID
yingce asset upload ./character.png --key cast/hero.base --json
yingce node create --input-file ./image-node.json --json
yingce generation quote --key shots/01/image --json
yingce generation submit --quote-id QUOTE_ID --max-cost 12.50 --json
yingce task wait TASK_ID --timeout 180s --output ./out/
```

`--max-cost` 单位是影策积分，十进制定点解析；服务端与 JSON 使用整数微积分的十进制字符串，例如 `"12500000"`，不使用浮点计算。报价无法给出可强制执行的费用边界时，M1 拒绝该模型/模式并明确原因。

### 4.3 输出与错误

HTTP 保持现有 `{code,data,msg,reason}`。CLI 包一层机器输出，进度只写 stderr：

```json
{
  "schemaVersion": 1,
  "ok": true,
  "data": {
    "operationId": "op_uuid",
    "taskId": "task_uuid",
    "canvasId": "canvas_uuid",
    "nodeId": "node_uuid",
    "submissionState": "accepted",
    "writebackState": "pending"
  },
  "meta": {"requestId": "req_uuid", "contractVersion": "external-authoring/1"}
}
```

失败含 `error={code,reason,message,retryable,recoveryAction,operationId?,details?}`。恢复动作使用枚举和结构化参数，不让 CLI 执行服务端返回的任意 Shell 字符串。

| 退出码 | 语义 | 典型 reason |
| --- | --- | --- |
| 0 | 当前命令成功；submit 仅表示受理 | — |
| 2 | 参数/合同错误 | `invalid_argument`、`contract_mismatch` |
| 3 | 需要登录 | `client_auth_required` |
| 4 | 权限不足 | `client_scope_denied` |
| 5 | 并发/版本冲突 | `canvas_conflict`、`sync_conflict` |
| 6 | 费用需重新授权 | `quote_expired`、`quote_changed`、`cost_limit_exceeded` |
| 7 | 服务已明确失败 | `task_failed`、`upload_failed` |
| 8 | 结果未知 | `submission_unknown`，只能查原操作 |
| 20 | 等待超时，任务可继续 | `wait_timeout` |
| 130 | 本地用户中断 | 不等于远端任务取消 |

HTTP 状态使用真实 400/401/403/404/409/413/429/503；HTTP 200 的非零业务 code 同样失败。不可访问的对象返回 404，避免泄漏其他账号的资源存在性。

## 5. 授权与身份流程

### 5.1 范围与身份

服务端建立 `ExternalPrincipal={userId,grantId,clientId,space,scopes,resourceSelector}`。userId 只能来自凭据，不能来自请求正文。空间类型显式 `personal|team`，team 必须指定 teamId；团队停用/成员移除在每次调用时生效。

scopes：`canvas.read`、`canvas.write`、`resource.read`、`resource.write`、`generation.submit`、`drama.read`、`drama.write`。生成还需目标画布写权限；scope 不代表额度。resourceSelector 显式 `selected` 或 `all_in_space`，selected 空集拒绝，不解释为全部。创建新对象需要对应 create 能力和该空间范围，项目级授权只能在该项目中创建。

有效权限 = 当前账号权限 ∩ 空间成员权限 ∩ 客户端 scopes ∩ 授权对象范围 ∩ 功能开关。service 层再次校验；内部 Agent 的 approval 和外部客户端 grant 不能互换。

### 5.2 设备授权

1. CLI 调 `POST /api/external/auth/challenges`，提交 clientId、设备展示名和申请范围；设备名只是展示，不用于信任判断。
2. 返回随机高熵 `deviceCode`、短 `userCode`、同站点 `verificationUrl`、expiresAt、pollAfterSeconds。建议有效期 10 分钟、轮询间隔 5 秒，可由运行策略调整。
3. CLI 打开 `/auth/device`，用户在影策网页登录，输入/核对 userCode。网页明确展示应用、设备、空间、权限、期限和对象范围；默认不批准计费权限。
4. 网页 Cookie + CSRF 保护下提交 approve/deny。userCode 仅定位挑战，不能换 token；deviceCode 不放 URL。
5. CLI `auth wait` 通过 POST body 轮询 challenge exchange。pending 不算失败；超频返回 429 和 Retry-After；拒绝/过期停止。
6. 批准后生成 grant 和 token family。exchange 响应遗失可用原挑战与同一 exchangeId 在短期内取回同一结果，服务端仅短期加密保留兑换响应；正常凭据表只保存摘要。
7. CLI 成功保存凭据后调用 `GET /api/external/me` 在线确认，再显示授权完成。

建议 access token 15 分钟、refresh token 滑动 30 天且绝对最长 90 天；具体值受站点策略控制并返回 expiresAt。M1 使用可撤销的随机 opaque token，按 token 摘要索引查 grant，避免撤销后等待长寿命 JWT 自然过期。

刷新通过单独 refreshId 幂等进行，CLI 对相同 profile 加跨进程锁。旧 refresh token 在短重试窗口内仅允许原 refreshId 获取相同响应；超窗或不同 refreshId 重用撤销 family。支持崩溃恢复所需的短期兑换回执必须加密、限时清除并排除日志。

凭据存系统安全存储；不可用时明确报错，可由用户显式选择权限 0600 的私有文件存储，不能静默落入项目目录。profile 以 origin + 本地 profile 名隔离。禁止 Authorization 随跨 origin 重定向传播。

`logout` 先撤销 grant/token family，再删除本地凭据。网络失败时报告“远端撤销未确认”；`logout --local-only` 只清本地，并提示网页管理页可撤销。撤销阻止新提交，已受理付费任务按既定任务生命周期结算，不冒充已取消。

## 6. HTTP API 设计

以下均为拟新增路由。`/api/external` 除 challenges/exchange/refresh 外必须通过外部 Bearer 鉴权；网页授权管理走 Cookie 路由，不共享认证降级逻辑。

| 方法与路径 | 用途/关键合同 |
| --- | --- |
| `POST /external/auth/challenges` | 创建挑战；IP、client 和账号相关限频，禁止客户端自定 grant ID |
| `POST /external/auth/exchange` | `{deviceCode,exchangeId}`，返回 pending/denied/expired 或 token |
| `POST /external/auth/refresh` | `{refreshToken,refreshId}`；轮换 |
| `POST /external/auth/revoke` | 撤销当前 family/grant |
| `GET /external/me` | 当前身份、授权范围、到期、空间 |
| `GET /external/capabilities` | 合同版本、服务功能、节点动作、分页/上传/批次限额 |
| `GET /external/models`、`GET /external/models/:id` | 当前范围有效模型与能力，不暴露 provider secrets |
| `GET/POST /external/canvases` | 游标分页/创建；创建接受 operationId |
| `GET /external/canvases/:id` | 摘要、revision；节点通过分页接口读取 |
| `GET /external/canvases/:id/nodes` | cursor、limit、types、keys；最多 100 项 |
| `GET /external/canvases/:id/nodes/:nodeId` | 语义投影及字段 hash，不返回任意内部状态 |
| `POST /external/canvases/:id/commands` | typed commands，最多 20 条，整批原子写入 |
| `POST /external/canvases/:id/edit-leases` | acquire/renew/release，仅受授权节点，复用既有租约机制 |
| `POST /external/uploads` | 创建分片会话，声明文件字节数、SHA-256、媒体类型 |
| `GET /external/uploads/:id` | 已确认分片与过期信息；支持上传恢复 |
| `PUT /external/uploads/:id/chunks/:index` | 校验长度/hash，同分片同内容幂等 |
| `POST /external/uploads/:id/complete` | 校验实际类型与整体 hash，登记 resource；不直接完成画布导入 |
| `POST /external/canvases/:id/imports` | 原子创建业务资产记录/节点/key/引用及操作回执 |
| `GET /external/resources/:id`、`GET /external/resources/:id/file` | 授权访问与 Range 下载，必要时签发受限媒体 URL |
| `POST /external/generation/quotes` | 校验目标、草稿、引用、模型、计价；返回冻结 quote |
| `POST /external/generations` | `{operationId,quoteId,maxChargeMicrocredits}`，原子受理 |
| `GET /external/tasks/:id` | 状态、费用状态、资源、writeback 状态，脱敏 |
| `POST /external/tasks/:id/cancel` | operationId；仅请求取消，不预先宣布退款 |
| `GET /external/operations/:id`、`GET /external/operations` | 按当前权限读取原回执；列表按 cursor 分页 |
| `/external/dramas/...` | M2 显式映射作品/集/角色/剧情段/导出动作，不提供任意路径透传 |
| `POST /external/sync/plans`、`POST /external/sync/commits` | M2 同步预检和按 plan/hash 提交 |
| `/external/workflows/...`、`/external/previs/...` | M3，后续按本方案状态机细化，不提前暴露不可执行路由 |

表中路径均省略 `/api`。网页新增 `GET /api/auth/device-challenges/:userCode`、`POST .../decision` 与 `GET/DELETE /api/profile/client-grants[/:id]`；决定和撤销操作均校验当前登录用户及 CSRF。API OpenAPI 定义与实际实现同时交付。

`StorageReadOnlyGuard`、功能开关、资源配额、SSRF 和限频必须覆盖新路由；外部 upload 路由不能绕过现有存储限制。capabilities 只能说明当前可尝试操作，真正执行仍重验。

## 7. 语义数据结构

### 7.1 画布命令

```json
{
  "operationId": "op_uuid",
  "baseRevision": 42,
  "commands": [{
    "kind": "node.create",
    "key": "shots/01/image",
    "nodeType": "image",
    "title": "第一镜",
    "generationSpec": {
      "version": 1,
      "mode": "image",
      "prompt": "角色站在雨夜街头",
      "modelSelection": {"kind": "logical", "logicalModelId": "model_uuid"},
      "options": {"imageResolution": "2K", "count": 1},
      "referenceBindings": [{
        "id": "hero", "nodeId": "node_hero", "mediaType": "image",
        "role": "reference", "order": 0, "resolution": "latest"
      }],
      "textInputMode": "prompt-only"
    }
  }]
}
```

`GenerationSpec` 字段来自已有合同，示例模型/规格只是占位，必须从运行目录取得。首版外部拒绝 `modelSelection.kind=channel` 和 `transientId`；文件先上传变为受权限保护的 resource。外部不能传任意 metadata、provider、APIKey、task 状态或 `TrustedServerMutation`。

更新命令明确 `nodeId/key`、`patch`、`expectedFields`；服务端 capability 白名单校验后转既有 CanvasOperation。同字段变化冲突，不同字段依据既有 before 合并。全局操作/删除需完整预期 hash；不能只比较全画布 revision 导致不相关修改也拒绝。

服务端按真实命令涉及节点取得/验证租约，CLI 不允许抢占浏览器租约。已提交的幂等操作查询不要求租约仍有效，查询前仍校验当前访问权限。操作提交事务内保存节点、key、回执，提交后走已有 realtime 通知。

### 7.2 稳定 key 与三个业务身份

- `projectId` 是项目，`canvasId` 是画布，`dramaId` 是短剧作品；字段不能互换。
- key 唯一范围为 `(ownerScope, canvasId, key)`，区分大小写，UTF-8 NFC 规范化，最多 240 字节；拒绝空段、控制符、`.`/`..` 段。key 不是文件路径，不能直接拼成本地路径。
- 节点改标题保留 key，显式 rename-key 用原子命令。删除保留 tombstone；旧 key 不自动指向新对象。恢复/复用需显式操作和版本检查。
- 项目文件中 key→ID 只是缓存，服务端绑定是权威来源。

### 7.3 quote 与 generation

quote 保存规范化 spec、模型目录 revision、计价 revision、参考资源身份与摘要、目标 generation 草稿 hash、ownerScope、expiresAt、requestHash。`latest` 引用在报价时解析成具体资源快照；提交时若节点当前参考变化，拒绝并重新报价，不能静默换输入。

建议 quote 有效期 5 分钟，返回 `estimatedMicrocredits`、`maximumMicrocredits`、`pricingBasis`。价格或模型变化、引用不可读、草稿变化、报价过期均拒绝提交；改标题/位置不应使生成报价失效。

generation 关联操作、quote、task、canvas、node、frozenSpec、outputResourceIds、writebackState。服务端保存的冻结 spec 不含供应商密钥；provider 配置走既有安全解析与任务密钥保护。

## 8. 数据库存储与约束

下表均拟新增，名称实施时核对现有 model，避免语义重复。任务、资源、画布、计费订单继续使用既有表。

| 表 | 主要字段 | 索引与约束 |
| --- | --- | --- |
| `external_auth_challenges` | id、device_code_hash、user_code_hash、client_id、requested_scope_json、decision、approved_user_id、expires_at、consumed_at | 两种 code hash 唯一；状态 CAS；过期不可授权 |
| `external_client_grants` | id、user_id、client_id、device_label、scope_json、selector_json、space_type、team_id、expires_at、revoked_at、revision | user_id 查询索引；显式空间校验；撤销递增 revision |
| `external_client_tokens` | id、grant_id、family_id、kind、token_hash、generation、expires_at、used_at、revoked_at | token_hash 唯一；family/generation 索引；不存明文 |
| `external_auth_exchanges` | challenge/family、exchange_id、request_hash、encrypted_response、expires_at | 幂等键唯一；仅短暂保留换证响应，过期销毁 |
| `authoring_operations` | id、user_id、owner_scope、client_id、grant_id、kind、request_hash、status、receipt_json、created_at、updated_at | `(owner_scope,id)` 唯一；同 ID 异 hash 409；无权用户看不到回执 |
| `canvas_object_keys` | owner_scope、canvas_id、key、object_type、object_id、binding_revision、deleted_at | `(owner_scope,canvas_id,key)` 唯一，tombstone 仍占用 |
| `authoring_quotes` | id、owner_scope、canvas_id、node_id、request_hash、snapshot_json、pricing_revision、max_microcredits、expires_at | owner 索引；冻结内容不原地修改 |
| `authoring_generations` | id、operation_id、quote_id、task_id、canvas_id、node_id、frozen_spec_json、writeback_state、writeback_reason、output_json | task_id、operation_id、quote_id 唯一；一个 quote 只受理一次 |
| `authoring_sync_plans` | M2：id、owner_scope、manifest_hash、base_hashes_json、changes_json、expires_at、commit_operation_id | 每次 commit 绑定原 plan；禁止客户端提交新变更替换计划 |
| `authoring_workflows/items` | M3：run_id、plan_hash、budget、items/dependencies、item 状态、attempt、operation/task ID | `(run_id,item_key,attempt)` 唯一；依赖环拒绝 |

`authoring_operations.status` 使用 accepted/completed/rejected；同步命令在一个事务中直接 completed，异步命令 completed 表示“受理动作已落库”，不表示媒体生成成功。媒体状态永远来自 task/generation。

回执可压缩归档，但删除详细内容后仍保留写入去重 tombstone 与请求 hash，防止旧客户端重放导致重复消费。敏感正文与日志分离；普通日志仅含 ID、reason、时延和状态，不记录 prompt、文件路径、凭据和签名 URL。

所有关系及唯一性对 SQLite/PostgreSQL 都有效；生产多实例不能靠进程锁保证去重。事务锁定目标、预算、quote 和操作键，唯一约束作为最后防线；锁顺序固定避免死锁。

## 9. 生成事务、回写与恢复

### 9.1 受理事务

1. 认证与 scope 校验，按 operationId 查回执；同 hash 返回原结果，不同 hash 拒绝。
2. 重验 quote 归属/有效期、节点草稿、模型/价格、参考资源、功能开关和余额。
3. 在同一数据库事务内认领 operationId/quote、保留费用、创建 task、创建 generation 绑定、写入节点当前 task/generation ID、保存回执。
4. 事务提交后通知 worker 与画布 realtime。队列提示丢失由既有持久任务扫描补偿，不依赖 CLI 在线。
5. 上游 HTTP 只能在事务外执行，不在数据库锁中等待模型。

实施前须把现有 CreateTask 的准备与落库边界核实到可使用同一 repository transaction；不能先创建 task，再单独 patch 节点而声称原子成功。已有 Agent 流程的行为通过专项回归保持不变。

### 9.2 状态分开表达

```mermaid
stateDiagram-v2
  [*] --> prepared: 本地保存操作身份
  prepared --> accepted: 服务端受理事务提交
  prepared --> rejected: 明确未受理
  prepared --> unknown: 响应丢失
  unknown --> accepted: 查到原回执
  unknown --> prepared: 未查到时重发同ID同正文
  accepted --> running: worker派发
  running --> succeeded: 资源成功
  running --> failed: 明确失败
  running --> uncertain: 上游结果未知
  uncertain --> succeeded: 按上游身份查回
  uncertain --> failed: 获得明确失败证据
```

这是外部恢复视图，不替换现有 Task 枚举。取消作为单独 cancellationState=requested/confirmed/too_late，完成与取消竞争由现有任务结算事实决定。`writebackState=pending|applied|detached|conflict|failed` 与生成状态独立。

任务成功后，资源落库与 generation 产物关联完成，再检查节点仍绑定同一 generation/task。相符则在画布操作事务中回写；节点删除或已启动新一轮则 detached，保留资源和原回执；不能把旧视频覆盖到新任务节点。回写失败可只重试回写，不重跑生成。

### 9.3 恢复矩阵

| 故障 | 必须采取的动作 | 不允许的动作 |
| --- | --- | --- |
| 上传中断 | 查询已确认分片、验证本地文件 hash 后补缺片 | 换文件内容继续旧 uploadId |
| 上传成功、节点导入失败 | 原 resourceId + 原导入 operationId 重试 | 重新上传/创建重复素材 |
| submit 响应丢失 | 查 operation；未找到可重发原 ID/正文，服务端唯一约束去重 | 生成新 ID 再提 |
| CLI wait 超时/进程退出 | 同 taskId 续查；返回退出码 20 | 自动取消/退款/重新生成 |
| 上游受理结果未知 | 保留 provider request ID，查状态；无法核实时 uncertain | 在不支持幂等的上游盲目重试 |
| 资源成功、画布回写失败 | generation 保留产物，仅修复回写 | 再次消耗模型额度 |
| 同 key 异内容创建 | 返回冲突，明确选择 update 或新 key | 按标题猜测覆盖 |
| 服务端重启 | 从任务/回执/绑定恢复，重放通知可去重 | 用客户端内存作为唯一状态 |
| 凭据刷新响应丢失 | 原 refreshId 获取限时回执 | 并发刷新/清空所有凭据 |
| 费用上限不够/报价变更 | 明确未受理并重新报价授权 | 自动提高上限 |
| 下载断网 | `.part` + Range；校验 ETag/hash 后原子 rename | 将半文件标记完成 |

本地 journal 以 SQLite 或原子 JSON 文件实现，M1 选原子 JSON + profile 文件锁即可：operationId、规范化请求、requestHash、server、subject、space、canvas、task、资源及阶段。文件权限 0600，默认位于用户私有状态目录，不写入 Git。请求正文可能包含用户创作内容，须提供 `state prune`，但清理不能删除服务端去重身份。

## 10. 短剧本地同步与制作台映射

### 10.1 工作目录

```text
作品/
  source/                   原文，只读
  story/setting.md
  story/outline.md
  story/E01.md
  cast/hero.md
  shots/E01.md
  out/E01/
  .yingce/project.json       非秘密绑定与稳定 key manifest
```

project.json 保存 schemaVersion、server、space、projectId/canvasId/dramaId、syncMode、entries。entry 包含 key、objectType、file、sectionId、远端 ID 缓存；同 key/sectionId 重复时报错。同步基线正文、hash 与冲突副本放私有 state，项目可显式导出供接手，不能默认上传整个目录。

syncMode 显式 `canvas|drama`：canvas 模式直接对应文本/卡片/分镜节点；drama 模式对应制作台设定、集、角色、剧情段，画布只作投影，不维护第二份独立正文。业务对象 ID 是正文真相源；投影可重建。

M2 第一批允许设定、剧本草稿、角色描述、镜头提示词同步。已批准/正在生成内容按现有制作台规则拒绝或创建新修订；不能通过 push 绕过“改稿、重新解析、放行”的业务动作。原文变更必须显式调用作品导入/改稿流程。

### 10.2 三方规则

| 与基线相比 | 默认动作 |
| --- | --- |
| 本地变、远端不变 | push；提交时 CAS 复验 |
| 本地不变、远端变 | pull，保留旧本地副本 |
| 两边变且最终内容相同 | 更新共同基线，无写入 |
| 两边不同变化 | conflict，输出 base/local/remote 文件与可读 diff |
| 本地文件缺失 | 标记 missing，不自动删远端 |
| 远端对象删除、本地还在 | conflict，不自动复活 |
| 只有位置/标题在网页变 | 不影响正文同步，按字段分别比较 |

`diff` 只读；`push` 生成 sync plan，再以 planId、expected hashes、operationId commit。冲突解决文件明确指定字段采用 local/remote/manual，新正文重新 hash；不提供无范围 `--force` 覆盖整项目。

首版同步按单画布/单集提交，单批最多 20 个动作，不承诺跨作品全原子。大项目拆成有序批次并返回逐批回执；某批冲突时停止其依赖批次，保留已提交批次。基线只在对应回执成功后更新。

## 11. 工作流、媒体工具与世界引擎

M3 workflow plan 包含 itemKey、command、dependsOn、outputBindings、model、预算边界。提交前检查 DAG 环、引用类型、权限、资源可用性和图规模；初始最多 100 项，能力接口返回真实上限。

节点状态 pending/ready/submitting/running/succeeded/failed/uncertain/blocked/cancelled。下游仅在上游资源就绪后启动；不把失败视频当空参考继续跑。调度通过持久状态和租约，预算采用原子预留；重试需新 attempt 与明确费用授权，resume 只恢复已有 attempt。

带未生成参考的下游不能预先伪造完整 quote：plan 给总预算估计与范围授权；执行阶段逐项解析真实参考并重新报价，只有在批准的模型、输入规则、单项/总额范围内才准入，否则 waiting_approval。首版可以暂不支持跨阶段自动费用授权，逐阶段要求批准。

媒体工具 registry 声明 inputKinds、执行位置（local/server）、费用类型、输出类型和恢复能力。图片裁切/抽帧与模型编辑分开；不可用功能返回 unavailable reason。本地 ffmpeg 通过固定 argv 调用，不能执行远端任意命令。

世界引擎 apply 复用已有场景合同与 Agent 校验。preview/export 需要真实渲染器：优先独立可控浏览器任务，短期一次性授权只读目标场景、只写指定产物，凭据不进入 URL。缺浏览器/GPU/编码器时明确失败；保存场景不代表已导出视频。M3 实施前补渲染会话、取消、超时、清理与资源入库专项合同。

保留现有“自动合成 + 剪映草稿/素材包”方向，不重建站内手工时间线编辑器。

## 12. Skill、安装与 Web 页面

两个 Skill 自行编写，不复制竞品提示词。共用认证/能力发现/费用/恢复参考；画布 Skill 写节点规划与参考规范，短剧 Skill 写设定→剧本→角色→分镜→审片→交付及连续性规则。示例只用实时 capabilities 支持的参数，禁止写死模型价格和用户账号。

Skill 的权限提示不是安全边界：所有权限、配额、预算与冲突由后端执行。即使外部 Agent 忽略 Skill，服务端仍拒绝非法动作。非交互 submit 的 max-cost 是客户端声明的预算授权，不声称已由网页人工确认；需要强人工确认的站点可配置 mandatory_web_approval，quote 返回 pending，CLI 无法自签批准。

安装产物：macOS arm64/amd64、Linux arm64/amd64、Windows amd64，带同版本 Skill、checksums、合同范围和安装清单。用户级目录原子替换，保留凭据与 journal；安装器只更新自己管理的 Skill，用户自建文件不覆盖；失败回滚原二进制与 Skill。`doctor` 检查安装重复、合同不匹配、权限和可选依赖，不运行收费任务。

Web 只新增两处主要入口：授权确认页、设置中的“已授权客户端”。管理页展示范围、设备名、最近使用、到期与撤销；画布操作记录显示外部客户端来源及操作身份。遵循现有主题和 AppModal，不新增全局样式补丁。项目/画布里不展示调试 token 或冗长协议字段。

## 13. 分阶段实施步骤与交付门槛

| 步骤 | 具体改动 | 前置条件 | 验收 |
| --- | --- | --- | --- |
| M0-1 | 补命令/API/schema fixtures；盘点现有任务去重与事务 | 本设计确认 | 每个命令明确服务入口，列出需提取逻辑 |
| M0-2 | 定义 ExternalPrincipal、GenerationPlan、Receipt；明确权限与费用范围 | M0-1 | DTO 无密钥、无内部 run 伪造字段 |
| M1-1 | clientaccess 表/迁移、challenge/token/revoke、Web 授权页 | M0 | 刷新丢响应、撤销、跨账号访问专项通过 |
| M1-2 | CLI module、输出/退出码、profile、schema、doctor、安装包 | M1-1 | 三系统安装冒烟、凭据隔离、合同不匹配拒绝 |
| M1-3 | 节点语义 commands、keys、租约、回执、实时通知 | M0-2 | 同操作重放、同字段冲突、不同字段合并、非法 metadata 拒绝 |
| M1-4 | 上传恢复、导入原子落点、下载校验 | M1-3 | 中断补片、导入失败不重复上传、引用资源不可误删 |
| M1-5 | quote、generation 准入事务、费用上限、结果回写 | M1-3/4 | 同 quote 并发仅一任务、超额零受理、旧任务不覆盖新节点 |
| M1-6 | task/operation 恢复与画布 Skill | M1-5 | CLI 退出续等、worker 重启、真实图片/视频/音频闭环 |
| M2-1 | 团队空间与权限裁剪 | M1 | 成员移除立即拒绝新操作，团队账务范围正确 |
| M2-2 | 短剧只读/草稿编辑/放行/导出 adapter | M1-5 | 不绕过制作台审批、预算、作品状态 |
| M2-3 | manifest、三方 diff、sync plan/commit、短剧 Skill | M2-2 | 网页改稿冲突可解，重推不重复节点，分批回执可恢复 |
| M3-1 | 独立 workflow 状态、依赖调度、预算与恢复 | M1/M2 | 上游失败阻塞下游、unknown 不重复提交、并发预算不超额 |
| M3-2 | 工具目录、本地审片、世界引擎导出 | M3 专项合同 | 真实媒体与渲染验收，错误不假报成功 |
| M4 | 入站 MCP adapter | 稳定共享服务 | 与 CLI 同权限/计费/恢复，无另一套业务实现 |

M1 完成前不开放“全自动整剧”宣传；M2 完成前不宣称本地/网页双向同步已支持。具体工期需在 M0 确认共享服务提取范围后估算，不用命令数量推算开发量。

## 14. 验证与文档更新

实施测试必须覆盖三层：CLI 的输出和恢复；后端真实事务、权限与计费；真实网页及媒体结果。SQLite 与 PostgreSQL 的并发唯一性、事务失败回滚都需验证；多实例 worker 场景覆盖 Redis 协调失效与恢复，不能只跑 mock。

最小真实验收使用独立测试账号/画布和批准的预算：上传角色图 → 生成参考图片 → 图生视频 → CLI 中断续等 → 下载校验 → 网页核对节点/连线/版本 → 单段重做 → 旧结果晚到不覆盖。音频另验输出格式与下载，任务状态不代替内容检查。

专项故障：请求已入库响应丢失；重复提交并发；同 quote 不同 op；上游超时；余额不足；报价变化；授权撤销；换团队；用户同时编辑；节点删除；下载部分完成；CLI 升级后恢复旧 journal。每项记录是否真实集成、测试替身或未覆盖。

实施时同步 `http-api.mdx`、`backend-database.mdx`、`code-map.mdx` 和实际存在的功能/验收入口；新建用户专题解释安装、授权、费用与恢复。新表只在代码实施时更新数据库现状文档，不能把本提案表误记成已建表。

推送前按仓库要求执行相关质量检查及 `bun scripts/verify-before-push.mjs`。CLI module 的格式、测试和交叉构建已加入脚本与 CI；当前各项实际验收以第 0 节和专项报告为准。未执行的收费供应商、跨系统安装与生产部署验证必须继续明确保留，不能以本机隔离验收替代。
