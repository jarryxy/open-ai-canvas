import { describe, expect, test } from "bun:test";
import { mergeNarrationSegments, splitNarrationSegment, insertNarrationFrame, deleteNarrationFrame, narrationFrames, narrationReferenceIds, narrationSceneIds, summarizeNarrationFrames } from "../src/lib/narration/segments";
import type { NarrationShot } from "../src/services/api/narration";

const shots: NarrationShot[] = [
    { id: "one", startMs: 0, endMs: 1250, cueIds: ["cue-1"], assetIds: ["actor", "room"], action: "进门", imagePrompt: "门口", videoPrompt: "推进", resourceId: "old-video", sourceInMs: 500 },
    { id: "two", startMs: 1250, endMs: 3000, cueIds: ["cue-1", "cue-2"], assetIds: ["room"], action: "坐下", imagePrompt: "桌前", videoPrompt: "固定" },
];
describe("SRT 生成段", () => {
    test("自动参考补入所属场景并去重，手动选择可排除全部场景", () => {
        const shot = { ...shots[0], sceneIds: ["room", "garden"], frames: [{ ...narrationFrames(shots[0])[0], sceneIds: ["garden", "street"] }] };
        expect(narrationReferenceIds(shot)).toEqual(["actor", "room", "garden", "street"]);
        expect(narrationReferenceIds({ ...shot, referenceAssetIds: ["actor"] })).toEqual(["actor"]);
        expect(narrationReferenceIds({ ...shot, referenceAssetIds: [] })).toEqual([]);
    });
    test("插镜重新关联相交字幕，删镜交还时间，保持原段边界", () => {
        const cues = [
            { id: "early", startMs: 0, endMs: 600 },
            { id: "late", startMs: 700, endMs: 1250 },
        ];
        const inserted = insertNarrationFrame(shots[0], 0, cues);
        expect(inserted.frames?.map((frame) => [frame.startMs, frame.endMs, frame.cueIds])).toEqual([
            [0, 625, ["early"]],
            [625, 1250, ["late"]],
        ]);
        const removed = deleteNarrationFrame(inserted, 0, cues);
        expect(removed.frames?.map((frame) => [frame.startMs, frame.endMs, frame.cueIds])).toEqual([[0, 1250, ["early", "late"]]]);
        expect(shots[0].frames).toBeUndefined();
        expect(() => deleteNarrationFrame(shots[0], 0, cues)).toThrow("唯一");
    });
    test("合并保留各镜头时间和引用，清除当前素材，不修改原数据", () => {
        const result = mergeNarrationSegments(shots, 0);
        expect(result).toHaveLength(1);
        expect(result[0].endMs).toBe(3000);
        expect(result[0].frames?.map((frame) => [frame.startMs, frame.endMs])).toEqual([
            [0, 1250],
            [1250, 3000],
        ]);
        expect(result[0].cueIds).toEqual(["cue-1", "cue-2"]);
        expect(result[0].assetIds).toEqual(["actor", "room"]);
        expect(result[0].resourceId).toBeUndefined();
        expect(shots[0].resourceId).toBe("old-video");
    });
    test("拆分恢复镜头内容但不误用段视频", () => {
        const split = splitNarrationSegment(mergeNarrationSegments(shots, 0), 0);
        expect(split.map((shot) => [shot.id, shot.startMs, shot.endMs, shot.action])).toEqual(shots.map((shot) => [shot.id, shot.startMs, shot.endMs, shot.action]));
        expect(split.every((shot) => !shot.resourceId)).toBe(true);
    });
    test("从逐镜重算摘要、场景和出镜资产，不改精修正文或手动参考顺序", () => {
        const shot = { ...shots[0], sceneIds: ["room"], referenceAssetIds: ["offscreen", "actor"] };
        const [original] = narrationFrames(shot);
        expect(original.movement).toBe("");
        const first = { ...original, assetIds: ["phone", "actor"], sceneIds: ["room"], endMs: 600, action: "抬手", imagePrompt: "手机正面", movement: "停稳" };
        const second = { ...original, id: "cut", startMs: 600, assetIds: ["cup"], sceneIds: [], action: "转身", imagePrompt: "门口背影", movement: "放手" };
        const edited = summarizeNarrationFrames(shot, [first, second]);
        expect(edited).toMatchObject({ action: "抬手；转身", imagePrompt: "手机正面", assetIds: ["actor", "phone", "cup"], sceneIds: ["room"], referenceAssetIds: ["offscreen", "actor"], videoPrompt: "推进" });
        const remaining = deleteNarrationFrame(edited, 0, []);
        expect(remaining).toMatchObject({ imagePrompt: "门口背影", action: "转身", assetIds: ["cup"], sceneIds: [], referenceAssetIds: ["offscreen", "actor"], videoPrompt: "推进" });
        const split = splitNarrationSegment([edited], 0);
        expect(split.map((s) => [s.videoPrompt, s.frames?.[0].movement, s.referenceAssetIds])).toEqual([
            ["", "停稳", ["offscreen", "actor"]],
            ["", "放手", ["offscreen", "actor"]],
        ]);
    });
    test("明确清空的场景不再从出镜布景继承，近景可以继承段场景", () => {
        const assets = [
            { id: "room", kind: "scene" },
            { id: "phone", kind: "prop" },
        ];
        expect(narrationSceneIds({ assetIds: ["room"], sceneIds: [] }, assets, ["outside"])).toEqual([]);
        expect(narrationSceneIds({ assetIds: ["phone"] }, assets, ["room"])).toEqual(["room"]);
        expect(narrationSceneIds({ assetIds: ["room"] }, assets, ["outside"])).toEqual(["room"]);
    });
    test("不允许跨时间空隙合并", () => {
        expect(() => mergeNarrationSegments([shots[0], { ...shots[1], startMs: 1400 }], 0)).toThrow("连续");
    });
});
