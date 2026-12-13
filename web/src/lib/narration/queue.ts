import type { NarrationDetail, NarrationJob, NarrationTask, NarrationWorkbench } from "@/services/api/narration";
import { canCancelGenerationTask, generationTaskStageLabel } from "@/lib/generation-task-display";
import { latestNarrationTasks } from "./progress";
import { matchesProductionQueueFilter, PRODUCTION_TASK_STATUS_LABEL, type ProductionQueueFilter } from "@/lib/production-queue";

export type NarrationQueueFilter = ProductionQueueFilter | "history";
export const NARRATION_TASK_STATUS_LABEL: Record<string, string> = { ...PRODUCTION_TASK_STATUS_LABEL, running: "处理中", unadopted: "未采用" };

export function matchesNarrationQueueFilter(item: NarrationQueueItem, filter: NarrationQueueFilter) {
    return filter === "history" ? !item.current : item.current && matchesProductionQueueFilter(item.status, filter, item.error);
}

export const NARRATION_JOB_KIND_LABEL: Record<string, string> = { assets: "资产提取", plan: "分镜拆分", prompts: "视频提示词", image: "参考图", video: "视频" };
export type NarrationQueueItem = {
    id: string;
    episodeId: string;
    revision: number;
    kind: string;
    label: string;
    status: string;
    error?: string;
    wait?: string;
    activity?: string;
    createdAt?: string;
    startedAt?: string;
    finishedAt?: string;
    binding?: NarrationTask;
    job?: NarrationJob;
    cancelable: boolean;
    current: boolean;
};

export function narrationQueueItems(workbench: NarrationWorkbench, details: (NarrationDetail | undefined)[]): NarrationQueueItem[] {
    const rows: NarrationQueueItem[] = [];
    const taskIds = new Set<string>();
    for (const detail of details) {
        if (!detail) continue;
        const latest = new Set(latestNarrationTasks(detail).map((task) => task.id));
        for (const binding of detail.tasks) {
            if (binding.taskId && taskIds.has(binding.taskId)) continue;
            if (binding.taskId) taskIds.add(binding.taskId);
            const asset = detail.assets.find((item) => item.id === binding.targetId);
            const shotIndex = detail.shots.findIndex((item) => item.id === binding.targetId);
            const target = asset?.name || (shotIndex >= 0 ? `镜头 ${shotIndex + 1}` : NARRATION_JOB_KIND_LABEL[binding.kind] || binding.kind);
            const current = latest.has(binding.id);
            rows.push(narrationBindingItem(binding, detail.episode, target, current, detail.needsReview));
        }
    }
    for (const job of workbench.jobs) {
        const episode = workbench.episodes.find((item) => item.id === job.episodeId);
        if (!episode || job.revision !== episode.revision || job.taskId || !["queued", "dispatching", "failed"].includes(job.status)) continue;
        rows.push({
            id: job.id,
            episodeId: job.episodeId,
            revision: job.revision,
            kind: job.kind,
            label: `${episode.title} · ${job.targetLabel || NARRATION_JOB_KIND_LABEL[job.kind] || job.kind}`,
            status: job.status,
            error: job.error,
            wait: job.status === "dispatching" ? "正在提交请求" : job.status === "failed" ? undefined : job.wait || "等待调度",
            createdAt: job.createdAt,
            job,
            cancelable: job.kind === "video" && !!job.batchId && job.status === "queued",
            current: true,
        });
    }
    return rows.sort((a, b) => (b.createdAt || "").localeCompare(a.createdAt || "") || b.id.localeCompare(a.id));
}

export function narrationBindingItem(binding: NarrationTask, episode: { id: string; title: string }, target: string, current: boolean, needsReview: boolean): NarrationQueueItem {
    const task = binding.task;
    const saving = !binding.applied && task?.status === "succeeded";
    return {
        id: binding.id,
        episodeId: episode.id,
        revision: binding.revision,
        kind: binding.kind,
        label: `${episode.title} · ${target}`,
        status: binding.applied ? "succeeded" : binding.applyError && current ? "failed" : saving ? (current ? "running" : "unadopted") : task?.status || "unknown",
        error: !binding.applied && current && binding.applyError ? binding.applyError : task?.status === "failed" ? task.error : undefined,
        wait: binding.applied ? undefined : saving && current && needsReview ? "请先核对文案" : task?.status === "queued" ? generationTaskStageLabel(task) : !task ? "任务记录暂不可用" : undefined,
        activity: saving && current && binding.applyError ? "回写失败" : saving && current ? "正在保存结果" : task?.status === "running" ? generationTaskStageLabel(task) : undefined,
        createdAt: task?.createdAt,
        startedAt: task?.startedAt,
        finishedAt: saving && current ? undefined : task?.completedAt,
        binding,
        cancelable: !!task && canCancelGenerationTask(task),
        current,
    };
}

export function narrationQueueTotals(items: NarrationQueueItem[]) {
    let spent = 0,
        held = 0;
    const billingKnown = items.every((item) => !item.binding || (!!item.binding.task && item.binding.billing !== undefined));
    for (const item of items) {
        const billing = item.binding?.billing;
        if (billing?.status === "settled") spent += billing.chargedMicrocredits ?? 0;
        else if (billing && ["reserved", "running", "uncertain"].includes(billing.status)) held += billing.reservedMicrocredits;
    }
    return {
        running: items.filter((item) => item.current && ["running", "dispatching"].includes(item.status)).length,
        queued: items.filter((item) => item.current && ["queued", "pending"].includes(item.status)).length,
        succeeded: items.filter((item) => item.current && item.status === "succeeded").length,
        spent,
        held,
        billingKnown,
    };
}
