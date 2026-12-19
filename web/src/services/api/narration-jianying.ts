import { http } from "./request";

export type NarrationDraftMode = "formal" | "rough";
export type NarrationJianyingOptions = { draftRoot: string; captions: boolean; mode?: NarrationDraftMode; sourceVolumes?: Record<string, { resourceId: string; volume: number }> };
export type NarrationJianyingPreview = {
    draftRoot: string;
    revision: string;
    totalSegments: number;
    availableSegments: number;
    missingSegments: number;
    staleSegments: number;
    durationMs: number;
    mediaBytes: number;
    captionCount: number;
    segments: { index: number; title: string; included: boolean; stale: boolean; volume?: number; reason?: string; durationMs: number; sourceDurationMs: number; durationEstimated: boolean }[];
    warnings: string[];
};
export function previewNarrationJianying(episodeId: string, options: NarrationJianyingOptions, signal?: AbortSignal) {
    return http.post<NarrationJianyingPreview>(`/narration/episodes/${encodeURIComponent(episodeId)}/jianying-draft/preview`, options, { signal });
}
