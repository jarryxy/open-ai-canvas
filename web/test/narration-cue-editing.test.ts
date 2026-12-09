import { describe, expect, test } from "bun:test";
import { applyNarrationShotEdit, selectNarrationFrameCues, selectNarrationShotCues } from "../src/lib/narration/cue-editing";
import { narrationFrames } from "../src/lib/narration/segments";
import type { NarrationCue, NarrationShot } from "../src/services/api/narration";

const cues: NarrationCue[] = Array.from({ length: 6 }, (_, i) => ({ id: `c${i}`, startMs: i * 1000 + 100, endMs: (i + 1) * 1000, text: `原文 ${i}` }));
const shot = (id: string, startMs: number, endMs: number): NarrationShot => ({
    id,
    startMs,
    endMs,
    cueIds: cues.filter((cue) => cue.startMs < endMs && cue.endMs > startMs).map((cue) => cue.id),
    action: id,
    assetIds: [],
    imagePrompt: "画面",
    videoPrompt: "运镜",
});
const plan = [shot("a", 0, 2000), shot("b", 2000, 4000), shot("c", 4000, 6000)];

function expectContinuous(shots: NarrationShot[]) {
    const frames = shots.flatMap(narrationFrames);
    expect(frames[0].startMs).toBe(0);
    expect(frames.at(-1)?.endMs).toBe(6000);
    frames.forEach((frame, i) => {
        expect(frame.endMs).toBeGreaterThan(frame.startMs);
        if (i) expect(frame.startMs).toBe(frames[i - 1].endMs);
        expect(frame.cueIds).toEqual(cues.filter((cue) => cue.startMs < frame.endMs && cue.endMs > frame.startMs).map((cue) => cue.id));
    });
    expect(new Set(shots.flatMap((item) => item.cueIds)).size).toBe(cues.length);
}

describe("分镜对应字幕调整", () => {
    test("按原文排序并同步前后镜头，原 SRT 和无关内容不变", () => {
        const before = JSON.stringify({ plan, cues });
        const draft = selectNarrationShotCues(plan, plan[1], ["c4", "c3", "c2", "c1"], cues);
        const saved = applyNarrationShotEdit(plan, draft, cues);
        expect(saved.map((item) => [item.startMs, item.endMs, item.cueIds])).toEqual([
            [0, 1100, ["c0"]],
            [1100, 5000, ["c1", "c2", "c3", "c4"]],
            [5000, 6000, ["c5"]],
        ]);
        expectContinuous(saved);
        expect(saved.map((item) => item.videoPrompt)).toEqual(plan.map((item) => item.videoPrompt));
        expect(JSON.stringify({ plan, cues })).toBe(before);
    });

    test("段内镜头调整同步相邻帧与段字幕集合", () => {
        const grouped = [{ ...shot("group", 0, 6000), frames: plan }];
        const draft = selectNarrationFrameCues(grouped, grouped[0], "b", ["c1", "c2", "c3", "c4"], cues);
        expectContinuous([draft]);
        expect(draft.frames?.[0].cueIds).toEqual(["c0"]);
        expect(draft.frames?.[2].cueIds).toEqual(["c5"]);
        expect(draft.cueIds).toEqual(cues.map((cue) => cue.id));
    });

    test("跨段切点同时调整相邻段的边缘帧", () => {
        const grouped = [plan[0], { ...plan[1], frames: [shot("b1", 2000, 2500), shot("b2", 2500, 4000)] }, { ...plan[2], frames: [shot("c1", 4000, 5500), shot("c2", 5500, 6000)] }];
        const draft = selectNarrationFrameCues(grouped, grouped[1], "b2", ["c2", "c3", "c4"], cues);
        const saved = applyNarrationShotEdit(grouped, draft, cues);
        expect(saved[1].endMs).toBe(5000);
        expect(saved[2].frames?.[0].startMs).toBe(5000);
        expect(saved[2].frames?.[1]).toEqual(grouped[2].frames?.[1]);
        expectContinuous(saved);
    });

    test("首尾固定、保留无字幕间隙，并保留一条字幕内已有切点", () => {
        const first = selectNarrationShotCues(plan, plan[0], ["c0"], cues);
        expect(first.startMs).toBe(0);
        expectContinuous(applyNarrationShotEdit(plan, first, cues));
        const last = selectNarrationShotCues(plan, plan[2], ["c5"], cues);
        expect(last.endMs).toBe(6000);
        expectContinuous(applyNarrationShotEdit(plan, last, cues));
        const shared = [shot("a", 0, 2500), shot("b", 2500, 4000), plan[2]];
        const draft = selectNarrationShotCues(shared, shared[1], ["c2", "c3", "c4"], cues);
        expect(draft.startMs).toBe(2500);
        expectContinuous(applyNarrationShotEdit(shared, draft, cues));
    });

    test("拒绝遗漏文案、非连续选择、失效字幕及吞掉相邻镜头", () => {
        expect(() => selectNarrationShotCues(plan, plan[1], [], cues)).toThrow("至少");
        expect(() => selectNarrationShotCues(plan, plan[1], ["c1", "c3"], cues)).toThrow("连续");
        expect(() => selectNarrationShotCues(plan, plan[1], ["missing"], cues)).toThrow();
        expect(() => selectNarrationShotCues(plan, plan[0], ["c1"], cues)).toThrow("遗漏");
        expect(() => selectNarrationShotCues(plan, plan[1], ["c2", "c3", "c4", "c5"], cues)).toThrow("时长");
        const grouped = [plan[0], { ...plan[1], frames: [shot("b1", 2000, 2500), shot("b2", 2500, 4000)] }, plan[2]];
        expect(() => selectNarrationShotCues(grouped, grouped[1], ["c3"], cues)).toThrow("时长");
    });

    test("手工时间输入保存时修复段内边界及字幕引用", () => {
        const grouped = plan.map((item) => ({ ...item, frames: [{ ...item }] }));
        const saved = applyNarrationShotEdit(grouped, { ...grouped[1], startMs: 1500, endMs: 4500 }, cues);
        expectContinuous(saved);
        expect(() => applyNarrationShotEdit(plan, { ...plan[0], startMs: 100 }, cues)).toThrow("首镜");
        expect(() => applyNarrationShotEdit(plan, { ...plan[1], endMs: 6000 }, cues)).toThrow("时长");
    });
});
