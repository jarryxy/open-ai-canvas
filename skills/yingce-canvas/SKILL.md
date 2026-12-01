---
name: yingce-canvas
description: 通过 yingce CLI 操作影策画布，上传参考素材，保存图片、视频或音频生成草稿，报价、提交任务、恢复等待并下载结果。用户要求在影策生成或编辑画布内容时使用。
---

# 影策画布

使用已经安装的 `yingce`。先运行 `yingce version --json`、`yingce auth status --json` 和 `yingce capabilities --json`，再用 `yingce model list --mode image --json` 或相应模式取得当前模型。服务合同、能力、价格由当前服务返回，不能从示例猜测。

## 授权与范围

- 没有授权时运行 `yingce auth login --server https://用户指定的站点`，让用户在同站点网页完成授权。生成需要显式申请 `generation.submit`，例如 `--scopes canvas.read,canvas.write,resource.read,resource.write,generation.submit`；授权页面是否同意由用户决定。
- 默认凭据存系统安全存储 helper。不可用时告知原因，用户明确选择后才用 `--credential-store file`。本地测试 HTTP 必须明确加 `--allow-local-http`，且仅支持 localhost。
- 通过 `yingce workspace show --json` 检查绑定。先列画布或明确创建，再 `workspace bind --canvas ID`。不要用标题猜测目标画布，不要静默改站点。

## 创作流程

1. 读取 `yingce schema --json`，并读取目标节点及引用素材。CLI 输入 JSON 不接受供应商密钥、任意上游地址、任务状态或内部 metadata。
2. 参考图先 `yingce asset upload ./reference.png --key cast/hero/base --json`。保存返回的资源和节点 ID，后续引用复用同一资产。
3. 用 UTF-8 JSON 写 `node.create` 输入，至少包含稳定 `key`、`nodeType`、`title`；生成节点使用已有 `generationSpec` 合同。运行 `yingce node create --input-file node.json --json`。可先从 `schema` 输出和当前模型约束构造，不硬编码模型参数。
4. `yingce generation quote --key shots/01/image --json` 冻结草稿和参考；向用户或调用任务的既有预算策略报告费用边界，再 `yingce generation submit --quote-id ID --max-cost 十进制积分 --json`。预算不能自动加大。保存草稿不代表已经生成，submit 成功只代表已受理。
5. `yingce task wait TASK_ID --timeout 180s --output ./out --json`。等待超时继续查原任务；完成后检查实际媒体内容与目标节点。任务完成不能替代画面、口型、连续性等内容验收。

更新节点使用 `node show` 返回的原字段，提交 `patch` 与 `expectedFields`。遇到冲突重新读取并明确合并，不覆盖网页刚改的内容。删除必须先读取 `hash` 并传 `--expected-hash`。

## 恢复

- stdout 是 JSON，stderr 是进度。退出码 20 表示等待超时；8 表示提交结果未知；5 表示冲突；6 表示费用需要重新授权。
- 写操作在发出前保存 operation ID。响应丢失运行 `yingce operation resume 原ID --json`；不可换新 ID 盲目重复生成。
- 上传中断用同一文件、key 和原 `--operation-id` 重跑 `asset upload`；CLI 会补缺片，上传完成后只恢复导入。
- 下载中断用同一资源和 output 重试，保留 `.part`；校验失败不把半文件交付。
- 已受理任务在 CLI 退出后继续执行。撤销客户端授权不代表任务已取消；取消使用 `task cancel` 并重新查询最终状态。

当前发行版仅支持 capabilities 明确开放的命令。工作流可用时，`workflow plan --input-file plan.json` 接收已生成的 quoteId 和依赖顺序，`workflow run ID --max-cost 总积分` 执行；报价到期会等待重新授权，不自动改模型、重新报价或重复付费。尚未产生的参考素材不能伪装成已冻结输入。不要将制作台文件同步、未来引用绑定或世界引擎导出设计当成已实现 API。
