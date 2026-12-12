import type { NarrationAsset, NarrationDetail } from "@/services/api/narration";
import { narrationAutoReferenceIds, narrationFrames, narrationReferenceIds } from "./segments";

export function narrationAssetUsage(detail: NarrationDetail) {
    const assets = new Map(detail.assets.map((asset) => [asset.id, asset]));
    return detail.shots.map((shot) => {
        const frames = narrationFrames(shot);
        const selected = narrationReferenceIds(shot);
        const ids = [...new Set([...shot.assetIds, ...selected, ...narrationAutoReferenceIds(shot)])];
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
