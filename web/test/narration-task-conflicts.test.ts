import { expect, test } from "bun:test";
import type { NarrationDetail, NarrationShot, NarrationTask } from "../src/services/api/narration";
import { narrationImageGenerationBlocked, narrationPendingWrites, narrationPlanGenerationBlocked, narrationShotGenerationBlocked } from "../src/lib/narration/task-conflicts";

const shot = { id: "a", assetIds: ["actor"], referenceAssetIds: ["prop"] } as NarrationShot;
const other = { id: "b", assetIds: ["other"] } as NarrationShot;
function detail(kind: string, targetId = "", status = "running", applied = false, revision = 1) {
    return { episode: { revision: 1 }, assets: [{ id: "actor", kind: "character" }], shots: [shot, other], tasks: [{ kind, targetId, revision, applied, task: { status } } as NarrationTask] } as NarrationDetail;
}

test("单段生成只阻止同段、所用素材及整集结构任务", () => {
    for (const status of ["pending", "queued", "running", "succeeded"]) {
        expect(narrationShotGenerationBlocked(detail("video", "b", status), shot)).toBe(false);
        expect(narrationShotGenerationBlocked(detail("prompts", "b", status), shot)).toBe(false);
        expect(narrationShotGenerationBlocked(detail("image", "other", status), shot)).toBe(false);
        for (const kind of ["video", "prompts"]) expect(narrationShotGenerationBlocked(detail(kind, "a", status), shot)).toBe(true);
        for (const id of ["actor", "prop"]) expect(narrationShotGenerationBlocked(detail("image", id, status), shot)).toBe(true);
        for (const kind of ["assets", "plan", "prompts"]) expect(narrationShotGenerationBlocked(detail(kind, "", status), shot)).toBe(true);
    }
});

test("参考图生成不受无关镜头影响，保留同资产及引用镜头保护", () => {
    expect(narrationImageGenerationBlocked(detail("video", "b"), "actor")).toBe(false);
    expect(narrationImageGenerationBlocked(detail("video", "a"), "actor")).toBe(true);
    expect(narrationImageGenerationBlocked(detail("prompts", "a"), "prop")).toBe(true);
    expect(narrationImageGenerationBlocked(detail("image", "other"), "actor")).toBe(false);
    expect(narrationImageGenerationBlocked(detail("image", "actor"), "actor")).toBe(true);
    for (const status of ["queued", "running", "succeeded"]) {
        const concurrent = detail("plan", "", status);
        expect(narrationImageGenerationBlocked(concurrent, "actor")).toBe(false);
        expect(narrationImageGenerationBlocked(concurrent, "prop")).toBe(true);
        expect(narrationPlanGenerationBlocked(detail("image", "actor", status))).toBe(false);
        concurrent.tasks.push(...detail("image", "actor", status).tasks);
        expect(narrationImageGenerationBlocked(concurrent, "actor")).toBe(true);
    }
});

test("内容写入保持整集保护，已应用、旧版本及结束任务不误锁", () => {
    expect(narrationPendingWrites(detail("video", "b"))).toHaveLength(1);
    for (const value of [detail("video", "a", "succeeded", true), detail("video", "a", "running", false, 0), detail("video", "a", "failed"), detail("video", "a", "cancelled")]) {
        expect(narrationPendingWrites(value)).toHaveLength(0);
        expect(narrationShotGenerationBlocked(value, shot)).toBe(false);
    }
});

test("分镜与提示词回写失败后释放操作，其他未结束的任务继续占用", () => {
    for (const [kind, target] of [
        ["plan", ""],
        ["prompts", ""],
        ["prompts", "a"],
    ]) {
        const data = detail(kind, target, "succeeded");
        expect(narrationPlanGenerationBlocked(data)).toBe(true);
        expect(narrationShotGenerationBlocked(data, shot)).toBe(true);
        data.tasks[0].applyError = "结果保存失败";
        expect(narrationPendingWrites(data)).toHaveLength(0);
        expect(narrationPlanGenerationBlocked(data)).toBe(false);
        expect(narrationShotGenerationBlocked(data, shot)).toBe(false);
        data.tasks.unshift(...detail(kind, target, "queued").tasks);
        expect(narrationPlanGenerationBlocked(data)).toBe(true);
        expect(narrationShotGenerationBlocked(data, shot)).toBe(true);
    }
});
