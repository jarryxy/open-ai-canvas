import { describe, expect, test } from "bun:test";
import { editNarrationClips, narrationEditClips, narrationMediaClip, narrationPicturePatch, validateNarrationEdits } from "../src/lib/narration/cut-editor";
import { narrationClipFrames, type NarrationEditClip } from "../src/lib/narration/cut";
import { narrationEditedTransitions, narrationFadeFilters, narrationFadeOverlay } from "../src/lib/narration/transitions";

const clips: NarrationEditClip[] = [
    { id: "one", shotId: "shot", title: "镜头1", startMs: 0, endMs: 2400, resourceId: "video1", sourceDurationMs: 10000, sourceInMs: 1000 },
    { id: "two", title: "镜头2", startMs: 2400, endMs: 6000, resourceId: "video2", sourceDurationMs: 10000, sourceInMs: 2000 },
];
describe("独立 SRT 剪辑规则", () => {
    test("拆分保留源入点、速度、制作镜头映射和整集时长", () => {
        const source = [{ ...clips[0], speed: 2 }, clips[1]];
        const split = editNarrationClips(source, { type: "split", id: "one", atMs: 1234, newId: "new" }, 6000);
        expect(split.map((c) => [c.startMs, c.endMs])).toEqual([
            [0, 1234],
            [1234, 2400],
            [2400, 6000],
        ]);
        expect(split[1].sourceInMs).toBe(3468);
        expect(split[1].shotId).toBe("shot");
        expect(source[0].endMs).toBe(2400);
    });
    test("边界调整同时更新相邻入点，保持连续且不移动后续时间", () => {
        const next = editNarrationClips(clips, { type: "boundary", id: "one", endMs: 3000 }, 6000);
        expect(next[1].sourceInMs).toBe(2600);
        expect(next.map((c) => [c.startMs, c.endMs])).toEqual([
            [0, 3000],
            [3000, 6000],
        ]);
        expect(() => editNarrationClips(clips, { type: "boundary", id: "one", endMs: 5950 }, 6000)).toThrow("0.1");
    });
    test("速度只改变取用量，素材不足时拒绝", () => {
        const next = editNarrationClips(clips, { type: "source", id: "one", patch: { speed: 2 } }, 6000);
        expect(narrationMediaClip(next[0]).outMs).toBe(5800);
        expect(next[1].startMs).toBe(2400);
        expect(() => editNarrationClips(clips, { type: "source", id: "two", patch: { sourceInMs: 8000 } }, 6000)).toThrow("素材不足");
    });
    test("交换、粘贴不交换时间槽；清空只阻止成片而不压缩时间", () => {
        const swapped = editNarrationClips(clips, { type: "swap", id: "one", otherId: "two" }, 6000);
        expect(swapped.map((c) => c.resourceId)).toEqual(["video2", "video1"]);
        expect(swapped.map((c) => c.endMs)).toEqual([2400, 6000]);
        const empty = editNarrationClips(clips, { type: "clear", id: "one" }, 6000);
        expect(() => validateNarrationEdits(empty, 6000)).not.toThrow();
        expect(() => validateNarrationEdits(empty, 6000, true)).toThrow("可用视频");
        expect(empty[1].startMs).toBe(2400);
    });
    test("近六分钟 89 段及等分的全局帧数没有累计漂移", () => {
        const duration = 351569;
        const source = [{ ...clips[0], startMs: 0, endMs: duration, sourceInMs: 0, sourceDurationMs: duration }];
        const next = editNarrationClips(source, { type: "equal", id: "one", ids: Array.from({ length: 88 }, (_, i) => `clip-${i}`) }, duration);
        expect(next.reduce((sum, clip) => sum + narrationClipFrames(clip.startMs, clip.endMs), 0)).toBe(Math.round((duration * 30) / 1000));
    });
    test("已有取用起点可读，显式剪辑保留独立快照", () => {
        const settings = { trims: { one: 700 }, audioOffsetMs: -500, volume: 1, captions: true };
        const initial = narrationEditClips(
            clips.map((c) => ({ ...c, url: "video" })),
            settings,
        );
        expect(initial[0].sourceInMs).toBe(700);
        expect(narrationEditClips([], { ...settings, editClips: initial })).toEqual(initial);
    });
    test("片段淡化只覆盖指定边，保留另一边白场规则，零淡化不发非法滤镜", () => {
        const sources = clips.map((c) => ({ ...c, url: "video" }));
        const effects = narrationEditedTransitions(sources, { transition: "fadewhite", transitionMs: 200 });
        expect(effects[0].out?.color).toBe("white");
        const custom = narrationEditedTransitions([{ ...sources[0], fadeInMs: 0 }, sources[1]], { transition: "fadewhite", transitionMs: 200 });
        expect(custom[0].out?.color).toBe("white");
        expect(narrationFadeFilters(custom[0], 72)).toHaveLength(1);
        expect(narrationFadeOverlay({ out: { frames: 0, color: "black" } }, 72, 72).opacity).toBe(0);
    });
    test("移除半帧范围内命中的关键帧，与共用控件的命中范围一致", () => {
        const clip = { ...clips[0], framingKeys: [{ sourceMs: 1500, framing: { scale: 1.5, panX: 0, panY: 0 } }] };
        const patch = narrationPicturePatch(clip, { type: "framingKey", id: clip.id, sourceMs: 1510, framing: null });
        expect(patch.framingKeys).toEqual([]);
        expect(patch.framing?.scale).toBe(1.5);
    });
});
