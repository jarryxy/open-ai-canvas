export function apimartSpecs({ ref, omit, coalesce, map, filter, eq, ne, gt, gte, lte, and, len, lower, conditional, sorted, bearer, jsonCreate }) {
  const model = ref("request.model");
  const is = (...models) => ({ $in: [model, models] });
  const implies = (condition, assertion) => conditional(condition, assertion, true);
  const rule = (assert, message) => ({ assert, message });
  const images = sorted(ref("request.images"));
  const urls = (media) => map(media, "media", ref("media.value"));
  const poll = { method: "GET", path: "/v1/tasks/{{taskId}}", query: { language: "zh" } };
  const response = (kind) => ({
    taskId: coalesce(ref("response.data.0.task_id"), ref("response.data.id"), ref("taskId")),
    status: conditional(ne(coalesce(ref("response.code"), 200), 200), "failed", coalesce(ref("response.data.status"), ref("response.data.0.status"), "pending")),
    message: coalesce(ref("response.data.error.message"), ref("response.error.message"), ref("response.message")),
    errorPaths: ["error.code"],
    // ApiMart puts every delivered URL in the first result group's URL array.
    [kind + "s"]: conditional(eq(ref("response.data.status"), "completed"), ref(`response.data.result.${kind}s.0.url`)),
    usage: ref("response.data.usage"),
    resultEphemeral: true
  });
  const common = { baseUrl: "https://api.apimart.ai", auth: bearer, poll };
  const seedream = is("seedream-5-5", "seedream-5-0-pro");
  const imageResolution = lower(ref("request.output.resolution"));
  const imageCount = coalesce(ref("request.output.count"), 1);
  const image = {
    ...common,
    providerId: "apimart-image", name: "ApiMart 异步图片", vendor: "ApiMart", capability: "image",
    imageParameters: [
      { name: "size", label: "画幅比例", type: "string", binding: "aspectRatio", encoding: "ratio", pricing: true },
      { name: "imageResolution", label: "分辨率", type: "string", binding: "resolution", pricing: true },
      { name: "count", label: "生成数量", type: "integer", binding: "imageCount", min: 1, max: 4, step: 1, default: 1 }
    ],
    params: [
      ["model", "string", true, "model", "目录配置的 ApiMart 上游模型 ID。"],
      ["prompt", "string", true, "prompt", "图片生成或编辑提示词。"],
      ["images", "media[]", false, "image_urls", "按顺序发送参考图 URL 或 Data URI；不支持蒙版。"],
      ["imageCount", "integer", false, "n", "Nano banana 2.1 官方版支持 1–4 张，其余模型仅 1 张。"],
      ["aspectRatio", "string", false, "size", "宽高比；可用值由目录逐模型限定。"],
      ["resolution", "string", false, "resolution", "独立分辨率档位，不映射到 quality。"],
      ["providerOptions", "object", false, "output_format", "Seedream 可通过 apimart-image.output_format 选择 png 或 jpeg。"]
    ],
    validations: [
      rule(is("gpt-image-2", "seedream-5-5", "seedream-5-0-pro", "gemini-nano-banana-2.1", "gemini-nano-banana-2.1-ext"), "不支持的 ApiMart 图片模型。"),
      rule(and(gte(imageCount, 1), lte(imageCount, conditional(is("gemini-nano-banana-2.1"), 4, 1))), "该 ApiMart 模型不支持此出图数量。"),
      rule(lte(len(images), conditional(seedream, 10, conditional(is("gpt-image-2"), 15, 100))), "参考图数量超过模型上限。"),
      rule(eq(len(filter(images, "media", eq(ref("media.role"), "mask"))), 0), "ApiMart 当前图片协议不支持蒙版。"),
      rule(implies(ne(imageResolution, ""), { $in: [imageResolution, conditional(seedream, ["1k", "1.5k", "2k"], ["1k", "2k", "4k"])] }), "不支持的图片分辨率档位。"),
      rule(implies(and(is("gemini-nano-banana-2.1-ext"), { $in: [ref("request.output.aspectRatio"), ["1:4", "4:1", "1:8", "8:1"]] }), { $in: [imageResolution, ["", "1k"]] }), "Nano banana 2.1 Ext 极端宽高比仅支持 1K。")
    ],
    create: jsonCreate("/v1/images/generations", {
      model, prompt: ref("request.prompt"), n: imageCount,
      size: omit(ref("request.output.aspectRatio")),
      resolution: omit(conditional(is("gpt-image-2"), imageResolution, { $upper: imageResolution })),
      image_urls: omit(urls(images)),
      output_format: omit(conditional(seedream, ref("request.providerOptions.apimart-image.output_format")))
    }),
    response: response("image"),
    notes: "依据 https://docs.apimart.ai/cn 的各模型图片文档及 tasks/status。所有模型均以 JSON 提交 /v1/images/generations，不走 multipart edits。创建读取 data[0].task_id，查询读取 data.status 和 data.result.images[0].url 数组，保留全部成品图；异步失败读取 data.error.message。当前接入普通文生图/参考图编辑，不开放图层拆分、透明背景或官方兜底切换。Gemini 官方版无固定参考图张数上限，目录使用宿主上限 100；Ext 总参考图不得超过 60 MB，该合计限制仍由上游校验。"
  };

  const magi = is("magi-2");
  const seed25 = is("seedance-2.5", "seedance-2-5-flash");
  const seedance = is("seedance-2.0", "seedance-2.5", "seedance-2-5-flash");
  const h3 = is("MiniMax-H3", "MiniMax-H3-Max", "MiniMax-H3-Lite");
  const wan = is("wan3.0-video");
  const muse = is("muse-video-ext");
  const grok = is("grok-imagine-1.5-video-ext");
  const frames = filter(images, "media", { $in: [ref("media.role"), ["first_frame", "last_frame"]] });
  const references = filter(images, "media", { $in: [coalesce(ref("media.role"), "reference_image"), ["reference", "reference_image"]] });
  const hasFrames = gt(len(frames), 0);
  const videos = sorted(ref("request.videos"));
  const audios = sorted(ref("request.audios"));
  const hasReferences = gt({ $add: [len(references), len(videos), len(audios)] }, 0);
  const duration = coalesce(ref("request.output.duration"), 5);
  const resolution = lower(ref("request.output.resolution"));
  const ratio = ref("request.output.aspectRatio");
  const maxImages = conditional(is("seedance-2.5"), 30, conditional(grok, 14, conditional({ $or: [magi, wan, is("seedance-2-5-flash")] }, 10, 9)));
  const maxAV = conditional(is("seedance-2.5"), 10, conditional({ $or: [magi, wan, is("seedance-2-5-flash")] }, 5, conditional({ $or: [grok, muse] }, 0, 3)));
  const resolutions = conditional(magi, ["1080p"], conditional(muse, ["720p"], conditional(is("MiniMax-H3"), ["768p", "2k"], conditional(is("MiniMax-H3-Max"), ["480p", "768p", "1080p"], conditional(is("MiniMax-H3-Lite"), ["480p", "768p"], conditional(seed25, conditional(is("seedance-2-5-flash"), ["480p", "720p"], ["480p", "720p", "1080p", "4k"]), conditional(is("seedance-2.0"), ["480p", "720p", "1080p", "4k"], ["480p", "720p", "1080p"])))))));
  const video = {
    ...common,
    providerId: "apimart-video", name: "ApiMart 异步视频", vendor: "ApiMart", capability: "video",
    poll: { ...poll, intervalSeconds: 5 },
    requiresPublicMediaUrls: true,
    videoReferences: { layout: "image-urls", token: "图片{n}", dramaTailFrame: "reference-image" },
    params: [
      ["model", "string", true, "model", "ApiMart 上游模型 ID；Flash 使用 seedance-2-5-flash，Grok 使用 grok-imagine-1.5-video-ext。"],
      ["prompt", "string", true, "prompt", "视频提示词。"],
      ["images", "media[]", false, "image_urls / image_with_roles", "参考图使用 image_urls，首尾帧按显式角色发送 image_with_roles；两组不混用。"],
      ["videos", "media[]", false, "video_urls", "参考视频公网 URL，Muse 和 Grok 不支持。"],
      ["audios", "media[]", false, "audio_urls", "参考音频公网 URL，Muse 和 Grok 不支持。"],
      ["duration", "integer", false, "duration", "指定整数秒，按模型限定范围。"],
      ["aspectRatio", "string", false, "size / aspect_ratio", "Seedance 2.5 首尾帧固定发送 adaptive。"],
      ["resolution", "string", false, "resolution", "MiniMax/Wan 使用大写档位，其余小写；按模型限定取值。"],
      ["generateAudio", "boolean", false, "generate_audio / audio", "MAGI/Seedance 发 generate_audio，Wan 发 audio；MiniMax/Muse 使用模型默认声音。"],
      ["watermark", "boolean", false, "watermark", "仅向支持模型发送；H3 Max 1080P 必须省略。"]
    ],
    validations: [
      rule(is("magi-2", "seedance-2.5", "seedance-2-5-flash", "seedance-2.0", "MiniMax-H3", "MiniMax-H3-Max", "MiniMax-H3-Lite", "wan3.0-video", "muse-video-ext", "grok-imagine-1.5-video-ext"), "不支持的 ApiMart 视频模型。"),
      rule(and(gte(duration, conditional(grok, 1, conditional({ $or: [wan, muse] }, 2, conditional(is("MiniMax-H3-Max"), 5, 4)))), lte(duration, conditional({ $or: [magi, seed25, wan] }, 30, conditional(muse, 10, 15)))), "视频时长超出模型范围。"),
      rule(implies(ne(resolution, ""), { $in: [resolution, resolutions] }), "不支持的 ApiMart 视频分辨率。"),
      rule(lte(len(references), maxImages), "参考图数量超过模型上限。"),
      rule(and(lte(len(videos), maxAV), lte(len(audios), maxAV)), "参考视频或音频数量超过模型上限。"),
      rule(eq({ $add: [len(frames), len(references)] }, len(images)), "不支持的图片角色。"),
      rule(implies(hasFrames, eq(hasReferences, false)), "首尾帧与参考素材请分开提交。"),
      ...["first_frame", "last_frame"].map((role) => rule(lte(len(filter(frames, "media", eq(ref("media.role"), role))), 1), "首帧和尾帧各最多一张。")),
      rule(implies(gt(len(filter(frames, "media", eq(ref("media.role"), "last_frame"))), 0), gt(len(filter(frames, "media", eq(ref("media.role"), "first_frame"))), 0)), "尾帧必须搭配首帧。"),
      rule(implies(muse, eq(hasFrames, false)), "Muse 仅支持参考图，不支持首尾帧控制。"),
      rule(implies(and(grok, eq(resolution, "1080p")), and(eq(len(references), 0), eq(len(filter(frames, "media", eq(ref("media.role"), "last_frame"))), 0))), "Grok 1080P 只支持文生或仅首帧。"),
      rule(implies(and(magi, hasFrames), ne(ratio, "21:9")), "MAGI 首尾帧不支持 21:9。"),
      rule(implies(and({ $or: [h3, is("seedance-2.0")] }, gt(len(audios), 0)), gt({ $add: [len(references), len(videos)] }, 0)), "参考音频需要搭配参考图或视频。"),
      rule(implies(and(is("MiniMax-H3-Lite"), eq(hasFrames, false)), { $not: { $in: [ratio, ["auto", "adaptive"]] } }), "H3 Lite 文生和参考模式需要具体比例。")
    ],
    create: jsonCreate("/v1/videos/generations", {
      model, prompt: ref("request.prompt"), duration,
      size: omit(conditional({ $or: [seedance, wan, grok] }, conditional(and(seed25, hasFrames), "adaptive", ratio))),
      aspect_ratio: omit(conditional({ $or: [magi, h3, muse] }, conditional({ $in: [ratio, ["auto", "adaptive"]] }, null, ratio))),
      resolution: omit(conditional({ $or: [h3, wan] }, { $upper: resolution }, resolution)),
      image_urls: omit(urls(references)),
      image_with_roles: omit(map(frames, "media", { url: ref("media.value"), role: ref("media.role") })),
      video_urls: omit(urls(videos)), audio_urls: omit(urls(audios)),
      omni_reference_task_type: omit(conditional(and({ $or: [magi, seed25] }, hasReferences), "reference")),
      generation_type: omit(conditional(and(wan, hasReferences), "reference")),
      generate_audio: omit(conditional({ $or: [magi, seedance] }, coalesce(ref("request.output.generateAudio"), ref("request.generateAudio")))),
      audio: omit(conditional(wan, coalesce(ref("request.output.generateAudio"), ref("request.generateAudio")))),
      watermark: omit(conditional({ $or: [seed25, wan, and(h3, { $not: and(is("MiniMax-H3-Max"), eq(resolution, "1080p")) })] }, coalesce(ref("request.output.watermark"), ref("request.watermark"))))
    }),
    response: response("video"),
    notes: "依据 https://docs.apimart.ai/cn/api-reference/videos/ 各模型文档。仅开放文生视频、首尾帧和参考生成，Muse 仅文生/参考图，不将参考图伪装成首帧；不开放 edit/extend/draft。参考素材须为公网 URL，保留素材顺序。MAGI/Seedance 2.5 明确 reference 模式，Wan 明确 generation_type，防止图片被误判为首帧。返回 data[0].task_id 后使用统一任务查询；读取 data.result.videos[0].url 数组，临时作品交给宿主转存。官方文档与价格入口：https://docs.apimart.ai/cn/api-reference/tasks/status 、https://apimart.ai/pricing 。"
  };
  return { id: "apimart", version: "1.0.0", name: "ApiMart 图片与视频", vendor: "ApiMart", providers: [image, video] };
}
