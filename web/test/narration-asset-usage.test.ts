import { expect, test } from "bun:test";
import { narrationAssetUsage } from "../src/lib/narration/asset-usage";
import type { NarrationDetail, NarrationShot } from "../src/services/api/narration";

test("asset audit includes frames and manual references without claiming historical usage", () => {
    const shot = { id: "s", assetIds: ["base", "scene"], referenceAssetIds: ["look", "missing"], frames: [{ id: "f", assetIds: ["base", "prop"] }] } as NarrationShot;
    const detail = {
        assets: [
            { id: "base", name: "主角", kind: "character", resourceId: "base-image" },
            { id: "look", parentId: "base", name: "礼服", kind: "character", resourceId: "look-image" },
            { id: "scene", name: "大厅", kind: "scene" },
            { id: "prop", name: "剑", kind: "prop", resourceId: "prop-image" },
        ],
        shots: [shot],
    } as NarrationDetail;
    const usage = narrationAssetUsage(detail)[0];
    expect(usage.assets.map((a) => a.id)).toEqual(["base", "scene", "look", "missing", "prop"]);
    expect(usage.assets.find((a) => a.id === "base")?.issue).toBe("未选为本段参考");
    expect(usage.assets.find((a) => a.id === "look")?.issue).toBeUndefined();
    expect(usage.assets.find((a) => a.id === "missing")?.issue).toBe("资产已缺失");
    expect(usage.assets.find((a) => a.id === "scene")?.issue).toBe("缺少参考图");
    expect(shot.referenceAssetIds).toEqual(["look", "missing"]);
});

test("explicit empty references stay empty while absent selection follows segment assets", () => {
    const detail = { assets: [{ id: "a", name: "道具", kind: "prop", resourceId: "image" }], shots: [{ id: "s", cueIds: [], assetIds: ["a"], referenceAssetIds: [] }] } as unknown as NarrationDetail;
    expect(narrationAssetUsage(detail)[0].assets[0].issue).toBe("未选为本段参考");
    delete detail.shots[0].referenceAssetIds;
    expect(narrationAssetUsage(detail)[0].assets[0].issue).toBeUndefined();
});
