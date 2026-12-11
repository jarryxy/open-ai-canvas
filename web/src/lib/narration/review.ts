import type { NarrationDetail, NarrationShot } from "@/services/api/narration";

export type NarrationPromptScope = "missing" | "review" | "missing-review" | "all";
export function narrationPromptStatus(shot: NarrationShot) {
    return shot.promptStatus ?? (shot.videoPrompt.trim() ? "ready" : "missing");
}
export function narrationPromptReady(detail: NarrationDetail, shot: NarrationShot) {
    return !detail.needsReview && narrationPromptStatus(shot) === "ready";
}
export function narrationEpisodeTextReady(detail: NarrationDetail) {
    return (
        !detail.needsReview &&
        detail.shots.length > 0 &&
        detail.shots.every((shot) => {
            const status = narrationPromptStatus(shot);
            return status === "ready" || (status === "missing" && !!shot.resourceId);
        })
    );
}
export function narrationBatchPrompts(detail: NarrationDetail, scope: NarrationPromptScope, includeProtected = false) {
    const targets: NarrationShot[] = [];
    let protectedCount = 0;
    for (const shot of detail.shots) {
        const state = narrationPromptStatus(shot);
        if (scope !== "all" && state !== scope && !(scope === "missing-review" && state !== "ready")) continue;
        // Existing footage with no body may have been uploaded. Filling gaps
        // should not turn that footage into a new generation job.
        if (state === "missing" && shot.resourceId && scope === "missing-review") continue;
        if (shot.videoPrompt.trim() && shot.promptSource !== "ai") {
            protectedCount++;
            if (!includeProtected) continue;
        }
        targets.push(shot);
    }
    return { targets, protectedCount };
}
