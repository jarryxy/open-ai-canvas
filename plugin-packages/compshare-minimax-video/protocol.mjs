export function compshareMiniMaxSpec({ ref, omit, coalesce, map, filter, eq, ne, gt, gte, lte, and, len, conditional, sorted, bearer, jsonCreate }) {
  const id = "compshare-minimax-video";
  const option = (key) => ref(`request.providerOptions.${id}.${key}`);
  const rule = (assert, message) => ({ assert, message });
  const oneOf = (value, values) => ({ $in: [value, values] });
  const media = (field, kind) => sorted(coalesce(ref(`request.${field}`), filter(ref("request.inputs"), "media", eq(ref("media.kind"), kind))));
  const images = media("images", "image");
  const videos = media("videos", "video");
  const audios = media("audios", "audio");
  const frames = filter(images, "media", oneOf(ref("media.role"), ["first_frame", "last_frame"]));
  const total = { $add: [len(images), len(videos), len(audios)] };
  const duration = coalesce(ref("request.output.duration"), ref("request.duration"));
  const resolution = { $upper: coalesce(ref("request.output.resolution"), ref("request.resolution"), "768P") };
  const ratio = coalesce(ref("request.output.aspectRatio"), ref("request.aspectRatio"), "16:9");
  const optimize = coalesce(option("use_context_ir"), false);
  const status = ref("response.task.status");
  const mediaBlock = (from, kind, role) => map(from, "media", {
    type: `${kind}_url`, [`${kind}_url`]: { url: ref("media.value") }, role
  });
  return {
    id, providerId: id, version: "1.0.1", name: "优云智算 MiniMax H3", vendor: "优云智算", capability: "video",
    baseUrl: "https://cp.compshare.cn", auth: bearer, requiresPublicMediaUrls: true,
    videoReferences: { layout: "content", token: "<Picture {n}>", dramaTailFrame: "parallel-only" },
    params: [
      ["model", "string", true, "model", "MiniMax-H3。"],
      ["prompt", "string", false, "content[type=text].text", "最多 10000 字符；纯文生视频不能为空。参考素材使用 <Picture N>、<Video N>、<Audio N>。"],
      ["images", "media[]", false, "content[type=image_url]", "首尾帧各 1 张或最多 9 张参考图；两种模式互斥。"],
      ["videos", "media[]", false, "content[type=video_url]", "最多 3 个参考视频。"],
      ["audios", "media[]", false, "content[type=audio_url]", "最多 3 个参考音频，可单独使用。"],
      ["duration", "integer", true, "duration", "4–30 秒整数。"],
      ["resolution", "string", false, "resolution", "480P、768P、1080P、2K、4K；默认 768P。"],
      ["aspectRatio", "string", false, "ratio", "默认 16:9，可显式选择 adaptive。"],
      ["generateAudio", "boolean", false, "mute_audio", "取反：生成声音时不静音。"],
      ["watermark", "boolean", false, "aigc_watermark", "AIGC 水印开关。"],
      ["use_context_ir", "boolean", false, "use_context_ir", "providerOptions.compshare-minimax-video.use_context_ir，默认关闭；开启每任务额外收取 5 优云积分。"],
      ["skill_id", "string", false, "skill_id", "providerOptions.compshare-minimax-video.skill_id，必须同时开启 use_context_ir。"]
    ],
    validations: [
      rule(oneOf(ref("request.model"), ["MiniMax-H3", "minimax-h3-lite"]), "不支持的优云智算 MiniMax H3 模型"),
      rule(and(gte(duration, 4), lte(duration, 30), eq(duration, { $toInt: duration })), "视频时长必须是 4–30 秒整数"),
      rule(oneOf(resolution, ["480P", "768P", "1080P", "2K", "4K"]), "不支持的视频分辨率"),
      rule(oneOf(ratio, ["adaptive", "21:9", "16:9", "4:3", "1:1", "3:4", "9:16"]), "不支持的视频比例"),
      rule(lte(len(ref("request.prompt")), 10000), "提示词最多 10000 字符"),
      rule({ $or: [gt(total, 0), ne({ $trim: ref("request.prompt") }, "")] }, "纯文生视频必须提供提示词"),
      rule(lte(len(images), 9), "最多 9 张参考图片"),
      rule(lte(len(videos), 3), "最多 3 个参考视频"),
      rule(lte(len(audios), 3), "最多 3 个参考音频"),
      rule(lte(total, 12), "参考图片、视频和音频合计最多 12 个"),
      ...["first_frame", "last_frame"].map((role) => rule(lte(len(filter(images, "media", eq(ref("media.role"), role))), 1), "首帧和尾帧各最多 1 张")),
      rule({ $or: [eq(len(frames), 0), eq(total, len(frames))] }, "首尾帧不能与参考图片、视频或音频混用"),
      rule({ $or: [eq(len(option("skill_id")), 0), eq(optimize, true)] }, "使用 Skill 必须开启 use_context_ir")
    ],
    create: jsonCreate("/minimax/v2/video_generation", {
      model: ref("request.model"),
      content: { $concatArrays: [
        conditional(gt(len(ref("request.prompt")), 0), [{ type: "text", text: ref("request.prompt") }], []),
        mediaBlock(images, "image", conditional(oneOf(ref("media.role"), ["first_frame", "last_frame"]), ref("media.role"), "reference_image")),
        mediaBlock(videos, "video", "reference_video"),
        mediaBlock(audios, "audio", "reference_audio")
      ] },
      duration, resolution, ratio,
      mute_audio: { $not: ref("request.output.generateAudio") },
      aigc_watermark: ref("request.output.watermark"),
      use_context_ir: optimize,
      skill_id: omit(option("skill_id"))
    }, { originPath: true }),
    poll: { method: "GET", path: "/minimax/v2/query/video_generation/{{taskId}}", originPath: true },
    response: {
      taskId: coalesce(ref("response.task.id"), ref("response.task_id"), ref("taskId")),
      status: conditional(eq(status, "blocked"), "failed", conditional(oneOf(status, ["scheduled", "moderating", "queued"]), "pending", coalesce(status, "pending"))),
      message: coalesce(ref("response.task.error.message"), ref("response.error.message"), ref("response.Message"), ref("response.error")),
      errorPaths: ["task.error.code", "error.http_code", "RetCode"],
      videos: conditional(eq(status, "succeeded"), ref("response.task.content.url")),
      usage: ref("response.task.usage"), resultEphemeral: true
    },
    notes: "依据 https://www.compshare.cn/docs/minimax-h3/api/minimax-h3-video-api 。必须使用视频工作台创建的 sk-ml- 专属 Key。首尾帧各最多一张，支持单独尾帧，不能混用参考素材。图片/视频/音频最多 9/3/3 个且合计不超过 12。参考视频和音频每段 2–15.08 秒、各类合计不超过 15.08 秒，图片尺寸和总请求体 72 MiB 等限制由上游最终校验。1080P 在 16–30 秒时及 2K/4K 使用后置超分，可能降级为 768P。未开放回调、预约、取消、积分或 Skill 管理接口；skill_id 仅引用已有 Skill。默认关闭另行计费的提示词优化，可通过扩展参数开启。目录人民币秒价由管理员指定，不代表优云积分兑换率或完整账单。"
  };
}
