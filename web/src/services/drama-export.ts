import { submitArchiveForm } from "@/services/archive-download";
import { readJianyingDraftRoot, writeJianyingDraftRoot } from "@/services/jianying-draft-preference";
import type { JianyingDraftOptions } from "./api/drama-export";
export { defaultJianyingDraftRoot, jianyingDraftRootProblem } from "@/lib/jianying-draft";

const JIANYING_ROOT_KEY = "yingce.drama.jianyingDraftRoot";

export function exportDramaJianyingDraft(projectId: string, episodeId: string, options: JianyingDraftOptions & { revision: string; allowIncomplete: boolean; allowStale: boolean }, onError: (message: string) => void) {
    return submitArchiveForm(
        `/dramas/${encodeURIComponent(projectId)}/episodes/${encodeURIComponent(episodeId)}/jianying-draft`,
        [
            ["draftRoot", options.draftRoot.trim()],
            ["captions", options.captions ? "1" : "0"],
            ["revision", options.revision],
            ["allowIncomplete", options.allowIncomplete ? "1" : "0"],
            ["allowStale", options.allowStale ? "1" : "0"],
        ],
        onError,
        "短剧导出下载",
    );
}

export function exportDramaAssetPackage(projectId: string, options: { episodeIds: string[]; media: boolean; prompts: boolean }, onError: (message: string) => void) {
    submitArchiveForm(
        `/dramas/${encodeURIComponent(projectId)}/asset-package`,
        [...options.episodeIds.map((id): [string, string] => ["episodeId", id]), ["media", options.media ? "1" : "0"], ["prompts", options.prompts ? "1" : "0"]],
        onError,
        "短剧导出下载",
    );
}

export function savedJianyingDraftRoot() {
    return readJianyingDraftRoot(JIANYING_ROOT_KEY);
}

export function saveJianyingDraftRoot(value: string) {
    writeJianyingDraftRoot(JIANYING_ROOT_KEY, value);
}
