import type { NarrationClip, NarrationCutSettings } from "./cut";

// 分镜交付使用制作源片段，不带入本机剪辑的替换、拆分、构图和混音。
export function narrationStoryboardSettings(clips: NarrationClip[], captions = true): NarrationCutSettings {
    return {
        trims: {},
        audioOffsetMs: 0,
        volume: 1,
        captions,
        editClips: clips.map(({ url: _url, ...clip }) => ({ ...clip, shotId: clip.id, sourceInMs: clip.sourceInMs ?? 0, speed: 1 })),
    };
}
