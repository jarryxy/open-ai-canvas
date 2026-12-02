# 服务商目录

`catalog.json` 是准备发布到自托管目录的真实目录；`catalog.example.json` 仅作格式示例。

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
