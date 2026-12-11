import { expect, test } from "bun:test";
import { DEFAULT_NARRATION_STORYBOARD as defaults, narrationStoryboard } from "../src/lib/narration/storyboard";
import { narrationGenerationSeconds } from "../src/lib/narration/model-duration";

test("文案解说默认固定机位、直接切镜，保留作品已设的运镜档位", () => {
    expect(narrationStoryboard()).toMatchObject({ cameraMotion: 2, transition: "cut", generationStrategy: "smart" });
    for (const generationStrategy of ["independent", "prefer"] as const) {
        expect(narrationStoryboard({ ...defaults, generationStrategy }).generationStrategy).toBe(generationStrategy);
    }
    expect(narrationStoryboard({ ...defaults, cameraMotion: 8 }).cameraMotion).toBe(8);
});

test("fixed and ranged requests honor declared model lengths", () => {
    const duration = { values: [5, 10] };
    expect(narrationGenerationSeconds(2700, duration, { ...defaults, segmentMode: "fixed", segmentSeconds: 10 })).toBe(10);
    expect(() => narrationGenerationSeconds(2700, duration, { ...defaults, segmentMode: "fixed", segmentSeconds: 6 })).toThrow();
    expect(() => narrationGenerationSeconds(5100, duration, { ...defaults, segmentMode: "range", segmentMaxSeconds: 9 })).toThrow();
});
