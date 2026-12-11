import { expect, test } from "bun:test";
import { DEFAULT_NARRATION_STORYBOARD as defaults } from "../src/lib/narration/storyboard";
import { narrationGenerationSeconds } from "../src/lib/narration/model-duration";

test("fixed and ranged requests honor declared model lengths", () => {
    const duration = { values: [5, 10] };
    expect(narrationGenerationSeconds(2700, duration, { ...defaults, segmentMode: "fixed", segmentSeconds: 10 })).toBe(10);
    expect(() => narrationGenerationSeconds(2700, duration, { ...defaults, segmentMode: "fixed", segmentSeconds: 6 })).toThrow();
    expect(() => narrationGenerationSeconds(5100, duration, { ...defaults, segmentMode: "range", segmentMaxSeconds: 9 })).toThrow();
});
