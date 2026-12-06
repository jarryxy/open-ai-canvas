import type { NarrationAsset, NarrationDetail } from "@/services/api/narration";
import { narrationFrames } from "./segments";

export function narrationAssetUsage(detail: NarrationDetail) {
    const assets = new Map(detail.assets.map((asset) => [asset.id, asset]));
    return detail.shots.map((shot) => {
        const frames = narrationFrames(shot);
        const selected = shot.referenceAssetIds ?? shot.assetIds;
        const ids = [...new Set([...shot.assetIds, ...selected, ...frames.flatMap((frame) => frame.assetIds)])];
        return {
            shot,
            frames,
            assets: ids.map((id) => {
                const asset = assets.get(id);
                return {
                    id,
                    asset,
                    name: asset?.lookName || asset?.name || id,
                    kind: asset?.category === "material" ? "image" : asset?.kind || "image",
                    issue: !asset ? "资产已缺失" : !asset.resourceId ? "缺少参考图" : !selected.includes(id) ? "未选为本段参考" : undefined,
                };
            }),
        };
    });
}

export type NarrationAssetUsage = ReturnType<typeof narrationAssetUsage>[number]["assets"][number];
export type NarrationAssetPreview = Pick<NarrationAsset, "name" | "resourceId">;
