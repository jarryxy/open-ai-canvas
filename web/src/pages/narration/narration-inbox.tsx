import { useState } from "react";
import { Button, Popconfirm } from "antd";
import { ArrowRight, CheckCheck, Film, Image, Inbox, RotateCcw, Save, ScrollText } from "lucide-react";
import { SegmentedControl } from "@/components/ui/base/segmented-control";
import type { NarrationInboxItem, NarrationRetryScope, NarrationWorkbench } from "@/services/api/narration";

const ROW_TYPES = {
    images: { label: "图片失败", icon: Image, action: "查看设定", order: 0 },
    videos: { label: "分镜视频失败", icon: Film, action: "查看分镜", order: 1 },
    episode_error: { label: "文案异常", icon: ScrollText, action: "查看文案", order: 2 },
    review: { label: "待审阅", icon: CheckCheck, action: "去审阅", order: 3 },
    result: { label: "结果待保存", icon: Save, action: "查看结果", order: 4 },
};

function rowType(item: NarrationInboxItem): keyof typeof ROW_TYPES {
    if (item.kind !== "failed") return item.kind;
    if (item.stage === "assets") return "images";
    if (item.stage === "studio") return "videos";
    return "episode_error";
}

type InboxFilter = "all" | "images" | "videos" | "review";
const FILTERS: { value: InboxFilter; label: string }[] = [
    { value: "all", label: "全部事项" },
    { value: "images", label: "图片" },
    { value: "videos", label: "分镜视频" },
    { value: "review", label: "待审阅" },
];
const RETRIES: { scope: NarrationRetryScope; label: string }[] = [
    { scope: "images", label: "重试图片" },
    { scope: "videos", label: "重试分镜视频" },
    { scope: "all", label: "重试全部失败" },
];

export function NarrationInbox({
    workbench,
    busy,
    onRetry,
    onOpen,
    onApply,
}: {
    workbench: NarrationWorkbench;
    busy: boolean;
    onRetry: (scope: NarrationRetryScope) => Promise<void>;
    onOpen: (item: NarrationInboxItem) => void;
    onApply: (item: NarrationInboxItem) => Promise<void>;
}) {
    const [filter, setFilter] = useState<InboxFilter>("all");
    const [retrying, setRetrying] = useState<NarrationRetryScope>();
    const items = workbench.inbox;
    const rows = items.map((item) => ({ item, type: rowType(item) })).sort((first, second) => ROW_TYPES[first.type].order - ROW_TYPES[second.type].order);
    const visible = filter === "all" ? rows : rows.filter(({ item, type }) => (filter === "review" ? item.kind !== "failed" : type === filter));
    const failureCount = workbench.counts.failed;
    const paused = workbench.project.status === "paused";
    const pending = busy || Boolean(retrying);
    return (
        <div className="drama-view drama-inbox">
            <section className="drama-view-main" aria-labelledby="narration-inbox-title">
                <header className="drama-view-head">
                    <div className="drama-inbox-bar">
                        <div className="drama-inbox-heading">
                            <h2 id="narration-inbox-title" className="drama-view-title">
                                待处理
                            </h2>
                            <span>共 {items.length} 项</span>
                            {failureCount > 0 && <span className="drama-inbox-failures">{failureCount} 项失败</span>}
                        </div>
                        {failureCount > 0 && (
                            <div className="drama-inbox-actions" role="group" aria-label="全剧失败项重试">
                                {RETRIES.map(({ scope, label }) => {
                                    const count = scope === "all" ? failureCount : rows.filter((row) => row.type === scope).length;
                                    return (
                                        <Popconfirm
                                            key={scope}
                                            title={`${label}？`}
                                            description={paused ? "失败目标将重新排队，项目保持暂停；点击继续后提交并按所用模型计费。" : "将按所用模型重新计费，旧版本任务不会重放。"}
                                            disabled={!count || pending}
                                            onConfirm={async () => {
                                                setRetrying(scope);
                                                try {
                                                    await onRetry(scope);
                                                } finally {
                                                    setRetrying(undefined);
                                                }
                                            }}
                                        >
                                            <Button size="small" type={scope === "all" ? "text" : "default"} icon={<RotateCcw className="size-3.5" />} disabled={!count || pending} loading={retrying === scope}>
                                                {label} <span className="drama-inbox-count">{count}</span>
                                            </Button>
                                        </Popconfirm>
                                    );
                                })}
                            </div>
                        )}
                    </div>
                </header>
                <div className="drama-view-scroll thin-scrollbar">
                    {items.length > 0 ? (
                        <div className="drama-inbox-content">
                            <SegmentedControl size="sm" ariaLabel="筛选待处理事项" options={FILTERS} value={filter} onChange={setFilter} />
                            {paused && <p className="drama-inbox-note">作品已暂停。重试只重新排队，点击顶部“继续”后恢复制作；正在运行的任务仍会完成。</p>}
                            {visible.length > 0 ? (
                                <table className="drama-inbox-table" aria-label="待处理事项">
                                    <thead>
                                        <tr>
                                            <th scope="col">类型</th>
                                            <th scope="col">处理对象</th>
                                            <th scope="col">原因与说明</th>
                                            <th scope="col">操作</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {visible.map(({ item, type }) => {
                                            const { label, icon: Icon, action } = ROW_TYPES[type];
                                            return (
                                                <tr key={item.id}>
                                                    <td>
                                                        <span className={`drama-inbox-type is-${item.kind === "failed" ? "error" : "warning"}`}>
                                                            <Icon size={15} />
                                                            {label}
                                                        </span>
                                                    </td>
                                                    <th scope="row">
                                                        {item.episodeTitle}
                                                        <small>{item.title}</small>
                                                    </th>
                                                    <td className="drama-inbox-detail">{item.message || "—"}</td>
                                                    <td>
                                                        <Button type="text" size="small" aria-label={`${action}：${item.episodeTitle}，${item.title}`} onClick={() => onOpen(item)}>
                                                            {action}
                                                            <ArrowRight size={14} />
                                                        </Button>
                                                        {item.kind === "result" && item.taskId && (
                                                            <Button size="small" disabled={pending} onClick={() => void onApply(item)}>
                                                                重试保存结果
                                                            </Button>
                                                        )}
                                                    </td>
                                                </tr>
                                            );
                                        })}
                                    </tbody>
                                </table>
                            ) : (
                                <p className="drama-inbox-note">当前没有这类待处理事项。</p>
                            )}
                        </div>
                    ) : (
                        <div className="drama-empty is-tall">
                            <Inbox className="size-8" />
                            <strong>一切顺利</strong>
                            <span>当前没有待处理事项。</span>
                        </div>
                    )}
                </div>
            </section>
        </div>
    );
}
