import { App, Button } from "antd";
import { AlertCircle, Copy, Crosshair } from "lucide-react";
import { AppModal } from "@/components/ui/product/app-modal";
import { JobStatusIcon } from "@/components/tasks/production-task-status";
import { formatJobElapsed, formatJobTime } from "@/lib/production-queue";
import { taskBillingLabel } from "@/lib/generation-task-billing";
import { NARRATION_JOB_KIND_LABEL, NARRATION_TASK_STATUS_LABEL, type NarrationQueueItem } from "@/lib/narration/queue";

export function NarrationQueueDetail({
    item,
    busy,
    onClose,
    onLocate,
    detailStatus,
    onApply,
    onRegenerate,
}: {
    item?: NarrationQueueItem;
    detailStatus?: { loading: boolean; error: boolean; retry: () => void };
    busy: boolean;
    onClose: () => void;
    onLocate: (episodeId: string, stage: string) => void;
    onApply: (item: NarrationQueueItem) => void;
    onRegenerate: (item: NarrationQueueItem) => void;
}) {
    const { message } = App.useApp();
    const task = item?.binding?.task;
    const copy = (text: string) =>
        void navigator.clipboard.writeText(text).then(
            () => message.success("已复制"),
            () => message.error("复制失败"),
        );
    return (
        <AppModal open={!!item} onCancel={onClose} footer={null} width={760} flush title={null} centered>
            {item && (
                <div className="drama-jobd">
                    <header className="drama-jobd-head">
                        <span className={`drama-jobd-status is-${item.status}`}>
                            <JobStatusIcon status={item.status} />
                            {NARRATION_TASK_STATUS_LABEL[item.status] || item.status}
                        </span>
                        <div className="min-w-0 flex-1">
                            <h3 title={item.label}>{item.label}</h3>
                            <p>
                                {NARRATION_JOB_KIND_LABEL[item.kind]} · V{item.revision}
                                {!item.current && " · 历史任务"}
                            </p>
                        </div>
                        <Button
                            size="small"
                            icon={<Crosshair className="size-3.5" />}
                            onClick={() => {
                                onLocate(item.episodeId, item.kind === "image" ? "assets" : item.kind === "video" ? "studio" : "copy");
                                onClose();
                            }}
                        >
                            定位到分集
                        </Button>
                    </header>
                    <dl className="drama-jobd-facts">
                        <div>
                            <dt>加入队列</dt>
                            <dd>{formatJobTime(item.createdAt)}</dd>
                        </div>
                        <div>
                            <dt>开始</dt>
                            <dd>{formatJobTime(item.startedAt)}</dd>
                        </div>
                        <div>
                            <dt>结束</dt>
                            <dd>
                                {formatJobTime(item.finishedAt)}
                                {item.startedAt && item.finishedAt && <small>用时 {formatJobElapsed(item.startedAt, item.finishedAt)}</small>}
                            </dd>
                        </div>
                        <div>
                            <dt>积分</dt>
                            <dd>{item.binding?.billing ? taskBillingLabel(item.binding.billing) : item.binding?.billing === null ? "0" : "—"}</dd>
                        </div>
                    </dl>
                    <div className="drama-jobd-body thin-scrollbar">
                        {detailStatus?.error ? (
                            <Button onClick={detailStatus.retry}>任务详情读取失败，重试</Button>
                        ) : detailStatus?.loading ? (
                            <p role="status">正在读取任务详情…</p>
                        ) : task ? (
                            <article className="drama-jobd-attempt is-latest">
                                <header>
                                    <JobStatusIcon status={item.status} />
                                    <strong>{NARRATION_TASK_STATUS_LABEL[item.status]}</strong>
                                    <span className="drama-jobd-muted">{item.activity || item.wait || (item.binding?.applied ? "已采用" : "")}</span>
                                </header>
                                <dl className="drama-jobd-grid">
                                    <div>
                                        <dt>模型</dt>
                                        <dd title={task.model}>{task.model || "—"}</dd>
                                    </div>
                                    <div>
                                        <dt>任务编号</dt>
                                        <dd title={task.id}>{task.id}</dd>
                                    </div>
                                </dl>
                                {task.prompt && (
                                    <details className="drama-disclosure">
                                        <summary>
                                            提示词<span className="drama-jobd-muted">{task.prompt.length} 字</span>
                                            <Button
                                                size="small"
                                                type="text"
                                                className="!ml-auto"
                                                icon={<Copy className="size-3.5" />}
                                                aria-label="复制提示词"
                                                onClick={(event) => {
                                                    event.preventDefault();
                                                    copy(task.prompt);
                                                }}
                                            />
                                        </summary>
                                        <pre className="drama-jobd-pre thin-scrollbar">{task.prompt}</pre>
                                    </details>
                                )}
                                {(task.resultJson || task.textDraft) && (
                                    <details className="drama-disclosure">
                                        <summary>返回结果</summary>
                                        <pre className="drama-jobd-pre thin-scrollbar">{task.resultJson || task.textDraft}</pre>
                                    </details>
                                )}
                                {item.binding && !item.binding.applied && task.status === "succeeded" && item.current && (
                                    <Button size="small" disabled={busy} onClick={() => onApply(item)}>
                                        重试保存结果
                                    </Button>
                                )}
                            </article>
                        ) : (
                            <div className="drama-jobd-empty">
                                {item.job ? (item.status === "failed" ? "请求提交失败。" : item.status === "dispatching" ? "正在提交请求。" : item.wait || "还没有提交过请求，正在排队。") : "任务记录暂不可用，请关闭后重新读取队列。"}
                            </div>
                        )}
                        {(item.error || task?.error) && (
                            <div className="drama-jobd-error">
                                <AlertCircle className="size-4 shrink-0" />
                                <p>{item.error || task?.error}</p>
                                <Button size="small" type="text" icon={<Copy className="size-3.5" />} aria-label="复制错误信息" onClick={() => copy(item.error || task?.error || "")} />
                            </div>
                        )}
                        {item.current && item.kind === "plan" && !item.binding?.applied && item.status === "failed" && (
                            <Button size="small" disabled={busy} onClick={() => onRegenerate(item)}>
                                重新生成分镜
                            </Button>
                        )}
                    </div>
                </div>
            )}
        </AppModal>
    );
}
