import { memo, useMemo } from "react";
import { useCutThumbnails } from "@/hooks/use-cut-thumbnails";
import type { CutAsset } from "@/lib/drama/episode-cut";
import type { NarrationEditClip } from "@/lib/narration/cut";

export const NarrationCutFilmstrip = memo(function NarrationCutFilmstrip({ clip, storageKey }: { clip: NarrationEditClip; storageKey: string }) {
    const durationMs = clip.sourceDurationMs ?? (clip.sourceInMs ?? 0) + (clip.endMs - clip.startMs) * (clip.speed ?? 1);
    const asset = useMemo<CutAsset | undefined>(() => (clip.resourceId ? { id: clip.resourceId, origin: "episode", name: clip.title, durationMs } : undefined), [clip.resourceId, clip.title, durationMs]);
    const { root, images, error } = useCutThumbnails(asset, storageKey, true);
    return (
        <span className="cut-filmstrip" ref={root}>
            {error ? <small>缩略图不可用</small> : images.map(({ url }) => <img key={url} src={url} alt="" draggable={false} />)}
        </span>
    );
});
