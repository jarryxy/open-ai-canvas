import { expect, test } from "bun:test";
import { DEFAULT_NARRATION_STORYBOARD as defaults } from "../src/lib/narration/storyboard";
import { narrationGenerationSeconds } from "../src/lib/narration/model-duration";
import { narrationTransitions, narrationFadeFilters, narrationFadeOverlay } from "../src/lib/narration/transitions";
import { narrationClipFrames } from "../src/lib/narration/cut";

test("fixed and ranged requests honor declared model lengths", () => {
    const duration = { values: [5, 10] };
    expect(narrationGenerationSeconds(2700, duration, { ...defaults, segmentMode: "fixed", segmentSeconds: 10 })).toBe(10);
    expect(() => narrationGenerationSeconds(2700, duration, { ...defaults, segmentMode: "fixed", segmentSeconds: 6 })).toThrow();
    expect(() => narrationGenerationSeconds(5100, duration, { ...defaults, segmentMode: "range", segmentMaxSeconds: 9 })).toThrow();
});
const clips = [
    { id: "a", url: "a", title: "a", startMs: 0, endMs: 2700, sceneId: "room" },
    { id: "b", url: "b", title: "b", startMs: 2700, endMs: 5000, sceneId: "street" },
];
test("transition uses original cut frames without changing total duration", () => {
    const effects = narrationTransitions(clips, { ...defaults, transition: "fadeblack", transitionMs: 400 });
    expect(effects).toEqual([{ out: { frames: 6, color: "black" } }, { in: { frames: 6, color: "black" } }]);
    expect(clips.reduce((sum, c) => sum + narrationClipFrames(c.startMs, c.endMs), 0)).toBe(150);
    expect(narrationFadeFilters(effects[0], 81)).toEqual(["fade=t=out:s=75:n=6:color=black"]);
    expect(narrationFadeOverlay(effects[0], 81, 78).opacity).toBe(0.5);
    expect(narrationFadeOverlay(effects[1], 69, 0).opacity).toBe(1);
    expect(narrationFadeOverlay(effects[1], 69, 6).opacity).toBe(0);
});
test("auto cuts same or unknown scenes, fades known scene changes; short shots clamp", () => {
    const auto = { ...defaults, transition: "auto" as const };
    expect(narrationTransitions(clips, auto)[0].out).toBeDefined();
    expect(narrationTransitions([clips[0], { ...clips[1], sceneId: "room" }], auto)).toEqual([{}, {}]);
    expect(narrationTransitions([clips[0], { ...clips[1], sceneId: undefined }], auto)).toEqual([{}, {}]);
    expect(narrationTransitions(clips)).toEqual([{}, {}]);
    expect(
        narrationTransitions(
            [
                { ...clips[0], endMs: 100 },
                { ...clips[1], startMs: 100 },
            ],
            { ...defaults, transition: "fadewhite", transitionMs: 1500 },
        )[0].out,
    ).toEqual({ frames: 1, color: "white" });
});
