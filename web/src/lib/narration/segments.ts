import type { NarrationFrame, NarrationShot } from "@/services/api/narration";

export function narrationAutoReferenceIds(shot: NarrationShot) {
    return [...new Set([...shot.assetIds, ...(shot.sceneIds ?? []), ...(shot.frames ?? []).flatMap((frame) => [...frame.assetIds, ...(frame.sceneIds ?? [])])])];
}

export function narrationReferenceIds(shot: NarrationShot) {
    return shot.referenceAssetIds ?? narrationAutoReferenceIds(shot);
}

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
                  movement: "",
                  sceneIds: shot.sceneIds,
                  shotSize: shot.shotSize,
                  camera: shot.camera,
                  transition: shot.transition,
              },
          ];
}

export function narrationSceneIds(shot: Pick<NarrationShot, "assetIds" | "sceneIds">, assets: { id: string; kind: string }[], segmentScenes?: string[]) {
    if (shot.sceneIds != null) return shot.sceneIds;
    const visible = shot.assetIds.filter((id) => assets.some((a) => a.id === id && a.kind === "scene"));
    return visible.length || segmentScenes?.length !== 1 ? visible : segmentScenes;
}

export function summarizeNarrationFrames(shot: NarrationShot, frames: NarrationFrame[]): NarrationShot {
    if (!frames.length) throw new Error("本段至少需要一个镜头");
    const first = frames[0];
    const visible = new Set(frames.flatMap((f) => f.assetIds));
    const assetIds = [...new Set([...shot.assetIds.filter((id) => visible.has(id)), ...visible])];
    // Explicit empty scene lists clear a location. An omitted list inherits its segment location.
    const sceneIds = [...new Set(frames.flatMap((f) => f.sceneIds ?? (shot.sceneIds?.length === 1 ? shot.sceneIds : [])))];
    return {
        ...shot,
        frames,
        assetIds,
        sceneIds: frames.some((f) => f.sceneIds !== undefined) ? sceneIds : shot.sceneIds,
        cueIds: [...new Set(frames.flatMap((f) => f.cueIds))],
        action: frames
            .map((f) => f.action)
            .filter(Boolean)
            .join("；"),
        imagePrompt: first.imagePrompt,
        shotSize: first.shotSize,
        camera: first.camera,
        transition: first.transition,
    };
}

// 插镜在本镜内部切分，删镜把其时间交给相邻镜头，始终覆盖原 SRT 区间。
export function insertNarrationFrame(shot: NarrationShot, index: number, cues: { id: string; startMs: number; endMs: number }[]): NarrationShot {
    const frames = narrationFrames(shot).map((frame) => ({ ...frame }));
    const frame = frames[index];
    if (!frame || frame.endMs - frame.startMs < 1000) throw new Error("本镜至少需要 1 秒才能插入镜头");
    const cut = Math.floor((frame.startMs + frame.endMs) / 2);
    const next = { ...frame, startState: undefined, link: undefined, id: crypto.randomUUID(), startMs: cut, action: "", imagePrompt: "", movement: "" };
    frame.endMs = cut;
    frame.endState = undefined;
    for (const item of [frame, next]) item.cueIds = cues.filter((cue) => cue.startMs < item.endMs && cue.endMs > item.startMs).map((cue) => cue.id);
    frames.splice(index + 1, 0, next);
    return summarizeNarrationFrames(shot, frames);
}

export function deleteNarrationFrame(shot: NarrationShot, index: number, cues: { id: string; startMs: number; endMs: number }[]): NarrationShot {
    const frames = narrationFrames(shot).map((frame) => ({ ...frame }));
    if (frames.length < 2 || !frames[index]) throw new Error("本段唯一的镜头不能删除");
    const removed = frames.splice(index, 1)[0];
    const adjacent = frames[index > 0 ? index - 1 : 0];
    if (index > 0) adjacent.endMs = removed.endMs;
    else adjacent.startMs = removed.startMs;
    adjacent.cueIds = cues.filter((cue) => cue.startMs < adjacent.endMs && cue.endMs > adjacent.startMs).map((cue) => cue.id);
    return summarizeNarrationFrames(shot, frames);
}

function availableId(id: string, used: Set<string>) {
    const next = used.has(id) ? crypto.randomUUID() : id;
    used.add(next);
    return next;
}
export function mergeNarrationSegments(shots: NarrationShot[], index: number, assets?: { id: string; kind: string }[]): NarrationShot[] {
    const left = shots[index],
        right = shots[index + 1];
    if (!left || !right || left.endMs !== right.startMs) throw new Error("只能合并时间连续的相邻段");
    const frameIds = new Set<string>();
    const frames = [left, right].flatMap((source) =>
        narrationFrames(source).map((frame) => ({ ...frame, id: availableId(frame.id, frameIds), sceneIds: assets ? narrationSceneIds(frame, assets, narrationSceneIds(source, assets)) : (frame.sceneIds ?? source.sceneIds) })),
    );

    const merged = summarizeNarrationFrames(
        {
            ...left,
            frames,
            endMs: right.endMs,
            cueIds: [...new Set([...left.cueIds, ...right.cueIds])],
            assetIds: [...new Set([...left.assetIds, ...right.assetIds])],
            referenceAssetIds: left.referenceAssetIds || right.referenceAssetIds ? [...new Set([...narrationReferenceIds(left), ...narrationReferenceIds(right)])] : undefined,
            action: frames.map((frame) => frame.action).join("；"),
            videoPrompt: "",
            sceneIds: left.sceneIds || right.sceneIds ? [...new Set([...(left.sceneIds ?? []), ...(right.sceneIds ?? [])])] : undefined,
            promptStatus: "missing",
            videoStatus: "missing",
            previousPrompt: undefined,
            promptSource: undefined,
            resourceId: undefined,
            sourceInMs: 0,
            assetsStale: false,
        },
        frames,
    );
    return [...shots.slice(0, index), merged, ...shots.slice(index + 2)];
}

export function splitNarrationSegment(shots: NarrationShot[], index: number): NarrationShot[] {
    const shot = shots[index];
    if (!shot?.frames || shot.frames.length < 2) throw new Error("本段只有一个镜头");
    const usedIds = new Set(shots.filter((item) => item.id !== shot.id).map((item) => item.id));
    return [
        ...shots.slice(0, index),
        ...shot.frames.map((frame, i) =>
            summarizeNarrationFrames(
                {
                    id: availableId(i === 0 ? shot.id : frame.id, usedIds),
                    startMs: frame.startMs,
                    endMs: frame.endMs,
                    action: frame.action,
                    imagePrompt: frame.imagePrompt,
                    cueIds: frame.cueIds,
                    assetIds: frame.assetIds,
                    sceneIds: frame.sceneIds ?? shot.sceneIds,
                    videoPrompt: "",
                    referenceAssetIds: shot.referenceAssetIds && [...shot.referenceAssetIds],
                    continuity: i === 0 ? shot.continuity : undefined,
                },
                [frame],
            ),
        ),
        ...shots.slice(index + 1),
    ];
}
