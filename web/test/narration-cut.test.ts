import { describe, expect, test } from "bun:test";
import { narrationCaptionSpans, narrationClipFrames, validateNarrationTimeline } from "../src/lib/narration/cut";

describe("narration timeline", () => {
    test("allows many shots for one cue while retaining subtitle gaps", () => {
        const cues = [
            { id: "a", startMs: 2000, endMs: 5000, text: "推门" },
            { id: "b", startMs: 6000, endMs: 8000, text: "抬头" },
        ];
        expect(narrationCaptionSpans(cues, 0, 3500)).toEqual([{ startMs: 2000, endMs: 3500, text: "推门" }]);
        expect(narrationCaptionSpans(cues, 3500, 8000)).toEqual([
            { startMs: 0, endMs: 1500, text: "推门" },
            { startMs: 2500, endMs: 4500, text: "抬头" },
        ]);
    });

    test("combines overlapping subtitle lines only during their overlap", () => {
        expect(
            narrationCaptionSpans(
                [
                    { id: "a", startMs: 0, endMs: 3000, text: "甲" },
                    { id: "b", startMs: 1000, endMs: 4000, text: "乙" },
                ],
                0,
                4000,
            ),
        ).toEqual([
            { startMs: 0, endMs: 1000, text: "甲" },
            { startMs: 1000, endMs: 3000, text: "甲\n乙" },
            { startMs: 3000, endMs: 4000, text: "乙" },
        ]);
    });

    test("refuses missing video or uncovered timeline instead of silently shortening it", () => {
        const clip = { id: "a", title: "镜头", url: "/video", startMs: 0, endMs: 2700 };
        expect(() => validateNarrationTimeline([clip], 2700)).not.toThrow();
        expect(() => validateNarrationTimeline([{ ...clip, startMs: 100 }], 2700)).toThrow("空隙");
        expect(() => validateNarrationTimeline([clip], 4000)).toThrow("完整覆盖");
        expect(() => validateNarrationTimeline([{ ...clip, url: "" }], 2700)).toThrow("可用视频");
    });

    test("global frame boundaries avoid rounding drift over many clips", () => {
        let totalFrames = 0;
        for (let index = 0; index < 100; index++) totalFrames += narrationClipFrames(index * 1234, (index + 1) * 1234);
        expect(totalFrames).toBe(Math.round((123400 * 30) / 1000));
    });
});
