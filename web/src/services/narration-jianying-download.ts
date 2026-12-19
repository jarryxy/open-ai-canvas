import { submitArchiveForm } from "@/services/archive-download";
import { readJianyingDraftRoot, writeJianyingDraftRoot } from "@/services/jianying-draft-preference";
import type { NarrationJianyingOptions } from "./api/narration-jianying";
export { defaultJianyingDraftRoot, jianyingDraftRootProblem } from "@/lib/jianying-draft";

const JIANYING_ROOT_KEY = "yingce.narration.jianyingDraftRoot";

export function downloadNarrationJianying(episodeId: string, options: NarrationJianyingOptions & { revision: string; allowIncomplete: boolean; allowStale: boolean }, onError: (message: string) => void) {
    return submitArchiveForm(
        `/narration/episodes/${encodeURIComponent(episodeId)}/jianying-draft`,
        [
            ["draftRoot", options.draftRoot.trim()],
            ["mode", options.mode ?? "formal"],
            ["captions", options.captions ? "1" : "0"],
            ["revision", options.revision],
            ["sourceVolumes", JSON.stringify(options.sourceVolumes ?? {})],
            ["allowIncomplete", options.allowIncomplete ? "1" : "0"],
            ["allowStale", options.allowStale ? "1" : "0"],
        ],
        onError,
        "文案解说导出下载",
    );
}

export function savedJianyingDraftRoot() {
    return readJianyingDraftRoot(JIANYING_ROOT_KEY);
}

export function saveJianyingDraftRoot(value: string) {
    writeJianyingDraftRoot(JIANYING_ROOT_KEY, value);
}
