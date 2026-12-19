import { http } from "@/services/api/request";
import type { NarrationDetail, NarrationModelChoice, NarrationVideoPreparation } from "@/services/api/narration";
import { createCanvasProjectWithRemoteSync, loadAssetsForUse } from "@/services/user-data-sync";

const path = (id: string) => `/narration/projects/${encodeURIComponent(id)}`;
export type NarrationCanvasEditor = "canvas" | "previs" | "timeline";
export type NarrationCanvasPreparation = {
    prompt: string;
    mode: "image" | "video";
    config: Record<string, unknown>;
    choice: NarrationModelChoice;
    referenceAudios?: NarrationVideoPreparation["referenceAudios"];
    references: { id: string; name?: string; storageKey: string; role?: string; width?: number; height?: number }[];
};
export const prepareNarrationCanvas = (episodeId: string, revision: number, kind: "image" | "video", targetId: string) =>
    http.post<NarrationCanvasPreparation>(`/narration/episodes/${encodeURIComponent(episodeId)}/canvas-prepare`, { revision, kind, targetId });
export async function openNarrationCanvasPath(project: { id: string; name: string }, episodeId?: string, shotId?: string, editor: NarrationCanvasEditor = "canvas") {
    if (editor !== "canvas" && (!episodeId || !shotId)) throw new Error("请选择需要精修的生成段");
    let { canvasId } = await http.get<{ canvasId: string }>(`${path(project.id)}/canvas`);
    if (!canvasId) {
        const created = await createCanvasProjectWithRemoteSync(`${project.name} · 文案精修`);
        if (created.syncError) throw new Error("精修画布暂未保存到服务端，请稍后重试");
        ({ canvasId } = await http.post<{ canvasId: string }>(`${path(project.id)}/canvas`, { canvasId: created.id }));
    }
    const params = new URLSearchParams({ narration: project.id });
    if (episodeId) params.set("narrationEpisode", episodeId);
    if (shotId) params.set("narrationShot", shotId);
    if (editor !== "canvas") params.set("narrationEditor", editor);
    return `/canvas/${encodeURIComponent(canvasId)}?${params}`;
}

export async function ensureNarrationCanvasAssets(projectId: string, items: { resourceId: string; title: string; category?: string }[]) {
    const unique = [...new Map(items.filter((item) => item.resourceId).map((item) => [item.resourceId, item])).values()];
    const byResource = new Map<string, string>();
    for (let offset = 0; offset < unique.length; offset += 64) {
        const { assets } = await http.post<{ assets: { resourceId: string; assetId: string }[] }>(`${path(projectId)}/canvas-assets`, { resources: unique.slice(offset, offset + 64) });
        for (const asset of assets) byResource.set(asset.resourceId, asset.assetId);
    }
    if (byResource.size) await loadAssetsForUse([...byResource.values()]);
    return byResource;
}

export const adoptNarrationCanvas = (episodeId: string, input: { revision: number; expectedStateHash: string; canvasId: string; nodeId: string; resourceId: string; kind: "asset" | "shot"; targetId: string }) =>
    http.post<NarrationDetail>(`/narration/episodes/${encodeURIComponent(episodeId)}/canvas-adopt`, input);
