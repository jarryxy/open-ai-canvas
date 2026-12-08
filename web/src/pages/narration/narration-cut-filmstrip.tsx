import { memo, useEffect, useRef, useState } from "react";
import { cutLocalThumbnails } from "@/services/drama-cut-media";
import type { NarrationEditClip } from "@/lib/narration/cut";

export const NarrationCutFilmstrip = memo(function NarrationCutFilmstrip({ clip, storageKey }: { clip: NarrationEditClip; storageKey: string }) {
    const root = useRef<HTMLSpanElement>(null);
    const [visible, setVisible] = useState(false);
    const [images, setImages] = useState<string[]>([]);
    const [error, setError] = useState(false);
    useEffect(() => {
        if (!root.current || !globalThis.IntersectionObserver) return;
        const observer = new IntersectionObserver(([entry]) => {
            if (entry.isIntersecting) {
                setVisible(true);
                observer.disconnect();
            }
        });
        observer.observe(root.current);
        return () => observer.disconnect();
    }, []);
    useEffect(() => {
        if (!visible || !clip.resourceId) return;
        let live = true;
        const urls: string[] = [];
        void cutLocalThumbnails({ id: clip.resourceId, origin: "episode", name: clip.title, durationMs: clip.sourceDurationMs ?? (clip.sourceInMs ?? 0) + (clip.endMs - clip.startMs) * (clip.speed ?? 1) }, storageKey)
            .then((frames) => {
                if (!live) return;
                frames.forEach(({ blob }) => urls.push(URL.createObjectURL(blob)));
                setImages(urls);
            })
            .catch(() => {
                if (live) setError(true);
            });
        return () => {
            live = false;
            urls.forEach(URL.revokeObjectURL);
        };
    }, [visible, clip.resourceId, clip.sourceDurationMs, storageKey]);
    return (
        <span className="cut-filmstrip" ref={root}>
            {error ? <small>缩略图不可用</small> : images.map((url) => <img key={url} src={url} alt="" draggable={false} />)}
        </span>
    );
});
