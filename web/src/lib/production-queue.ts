export type ProductionQueueFilter = "all" | "active" | "failed";

export function matchesProductionQueueFilter(status: string, filter: ProductionQueueFilter, error?: string) {
    return filter === "all" || (filter === "failed" ? status === "failed" || Boolean(error && status === "queued") : status === "running" || status === "queued" || status === "pending" || status === "dispatching");
}

export const PRODUCTION_TASK_STATUS_LABEL: Record<string, string> = {
    queued: "排队中",
    pending: "排队中",
    dispatching: "提交中",
    running: "生成中",
    succeeded: "已完成",
    failed: "失败",
    canceled: "已取消",
    cancelled: "已取消",
    rejected: "提交被拒绝",
    auto_rewrite: "输出校验未通过，已排队重写",
    unknown: "任务记录暂不可用",
};

export function formatJobTime(value?: string) {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    const sameDay = date.toDateString() === new Date().toDateString();
    return date.toLocaleString("zh-CN", sameDay ? { hour: "2-digit", minute: "2-digit", second: "2-digit" } : { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

export function formatJobElapsed(start?: string, end?: string, now = Date.now()) {
    if (!start) return "—";
    const ms = (end ? new Date(end).getTime() : now) - new Date(start).getTime();
    if (!Number.isFinite(ms) || ms < 0) return "—";
    const seconds = Math.floor(ms / 1000);
    return seconds >= 60 ? `${Math.floor(seconds / 60)} 分 ${seconds % 60} 秒` : `${seconds} 秒`;
}
