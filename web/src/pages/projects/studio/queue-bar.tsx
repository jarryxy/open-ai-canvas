import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Button } from "antd";
import { CollapsibleQueue } from "@/components/tasks/collapsible-queue";

import { dramaKeys } from "@/lib/drama/drama-query-keys";
import { ProductionQueueSummary, ProductionQueueFilters, ProductionQueueRow, ProductionQueueEmpty } from "@/components/tasks/production-queue";
import { matchesProductionQueueFilter, type ProductionQueueFilter } from "@/lib/production-queue";
import { cancelDramaJob, listDramaJobs, type DramaJob, type DramaSummary } from "@/services/api/drama";

import { formatCredits } from "../drama-shared";
import { formatDramaJobActivity, JOB_KIND_LABEL, JobDetailModal } from "./job-detail";

export function QueueBar({ projectId, summary, onOpenInbox, onJump }: { projectId: string; summary: DramaSummary; onOpenInbox: () => void; onJump: (job: DramaJob) => void }) {
    const { message, modal } = App.useApp();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [filter, setFilter] = useState<ProductionQueueFilter>("all");
    const [detailJob, setDetailJob] = useState<DramaJob>();
    const { jobCounts, production } = summary;
    const failedItems = summary.inboxFailureCount;
    const jobsKey = dramaKeys.jobs(projectId);
    const jobsQuery = useQuery({
        queryKey: jobsKey,
        queryFn: ({ signal }) => listDramaJobs(projectId, 120, signal),
        enabled: open,
        refetchInterval: ({ state: { data } }) => {
            if (!open) return false;
            if (jobCounts.running || data?.jobs.some((job) => job.status === "running") || (jobCounts.queued && production.status === "running")) return 3_000;
            return jobCounts.queued || data?.jobs.some((job) => job.status === "queued") ? 12_000 : false;
        },
    });
    const jobs = useMemo(() => (jobsQuery.data?.jobs || []).filter((job) => matchesProductionQueueFilter(job.status, filter, job.error)), [filter, jobsQuery.data]);
    const cancel = useMutation({
        mutationFn: (job: DramaJob) => cancelDramaJob(projectId, job.id),
        onSuccess: (updated) => {
            queryClient.setQueryData<{ jobs: DramaJob[] }>(jobsKey, (data) => data && { jobs: data.jobs.map((job) => (job.id === updated.id ? updated : job)) });
            if (updated.taskId) window.dispatchEvent(new CustomEvent("wallet:updated"));
            message.success("已撤出队列");
        },
        onError: (error) => message.error(error instanceof Error ? error.message : "撤出队列失败"),
        onSettled: (_, __, job) => {
            void queryClient.invalidateQueries({ queryKey: jobsKey });
            void queryClient.invalidateQueries({ queryKey: dramaKeys.summary(projectId) });
            void queryClient.invalidateQueries({ queryKey: ["drama", projectId, "job", job.id] });
            if (job.episodeId) void queryClient.invalidateQueries({ queryKey: dramaKeys.episode(projectId, job.episodeId) });
            if (job.kind === "cast_image") void queryClient.invalidateQueries({ queryKey: dramaKeys.cast(projectId) });
        },
    });
    const confirmCancel = (job: DramaJob) =>
        modal.confirm({
            title: "撤出这项任务？",
            content: job.label,
            okText: "撤出队列",
            cancelText: "返回",
            okButtonProps: { danger: true },
            centered: true,
            onOk: () => cancel.mutateAsync(job),
        });
    const budget = production.budgetMicrocredits;
    const held = production.heldMicrocredits || 0;
    // 预算进度与后端预算判断同一口径：已扣费加未结算订单的冻结额。
    const committed = production.spentMicrocredits + held;
    const usage = budget ? Math.min(1, committed / budget) : 0;
    return (
        <CollapsibleQueue
            open={open}
            onOpenChange={setOpen}
            footer={<JobDetailModal projectId={projectId} job={detailJob} onClose={() => setDetailJob(undefined)} onLocate={onJump} />}
            summary={
                <ProductionQueueSummary running={jobCounts.running || 0} queued={jobCounts.queued || 0} succeeded={jobCounts.succeeded || 0} failed={failedItems} onOpenInbox={onOpenInbox}>
                    <span className="drama-queue-budget">
                        {budget ? (
                            <span className="drama-queue-meter">
                                <span className={usage >= 0.9 ? "is-warn" : ""} style={{ width: `${Math.max(usage * 100, committed ? 3 : 0)}%` }} />
                            </span>
                        ) : null}
                        已用 <b>{formatCredits(production.spentMicrocredits)}</b>
                        {held > 0 ? <> · 冻结 {formatCredits(held)}</> : null}
                        {budget ? <> / {formatCredits(budget)} 积分</> : " 积分 · 不限预算"}
                    </span>
                </ProductionQueueSummary>
            }
        >
            <ProductionQueueFilters value={filter} onChange={setFilter} />
            <div className="drama-queue-list thin-scrollbar" role="list">
                {jobs.map((job) => {
                    const status = job.cancelable ? "queued" : job.status;
                    return (
                        <ProductionQueueRow
                            key={job.id}
                            status={status}
                            kind={JOB_KIND_LABEL[job.kind]}
                            label={job.label}
                            labelTitle={job.providerStage ? `${job.label} · ${job.providerStage}` : job.label}
                            activity={status === "running" ? formatDramaJobActivity(job) : undefined}
                            error={job.error && (status === "failed" || status === "queued") ? job.error : undefined}
                            wait={status === "queued" ? job.wait || job.taskStage : undefined}
                            createdAt={job.createdAt}
                            startedAt={job.startedAt}
                            finishedAt={job.finishedAt}
                            cost={job.costMicrocredits ? `${formatCredits(job.costMicrocredits)} 积分` : ""}
                            onClick={() => setDetailJob(job)}
                            action={
                                job.cancelable ? (
                                    <Button size="small" type="text" className="drama-job-cancel" onClick={() => confirmCancel(job)}>
                                        撤出队列
                                    </Button>
                                ) : null
                            }
                        />
                    );
                })}
                <ProductionQueueEmpty loading={jobsQuery.isLoading} error={jobsQuery.isError} empty={!jobs.length} filter={filter} onRetry={() => void jobsQuery.refetch()} />
            </div>
        </CollapsibleQueue>
    );
}
