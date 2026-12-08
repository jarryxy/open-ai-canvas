import { CUT_SPEEDS, cutFramingAt, cutFramingKeyNear, type CutClip, type CutEdit } from "@/lib/drama/episode-cut";
import type { NarrationClip, NarrationCutSettings, NarrationEditClip } from "./cut";

export const MIN_NARRATION_EDIT_MS = 100;
export function narrationEditClips(sources: NarrationClip[], settings: NarrationCutSettings): NarrationEditClip[] {
    return settings.editClips ?? sources.map(({ url: _url, ...clip }) => ({ ...clip, shotId: clip.id, sourceInMs: settings.trims[clip.id] ?? clip.sourceInMs ?? 0, speed: 1 }));
}

export function narrationMediaClip(clip: NarrationEditClip): CutClip {
    const speed = clip.speed ?? 1;
    const inMs = clip.sourceInMs ?? 0;
    return {
        id: clip.id,
        asset: { id: clip.resourceId || "", origin: "episode", name: clip.title, durationMs: clip.sourceDurationMs ?? inMs + (clip.endMs - clip.startMs) * speed },
        inMs,
        outMs: inMs + (clip.endMs - clip.startMs) * speed,
        speed,
        framing: clip.framing,
        framingKeys: clip.framingKeys,
        fadeInMs: clip.fadeInMs,
        fadeOutMs: clip.fadeOutMs,
        volume: 0,
        caption: "",
    };
}

export function validateNarrationEdits(clips: NarrationEditClip[], durationMs: number, requireMedia = false) {
    if (!clips.length || !Number.isFinite(durationMs) || durationMs <= 0) throw new Error("请先确认本集分镜");
    let cursor = 0;
    const ids = new Set<string>();
    for (const clip of clips) {
        if (!clip.id || ids.has(clip.id)) throw new Error("剪辑片段 ID 重复或为空");
        ids.add(clip.id);
        if (![clip.startMs, clip.endMs, clip.sourceInMs ?? 0, clip.speed ?? 1].every(Number.isFinite) || Math.abs(clip.startMs - cursor) > 0.01 || clip.endMs <= clip.startMs) throw new Error("剪辑必须连续覆盖 SRT 时间轴，不能出现空隙或重叠");
        if (!CUT_SPEEDS.includes((clip.speed ?? 1) as (typeof CUT_SPEEDS)[number]) || (clip.sourceInMs ?? 0) < 0) throw new Error("素材取用起点或速度无效");
        if (requireMedia && !clip.resourceId) throw new Error(`「${clip.title}」还没有可用视频`);
        const media = narrationMediaClip(clip);
        if (clip.sourceDurationMs && media.outMs > clip.sourceDurationMs + 50) throw new Error(`「${clip.title}」素材不足，请调整取用起点、速度或替换素材`);
        for (const framing of [clip.framing, ...(clip.framingKeys ?? []).map((key) => key.framing)]) {
            if (framing && (![framing.scale, framing.panX, framing.panY].every(Number.isFinite) || framing.scale < 1 || framing.scale > 2 || Math.abs(framing.panX) > 1 || Math.abs(framing.panY) > 1)) throw new Error("构图参数无效");
        }
        if ((clip.framingKeys ?? []).some((key) => !Number.isFinite(key.sourceMs) || key.sourceMs < 0)) throw new Error("构图关键帧无效");
        if ([clip.fadeInMs, clip.fadeOutMs].some((ms) => ms !== undefined && (!Number.isFinite(ms) || ms < 0 || ms > (clip.endMs - clip.startMs) / 2))) throw new Error("淡化时长不能超过片段的一半");
        cursor = clip.endMs;
    }
    if (Math.abs(cursor - durationMs) > 0.01) throw new Error("剪辑总时长必须与本集 SRT 一致，请重新核对剪辑");
}

export type NarrationEdit =
    | { type: "split"; id: string; atMs: number; newId: string }
    | { type: "equal"; id: string; ids: string[] }
    | { type: "boundary"; id: string; endMs: number }
    | { type: "source"; id: string; patch: Partial<NarrationEditClip> }
    | { type: "clear"; id: string }
    | { type: "swap"; id: string; otherId: string }
    | { type: "replace"; id: string; source: NarrationEditClip };

