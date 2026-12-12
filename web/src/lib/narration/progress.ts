import type { NarrationDetail, NarrationProgressSummary, NarrationShot, NarrationTask } from "@/services/api/narration";
import { narrationPromptStatus, narrationEpisodeTextReady } from "./review";

export function narrationVideoReady(shot: NarrationShot) {
    return Boolean(shot.resourceId) && (shot.videoStatus ? shot.videoStatus === "ready" : !shot.assetsStale);
}

export function latestNarrationTasks(detail: NarrationDetail): NarrationTask[] {
    // API 按创建时间倒序返回；先取最新任务，再判断是否已采用，避免旧失败覆盖新结果。
    const seen = new Set<string>();
    return detail.tasks.filter((task) => {
        if (task.revision !== detail.episode.revision) return false;
        const key = `${task.kind}:${task.targetId || ""}`;
        if (seen.has(key)) return false;
        seen.add(key);
        return true;
    });
}

export function latestNarrationTask(detail: NarrationDetail, kind: string, targetId?: string) {
    return detail.tasks.find((task) => task.revision === detail.episode.revision && task.kind === kind && (task.targetId || "") === (targetId || ""));
}

export function narrationAwaitingWriteback(task: NarrationTask) {
    return !task.applied && !task.applyError && task.task?.status === "succeeded";
}

export function narrationEpisodeProgress(detail: NarrationDetail) {
    const tasks = latestNarrationTasks(detail);
    const active = tasks.filter((item) => !item.applied && ["pending", "queued", "running"].includes(item.task?.status || ""));
    const failed = tasks.filter((item) => !item.applied && (!!item.applyError || item.task?.status === "failed" || (item.kind !== "image" && item.task?.status === "cancelled")));
    const applying = tasks.filter(narrationAwaitingWriteback);
    const videos = detail.shots.filter(narrationVideoReady).length;
    const staleVideos = detail.shots.filter((shot) => shot.resourceId && !narrationVideoReady(shot)).length;
    const images = detail.assets.filter((asset) => asset.resourceId).length;
    const prompts = detail.shots.filter((shot) => narrationPromptStatus(shot) === "ready").length;
    const reviewPrompts = detail.shots.filter((shot) => narrationPromptStatus(shot) === "review").length;
    const status = detail.needsReview || failed.length ? "attention" : active.length || applying.length ? "running" : staleVideos || reviewPrompts ? "attention" : detail.shots.length > 0 && videos === detail.shots.length ? "ready" : "pending";
    return { tasks, active, failed, applying, videos, staleVideos, images, prompts, reviewPrompts, status } as const;
}

export type NarrationStage = "copy" | "assets" | "studio" | "final";

export function narrationStageProgress(detail: NarrationDetail, stage: NarrationStage) {
    return narrationSummaryStage(narrationSummaryFromDetail(detail), stage);
}
export function narrationSummaryFromDetail(detail: NarrationDetail): NarrationProgressSummary {
    const progress = narrationEpisodeProgress(detail);
    return {
        ...progress,
        written: detail.shots.filter((s) => s.videoPrompt?.trim()).length,
        textReady: narrationEpisodeTextReady(detail),
        approved: detail.approved !== false,
        assetsPrepared: !!detail.assetsPrepared,
        planBlocked: [...progress.active, ...progress.applying].some((t) => t.kind !== "image" || !detail.assets.some((a) => a.id === t.targetId && a.kind === "character")),
        needsReview: detail.needsReview,
        shots: detail.shots.length,
        assets: detail.assets.length,
        final: detail.final,
        finalStale: !!detail.finalStale,
        active: progress.active.map((t) => t.kind),
        applying: progress.applying.map((t) => t.kind),
        failed: progress.failed.map((t) => t.kind),
        writeErrors: progress.failed.filter((t) => t.applyError).map((t) => t.kind),
    };
}

export function narrationSummaryStage(
    progress: Pick<NarrationProgressSummary, "needsReview" | "shots" | "assets" | "final" | "finalStale" | "active" | "applying" | "failed" | "writeErrors" | "reviewPrompts" | "staleVideos" | "images" | "videos">,
    stage: NarrationStage,
) {
    const kinds = stage === "copy" ? ["assets", "plan", "prompts"] : stage === "assets" ? ["image"] : ["video"];
    if (progress.needsReview) return { state: "attention", label: "待核对文案" } as const;
    if (progress.writeErrors.some((kind) => kinds.includes(kind))) return { state: "error", label: "回写失败" } as const;
    if (progress.failed.some((kind) => kinds.includes(kind))) return { state: "error", label: "生成未完成" } as const;
    if (progress.active.some((kind) => kinds.includes(kind))) return { state: "active", label: "生成中" } as const;
    if (progress.applying.some((kind) => kinds.includes(kind))) return { state: "active", label: "正在保存结果" } as const;
    const total = stage === "assets" ? progress.assets : progress.shots;
    const ready = stage === "assets" ? progress.images : progress.videos;
    if ((stage === "copy" || stage === "studio") && progress.reviewPrompts) return { state: "attention", label: `${progress.reviewPrompts} 段提示词待核对` } as const;
    if (stage === "copy") return { state: total ? "done" : "todo", label: total ? `${total} 段` : "待拆分镜" } as const;
    if ((stage === "studio" || stage === "final") && progress.staleVideos) return { state: "attention", label: `${progress.staleVideos} 段视频待核对` } as const;
    const done = total > 0 && ready === total;
    if (stage === "final") {
        if (progress.final) return { state: progress.finalStale ? "attention" : "done", label: progress.finalStale ? "待重新合成" : "已成片" } as const;
        return { state: done ? "attention" : "todo", label: done ? "可合成" : "待画面就绪" } as const;
    }
    return { state: done ? "done" : "todo", label: total ? `${ready} / ${total}` : stage === "assets" ? "待提取资产" : "待拆分镜" } as const;
}

export function narrationNeedsPolling(detail?: NarrationDetail) {
    if (!detail) return false;
    return latestNarrationTasks(detail).some((item) => !item.applied && !item.applyError && ["pending", "queued", "running", "succeeded"].includes(item.task?.status || ""));
}
