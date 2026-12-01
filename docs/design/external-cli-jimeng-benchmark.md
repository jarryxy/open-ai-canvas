# 外部创作 CLI：即梦功能分析与影策对标方案

> 状态：调研与实施提案，未实施。目标是让 Codex 等外部 Agent 直接操作影策画布与短剧制作台。
> 证据范围：官方安装器、已安装 CLI 的帮助与只读联网请求、配套 Skill、部分发布包静态分析，以及影策当前源码。未提交收费生成任务，未验证即梦写入与成片质量。

具体命令、API、授权与数据模型、恢复状态机及实施步骤见 [CLI 与创作 Skill 详细设计](external-cli-detailed-design.md)。该文细化并约束本文中的方向性建议。

## 1. 结论与产品边界

建议交付一个 `yingce` CLI、两个 Skill（`yingce-canvas` 和 `yingce-drama`），共用身份、服务地址、资源、任务与恢复合同。通用画布和短剧制作使用不同命令域，避免复制两套认证、模型目录和任务恢复逻辑。

首版目标：安装 → 浏览器授权 → 选择画布 → 上传并创建参考节点 → 生图 → 引用图片生成视频 → 等待和下载 → 网页显示相同结果。第二阶段再提供本地剧本文件与画布的冲突检测、按集制作和交付。

本提案面向“外部 Agent 调用影策”。现有 MCP 功能主要是影策 Agent 调用外部工具，方向不同。已有 [yingce-bridge 提案](yingce-bridge-architecture.md) 面向影策调度用户本地能力，也不是本 CLI 的前置条件。CLI 可独立使用 HTTPS 请求影策，无需常驻进程或新增 LLM。

## 2. 安装与验证结果

当前执行环境为 macOS arm64。下载并检查了两个官方安装入口后执行安装：

