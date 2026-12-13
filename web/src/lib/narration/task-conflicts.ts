import { narrationAutoReferenceIds } from "./segments";
import type { NarrationDetail, NarrationShot } from "@/services/api/narration";
import { latestNarrationTasks, narrationAwaitingWriteback } from "./progress";

export function narrationPendingWrites(detail: NarrationDetail) {
    return latestNarrationTasks(detail).filter((binding) => (!binding.applied && ["pending", "queued", "running"].includes(binding.task?.status || "")) || narrationAwaitingWriteback(binding));
}

export function narrationPromptOnly(original: NarrationShot, draft: NarrationShot) {
    return original.videoPrompt !== draft.videoPrompt && JSON.stringify({ ...original, videoPrompt: draft.videoPrompt }) === JSON.stringify(draft);
}

export function narrationShotGenerationBlocked(detail: NarrationDetail, shot: NarrationShot): boolean {
    const assets = new Set([...narrationAutoReferenceIds(shot), ...(shot.referenceAssetIds || [])]);
    return narrationPendingWrites(detail).some((binding) => {
        if (binding.kind === "image") return assets.has(binding.targetId || "");
        if (binding.kind === "video" || binding.kind === "prompts") return !binding.targetId || binding.targetId === shot.id;
        return true;
    });
}

export function narrationImageGenerationBlocked(detail: NarrationDetail, assetId: string, catalogue = detail.assets): boolean {
    return narrationPendingWrites(detail).some((binding) => {
        if (binding.kind === "plan") return !catalogue.some((asset) => asset.id === assetId && asset.kind === "character");
        if (binding.kind === "image") return binding.targetId === assetId;
        if (binding.kind === "video" || binding.kind === "prompts") {
            if (!binding.targetId) return true;
            const shot = detail.shots.find((item) => item.id === binding.targetId);
            return !shot || narrationAutoReferenceIds(shot).includes(assetId) || !!shot.referenceAssetIds?.includes(assetId);
        }
        return true;
    });
}

export function narrationPlanGenerationBlocked(detail: NarrationDetail): boolean {
    return narrationPendingWrites(detail).some((binding) => binding.kind !== "image" || !detail.assets.some((asset) => asset.id === binding.targetId && asset.kind === "character"));
}
