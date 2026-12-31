import assert from "node:assert/strict";
import { test } from "node:test";
import { applyCutEdit, wholeClip, type EpisodeCut } from "./episode-cut";

const baseCut: EpisodeCut = {
    clips: [
        {
            ...wholeClip({ id: "v1", origin: "episode", name: "第 1 段", durationMs: 5000, contentDurationMs: 4200 }, "c1"),
            outMs: 5000,
            matchLoudness: false,
            softenJoin: false,
        },
        {
            ...wholeClip({ id: "v2", origin: "episode", name: "第 2 段", durationMs: 5000, contentDurationMs: 4500 }, "c2"),
            outMs: 5000,
            matchLoudness: false,
            softenJoin: false,
        },
    ],
    music: null,
};

test("polishDrama normalizes loudness, softens joins, and trims trailing handles", () => {
    const polished = applyCutEdit(baseCut, { type: "polishDrama" });
    assert.equal(polished.clips[0].outMs, 4200);
    assert.equal(polished.clips[0].matchLoudness, true);
    assert.equal(polished.clips[0].softenJoin, false);
    assert.equal(polished.clips[1].outMs, 4500);
    assert.equal(polished.clips[1].matchLoudness, true);
    assert.equal(polished.clips[1].softenJoin, true);
});

test("captionStyle updates subtitle preset cleanly", () => {
    const styled = applyCutEdit(baseCut, { type: "captionStyle", style: "drama_gold" });
    assert.equal(styled.captionStyle, "drama_gold");
});

test("polishDrama preserves the narration source offset and muted audio", () => {
    const clip = wholeClip({ id: "v3", origin: "episode", name: "解说", durationMs: 6000, sourceInMs: 1500, contentDurationMs: 3000, defaultVolume: 0 }, "c3");
    const polished = applyCutEdit({ clips: [{ ...clip, outMs: 5500 }], music: null }, { type: "polishDrama" });
    assert.equal(polished.clips[0].inMs, 1500);
    assert.equal(polished.clips[0].outMs, 4500);
    assert.equal(polished.clips[0].volume, 0);
});
