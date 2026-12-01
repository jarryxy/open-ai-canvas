# 外部 CLI 本机隔离验证

本文用于复验外部 CLI 的真实 HTTP、授权、画布、资源及文件同步链路。生产部署仍使用仓库既有 Release/Compose/Host Updater 流程；本机端口、测试账号和缓存不能作为生产配置复制。

本轮已完成基础 CLI 46 步、三媒体生成协议链路 28 步、工作流及跨后端重启 23 步、原上传恢复、安装校验及本地媒体验收。图片/视频/音频生成使用零费用回环协议服务返回固定媒体，验证真实 Worker、存储、回写和下载，不代表真实模型质量或付费供应商账务。各阶段边界见[详细设计第 0 节](external-cli-detailed-design.md#0-当前实施状态与验收边界)。

## 1. 准备与启动

准备 `backend/go.mod` 要求的 Go、Bun、Python 3；可选安装能实际启动的 ffmpeg/ffprobe。先检查 `127.0.0.1:18081` 和 `127.0.0.1:3001` 未被其他实例占用，保留已有进程。以下命令从仓库根目录运行，使用独立 CLI profile/state 和 Git 忽略目录；后端遵循项目规定的开发数据目录。

```bash
PROJECT_DIR="$(pwd)"
mkdir -p .local/project-workbench-debug .local/cache/external-cli
mkdir -p .local/cache/go-build .local/cache/go-mod
export GOCACHE="$PROJECT_DIR/.local/cache/go-build"
export GOMODCACHE="$PROJECT_DIR/.local/cache/go-mod"

go -C cli build -o "$PROJECT_DIR/.local/cache/external-cli/yingce" ./cmd/yingce
go -C backend build -o "$PROJECT_DIR/.local/cache/external-cli/server" ./cmd/server

CANVAS_BACKEND_ADDR=127.0.0.1:18081 \
CANVAS_BACKEND_DATA_DIR="$PROJECT_DIR/.local/project-workbench-debug" \
CANVAS_DATABASE_DRIVER=sqlite \
CANVAS_CORS_ORIGINS=http://127.0.0.1:3001 \
CANVAS_PUBLIC_BASE_URL=http://127.0.0.1:3001 \
CANVAS_REGISTRATION_ENABLED=false \
"$PROJECT_DIR/.local/cache/external-cli/server"
```

不要覆盖已存在的开发数据库。需要完全重新开始时，先备份当前目录并明确安排新测试数据；不要删除现有目录来修复迁移错误。此处保留关闭公开注册，通过站点已有初始化/账号管理流程准备专用测试账号，不在脚本或文档中保存密码。

前端另开终端，在仓库根目录执行：

```bash
cd web
bun install --frozen-lockfile
VITE_API_PROXY_TARGET=http://127.0.0.1:18081 \
  bun run dev --host 127.0.0.1 --port 3001 --strictPort
```

这是可复用的 Vite 联调入口。本轮实际页面验收使用构建后的前端和同源代理：`bun run build` 后执行 `VITE_API_PROXY_TARGET=http://127.0.0.1:18081 node node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 3001 --strictPort`。不要强制 `bun --bun` 运行 Vite preview：本机 Bun 1.3.9 在 WebSocket 关闭时因缺少 `socket.destroySoon` 退出；改用现有 Node 后重新验收音视频播放及实时同步通过。需要验证内置云端 Agent 时，额外按项目 Agent 运行要求安装 `backend/agent-runtime/pi` 依赖；外部 CLI 本身不需要调用 LLM 或启动独立客户端守护进程。

访问 [本机工作台](http://127.0.0.1:3001)，并检查 [后端就绪接口](http://127.0.0.1:18081/api/health/ready)。就绪只证明服务和迁移入口可用，后续仍需真实登录和业务操作。

## 2. 配置 CLI 并由网页授权

第三个终端从仓库根目录运行。以下 Shell 函数仅为本机示例固定 origin 和输出格式，不写入用户的全局 Shell 配置。

```bash
PROJECT_DIR="$(pwd)"
export YINGCE_STATE_DIR="$PROJECT_DIR/.local/cache/external-cli/state"
yingce() {
  "$PROJECT_DIR/.local/cache/external-cli/yingce" "$@" \
    --profile local-verification \
    --server http://127.0.0.1:3001 --allow-local-http --json
}

yingce version
yingce auth login \
  --scopes canvas.read,canvas.write,resource.read,resource.write,drama.read,drama.write,generation.submit
```

用户在同站点 `/auth/device` 页面登录，核对 userCode、设备和 scopes 后决定是否批准；CLI 不读取网页 Cookie。默认安全存储需要系统 credential helper。如果本机明确选择临时文件凭据，将 `--credential-store file` 加到 `auth login`；该选择写入 profile，后续命令沿用。本轮隔离验证使用了这一显式文件方案。

不自动打开浏览器时可加 `--no-browser --no-wait`，完成网页批准后运行 `yingce auth wait`。deviceCode、token 和 refresh token 保留在私有状态，不能复制进测试报告。

```bash
yingce auth status
yingce capabilities
yingce doctor
yingce schema
```

## 3. 画布、资源和恢复验证

在专用测试目录执行命令，避免把绑定写入其他工作项目。把返回的真实 ID 赋给变量，示例占位符不应直接提交。

```bash
mkdir -p "$PROJECT_DIR/.local/cache/external-cli/workspace"
cd "$PROJECT_DIR/.local/cache/external-cli/workspace"

yingce canvas create --title 'CLI 验收画布'
CANVAS_ID='替换为返回的 canvasId'
yingce workspace bind --canvas "$CANVAS_ID"

cat > text-node.json <<'JSON'
{"key":"story/intro","nodeType":"text","title":"剧本草稿","content":"起始剧本"}
JSON
yingce node create --input-file text-node.json
yingce node list
```

更新前用 `node show NODE_ID` 读取当前字段，在输入中提交 `patch` 和 `expectedFields`。用旧值提交不同新值应返回冲突；用相同目标值重放可能作为幂等更新接受，不能将其误判为冲突测试失败。删除必须带当前 `hash`，删除后复用旧 key 应拒绝。

```bash
yingce asset upload ./reference.png --key cast/reference --operation-id upload-verification-01
RESOURCE_ID='替换为返回的 resourceId'
yingce asset download "$RESOURCE_ID" --output ./download.png
```

再次以完全相同的文件、key 和 operation ID 执行上传，确认 resource/node 不重复。中断分片或在上传完成前重启测试后端，再执行原命令；成功不能通过换 operation ID 掩盖。比较源文件和下载文件的 SHA-256，另检查报告中的 `verifiedServerHash`，区分“有服务端摘要可校验”和“只有本地计算摘要”。

一般写入响应丢失使用 `yingce operation resume OPERATION_ID`。同 operation ID 换正文应返回冲突。任务等待超时退出码为 20；结果未知为 8；均不应自动建立第二个收费任务。

## 4. 三方同步与短剧草稿

在当前 `.yingce/project.json` 保留 server、canvasId 等真实绑定，增加：

```json
{
  "syncMode": "canvas",
  "entries": [
    {"key":"story/intro","objectType":"text","file":"story.md","title":"剧本草稿"}
  ]
}
```

这段是增补字段，不是替换完整绑定文件。先使 `story.md` 与远端文本一致，执行 `drama diff`、`drama push` 建立基线。之后分别检查本地改动推送、远端改动拉取，以及两边不同修改时的冲突拒绝。

```bash
yingce drama diff
yingce drama push
yingce drama pull
```

冲突解决文件逐项指定 `key`、`choice=local|remote` 和 diff 返回的 `baseHash/localHash/remoteHash`。选 local 用 `drama push --resolution-file resolution.json`；选 remote 用 `drama pull --resolution-file resolution.json`。在准备解决后再次修改远端，原解决文件必须失败，不能覆盖更新。当前只支持 text 整文件，不支持 sectionId、制作台正文同步或缺文件自动删除远端。

短剧草稿验证使用 `drama init --input-file project.json`，输入示例：

```json
{
  "name": "CLI 草稿验收",
  "sourceFormat": "script",
  "chapters": [{"title":"第一集","text":"角色在雨夜街头寻找线索。"}]
}
```

CLI 强制以 `start=false` 创建。随后用 `drama chapter/cast list/show` 取得 ID/hash，测试 chapter 更新、旧 hash 拒绝、cast 新增修改、`drama pause`。`drama export --drama ID --format assets --output assets.zip` 取得真实 ZIP 后再打开检查。本轮已验 assets 格式；不要据此报告自动开拍、计费放行或剪映格式均已通过。

## 5. 媒体工具、打包与验证清单

```bash
yingce media tools
yingce media probe ./clip.mp4
yingce media frames ./clip.mp4 --output ./frames-new --max-frames 12 --fps 1

cat > clips.json <<'JSON'
{"files":["./clip01.mp4","./clip02.mp4"]}
JSON
yingce media compose --input-file clips.json --output ./combined.mp4
yingce media probe ./combined.mp4
```

`frames` 要求新输出目录，`compose` 不覆盖现有文件且只做兼容编码的流复制。检查实际帧、视频和时长。本轮发现系统 ffmpeg 命令存在但动态库缺失，已改用隔离的可运行二进制完成验收；产品不会自动修改系统安装，`media tools` 会把这种情况报告为不可用。

回到仓库根目录：

```bash
go -C cli test -race ./...
bash scripts/build-cli.sh
```

包输出位于 `.local/cache/cli-release/releases/<VERSION>/`。先解压当前平台归档，再用 `python3 scripts/install-cli.py --package "$PACKAGE_DIR" --bin-dir .local/tmp/cli-install/bin --skills-dir .local/tmp/cli-install/skills` 验证离线安装；`PACKAGE_DIR` 为实际解压目录。安装器校验包内 SHA256SUMS，篡改文件必须导致安装失败，目标目录保持未写入。后续增加的原生安装器、Web 镜像分发和 Linux 容器验收见 [CLI 分发隔离验收](cli-distribution-local-verification.md)。不要将交叉构建成功写成五个平台都已安装运行。

| 验证对象 | 本轮证据 | 结论 |
| --- | --- | --- |
| 主流程 | `cli-smoke.json` | 31 步通过，含预期冲突/拒绝 |
| 补充短剧及同步 | `cli-extra-smoke.json` | 15 步通过，assets ZIP 已打开 |
| 跨重启上传 | `upload-restart-smoke.json` | 原 operation/文件恢复成功 |
| 三媒体生成 | `generation-smoke.json` | 28 次命令通过；重复提交、视频超时续等、落盘回写、下载摘要均核对 |
| 工作流恢复 | `workflow-smoke.json` | 23 次命令通过；视频在运行中重启后端，原 taskId 保留，下游按依赖完成 |
| 真实浏览器 | `browser-smoke.json` | 网页批准授权、管理列表、图片预览、音视频播放、CLI 改名即时同步通过 |
| 安装与篡改 | `installer-smoke.json` | macOS arm64 隔离安装/升级、篡改拒绝通过 |
| 本地媒体 | `media-smoke.json` | 抽帧与合成检查通过，两段 1 秒合成为 2 秒 |
| 既有后端回归 | `external-existing-app-regression.jsonl`、`external-existing-canvas-regression.jsonl`（缓存根目录） | 含子用例 208 项通过；3 项依赖 PostgreSQL/Redis 而跳过 |

报告保留于 `.local/cache/external-cli/`，不要提交私有 state、数据库、媒体或凭据。完成后分别停止自己启动的终端服务；撤销测试授权用 `auth logout`，离线清理只能报告本地凭据已清除，不能宣称远端已撤销。
