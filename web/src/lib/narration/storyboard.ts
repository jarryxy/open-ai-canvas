import type { DramaStoryboardSettings } from "@/services/api/drama";

export type NarrationStoryboard = Pick<DramaStoryboardSettings, "segmentMode" | "segmentSeconds" | "segmentMinSeconds" | "segmentMaxSeconds" | "pacing" | "performance" | "cameraMotion" | "transition" | "transitionMs"> & {
    generationStrategy?: "independent" | "smart" | "prefer";
};
export const DEFAULT_NARRATION_STORYBOARD: NarrationStoryboard = {
    generationStrategy: "smart",
    segmentMode: "auto",
    segmentSeconds: 10,
    segmentMinSeconds: 4,
    segmentMaxSeconds: 10,
    pacing: "standard",
    performance: 7,
    cameraMotion: 2,
    transition: "cut",
    transitionMs: 150,
};
export const narrationStoryboard = (value?: NarrationStoryboard): NarrationStoryboard => ({ ...DEFAULT_NARRATION_STORYBOARD, ...value });
