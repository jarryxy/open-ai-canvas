# MiniMax H3 多图续接协议插件

独立插件 `minimax-h3-continuity`，不替换 `minimax-hailuo-video-v2` 或其 provider `minimax-video`。

渠道模型需显式选择本插件协议后才启用多图续接。上一段尾帧使用 `first_frame`，角色、场景和道具使用 `reference_image`，首帧计入图片总上限。文案解说使用支持多图的生成准备逻辑。

沿用 MiniMax `/v2/video_generation` 请求与查询协议；扩展参数位于 `providerOptions.minimax-h3-continuity`。混合首帧与参考图时按请求画幅生成。

完整字段见 [docs/interface.md](docs/interface.md)。
