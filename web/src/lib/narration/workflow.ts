import type { NarrationDetail, NarrationSettings } from "@/services/api/narration";

export function narrationWorkflow(detail: NarrationDetail, settings: NarrationSettings, firstEpisode: boolean) {
    const ready = !detail.needsReview && detail.shots.length > 0 && detail.shots.every((shot) => shot.videoPrompt.trim());
    const finished = detail.shots.length > 0 && detail.shots.every((shot) => shot.resourceId);
    const needsApproval = (!settings.reviewMode || settings.reviewMode === "step" || settings.reviewMode === "every") && !detail.approved;
    return {
        review: ready && !finished && needsApproval,
        generate: ready && !finished && !needsApproval && settings.mediaMode === "manual" && !detail.mediaReleased,
        sample: ready && finished && firstEpisode && settings.reviewMode === "sample" && !detail.sampleApproved && !!detail.final?.resourceId && !detail.finalStale,
    };
}
