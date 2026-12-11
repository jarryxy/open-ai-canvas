import type { NarrationDetail, NarrationShot, NarrationTask } from "@/services/api/narration";
import { narrationPromptStatus } from "./review";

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
    const failed = tasks.filter((item) => !item.applied && (!!item.applyError || ["failed", "cancelled"].includes(item.task?.status || "")));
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
    const progress = narrationEpisodeProgress(detail);
    const kinds = stage === "copy" ? ["assets", "plan", "prompts"] : stage === "assets" ? ["image"] : ["video"];
    if (detail.needsReview) return { state: "attention", label: "待核对文案" } as const;
    if (progress.tasks.some((task) => !task.applied && task.applyError && kinds.includes(task.kind))) return { state: "error", label: "回写失败" } as const;
    if (progress.failed.some((task) => kinds.includes(task.kind))) return { state: "error", label: "生成未完成" } as const;
    if (progress.active.some((task) => kinds.includes(task.kind))) return { state: "active", label: "生成中" } as const;
    if (progress.applying.some((task) => kinds.includes(task.kind))) return { state: "active", label: "正在保存结果" } as const;
    const total = stage === "assets" ? detail.assets.length : detail.shots.length;
    const ready = stage === "assets" ? progress.images : progress.videos;
    if ((stage === "copy" || stage === "studio") && progress.reviewPrompts) return { state: "attention", label: `${progress.reviewPrompts} 段提示词待核对` } as const;
    if (stage === "copy") return { state: total ? "done" : "todo", label: total ? `${total} 段` : "待拆分镜" } as const;
    if ((stage === "studio" || stage === "final") && progress.staleVideos) return { state: "attention", label: `${progress.staleVideos} 段视频待核对` } as const;
    const done = total > 0 && ready === total;
    if (stage === "final") {
        if (detail.final) return { state: detail.finalStale ? "attention" : "done", label: detail.finalStale ? "待重新合成" : "已成片" } as const;
        return { state: done ? "attention" : "todo", label: done ? "可合成" : "待画面就绪" } as const;
    }
    return { state: done ? "done" : "todo", label: total ? `${ready} / ${total}` : stage === "assets" ? "待提取资产" : "待拆分镜" } as const;
}

export function narrationNeedsPolling(detail?: NarrationDetail) {
    if (!detail) return false;
    return latestNarrationTasks(detail).some((item) => !item.applied && ["pending", "queued", "running", "succeeded"].includes(item.task?.status || ""));
}
