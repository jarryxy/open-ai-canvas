import { useEffect, useRef, useState } from "react";
import { App, Button } from "antd";
import { CollapsibleQueue } from "@/components/tasks/collapsible-queue";
import { ProductionQueueSummary, ProductionQueueRow, ProductionQueueEmpty } from "@/components/tasks/production-queue";
import { matchesNarrationQueueFilter, narrationQueueItems, narrationBindingItem, NARRATION_JOB_KIND_LABEL, type NarrationQueueFilter, type NarrationQueueItem } from "@/lib/narration/queue";
import { formatCredits } from "@/constant/credits";
import * as api from "@/services/api/narration";
import { cancelGenerationTask, queryGenerationTask } from "@/services/api/task-center";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { NarrationQueueDetail } from "./narration-queue-detail";

export function NarrationQueue({
    workbench,
    userId,
    busy,
    run,
    onOpenInbox,
    onLocate,
}: {
    workbench: api.NarrationWorkbench;
    userId?: string;
    busy: boolean;
    run: (operation: () => Promise<unknown>) => Promise<void>;
    onOpenInbox: () => void;
    onLocate: (episodeId: string, stage: string) => void;
}) {
    const { modal } = App.useApp();
    const [queueOpen, setQueueOpen] = useState(false);
    const [queueFilter, setQueueFilter] = useState<NarrationQueueFilter>("all");
    const [detailId, setDetailId] = useState<string>();
    const history = queueFilter === "history";
    const projectId = workbench.project.id;
    const list = useInfiniteQuery({
        queryKey: ["narration", userId, "queue", projectId, history],
        enabled: queueOpen && !!userId,
        initialPageParam: "",
        queryFn: ({ pageParam, signal }) => api.getNarrationQueuePage(projectId, history, pageParam, signal),
        getNextPageParam: (last) => last.next || undefined,
        refetchInterval: queueOpen && !history && (workbench.counts.running || workbench.counts.queued) ? 3000 : false,
    });
    const signature = [workbench.counts.queued, workbench.counts.running, workbench.counts.failed, workbench.queue?.succeeded].join("/");
    const previous = useRef(signature);
    const { refetch } = list;
    useEffect(() => {
        if (previous.current !== signature && queueOpen && !history) void refetch();
        previous.current = signature;
    }, [signature, queueOpen, history, refetch]);
    const episodes = new Map(workbench.episodes.map((e) => [e.id, e]));
    const items = queueOpen ? narrationQueueItems(workbench, []) : [];
    const replaced = new Set(items.filter((item) => item.job?.kind === "video" && item.job.batchId).map((item) => JSON.stringify([item.episodeId, item.job?.targetId])));
    for (const page of (queueOpen ? list.data?.pages : []) ?? [])
        for (const binding of page.rows) {
            const ep = episodes.get(binding.episodeId);
            if (!history && binding.kind === "video" && replaced.has(JSON.stringify([binding.episodeId, binding.targetId]))) continue;
            if (ep) items.push(narrationBindingItem(binding, ep, binding.targetLabel || NARRATION_JOB_KIND_LABEL[binding.kind] || binding.kind, !history, !!workbench.progress?.[ep.id]?.needsReview));
        }
    items.sort((a, b) => (b.createdAt || "").localeCompare(a.createdAt || "") || b.id.localeCompare(a.id));
    const selected = items.find((i) => i.id === detailId);
    const taskId = selected?.binding?.taskId;
    const detail = useQuery({
        queryKey: ["narration", userId, "queue-task", taskId],
        enabled: !!taskId && queueOpen,
        queryFn: ({ signal }) => queryGenerationTask(taskId!, { signal }),
        refetchInterval: selected?.status === "running" || selected?.status === "queued" ? 3000 : false,
    });
    const totals = workbench.queue;
    const allLoaded = !!totals;
    const visibleItems = items.filter((item) => matchesNarrationQueueFilter(item, queueFilter));
    const confirmCancel = (item: NarrationQueueItem) =>
        modal.confirm({
            title: "撤出这项任务？",
            content: item.label,
            okText: "撤出队列",
            cancelText: "返回",
            okButtonProps: { danger: true },
            centered: true,
            onOk: () =>
                run(async () => {
                    if (item.job?.batchId) {
                        const count = await api.cancelNarrationVideos(item.episodeId, item.job.batchId, { jobId: item.job.id });
                        if (!count) throw new Error("作业已进入提交阶段或已撤出，请刷新队列");
                        return;
                    }
                    if (item.binding) await cancelGenerationTask(item.binding.taskId);
                }),
        });
    return (
        <CollapsibleQueue
            open={queueOpen}
            onOpenChange={(open) => {
                setQueueOpen(open);
                if (!open) setDetailId(undefined);
            }}
            footer={
                <NarrationQueueDetail
                    item={selected?.binding && detail.data ? { ...selected, binding: { ...selected.binding, task: detail.data } } : selected}
                    detailStatus={{ loading: !!taskId && detail.isLoading, error: detail.isError, retry: () => void detail.refetch() }}
                    busy={busy}
                    onClose={() => setDetailId(undefined)}
                    onLocate={onLocate}
                    onApply={(item) => void run(() => api.applyNarrationTask(item.episodeId, item.binding!.taskId, item.revision))}
                    onRegenerate={(item) => {
                        const idempotencyKey = crypto.randomUUID();
                        modal.confirm({
                            title: "重新生成本集分镜？",
                            content: "将重新调用文本模型并按渠道规则计费。旧结果保留，新结果通过校验后才会采用。",
                            okText: "重新生成",
                            cancelText: "取消",
                            centered: true,
                            onOk: () =>
                                run(async () => {
                                    const models = workbench.project.settings.models;
                                    if (!(models.scriptText || models.text)) throw new Error("请先在顶部模型设置中选择文本模型");
                                    await api.generateNarrationTask(item.episodeId, { revision: item.revision, kind: "plan", idempotencyKey });
                                    setDetailId(undefined);
                                }),
                        });
                    }}
                />
            }
            summary={
                <ProductionQueueSummary running={allLoaded ? totals.running : undefined} queued={allLoaded ? totals.queued : undefined} succeeded={allLoaded ? totals.succeeded : undefined} failed={workbench.counts.failed} onOpenInbox={onOpenInbox}>
                    <span className="drama-queue-budget">
                        已用 <b>{allLoaded && totals.billingKnown ? formatCredits(totals.spent, 2) : "—"}</b>
                        {allLoaded && totals.billingKnown && totals.held > 0 ? <> · 冻结 {formatCredits(totals.held, 2)}</> : null} 积分
                    </span>
                </ProductionQueueSummary>
            }
        >
            <div className="drama-queue-filters" role="tablist" aria-label="队列筛选">
                {(
                    [
                        ["all", "当前任务"],
                        ["active", "进行中"],
                        ["failed", "失败"],
                        ["history", "历史任务"],
                    ] as const
                ).map(([key, label]) => (
                    <button key={key} type="button" role="tab" className="drama-filter" aria-pressed={queueFilter === key} aria-selected={queueFilter === key} onClick={() => setQueueFilter(key)}>
                        {label}
                    </button>
                ))}
                <span className="ml-auto drama-queue-hint">点击任一行查看请求详情</span>
            </div>
            <div className="drama-queue-list thin-scrollbar" role="list" aria-label="项目生成任务">
                {visibleItems.map((item) => (
                    <ProductionQueueRow
                        key={item.id}
                        status={item.status}
                        kind={NARRATION_JOB_KIND_LABEL[item.kind] || item.kind}
                        label={item.label}
                        activity={item.activity}
                        error={item.error}
                        wait={item.wait}
                        createdAt={item.createdAt}
                        startedAt={item.startedAt}
                        finishedAt={item.finishedAt}
                        cost={item.binding?.billing?.status === "settled" && item.binding.billing.chargedMicrocredits ? `${formatCredits(item.binding.billing.chargedMicrocredits, 2)} 积分` : ""}
                        onClick={() => setDetailId(item.id)}
                        action={
                            item.cancelable ? (
                                <Button size="small" type="text" className="drama-job-cancel" disabled={busy} onClick={() => confirmCancel(item)}>
                                    撤出队列
                                </Button>
                            ) : item.kind === "video" && item.current && item.status === "failed" && !item.binding?.applyError ? (
                                <Button
                                    size="small"
                                    type="text"
                                    disabled={busy}
                                    onClick={() =>
                                        modal.confirm({
                                            title: "重新生成这段视频？",
                                            content: `${item.label} 将按最新已保存的提示词和作品模型排队，按实际用量计费。`,
                                            okText: "重新排队",
                                            cancelText: "取消",
                                            onOk: () => run(() => api.retryNarration(projectId, workbench.project.revision, "videos", item.id)),
                                        })
                                    }
                                >
                                    重试
                                </Button>
                            ) : null
                        }
                    />
                ))}
                {history && list.hasNextPage && (
                    <Button loading={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
                        加载更多历史任务
                    </Button>
                )}
                {detail.isError && detailId && <Button onClick={() => void detail.refetch()}>任务详情读取失败，重试</Button>}
                <ProductionQueueEmpty loading={list.isLoading} error={list.isError} empty={allLoaded && !visibleItems.length} filter={queueFilter === "history" ? "all" : queueFilter} onRetry={() => void list.refetch()} />
            </div>
        </CollapsibleQueue>
    );
}
