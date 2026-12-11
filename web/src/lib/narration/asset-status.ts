import type { NarrationAsset, NarrationDetail } from "@/services/api/narration";
import { latestNarrationTask } from "./progress";
import { narrationPendingWrites } from "./task-conflicts";

export type NarrationAssetStatus = "draft" | "busy" | "failed" | "pending" | "ready";

export function narrationAssetEditingBlocked(detail: NarrationDetail): boolean {
    // 图片任务按资产限制；其他任务继续保护整集结构与引用。
    return narrationPendingWrites(detail).some((binding) => binding.kind !== "image");
}

export function narrationAssetStatus(detail: NarrationDetail, asset: NarrationAsset): NarrationAssetStatus {
    const binding = latestNarrationTask(detail, "image", asset.id);
    if (binding && !binding.applied) {
        if (binding.applyError) return "failed";
        const status = binding.task?.status;
        if (status && ["queued", "running", "pending"].includes(status)) return "busy";
        if (status === "failed" || status === "cancelled") return "failed";
        if (status === "succeeded") return "pending";
    }
    return asset.resourceId ? "ready" : "draft";
}
