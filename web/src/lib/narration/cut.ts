import type { CutFraming, CutFramingKey } from "@/lib/drama/episode-cut";

export type NarrationClip = { id: string; url: string; startMs: number; endMs: number; title: string; sceneId?: string; resourceId?: string; sourceInMs?: number; sourceDurationMs?: number; stale?: boolean };
export type NarrationEditClip = Omit<NarrationClip, "url"> & { shotId?: string; speed?: number; framing?: CutFraming; framingKeys?: CutFramingKey[]; fadeInMs?: number; fadeOutMs?: number };
export type NarrationAudioTrack = { id: string; audioResourceId: string; name: string; durationMs: number; role: "voice" | "ambience" | "music"; startMs: number; sourceInMs: number; volume: number; fadeMs?: number; duckVoice?: boolean };
export type NarrationOverlay = { videoResourceId: string; name: string; sourceDurationMs: number; startMs: number; durationMs: number; corner: "tl" | "tr" | "bl" | "br"; scale: number };
export type NarrationCue = { id: string; startMs: number; endMs: number; text: string };
export type NarrationCutDraft = {
    trims: Record<string, number>;
    audio?: Blob;
    audioName?: string;
    audioOffsetMs: number;
    volume: number;
    captions: boolean;
    editClips?: NarrationEditClip[];
    audioTracks?: NarrationAudioTrack[];
    overlay?: NarrationOverlay | null;
};
export type NarrationCutSettings = Omit<NarrationCutDraft, "audio"> & { audioResourceId?: string };

export function validateNarrationTimeline(clips: NarrationClip[], durationMs: number) {
    if (!clips.length || !Number.isFinite(durationMs) || durationMs <= 0) throw new Error("请先生成本集视频");
    let cursor = 0;
    for (const clip of clips) {
        if (!clip.url) throw new Error(`「${clip.title}」还没有可用视频`);
        if (![clip.startMs, clip.endMs].every(Number.isFinite) || Math.abs(clip.startMs - cursor) > 1 || clip.endMs <= clip.startMs) throw new Error("镜头时间轴存在空隙或重叠，请先重新确认分镜");
        cursor = clip.endMs;
    }
    if (Math.abs(cursor - durationMs) > 1) throw new Error("镜头没有完整覆盖本集字幕时间轴");
}

export function narrationCaptionSpans(cues: NarrationCue[], startMs: number, endMs: number) {
    const relevant = cues.filter((cue) => cue.startMs < endMs && cue.endMs > startMs);
    const boundaries = Array.from(new Set([startMs, endMs, ...relevant.flatMap((cue) => [Math.max(startMs, cue.startMs), Math.min(endMs, cue.endMs)])])).sort((a, b) => a - b);
    return boundaries
        .slice(0, -1)
        .map((start, index) => ({
            startMs: start - startMs,
            endMs: boundaries[index + 1] - startMs,
            text: relevant
                .filter((cue) => cue.startMs <= start && cue.endMs > start)
                .map((cue) => cue.text)
                .join("\n"),
        }))
        .filter((span) => span.text);
}

export function narrationFrame(aspectRatio: string) {
    return aspectRatio === "16:9" ? { width: 1280, height: 720 } : aspectRatio === "1:1" ? { width: 720, height: 720 } : { width: 720, height: 1280 };
}

export function narrationClipFrames(startMs: number, endMs: number) {
    const frames = Math.round((endMs * 30) / 1000) - Math.round((startMs * 30) / 1000);
    if (frames < 1) throw new Error("镜头短于一个视频帧，请调整分镜");
    return frames;
}
