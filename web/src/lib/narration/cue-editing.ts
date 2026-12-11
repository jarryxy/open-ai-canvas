import type { NarrationCue, NarrationFrame, NarrationShot } from "@/services/api/narration";
import { narrationFrames, summarizeNarrationFrames } from "./segments";

function intersectingCueIds(frame: Pick<NarrationFrame, "startMs" | "endMs">, cues: NarrationCue[]) {
    return cues.filter((cue) => cue.startMs < frame.endMs && cue.endMs > frame.startMs).map((cue) => cue.id);
}

function resizeFrame<T extends NarrationFrame>(frame: T, startMs: number, endMs: number, cues: NarrationCue[]): T {
    if (!Number.isSafeInteger(startMs) || !Number.isSafeInteger(endMs) || startMs < 0 || endMs <= startMs) {
        throw new Error("调整会使当前或相邻镜头没有有效时长，请缩小字幕范围，或先拆分、合并镜头。");
    }
    return { ...frame, startMs, endMs, cueIds: intersectingCueIds({ startMs, endMs }, cues) };
}

function resizeShot(shot: NarrationShot, startMs: number, endMs: number, cues: NarrationCue[]): NarrationShot {
    const next = resizeFrame(shot, startMs, endMs, cues);
    if (shot.frames?.length) {
        next.frames = shot.frames.map((frame, index, frames) => (index === 0 || index === frames.length - 1 ? resizeFrame(frame, index === 0 ? startMs : frame.startMs, index === frames.length - 1 ? endMs : frame.endMs, cues) : frame));
    }
    return summarizeNarrationFrames(next, narrationFrames(next));
}

// Both editors save the whole plan: moving a segment boundary also moves its
// adjacent segment's edge frame, without stretching or deleting other frames.
export function applyNarrationShotEdit(shots: NarrationShot[], draft: NarrationShot, cues: NarrationCue[]): NarrationShot[] {
    const index = shots.findIndex((shot) => shot.id === draft.id);
    if (index < 0) throw new Error("镜头不存在，请重新载入后编辑。");
    const duration = Math.max(0, ...cues.map((cue) => cue.endMs));
    if ((index === 0 && draft.startMs !== 0) || (index === shots.length - 1 && draft.endMs !== duration)) {
        throw new Error("首镜必须从 0 开始，末镜必须覆盖至原 SRT 结束。");
    }
    const old = shots[index];
    return shots.map((shot, position) => {
        if (position === index) {
            return old.startMs !== draft.startMs || old.endMs !== draft.endMs ? resizeShot(draft, draft.startMs, draft.endMs, cues) : draft;
        }
        if (position === index - 1 && shot.endMs !== draft.startMs) return resizeShot(shot, shot.startMs, draft.startMs, cues);
        if (position === index + 1 && shot.startMs !== draft.endMs) return resizeShot(shot, draft.endMs, shot.endMs, cues);
        return shot;
    });
}

function selectedRange(frame: NarrationFrame, cueIds: string[], cues: NarrationCue[], first: boolean, last: boolean) {
    const selected = cues.filter((cue) => cueIds.includes(cue.id));
    if (!selected.length) throw new Error("请至少选择一条字幕；无字幕镜头可通过调整切点保留。");
    if (selected.length !== new Set(cueIds).size) throw new Error("选择的字幕已失效，请重新载入后编辑。");
    const from = cues.indexOf(selected[0]);
    const to = cues.indexOf(selected[selected.length - 1]);
    if (to - from + 1 !== selected.length) throw new Error("请选择连续的字幕，不能跳过中间文案。");
    const head = selected[0],
        tail = selected[selected.length - 1];
    // Keep cuts inside a shared subtitle when that edge subtitle is unchanged.
    const startMs = first ? 0 : frame.cueIds[0] === head.id && head.startMs <= frame.startMs && frame.startMs < head.endMs ? frame.startMs : head.startMs;
    const endMs = last ? Math.max(...cues.map((cue) => cue.endMs)) : frame.cueIds.at(-1) === tail.id && tail.startMs < frame.endMs && frame.endMs <= tail.endMs ? frame.endMs : tail.endMs;
    const next = resizeFrame(frame, startMs, endMs, cues);
    if (next.cueIds.length !== selected.length || next.cueIds.some((id, index) => id !== selected[index].id)) {
        throw new Error("该选择会遗漏首尾或重叠时间内的字幕，请保留该时间范围内的全部字幕。");
    }
    return next;
}

export function selectNarrationShotCues(shots: NarrationShot[], draft: NarrationShot, cueIds: string[], cues: NarrationCue[]): NarrationShot {
    const index = shots.findIndex((shot) => shot.id === draft.id);
    const next = selectedRange(draft, cueIds, cues, index === 0, index === shots.length - 1);
    const resized = resizeShot({ ...draft, cueIds: next.cueIds }, next.startMs, next.endMs, cues);
    return applyNarrationShotEdit(shots, resized, cues)[index];
}

export function selectNarrationFrameCues(shots: NarrationShot[], draft: NarrationShot, frameId: string, cueIds: string[], cues: NarrationCue[]): NarrationShot {
    if (!draft.frames?.length) return selectNarrationShotCues(shots, draft, cueIds, cues);
    const frames = narrationFrames(draft).map((frame) => ({ ...frame }));
    const index = frames.findIndex((frame) => frame.id === frameId);
    if (index < 0) throw new Error("镜头不存在，请重新载入后编辑。");
    const shotIndex = shots.findIndex((shot) => shot.id === draft.id);
    const next = selectedRange(frames[index], cueIds, cues, shotIndex === 0 && index === 0, shotIndex === shots.length - 1 && index === frames.length - 1);
    frames[index] = next;
    if (index > 0) frames[index - 1] = resizeFrame(frames[index - 1], frames[index - 1].startMs, next.startMs, cues);
    if (index < frames.length - 1) frames[index + 1] = resizeFrame(frames[index + 1], next.endMs, frames[index + 1].endMs, cues);
    const result = summarizeNarrationFrames({ ...draft, startMs: frames[0].startMs, endMs: frames[frames.length - 1].endMs }, frames);
    result.cueIds = intersectingCueIds(result, cues);
    return applyNarrationShotEdit(shots, result, cues)[shotIndex];
}
