import { describe, expect, test } from "bun:test";
import { mergeNarrationSegments, splitNarrationSegment, insertNarrationFrame, deleteNarrationFrame } from "../src/lib/narration/segments";
import type { NarrationShot } from "../src/services/api/narration";

const shots: NarrationShot[] = [
    { id: "one", startMs: 0, endMs: 1250, cueIds: ["cue-1"], assetIds: ["actor", "room"], action: "进门", imagePrompt: "门口", videoPrompt: "推进", resourceId: "old-video", sourceInMs: 500 },
    { id: "two", startMs: 1250, endMs: 3000, cueIds: ["cue-1", "cue-2"], assetIds: ["room"], action: "坐下", imagePrompt: "桌前", videoPrompt: "固定" },
];
describe("SRT 生成段", () => {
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
    test("不允许跨时间空隙合并", () => {
        expect(() => mergeNarrationSegments([shots[0], { ...shots[1], startMs: 1400 }], 0)).toThrow("连续");
    });
});
