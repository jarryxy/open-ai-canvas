import { expect, test } from "bun:test";
import { narrationAssetStatus } from "../src/lib/narration/asset-status";
import type { NarrationAsset, NarrationDetail, NarrationTask } from "../src/services/api/narration";

const asset: NarrationAsset = { id: "a", kind: "character", name: "角色", description: "", imagePrompt: "", resourceId: "new-image" };
const binding = (status: string, applied = false, revision = 1, targetId = "a") => ({ kind: "image", targetId, revision, applied, task: { status } }) as NarrationTask;
const detail = (...tasks: NarrationTask[]) => ({ episode: { revision: 1 }, tasks }) as NarrationDetail;

test("adopted regeneration supersedes historical failure", () => {
    expect(narrationAssetStatus(detail(binding("succeeded", true), binding("failed")), asset)).toBe("ready");
});

test("latest attempt determines running, review and failure states even with an existing image", () => {
    for (const [status, expected] of [
        ["queued", "busy"],
        ["running", "busy"],
        ["succeeded", "pending"],
        ["failed", "failed"],
        ["cancelled", "failed"],
    ] as const) {
        expect(narrationAssetStatus(detail(binding(status), binding("failed")), asset)).toBe(expected);
    }
});

test("other assets and old revisions do not override the current image", () => {
    expect(narrationAssetStatus(detail(binding("failed", false, 0), binding("failed", false, 1, "other")), asset)).toBe("ready");
    expect(narrationAssetStatus(detail(), { ...asset, resourceId: undefined })).toBe("draft");
});
