import { readZipEntry } from "@/lib/zip-entries";
import { buildNarrationAssetImportPlan, type NarrationAssetImportPlan, type NarrationAssetPackage, type NarrationImportOptions } from "@/lib/narration/asset-package";
import { getNarrationProject, getNarrationEpisode, updateNarrationEpisode, type NarrationAsset, type NarrationShot } from "@/services/api/narration";
import { uploadResourceFile } from "@/services/api/resources";
import { apiBaseURL } from "@/services/api/request";

export async function planNarrationAssetImport(projectId: string, pkg: NarrationAssetPackage, options: NarrationImportOptions) {
    const project = await getNarrationProject(projectId);
    const sourceNumbers = new Set(pkg.manifest.episodes.map((episode) => episode.number));
    const targets = [];
    for (const [index, episode] of project.episodes.entries()) if (sourceNumbers.has(index + 1)) targets.push({ number: index + 1, detail: await getNarrationEpisode(episode.id) });
    return buildNarrationAssetImportPlan(pkg, options, targets);
}

export type NarrationImportResult = { succeeded: number; failed: Array<{ label: string; message: string }> };
export async function applyNarrationAssetImport(pkg: NarrationAssetPackage, plan: NarrationAssetImportPlan, userId: string, onProgress?: (done: number, total: number) => void): Promise<NarrationImportResult> {
    if (!userId) throw new Error("请登录后再导入资产包");
    const result: NarrationImportResult = { succeeded: 0, failed: [] };
    const written = new Map<string, NarrationAsset>();
    const compareShots = (shots: NarrationShot[]) => shots.map((s) => ([...s.assetIds, ...(s.referenceAssetIds || []), ...(s.frames || []).flatMap((frame) => frame.assetIds)].some((id) => written.has(id)) ? { ...s, assetsStale: undefined } : s));
    for (const [index, operation] of plan.operations.entries()) {
        try {
            if (!operation.detail.stateHash) throw new Error("导入预览缺少内容版本，请重新预览");
            const current = await getNarrationEpisode(operation.detail.episode.id);
            const expectedAssets = operation.detail.assets.map((a) => written.get(a.id) || a);
            if (current.episode.revision !== operation.detail.episode.revision || JSON.stringify([current.assets, compareShots(current.shots)]) !== JSON.stringify([expectedAssets, compareShots(operation.detail.shots)]))
                throw new Error("本集内容或媒体已变化，请重新预览后导入");
            const assets = operation.assets.map((asset) => ({ ...(written.get(asset.id) || asset) }));
            for (const image of operation.images) {
                const blob = await readZipEntry(pkg.file, image.entry, image.mime);
                const bitmap = await createImageBitmap(blob);
                const { width, height } = bitmap;
                bitmap.close();
                if (!width || !height) throw new Error("参考图无法解码，请检查资产包");
                const resource = await uploadResourceFile(blob, "image", { fileName: image.fileName, expectedUserId: userId, width, height });
                assets.find((asset) => asset.id === image.assetId)!.resourceId = resource.id;
            }
            const voiceSamples: Record<string, string> = {};
            for (const voice of operation.voices) {
                const file = await readZipEntry(pkg.file, voice.entry, voice.mime);
                const sample = await uploadResourceFile(file, "audio", { fileName: voice.fileName, expectedUserId: userId });
                voiceSamples[voice.assetId] = sample.id;
            }
            const latest = await getNarrationEpisode(operation.detail.episode.id);
            if (latest.episode.revision !== current.episode.revision || latest.stateHash !== current.stateHash) throw new Error("上传期间本集已变化，未覆盖当前内容，请重新预览");
            const saved = await updateNarrationEpisode(operation.detail.episode.id, {
                revision: current.episode.revision,
                expectedStateHash: current.stateHash,
                assets,
                voiceSamples,
                shots: operation.shots.map((shot) => ({ ...shot, assetsStale: current.shots.find((s) => s.id === shot.id)?.assetsStale })),
            });
            for (const asset of saved.assets) {
                const previous = current.assets.find((a) => a.id === asset.id);
                if (previous?.version !== asset.version) written.set(asset.id, asset);
            }
            result.succeeded += operation.labels.length;
        } catch (error) {
            result.failed.push({ label: `第 ${operation.number} 集`, message: error instanceof Error ? error.message : "导入失败" });
        }
        onProgress?.(index + 1, plan.operations.length);
    }
    return result;
}

// Download through a browser document so large ZIPs never become an in-memory Blob.
export function exportNarrationAssetPackage(projectId: string, options: { episodeIds: string[]; media: boolean; prompts: boolean }, onError: (message: string) => void) {
    const frame = document.createElement("iframe");
    frame.hidden = true;
    frame.title = "文案解说资产包下载";
    frame.onload = () => {
        try {
            const raw = frame.contentDocument?.body?.textContent;
            if (!raw) return;
            try {
                const failure = JSON.parse(raw) as { code?: number; msg?: string };
                onError(failure.code ? failure.msg || "资产包导出失败" : "没有收到 ZIP 附件，请重新打包");
            } catch {
                onError("下载响应无法识别，请检查浏览器下载列表");
            }
            frame.remove();
        } catch {
            // Cross-origin attachments cannot be inspected; the browser owns download progress.
        }
    };
    document.body.append(frame);
    const downloadDocument = frame.contentDocument!;
    const referrer = downloadDocument.createElement("meta");
    referrer.name = "referrer";
    referrer.content = "strict-origin";
    downloadDocument.head.append(referrer);
    const form = downloadDocument.createElement("form");
    form.method = "post";
    form.action = new URL(`${String(apiBaseURL).replace(/\/+$/, "")}/narration/projects/${encodeURIComponent(projectId)}/asset-package`, document.baseURI).href;
    for (const [name, value] of [...options.episodeIds.map((id): [string, string] => ["episodeId", id]), ["media", options.media ? "1" : "0"], ["prompts", options.prompts ? "1" : "0"]]) {
        const input = downloadDocument.createElement("input");
        input.type = "hidden";
        input.name = name;
        input.value = value;
        form.append(input);
    }
    downloadDocument.body.append(form);
    try {
        form.submit();
    } catch (error) {
        frame.remove();
        throw error;
    } finally {
        form.remove();
    }
}
