import type { NarrationDetail, NarrationProgressSummary } from "@/services/api/narration";
import { formatDuration } from "@/lib/drama/drama-format";
import { narrationSummaryFromDetail } from "./progress";

export function narrationEpisodeRailState(detail?: NarrationDetail, failed = false) {
    if (failed) return { status: "unknown", tone: "error", label: "进度读取失败" } as const;
    if (!detail) return { status: "unknown", tone: "idle", label: "读取进度…" } as const;
    return narrationRailSummaryState(narrationSummaryFromDetail(detail), detail.episode.durationMs);
}
export function narrationRailSummaryState(
    progress: Pick<NarrationProgressSummary, "failed" | "writeErrors" | "active" | "applying" | "reviewPrompts" | "staleVideos" | "needsReview" | "final" | "finalStale" | "assetsPrepared" | "assets" | "shots" | "images" | "prompts" | "videos">,
    durationMs: number,
) {
    if (progress.failed.length) return { status: "attention", tone: "error", label: progress.writeErrors.length ? "结果保存失败，待处理" : "生成失败，待处理" } as const;
    if (progress.needsReview) return { status: "attention", tone: "review", label: "待核对文案与分镜" } as const;
    if (progress.active.length || progress.applying.length) {
        const kind = progress.active[0];
        const label =
            kind === "assets"
                ? "提取资产"
                : kind === "plan"
                  ? "拆分分镜"
                  : kind === "prompts"
                    ? `提示词 ${progress.prompts}/${progress.shots}`
                    : kind === "image"
                      ? `参考图 ${progress.images}/${progress.assets}`
                      : kind === "video"
                        ? `视频 ${progress.videos}/${progress.shots}`
                        : "正在保存结果";
        return { status: "running", tone: "active", label } as const;
    }
    if (progress.reviewPrompts) return { status: "attention", tone: "review", label: `${progress.reviewPrompts} 段提示词待核对` } as const;
    if (progress.staleVideos) return { status: "attention", tone: "review", label: `${progress.staleVideos} 段视频待核对` } as const;
    if (progress.final && !progress.finalStale) return { status: "done", tone: "done", label: `已完成 · ${formatDuration(progress.final.durationMs ?? durationMs)}` } as const;
    if (progress.finalStale) return { status: "attention", tone: "review", label: "已修改 · 待重新合成" } as const;
    if (progress.shots > 0 && progress.videos === progress.shots) return { status: "attention", tone: "review", label: "待本机合成" } as const;
    if (!progress.shots && !progress.assetsPrepared) return { status: "attention", tone: "idle", label: "待提取资产" } as const;
    if (!progress.shots) return { status: "attention", tone: "idle", label: "待拆分镜" } as const;
    if (progress.prompts < progress.shots) return { status: "attention", tone: "ready", label: `提示词 ${progress.prompts}/${progress.shots} · 待生成` } as const;
    return { status: "attention", tone: "ready", label: `视频 ${progress.videos}/${progress.shots} · 待生成画面` } as const;
}

export function matchesNarrationEpisodeSearch(number: number, title: string, search: string) {
    const query = search.trim().toLocaleLowerCase();
    if (!query) return true;
    const episodeNumber = query.match(/^(?:第\s*)?(\d+)\s*集?$/);
    return episodeNumber ? number === Number(episodeNumber[1]) : title.toLocaleLowerCase().includes(query);
}