// Each edit keeps absolute SRT slots. Only source selections move between slots.
export function editNarrationClips(input: NarrationEditClip[], edit: NarrationEdit, durationMs: number) {
    const clips = structuredClone(input);
    const index = clips.findIndex((clip) => clip.id === edit.id);
    if (index < 0) throw new Error("剪辑片段已更新，请重新选择");
    const clip = clips[index];
    const replace = (target: NarrationEditClip, source: NarrationEditClip) => {
        const { url: _url, ...media } = source as NarrationClip & NarrationEditClip;
        return { ...media, id: target.id, startMs: target.startMs, endMs: target.endMs };
    };
    if (edit.type === "split" || edit.type === "equal") {
        const points = edit.type === "split" ? [clip.startMs, edit.atMs, clip.endMs] : Array.from({ length: edit.ids.length + 2 }, (_, i) => clip.startMs + Math.round(((clip.endMs - clip.startMs) * i) / (edit.ids.length + 1)));
        if (points.some((point, i) => i > 0 && point - points[i - 1] < MIN_NARRATION_EDIT_MS)) throw new Error("拆分后的每段至少需要 0.1 秒");
        const ids = edit.type === "split" ? [edit.newId] : edit.ids;
        clips.splice(
            index,
            1,
            ...points.slice(0, -1).map((start, i) => ({
                ...clip,
                id: i === 0 ? clip.id : ids[i - 1],
                startMs: start,
                endMs: points[i + 1],
                sourceInMs: (clip.sourceInMs ?? 0) + (start - clip.startMs) * (clip.speed ?? 1),
                fadeInMs: i === 0 ? (clip.fadeInMs === undefined ? undefined : Math.min(clip.fadeInMs, (points[i + 1] - start) / 2)) : 0,
                fadeOutMs: i === points.length - 2 ? (clip.fadeOutMs === undefined ? undefined : Math.min(clip.fadeOutMs, (points[i + 1] - start) / 2)) : 0,
            })),
        );
    } else if (edit.type === "boundary") {
        const next = clips[index + 1];
        if (!next || edit.endMs - clip.startMs < MIN_NARRATION_EDIT_MS || next.endMs - edit.endMs < MIN_NARRATION_EDIT_MS) throw new Error("相邻片段至少保留 0.1 秒，整集结尾不可移动");
        next.sourceInMs = (next.sourceInMs ?? 0) + (edit.endMs - next.startMs) * (next.speed ?? 1);
        clip.endMs = next.startMs = edit.endMs;
        for (const item of [clip, next]) {
            if (item.fadeInMs !== undefined) item.fadeInMs = Math.min(item.fadeInMs, (item.endMs - item.startMs) / 2);
            if (item.fadeOutMs !== undefined) item.fadeOutMs = Math.min(item.fadeOutMs, (item.endMs - item.startMs) / 2);
        }
    } else if (edit.type === "source") {
        clips[index] = { ...clip, ...edit.patch, id: clip.id, startMs: clip.startMs, endMs: clip.endMs };
    } else if (edit.type === "clear") {
        clips[index] = { id: clip.id, startMs: clip.startMs, endMs: clip.endMs, title: "待替换画面", sourceInMs: 0, speed: 1 };
    } else if (edit.type === "replace") {
        clips[index] = replace(clip, edit.source);
    } else {
        const other = clips.findIndex((item) => item.id === edit.otherId);
        if (other < 0) throw new Error("目标片段不存在");
        clips[index] = replace(clip, clips[other]);
        clips[other] = replace(clips[other], clip);
    }
    validateNarrationEdits(clips, durationMs);
    return clips;
}

export function narrationPicturePatch(clip: NarrationEditClip, edit: CutEdit): Partial<NarrationEditClip> {
    switch (edit.type) {
        case "speed":
            return { speed: edit.speed };
        case "framing":
            return { framing: edit.framing, framingKeys: undefined };
        case "fade":
            return { [edit.edge]: edit.ms };
        case "framingKey": {
            const match = cutFramingKeyNear(narrationMediaClip(clip), edit.sourceMs);
            const keys = (clip.framingKeys ?? []).filter((key) => key !== match);
            if (edit.framing) keys.push({ sourceMs: edit.sourceMs, framing: edit.framing });
            return { framingKeys: keys.sort((a, b) => a.sourceMs - b.sourceMs), framing: keys.length ? clip.framing : cutFramingAt(narrationMediaClip(clip), edit.sourceMs) };
        }
        default:
            throw new Error("该操作不适用于固定 SRT 时间轴");
    }
}
