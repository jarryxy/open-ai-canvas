import { memo } from "react";
import type { CutClip } from "@/lib/drama/episode-cut";
import { useCutThumbnails } from "@/hooks/use-cut-thumbnails";
import { MediaThumb } from "../drama-shared";

export const CutFilmstrip = memo(function CutFilmstrip({ clip, storageKey }: { clip: CutClip; storageKey: string }) {
    const { asset } = clip;
    const { images, error } = useCutThumbnails(asset.origin === "file" ? asset : undefined, storageKey);
    if (asset.origin === "episode")
        return asset.posterId ? (
            <span className="cut-filmstrip">
                <MediaThumb resourceId={asset.posterId} alt="" />
            </span>
        ) : null;
    const from = Math.max(
        0,
        images.findLastIndex((frame) => frame.timeMs <= clip.inMs),
    );
    return (
        <span className="cut-filmstrip">
            {error ? (
                <small title={error}>缩略图不可用</small>
            ) : (
                images
                    .slice(from)
                    .filter((frame) => frame.timeMs < clip.outMs)
                    .map((frame) => <img key={frame.url} src={frame.url} alt="" draggable={false} />)
            )}
        </span>
    );
});
