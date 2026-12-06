import { useSyncExternalStore, type ReactNode } from "react";
import { Button } from "antd";
import { AlertCircle, ChevronRight, Loader2 } from "lucide-react";
import { subscribeTaskTicker, taskTickerSnapshot } from "@/lib/canvas/task-ticker";
import { formatJobElapsed, formatJobTime, type ProductionQueueFilter } from "@/lib/production-queue";
import { JobStatusIcon } from "./production-task-status";

export function ProductionQueueSummary({ running, queued, succeeded, failed, onOpenInbox, children }: { running?: number; queued?: number; succeeded?: number; failed: number; onOpenInbox: () => void; children?: ReactNode }) {
    return (
        <>
            <span className={`drama-queue-stat ${running ? "is-run" : ""}`}>
                {running ? <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" /> : <span className="drama-dot opacity-40" />}运行中 <b>{running ?? "—"}</b>
            </span>
            <span className="drama-queue-stat">
                排队 <b>{queued ?? "—"}</b>
            </span>
            <span className="drama-queue-stat">
                已完成 <b>{succeeded ?? "—"}</b>
            </span>
            {failed > 0 && (
                <Button size="small" type="text" className="drama-queue-stat is-err" icon={<AlertCircle className="size-3.5" />} onClick={onOpenInbox}>
                    查看失败项 <b>{failed}</b>
                </Button>
            )}
            {children}
        </>
    );
}

export function ProductionQueueFilters({ value, onChange }: { value: ProductionQueueFilter; onChange: (filter: ProductionQueueFilter) => void }) {
    return (
        <div className="drama-queue-filters" role="tablist" aria-label="队列筛选">
            {(
                [
                    ["all", "全部"],
                    ["active", "进行中"],
                    ["failed", "失败"],
                ] as const
            ).map(([key, label]) => (
                <button key={key} type="button" role="tab" className="drama-filter" aria-pressed={value === key} aria-selected={value === key} onClick={() => onChange(key)}>
                    {label}
                </button>
            ))}
            <span className="ml-auto drama-queue-hint">点击任一行查看请求详情</span>
        </div>
    );
}

export function ProductionQueueRow({
    status,
    kind,
    label,
    labelTitle,
    activity,
    error,
    wait,
    createdAt,
    startedAt,
    finishedAt,
    cost,
    onClick,
    action,
}: {
    status: string;
    kind: string;
    label: string;
    labelTitle?: string;
    activity?: string;
    error?: string;
    wait?: string;
    createdAt?: string;
    startedAt?: string;
    finishedAt?: string;
    cost?: ReactNode;
    onClick: () => void;
    action?: ReactNode;
}) {
    const displayStatus = status === "cancelled" ? "canceled" : status;
    return (
        <div role="listitem" className="drama-job-row">
            <button type="button" className={`drama-job is-${displayStatus}`} onClick={onClick}>
                <JobStatusIcon status={status} />
                <span className="drama-job-kind">{kind}</span>
                <span className="drama-job-label" title={labelTitle || label}>
                    {label}
                    {activity ? <span className="drama-job-progress"> · {activity}</span> : null}
                </span>
                <span className={`drama-job-error${error ? "" : " is-wait"}`} title={error || wait}>
                    {error || wait}
                </span>
                {status === "running" && startedAt ? <RunningJobTime startedAt={startedAt} /> : <span className="drama-job-time">{formatJobTime(finishedAt || createdAt)}</span>}
                <span className="drama-job-cost">{cost}</span>
                <ChevronRight className="drama-job-chevron size-3.5" />
            </button>
            {action}
        </div>
    );
}

export function ProductionQueueEmpty({ loading, error, empty, filter, onRetry }: { loading: boolean; error: boolean; empty: boolean; filter: ProductionQueueFilter; onRetry: () => void }) {
    if (error)
        return (
            <div className="drama-queue-empty" role="alert">
                队列读取失败，
                <Button size="small" type="link" onClick={onRetry}>
                    重新读取
                </Button>
            </div>
        );
    if (loading) return <div className="drama-queue-empty">正在读取队列…</div>;
    return empty ? <div className="drama-queue-empty">{filter === "failed" ? "没有失败的工作" : filter === "active" ? "没有进行中的工作" : "还没有调度记录"}</div> : null;
}

function RunningJobTime({ startedAt }: { startedAt: string }) {
    const now = useSyncExternalStore(subscribeTaskTicker, taskTickerSnapshot, taskTickerSnapshot);
    return <span className="drama-job-time">{formatJobElapsed(startedAt, undefined, now)}</span>;
}
