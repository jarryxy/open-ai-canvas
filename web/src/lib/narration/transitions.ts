import { narrationClipFrames, type NarrationClip, type NarrationEditClip } from "./cut";
import { narrationStoryboard, type NarrationStoryboard } from "./storyboard";

export type NarrationFade = { frames: number; color: "black" | "white" };
export type NarrationClipTransition = { in?: NarrationFade; out?: NarrationFade };

// Frame counts stay fixed. Each cut allocates at most half of either neighbour.
export function narrationTransitions(clips: NarrationClip[], value?: NarrationStoryboard): NarrationClipTransition[] {
    const rules = narrationStoryboard(value);
    const result: NarrationClipTransition[] = clips.map(() => ({}));
    if (rules.transition === "cut") return result;
    for (let i = 1; i < clips.length; i++) {
        if (rules.transition === "auto" && (!clips[i - 1].sceneId || !clips[i].sceneId || clips[i - 1].sceneId === clips[i].sceneId)) continue;
        const frames = Math.min(Math.max(1, Math.round((rules.transitionMs * 30) / 2000)), Math.floor(narrationClipFrames(clips[i - 1].startMs, clips[i - 1].endMs) / 2), Math.floor(narrationClipFrames(clips[i].startMs, clips[i].endMs) / 2));
        if (frames < 1) continue;
        const fade: NarrationFade = { frames, color: rules.transition === "fadewhite" ? "white" : "black" };
        result[i - 1].out = fade;
        result[i].in = fade;
    }
    return result;
}

export function narrationFadeFilters(effect: NarrationClipTransition, totalFrames: number): string[] {
    const filters: string[] = [];
    if (effect.in?.frames) filters.push(`fade=t=in:s=0:n=${effect.in.frames}:color=${effect.in.color}`);
    if (effect.out?.frames) filters.push(`fade=t=out:s=${totalFrames - effect.out.frames}:n=${effect.out.frames}:color=${effect.out.color}`);
    return filters;
}

export function narrationEditedTransitions(clips: (NarrationClip & Partial<NarrationEditClip>)[], storyboard?: NarrationStoryboard) {
    return narrationTransitions(clips, storyboard).map((effect, index) => ({
        in: clips[index].fadeInMs === undefined ? effect.in : { frames: Math.round((clips[index].fadeInMs! * 30) / 1000), color: "black" as const },
        out: clips[index].fadeOutMs === undefined ? effect.out : { frames: Math.round((clips[index].fadeOutMs! * 30) / 1000), color: "black" as const },
    }));
}

export function narrationFadeOverlay(effect: NarrationClipTransition, totalFrames: number, localFrame: number) {
    if (effect.in?.frames && localFrame < effect.in.frames) return { color: effect.in.color, opacity: Math.max(0, 1 - localFrame / effect.in.frames) };
    if (effect.out?.frames && localFrame >= totalFrames - effect.out.frames) return { color: effect.out.color, opacity: Math.min(1, (localFrame - totalFrames + effect.out.frames) / effect.out.frames) };
    return { color: "black", opacity: 0 };
}
