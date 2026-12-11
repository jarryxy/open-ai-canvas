import type { NarrationDetail } from "@/services/api/narration";
import { formatDuration } from "@/lib/drama/drama-format";
import { narrationEpisodeProgress } from "./progress";

export function narrationEpisodeRailState(detail?: NarrationDetail, failed = false) {
    if (failed) return { status: "unknown", tone: "error", label: "进度读取失败" } as const;
    if (!detail) return { status: "unknown", tone: "idle", label: "读取进度…" } as const;
    const progress = narrationEpisodeProgress(detail);
    if (progress.failed.length) return { status: "attention", tone: "error", label: progress.failed.some((task) => task.applyError) ? "结果保存失败，待处理" : "生成失败，待处理" } as const;
    if (detail.needsReview) return { status: "attention", tone: "review", label: "待核对文案与分镜" } as const;
    if (progress.active.length || progress.applying.length) {
        const kind = progress.active[0]?.kind;
        const label =
            kind === "assets"
                ? "提取资产"
                : kind === "plan"
                  ? "拆分分镜"
                  : kind === "prompts"
                    ? `提示词 ${progress.prompts}/${detail.shots.length}`
                    : kind === "image"
                      ? `参考图 ${progress.images}/${detail.assets.length}`
                      : kind === "video"
                        ? `视频 ${progress.videos}/${detail.shots.length}`
                        : "正在保存结果";
        return { status: "running", tone: "active", label } as const;
    }
    if (progress.reviewPrompts) return { status: "attention", tone: "review", label: `${progress.reviewPrompts} 段提示词待核对` } as const;
    if (progress.staleVideos) return { status: "attention", tone: "review", label: `${progress.staleVideos} 段视频待核对` } as const;
    if (detail.final && !detail.finalStale) return { status: "done", tone: "done", label: `已完成 · ${formatDuration(detail.final.durationMs ?? detail.episode.durationMs)}` } as const;
    if (detail.finalStale) return { status: "attention", tone: "review", label: "已修改 · 待重新合成" } as const;
    if (progress.status === "ready") return { status: "attention", tone: "review", label: "待本机合成" } as const;
    if (!detail.shots.length) return { status: "attention", tone: "idle", label: "待拆分镜" } as const;
    if (progress.prompts < detail.shots.length) return { status: "attention", tone: "ready", label: `提示词 ${progress.prompts}/${detail.shots.length} · 待生成` } as const;
    if (detail.approved === false) return { status: "attention", tone: "review", label: "等待审阅" } as const;
    return { status: "attention", tone: "ready", label: `视频 ${progress.videos}/${detail.shots.length} · 待生成画面` } as const;
}

export function matchesNarrationEpisodeSearch(number: number, title: string, search: string) {
    const query = search.trim().toLocaleLowerCase();
    if (!query) return true;
    const episodeNumber = query.match(/^(?:第\s*)?(\d+)\s*集?$/);
    return episodeNumber ? number === Number(episodeNumber[1]) : title.toLocaleLowerCase().includes(query);
}
