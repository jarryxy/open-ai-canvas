# 服务商目录

`catalog.json` 是准备发布到自托管目录的真实目录；`catalog.example.json` 仅作格式示例。

## ApiMart

ApiMart 长期展示，包含 5 个图片模型和 10 个视频模型。Base URL 为 `https://api.apimart.ai`，Key 在 [ApiMart API Key](https://apimart.ai/keys) 创建。先发布并加载 `apimart.yingce-plugin` 1.0.0（`apimart-image`、`apimart-video` 两个 Provider），再发布静态目录；只修改本仓库不会更新线上目录或已安装渠道。

图片：`gpt-image-2`、`seedream-5-5`、`seedream-5-0-pro`、`gemini-nano-banana-2.1`、`gemini-nano-banana-2.1-ext`。视频：`magi-2`、`seedance-2.5`、`seedance-2.5-flash`、`seedance-2.0`、`MiniMax-H3`、`MiniMax-H3-Max`、`MiniMax-H3-Lite`、`wan3.0-video`、`muse-video-ext`、`grok-imagine-1.5-video-apimart`。

目录的 `modelKey` 保留上述名称；按当前官方文档，Flash 的 `providerModelKey` 使用 `seedance-2-5-flash`（带点写法不受支持），Grok 使用 `grok-imagine-1.5-video-ext`（价格接口仍返回 canonical 名 `grok-imagine-1.5-video-apimart`）。模型能力以 [ApiMart 文档](https://docs.apimart.ai/cn) 为依据，所有生成都异步查询 `GET /v1/tasks/{task_id}`。不复用 OpenAI 同步图片协议。

价格来自公开 `GET https://api.apimart.ai/api/pricing/model?model=<上游模型名>` 的标价字段（`resolution_prices`、`billing_tiers`、`input_image_price`），暂按固定 **1 美元 = 7 元**折算；这是目录配置假设，不是实时汇率，也不使用会员或账户专属折扣。Seedream 普通生成使用 `image_usage`，包含输入图片费用和按实际输出像素分档；Seedance 2.5 / Flash 使用 token 档并配置参考视频 token 价。Nano banana 官方版按分辨率的预扣单价估算，不能完整表示上游文本/图片分别计价的 token 账单。Seedance 2.0 和 H3 系列当前仅配置输出秒价，参考视频与超免费张数图片附加费未纳入目录；安装前应按实际账户报价和使用方式调整，不能将这些成本配置视为完整上游实扣金额。

本次开放普通文生图/参考图编辑、文生视频、首尾帧和多模态参考（按模型差异）；未开放图片拆层、蒙版、视频编辑/延长或 Draft。Muse 只支持文生/参考图；图片不是精确首帧。Nano banana 参考图 100 张是宿主上限，不是官方保证；Ext 图片合计 60 MB、Muse 图片合计 11 MiB 等限制仍由上游校验。真实 Key 鉴权、生成、媒体转存及账单待联调。

## 其他服务商

DeepSeek 条目长期展示，接入 `deepseek-flash` 和 `deepseek-v4-pro`，通过现有 `chat-completion` 协议调用 `https://api.deepseek.com/chat/completions`。依据 [官方模型与价格](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) 配置 1M 上下文、384K 最大输出；[思考模式](https://api-docs.deepseek.com/zh-cn/guides/thinking_mode/) 支持 off/low/high/max，默认 high。

DeepSeek 目录价格采用高峰价（人民币元/百万 token）：Flash 输入 2、输出 8、缓存命中 0.04；V4 Pro 输入 9、输出 27、缓存命中 0.30。官方空闲时段半价，当前目录不支持自动按时段切价，安装后的价格仍按固定配置计算。高峰为北京时间工作日（不含中国法定节假日）9:00–12:00、14:00–18:00，其余为空闲时段。

Flash 开启图片输入，按应用现有能力配置上限限制为 100 张、单图 32 MiB；官方最多 600 张，另有请求体 48 MiB、图片总大小及像素限制，不能将本地单图校验视为完整上游校验，详见 [图像理解](https://api-docs.deepseek.com/zh-cn/guides/vision/)。V4 Pro 不开启图片或视频输入。提示词字符上限采用应用允许的 1000000 字符，与 token 上限分别约束。真实密钥、流式输出、工具调用和账单仍需联调。

默认目录为 `https://drama-providercatalog.yuencode.cn/v1/catalog.json`，默认 Logo 根地址为 `https://drama-providercatalog.yuencode.cn`。后端支持 `CANVAS_PROVIDER_CATALOG_URL` 和 `CANVAS_PROVIDER_CATALOG_LOGO_BASE` 覆盖；未填或空白使用默认值。请填写包含 `https://` 的完整 URL。`CANVAS_PROVIDER_CATALOG_DISABLED=1` 关闭目录读取，不影响已安装渠道。Compose 已透传这三个变量，修改后重新创建后端容器；宿主机运行需重启后端进程。

缓存记录绑定目录 URL 和 Logo 根地址，切换任一地址时不会加载另一来源的旧快照；旧版无来源标记的缓存也会重新拉取。代码配置变更不会自动部署静态站点，须另行将 JSON 和 Logo 发布到目标域名。

火山方舟条目长期展示，包含 Seedream 5.5、5.0-flash、5.0-pro 和 Seedance 2.5、2.5-flash、2.0、2.0-mini、2.0-fast；不接入 5.0-lite、4.5。Base URL 为 `https://ark.cn-beijing.volces.com/api/v3`，使用推理 API Key。`GET /models` 仅验证鉴权和模型可见性，不证明账号已开通实际调用权限。

价格依据 [官方价格](https://ark.volcengine.com/region:cn-beijing/docs/model-pricing.md)，能力依据 [图片 API](https://ark.volcengine.com/region:cn-beijing/docs/image-generation-api.md) 和 [视频 API](https://ark.volcengine.com/region:cn-beijing/docs/create-video-generation-task-api.md)。视频 `referenceVideoBilling` 开启时，每档必须填写 `referenceVideoOutputPerMillion`（人民币元/百万输出 token）；图片使用 `image_usage` 和 `imagePricing`，该结构价格明确采用 microcredits（1 元 = 1000000），包括输入单价、免费输入张数、输出像素上限与单价。5.0-pro 通过 `layerDecomposition` 区分普通生成与拆层价格。加价只作用于金额，不改变免费张数及像素边界。

发布顺序：先发布支持新增目录价格字段的后端与前端，并加载 Seedream 2.2.0 插件包，再发布静态目录。修改本文件和 JSON 不会自动更新线上目录，也不会修改已安装渠道的价格。

当前添加秘塔，广告期从添加时起一年（具体时间见 JSON）。卡片按北京时间显示完整起止年份、明确到期日和剩余天数。

长期推广配置：在服务商对象中设置 `"permanent": true`，保留 `startsAt`，可以省略 `endsAt`。此时到达开始时间后持续展示，卡片显示“长期推广 · 无到期日”。定期推广保持 `permanent` 不填或为 `false`，必须设置晚于开始时间的 `endsAt`。秘塔仍按已确认的一年展示，没有自动改为长期。平台 Logo 从 https://metaso.cn 官网左上角内联 SVG 采集，保存在 `logos/metaso.svg`；模型 Logo 使用产品现有的 `minimax` 标识。

秘塔价格按用户确认的每秒计费：480P 0.075 元、768P 0.09 元、1440P（2K）0.18 元。1 元 = 1 积分。

发布时目录结构应为：

```
/srv/yingce-catalog/v1/catalog.json
/srv/yingce-catalog/v1/logos/metaso.svg
```

已部署至服务器，`https://ai.yingce.tv/v1/catalog.json` 与秘塔 Logo 均验证返回 HTTP 200。只更新静态目录与 Caddy 站点，未部署影策主应用。目录拉取总超时为 3 秒，失败后普通读取冷却 30 秒，手动刷新仍立即尝试；刷新接口每次只拉取一次，并发刷新共享同一次请求；已有缓存立即返回，过期时后台刷新，不会被网络请求持锁阻塞。源站（绕过 Cloudflare）HTTPS 校验也已通过；HTTP 自动 308 跳转到 HTTPS。当前能力配置支持 4–30 秒，默认 15 秒，参考图/视频/音频为 9/3/3，支持五种生成方式。注意：模型描述中的“2K 最长 15 秒”尚未在本次目录接入中增加按分辨率的联合校验，不能将描述视为已实现的请求限制。真实 API Key 连通与生成尚未联调。
