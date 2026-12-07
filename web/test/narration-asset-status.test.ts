import { expect, test } from "bun:test";
import { narrationAssetEditingBlocked, narrationAssetStatus } from "../src/lib/narration/asset-status";
import type { NarrationAsset, NarrationDetail, NarrationTask } from "../src/services/api/narration";

const asset: NarrationAsset = { id: "a", kind: "character", name: "角色", description: "", imagePrompt: "", resourceId: "new-image" };
const binding = (status: string, applied = false, revision = 1, targetId = "a") => ({ kind: "image", targetId, revision, applied, task: { status } }) as NarrationTask;
const detail = (...tasks: NarrationTask[]) => ({ episode: { revision: 1 }, tasks }) as NarrationDetail;

test("image generation only blocks its asset while other tasks protect episode editing", () => {
    for (const status of ["pending", "queued", "running", "succeeded"]) {
        const task = binding(status);
        expect(narrationAssetEditingBlocked(detail(task))).toBe(false);
        expect(narrationAssetStatus(detail(task), { ...asset, id: "other" })).toBe("ready");
        for (const kind of ["assets", "plan", "prompts", "video"]) {
            expect(narrationAssetEditingBlocked(detail(task, { ...task, kind }))).toBe(true);
            expect(narrationAssetEditingBlocked(detail({ ...task, kind, applied: true }))).toBe(false);
            expect(narrationAssetEditingBlocked(detail({ ...task, kind, revision: 0 }))).toBe(false);
        }
    }
    for (const status of ["failed", "cancelled"]) {
        expect(narrationAssetEditingBlocked(detail({ ...binding(status), kind: "plan" }))).toBe(false);
    }
});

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
