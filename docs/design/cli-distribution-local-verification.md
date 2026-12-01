# CLI 介绍与安装分发：本机隔离验收

## 实现范围

- Web `/cli` 与工作台、画布、短剧制作台三个右上角入口；支持返回来源页面。
- 两张创作卡片使用同一 `yingce`，分别生成画布或短剧 Skill 引导。短剧指令额外申请 `drama.read/write`，均不自动申请付费生成权限。
- Bash、PowerShell、CMD 安装入口，版本化五平台包、发行清单和 SHA-256；包中同时包含两份 Skill 和可选 Python 离线安装器。
- Web 镜像从独立 `/opt/canvas-cli` 分发，缺失文件 404，不使用 SPA 回退；镜像回滚同步切换下载版本。
- 发布流水线一次构建分发产物供 Web 双架构镜像及 Release 使用；镜像内执行 HTTP 验收。Quality checks 增加 macOS、Linux、Windows 原生安装回归，推送前脚本增加当前平台安装检查。

## 隔离方式

源码快照及测试输出保存在仓库忽略的 `.local/tmp/cli-validation/`。前端使用该快照构建真实 Web 镜像，测试容器 `yingce-cli-web-isolated` 只绑定 `127.0.0.1:18090`。后端复用此前编译的外部 CLI 测试服务二进制（本轮未修改后端代码），以 `127.0.0.1:18091` 和快照内独立 `.local/project-workbench-debug` 数据目录启动，使用新建测试账号。Nginx 仅将后端上游地址替换为测试端口，其余路由保持产品配置。

CLI、Skill 和凭据均写入隔离测试目录，没有改动用户现有 CLI 安装或默认凭据。已有 `3001` 前端与 `18081` 后端未替换。

## 已完成验收

| 范围 | 结果与证据 |
| --- | --- |
| 前端专项 | `cli-install-instructions.test.ts` 3 项通过；验证站点地址、Skill 分流、拒绝非 origin 输入、公开介绍与受保护授权边界 |
| 前端质量 | 隔离快照 `bun run build`、`bun run typecheck`、`bun run lint` 通过；构建仍有项目现有的大 chunk / 动态导入提示 |
| 打包 | 五平台构建通过；Windows zip、其他平台 tar.gz；修复 macOS AppleDouble 文件进入归档的问题 |
| macOS arm64 安装 | 安装、真实二进制版本、两份 Skill、托管升级、非托管保护、替换失败回滚、损坏包拒绝通过 |
| Linux arm64 安装 | 在独立 Linux 容器执行相同安装回归，通过 |
| Docker 构建 | 真实根 Dockerfile 的 `cli-prebuilt` Web 镜像构建及默认 `cli-build` 源码打包阶段均通过 |
| HTTP 分发 | `/cli`、`/cli/`、三个脚本、两层 manifest、五个包长度与摘要、SHA256SUMS、缺失文件 404 通过 |
| 授权链路 | 从测试站下载安装，浏览器登录并查询设备请求；测试 API 批准后，CLI `auth wait/status`、`capabilities`、`doctor` 成功；未申请生成权限 |
| 真实业务调用 | 已授权的下载版 CLI 成功创建测试画布和短剧草稿；浏览器能打开两者 |
| 浏览器交互 | 三处入口、返回原画布与短剧、两卡片复制成功反馈、安装命令展开、授权管理链接、直接刷新通过 |
| 布局 | 实际页面浅色、深色及桌面双卡片检查；390px 手机单列与长命令换行正常，页面宽度与滚动宽度均为 390px |
| 流水线静态检查 | 两个 workflow YAML 解析成功；`git diff --check` 通过 |

本地测试使用仓库当前 `VERSION`，不代表对应版本已发布。安装回归日志为 `mac-install.log`、`linux-install.log`，镜像构建日志为 `docker-build.log`、`docker-source-cli.log`，HTTP 分发日志为 `http-distribution.log`；均在上述隔离目录，不提交含账号或凭据的测试文件。

## 尚未覆盖

- Windows 原生执行与 Linux amd64 / macOS amd64 实机安装；Windows 安装器已接入 CI，当前仅完成其包的构建与 HTTP 摘要校验。
- GitHub Actions 实际运行、GHCR 推送、多架构发布与正式 Release 附件下载。本轮按要求不推送，因此未触发这些流程。
- 系统 credential helper、生产 PostgreSQL/Redis/对象存储、真实付费生成；本轮授权使用显式隔离文件凭据，不涉及模型费用。
- 推送前全量验证脚本尚未执行；后续推送仍须按仓库要求在干净提交上完成相应检查。

用户体验仍待最终确认，已同步到专题文档与待测试清单。
