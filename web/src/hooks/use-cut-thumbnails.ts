import { useEffect, useRef, useState } from "react";
import type { CutAsset } from "@/lib/drama/episode-cut";
import { cutLocalThumbnails } from "@/services/drama-cut-media";

export function useCutThumbnails(asset: CutAsset | undefined, storageKey: string, lazy = false) {
    const root = useRef<HTMLSpanElement>(null);
    const [visible, setVisible] = useState(!lazy);
    const [result, setResult] = useState<{ key: string; images: { timeMs: number; url: string }[]; error: string }>();
    const key = JSON.stringify([asset, storageKey]);
    useEffect(() => {
        if (!lazy || visible) return;
        if (!globalThis.IntersectionObserver) {
            setVisible(true);
            return;
        }
        if (!root.current) return;
        const observer = new IntersectionObserver(([entry]) => {
            if (entry.isIntersecting) {
                setVisible(true);
                observer.disconnect();
            }
        });
        observer.observe(root.current);
        return () => observer.disconnect();
    }, [lazy, visible]);
    useEffect(() => {
        if (!asset || (lazy && !visible)) return;
        let active = true;
        const urls: string[] = [];
        void cutLocalThumbnails(asset, storageKey)
            .then((frames) => {
                if (!active) return;
                const images = frames.map(({ timeMs, blob }) => {
                    const url = URL.createObjectURL(blob);
                    urls.push(url);
                    return { timeMs, url };
                });
                setResult({ key, images, error: "" });
            })
            .catch((cause) => {
                if (active) setResult({ key, images: [], error: cause instanceof Error ? cause.message : "缩略图读取失败" });
            });
        return () => {
            active = false;
            urls.forEach((url) => URL.revokeObjectURL(url));
        };
    }, [asset, storageKey, lazy, visible, key]);
    return { root, images: result?.key === key ? result.images : [], error: result?.key === key ? result.error : "" };
}