- 画布：[官方安装脚本](https://jimeng.jianying.com/canvas-cli/install.sh)，安装 `dreamina-canvas` 1.5.0，commit `c801c438`。
- 短剧：[官方安装脚本](https://jimeng.jianying.com/novel-cli)，安装 `jimeng-novel` 1.0.13，commit `98d5013ef18bb80fab4fbf71baf0884d2854586f`。使用本机现有 Python 3.12 满足安装前置条件。
- 两者位于用户级 `.local/bin`；画布 Skill 注册于 `.agents/skills/dreamina-canvas-cli`，短剧 Skill 注册于 `.agents`、`.codex`、`.claude` 的 skills 目录。
- 两者 version/help 可执行；画布 `auth account`、`briefing`、图片模型目录成功；短剧 `status` 为 `logged_in`，`account get` 和图片模型目录成功。
- 受限执行最初返回未认证/DNS 错误；在允许网络和本机凭据访问的相同用户环境中验证成功。该现象不能用来认定用户登录失效。
- 已复用有效授权，无需再次打开授权页；没有创建测试画布、上传用户文件或消费生成积分。

授权失效时，画布使用 `auth login` 获取本次 challenge 后执行 `auth wait`；短剧使用 `login --non-interactive -j` 后执行其返回的 `nextCommand`。网页由用户登录确认，Agent 不收集密码、Cookie 或验证码。完成以 CLI 登录结果和账号查询为准。

## 3. 两个 CLI 的功能分工

| 维度 | 全能画布 CLI | 短剧 CLI | 对标重点 |
| --- | --- | --- | --- |
| 能力发现 | schema、model、voice、skill、briefing | schema、model、node tool 分类目录 | 机器可读能力、参数与可用性 |
| 工作区 | canvas、个人/团队 space、profile | init 绑定目录与画布、space | 服务地址/账号/空间/项目明确绑定 |
| 内容组织 | typed 文本、图片、视频、音频、Element、timeline | 剧本、角色/场景、分集节点、group、edge、layout | 按业务意图维护节点与引用 |
| 素材 | resource upload/get/download | resource、node download、文件或节点引用 | 上传、登记、画布落点闭环 |
| 生成 | node create/edit --run、quote/confirm/run | generate-*、node batch/run/result、credit estimate | 可预估、可恢复的异步任务 |
| 恢复 | submitId、operation status/wait、operationRef | 稳定 key、node result、工具结果恢复 | 响应未知时查原操作，避免重复扣费 |
| 批处理 | workflow quote/confirm/run/wait/cancel | 多节点、多集批量制作 | 依赖顺序、失败隔离和预算 |
| 3D | director create/apply/pull/push/preview/export | Skill 组织白模预演 | 场景合同与真实渲染出口分开 |
| 图像处理 | cutout、upscale 等 | 换光、三视图、表情、局部编辑、扩图、拆图、宫格等命令目录 | 逐项映射现有工具与可用模型 |
| 视频处理 | video-edit、interpolate、depth-capture 等 | 分析、拆解、抠像、抽帧、时间裁切、速度等目录 | 不将目录声明当成效果验证 |
| 本地工作流 | Skill 保存最小任务身份 | Markdown 小节、项目 key、push/diff、冲突文件 | 文件创作与网页协作 |
| 后期交付 | timeline、资源导出 | frames 审片、compose、transcribe、upscale | 自动合成与可编辑工程交付 |

短剧的很多价值来自 Skill 及其辅助脚本，而不只是 CLI 子命令。例如 `project.py canvas push|diff|shots` 维护本地文本、卡片、分集分组和冲突；写作、审片、连续性要求属于创作方法层。影策应自行编写适配自身数据模型的 Skill 与脚本。

## 4. 发布包静态分析的观察

### 4.1 全能画布

REA 对安装后的 arm64 Mach-O 读取 Go build info：嵌入 Go 版本为 `go1.24.13`，依赖包含 Cobra、pflag、go-keyring、goja。二进制 SHA-256 为 `c594aac4cc696918343868f12b0b008710431e86d1837d3cc3b3ba56c9da18c6`。

证据 ID：`ev_3dd3b67b09258e9835f8e8391542681dcb98eb960494e95382e4600930b58cca`。只证明发布物携带的构建信息；没有恢复其全部函数、凭据实现或云端执行逻辑。

### 4.2 短剧

安装器部署原生可执行文件以及 `runtime/canvas.cjs`、`edit.cjs` 和共享画布命令运行时。对前两个 CJS 的静态分析与直接阅读显示：

- `canvas.cjs` 创建共享画布运行时，通过 RPC 承接资源查询、分配、apply、guard 和配置。
- `edit.cjs` 将公开的 node/edge/group/layout 语义映射到 SDK mutations，隔离持久化形状。
- 修改先经过检查，调用 `apply_mutations` 时声明 `atomic:true`，然后 flush 并 `waitUntilSaved`；保存不确定时返回 `SAVE_UNCONFIRMED` 并要求先查询。
- 媒体、内容、删除及连线修改有 guard；生成期间名称和位置修改走不同边界。
- 派生产物绑定包含来源与 key 校验，冲突时保留已有节点。

REA 父证据 ID：`ev_e78ef6987af2d46aeba98e859b1cdbfc1ed5f35b38ca82bdfa70dcb1fb5af84f`。静态读取两份 CJS，未分析其余三个清单文件，不证明服务端事务和网络行为实际符合全部声明。

值得复用的是架构思路：**稳定的创作命令 → 共享业务操作 → 等待持久化确认**。影策有自己的画布操作合同，不需要引入对方 SDK 或重建同款内部数据结构。

## 5. 影策现状与缺口

| 能力 | 当前证据 | 结论与改造 |
| --- | --- | --- |
| 登录与对象权限 | `backend/internal/handler/auth.go` 的 currentUser/sessionCookie | 常规业务入口读会话 Cookie；新增面向外部客户端的授权，不借用模型 API Key |
| 资源上传 | `handler/user_data.go`、`resource_upload_session.go` | 已有普通/分片上传；CLI 补文件识别、恢复与上传后资产/节点登记 |
| 画布写入 | `canvas/operations.go`、`edit_leases.go` | 已有 mutationId、baseRevision、字段 before、租约和操作回执；可复用，不整张覆盖画布 |
| 节点语义 | `canvas/capability/builtin.go`、`registry.go` | 文本、媒体、角色、背板、批量表、结构化分镜已有能力定义；导出裁剪后的外部能力目录 |
| 模型与价格 | `handler/model_catalog.go`、`app/task_creation.go` | 已有目录/报价与服务端准入；CLI 使用 logicalModelId，禁止固定某供应商的参数 |
| 通用生成 | `handler/routes.go`、`app/service.go`、`task_creation.go` | 已有任务创建、幂等键和最大费用字段；仍需明确节点关联、引用快照和结果回写合同 |
| 内部 Agent 编排 | `app/cloud_agent_tool_bindings.go`、`cloud_agent_media*.go` | 语义工具齐全，但部分依赖 run、checkpoint、approval、budget；不能直接导出内部工具执行口 |
| 批量生成 | `app/cloud_agent_media_batch.go` | 已有批次提交、回写与恢复；当前批次状态绑定 cloudAgentRuntime，外部 workflow 需抽取或独立持久化 |
| 短剧制作 | `handler/drama_routes.go`、`app/drama_*` | 已有作品、集、剧情段、角色造型、放行、重试、精修画布及版本；优先封装现有业务 |
| 世界引擎 | `web/src/components/canvas/previs/`、`lib/canvas/previs/`、`app/cloud_agent_previs*.go` | 场景编辑能力已有；CLI 预览/录制还需可控渲染会话和资源入库 |
| 后期 | `app/timeline_render_plan.go`、`task_render.go`、`drama_export.go`、`internal/jianying/draft.go` | 复用自动合成、剪映草稿/资产包；站内手工时间线已退场，不因对标重新引入 |
| 本地同步 | 未发现与 novel push/diff 等价的外部创作工作目录协议 | 新建稳定 key、基线快照、三方合并及冲突回执 |

上传一个资源不等于创建了素材，也不等于画布出现节点；创建任务不等于生成成功，也不等于结果已显示在画布。CLI 必须分别报告这几个阶段。

## 6. 目标架构与职责

```text
Codex / Claude / 其他外部 Agent
                 │ 两个创作 Skill
                 ▼
          yingce CLI（一个安装包）
                 │ HTTPS + 外部客户端授权
                 ▼
HTTP handler → service 别名 → app 组合根
                 ├─ 外部客户端权限、操作回执
                 ├─ canvas capability / operations / layout
                 ├─ generation 合同 / 任务准入 / worker / 计费
                 └─ drama / assets / export
                 │
                 ▼
       repository / 数据库 / 资源存储
                 │ 已有 realtime 通知
                 ▼
              影策 Web
```

建议新增独立 Go module `cli/`，产出 `yingce`，避免 CLI 随后端 GORM/Gin 依赖分发。使用小型手写 HTTP adapter 处理现有信封和结构化错误；网页继续使用现有 `http`，不改为自动生成客户端。

后端新增 `internal/clientaccess/` 管授权；`internal/authoring/` 承接真正需要共享的语义校验和计划构建。跨域执行由 `app` 组合，service 仅再导出。域包不能反向 import app/service。已有 canvas 与 generation 纯合同可直接复用，不为透传创建新 helper。

内部 Agent、外部 CLI、未来入站 MCP 都调用同一受校验创作服务；各入口保留自己的身份与审批方式。外部 CLI 不伪造 AgentRunID，不调用 Pi runtime 内部回调接口。

## 7. 关键合同

### 授权

提供设备授权流程：CLI 请求 challenge → 用户在影策已登录网页确认设备、空间、权限及项目范围 → CLI 等待换取凭证。短期 access token + 可撤销、轮换的 refresh token；客户端优先系统安全存储，服务端存凭证摘要而非明文。部署地址必须显式配置，账号和状态按服务 origin 隔离。

权限候选为 `canvas.read/write`、`resource.read/write`、`generation.submit`、`drama.read/write`。有效权限为账号权限、团队成员资格、客户端授权范围、目标对象归属的交集；每次执行重新校验。网页保留 Cookie/CSRF 合同，Bearer 只进入明确允许的外部路由，不能意外开放管理员入口。

新增授权数据需要正式迁移与数据库文档，包括 device challenge、client grant 和 refresh token 轮换记录。授权页仅显示必要信息；凭据不进入 URL、项目配置、日志或诊断包。

### 语义操作与并发

对外采用 create/update/connect/arrange/import 等业务动作，服务端映射到现有 operations。请求包含操作身份、画布 ID、预期版本/字段及必要租约；结果返回节点 ID、资源 ID、revision、持久化状态及画布链接。

外部输入不能设置 `TrustedServerMutation`。浏览器正在编辑同一字段时返回明确冲突；不同字段按现有合同合并。撤销必须使用服务端记录的受影响对象和预期状态，不能覆盖用户后续修改。

### 稳定业务 key

`cast/主角.日常`、`E01/S01` 等 key 属于项目/画布命名空间，服务端唯一约束并映射到真实节点 ID，不能仅靠节点标题或客户端缓存去重。跨账号、跨团队、跨服务同名 key 互不影响；重命名标题不修改 key。

### 生成与费用

引用可用节点身份或固定资源版本；提交时解析并冻结实际输入与模型配置。节点编辑草稿与已提交任务分离。服务端从真实目录报价，费用授权绑定输入摘要、模型、数量、引用、空间、有效期和最大费用；超过已授权上限或修改关键输入必须重新批准。

同一幂等键与同一请求返回原回执，不再次创建或扣费；同键异参拒绝。提交响应丢失后按操作 ID 查询，CLI 超时不改变任务终态。结果写回检查原节点仍绑定同一任务；节点已删除/换任务时保留产物与明确回执，不覆盖新内容。

CLI `--yes` 不能替代服务端的费用上限和权限校验。Skill 可以引导用户授权某一批预算，服务端仍须强制执行该边界。

### 本地同步

建议 `.yingce/project.json` 保存 server、space、projectId、canvasId 和 key 映射；本机私有状态保存任务 journal 与同步基线。项目文件不含 token。

push 前比较基线、本地、远端三份内容：单侧修改可自动同步，双侧同字段修改生成 conflict；diff/pull/push 都有结构化输出。工作目录正文可以是 Markdown，小节解析保留稳定 key；原文只读，生成结果保留版本。默认保持用户移动过的布局，只有显式 arrange 才重排。

### 能力发现与输出

`schema` 描述 CLI 参数；`capabilities` 返回当前服务、账号、空间可执行动作；`model list/describe` 返回真实模式、参考类型/数量、时长/分辨率等限制。工具目录区分本地确定性处理、服务端生成和暂不可用功能，避免暴露不可执行按钮的等价命令。

stdout JSON 单一信封，stderr 输出人类进度；稳定 reason、requestId、operationId 和退出码。`task wait` 首版可轮询；不能把现有文本 SSE 当作所有媒体任务事件流。后续媒体 SSE 必须另定游标、重连与回放合同。

## 8. 命令与 Skill 设计草案

以下为建议接口，当前不可执行：

```text
yingce auth login|status|logout
yingce doctor
yingce schema / capabilities
yingce space list|use
yingce canvas list|create|use|show
yingce node list|show|create|update|delete|connect|arrange
yingce asset upload|list|download
yingce model list|describe
yingce generation quote|submit
yingce task show|wait|cancel
yingce workflow plan|quote|run|status|resume|cancel
yingce drama init|status|pull|diff|push
yingce drama episode ... / cast ... / shot ... / export ...
yingce media frames|compose
yingce previs show|apply|preview|export
```

`asset upload --canvas` 封装资源上传、业务登记、节点创建；必须返回各步骤真实状态与恢复身份。`generation submit --node` 复用已保存草稿并返回 taskId/nodeId。命令中明确区分 projectId（项目）、canvasId（画布）和 dramaId（作品），不能沿用对方 projectId 命名造成混淆。

两个 Skill 共用命令参考与认证/预算/恢复说明，分别增加：

- `yingce-canvas`：最小节点图、参考素材、图片/视频/音频、局部编辑、布局和结果检查。
- `yingce-drama`：设定/大纲/剧本、角色造型、分集分镜、段间连续性、预算批次、审片、局部重做和交付。

模型和价格从实时目录发现，创作方法写入 Skill，可靠写入和计费规则放服务端。安装包附带两个 Skill、版本、checksums 和支持的 API 版本；用户级安装，升级原子替换并保留登录及操作 journal。

## 9. 分阶段实施与验收

| 阶段 | 交付范围 | 验收门槛 |
| --- | --- | --- |
| M0 合同盘点 | 节点/生成共同服务边界，schema，授权与操作回执设计 | 明确每个命令对应已有域或新增逻辑；不复制内部 Agent 状态机 |
| M1 通用创作闭环 | CLI 安装、授权、目录、上传落点、图片/视频/音频提交、查询下载、画布同步、基础 Skill | 真实网页显示上传及生成结果；CLI 退出后任务继续、可重新等待；响应丢失不重复扣费 |
| M2 短剧协作 | key 映射、Markdown 同步、角色/集/剧情段入口、批次报价、短剧 Skill、草稿/资产包导出 | 同步不重复节点；网页改稿产生可解决冲突；能对单段重做而保留已完成结果 |
| M3 高级工具 | 媒体处理分类、本地审片、恢复型 DAG、世界引擎预览/导出 | 工具逐项真产物验收；浏览器渲染失败不假报成功；无头服务器有明确能力缺失提示 |
| M4 可选 MCP | 对外提供共享能力的 MCP adapter | 与 CLI 同权限、同预算、同操作身份；无独立业务实现 |

M1 最小演示：新建专用验收画布 → 上传授权样图 → 创建图片节点并生成 → 引用其结果生成视频 → 重启 CLI 续等 → 下载并验媒体 → 网页核对节点、连线、状态及资源。收费生成须使用用户明确批准的模型和预算。

故障用例必须覆盖：过期/撤销授权、跨账号/团队访问、断点上传、同键异参、服务端已受理但客户端超时、同字段并发修改、结果晚到、删除仍被引用资源、取消与完成竞争、worker 重启、余额不足及报价变更。

## 10. 预期改动面与验证纪律

新增 `cli/`、两个自有 Skill、外部认证与创作路由、必要数据库迁移、授权管理页。调整 app 中共享的创作编排与任务回写，复用现有 canvas、assets、drama、generation、repository。同步 HTTP API、数据库、代码地图、功能与验收文档；核对实际存在的文档位置再接索引。

实施阶段按风险跑授权/幂等/并发/任务回写专项测试，再进行真实路由与媒体验收。推送前按仓库约定执行 `bun scripts/verify-before-push.mjs`。当前仅调研和文档，没有运行项目构建、测试或 dev server，没有验证收费生成、上传、画布修改及导演台渲染。
