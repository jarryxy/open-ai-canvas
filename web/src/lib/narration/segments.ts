import type { NarrationFrame, NarrationShot } from "@/services/api/narration";

export function narrationFrames(shot: NarrationShot): NarrationFrame[] {
    return shot.frames?.length
        ? shot.frames
        : [
              {
                  id: shot.id,
                  startMs: shot.startMs,
                  endMs: shot.endMs,
                  cueIds: [...shot.cueIds],
                  assetIds: [...shot.assetIds],
                  action: shot.action,
                  imagePrompt: shot.imagePrompt,
                  videoPrompt: shot.videoPrompt,
                  shotSize: shot.shotSize,
                  camera: shot.camera,
                  transition: shot.transition,
              },
          ];
}

// 插镜在本镜内部切分，删镜把其时间交给相邻镜头，始终覆盖原 SRT 区间。
export function insertNarrationFrame(shot: NarrationShot, index: number, cues: { id: string; startMs: number; endMs: number }[]): NarrationShot {
    const frames = narrationFrames(shot).map((frame) => ({ ...frame }));
    const frame = frames[index];
    if (!frame || frame.endMs - frame.startMs < 1000) throw new Error("本镜至少需要 1 秒才能插入镜头");
    const cut = Math.floor((frame.startMs + frame.endMs) / 2);
    const next = { ...frame, id: crypto.randomUUID(), startMs: cut, action: "", imagePrompt: "", videoPrompt: "" };
    frame.endMs = cut;
    for (const item of [frame, next]) item.cueIds = cues.filter((cue) => cue.startMs < item.endMs && cue.endMs > item.startMs).map((cue) => cue.id);
    frames.splice(index + 1, 0, next);
    return { ...shot, frames };
}

export function deleteNarrationFrame(shot: NarrationShot, index: number, cues: { id: string; startMs: number; endMs: number }[]): NarrationShot {
    const frames = narrationFrames(shot).map((frame) => ({ ...frame }));
    if (frames.length < 2 || !frames[index]) throw new Error("本段唯一的镜头不能删除");
    const removed = frames.splice(index, 1)[0];
    const adjacent = frames[index > 0 ? index - 1 : 0];
    if (index > 0) adjacent.endMs = removed.endMs;
    else adjacent.startMs = removed.startMs;
    adjacent.cueIds = cues.filter((cue) => cue.startMs < adjacent.endMs && cue.endMs > adjacent.startMs).map((cue) => cue.id);
    return { ...shot, frames };
}

export function mergeNarrationSegments(shots: NarrationShot[], index: number): NarrationShot[] {
    const left = shots[index],
        right = shots[index + 1];
    if (!left || !right || left.endMs !== right.startMs) throw new Error("只能合并时间连续的相邻段");
    const frames = [...narrationFrames(left), ...narrationFrames(right)];
    const merged: NarrationShot = {
        ...left,
        frames,
        endMs: right.endMs,
        cueIds: [...new Set([...left.cueIds, ...right.cueIds])],
        assetIds: [...new Set([...left.assetIds, ...right.assetIds])],
        referenceAssetIds: left.referenceAssetIds || right.referenceAssetIds ? [...new Set([...(left.referenceAssetIds ?? left.assetIds), ...(right.referenceAssetIds ?? right.assetIds)])] : undefined,
        action: frames.map((frame) => frame.action).join("；"),
        videoPrompt: frames.map((frame, i) => `镜头 ${i + 1}（${(frame.startMs - left.startMs) / 1000}–${(frame.endMs - left.startMs) / 1000} 秒）：${frame.videoPrompt || frame.action}`).join("\n"),
        resourceId: undefined,
        sourceInMs: 0,
        assetsStale: false,
    };
    return [...shots.slice(0, index), merged, ...shots.slice(index + 2)];
}

export function splitNarrationSegment(shots: NarrationShot[], index: number): NarrationShot[] {
    const shot = shots[index];
    if (!shot?.frames?.length) throw new Error("本段只有一个镜头");
    return [...shots.slice(0, index), ...shot.frames.map((frame) => ({ ...frame })), ...shots.slice(index + 1)];
}
