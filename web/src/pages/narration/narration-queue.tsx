import { useState } from "react";
import { App, Button } from "antd";
import { CollapsibleQueue } from "@/components/tasks/collapsible-queue";
import { ProductionQueueSummary, ProductionQueueRow, ProductionQueueEmpty } from "@/components/tasks/production-queue";
import { matchesNarrationQueueFilter, narrationQueueItems, narrationQueueTotals, NARRATION_JOB_KIND_LABEL, type NarrationQueueFilter, type NarrationQueueItem } from "@/lib/narration/queue";
import { formatCredits } from "@/constant/credits";
import * as api from "@/services/api/narration";
import { cancelGenerationTask } from "@/services/api/task-center";
import { useNarrationEpisodes } from "./use-narration-episodes";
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
    const details = useNarrationEpisodes(workbench.episodes, userId, true);
    const items = narrationQueueItems(
        workbench,
        details.map((query) => query.data),
    );
    const totals = narrationQueueTotals(items);
    const allLoaded = details.every((query) => query.data && !query.isError);
    const visibleItems = items.filter((item) => matchesNarrationQueueFilter(item, queueFilter));
    const confirmCancel = (item: NarrationQueueItem) =>
        modal.confirm({
            title: "撤出这项任务？",
            content: item.label,
            okText: "撤出队列",
            cancelText: "返回",
            okButtonProps: { danger: true },
            centered: true,
            onOk: () => run(() => cancelGenerationTask(item.binding!.taskId)),
        });
    return (
        <CollapsibleQueue
            open={queueOpen}
            onOpenChange={setQueueOpen}
            footer={
                <NarrationQueueDetail
                    item={items.find((item) => item.id === detailId)}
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
                                    if (workbench.project.status === "paused") throw new Error("请先恢复作品制作，再重新生成分镜");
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
                            ) : null
                        }
                    />
                ))}
                <ProductionQueueEmpty
                    loading={details.some((query) => query.isLoading)}
                    error={details.some((query) => query.isError)}
                    empty={allLoaded && !visibleItems.length}
                    filter={queueFilter === "history" ? "all" : queueFilter}
                    onRetry={() => void Promise.all(details.map((query) => query.refetch()))}
                />
            </div>
        </CollapsibleQueue>
    );
}
