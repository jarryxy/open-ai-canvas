import { EpisodeRailActions, EpisodeRailHeader, EpisodeRailSelection } from "@/components/production/episode-rail";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type CSSProperties } from "react";
import { App, Button, Input } from "antd";
import { Plus } from "lucide-react";
import { useNavigate } from "react-router";

import { narrationSummaryStage } from "@/lib/narration/progress";
import { matchesNarrationEpisodeSearch, narrationRailSummaryState } from "@/lib/narration/episode-rail";
import { getNarrationEpisode, type NarrationProgressSummary, deleteNarrationEpisode, generateNarrationTask, updateNarrationEpisode, type NarrationDetail, type NarrationEpisode, type NarrationProject } from "@/services/api/narration";
import { AppModal } from "@/components/ui/product/app-modal";
import { NarrationPromptBatchModal } from "./narration-prompt-batch";

const filters = [
    { id: "all", label: "全部" },
    { id: "attention", label: "待处理" },
    { id: "running", label: "制作中" },
    { id: "done", label: "已完成" },
];

export default function NarrationEpisodeRail({
    episodes,
    summaries,
    projectId,
    activeEpisode,
    stage,
    userId,
    busy,
    onAdd,
    onSelectEpisode,
    project,
    run,
    onInsert,
    onDeleted,
}: {
    episodes: NarrationEpisode[];
    summaries: Record<string, NarrationProgressSummary>;
    projectId: string;
    activeEpisode?: string;
    stage: string;
    userId?: string;
    busy: boolean;
    onAdd: () => void;
    onSelectEpisode?: () => void;
    project: NarrationProject;
    run: (operation: () => Promise<unknown>, options?: { episodeId: string | null }) => Promise<void>;
    onInsert: (episode: NarrationEpisode, position: "before" | "after") => void;
    onDeleted: (id: string) => void;
}) {
    const navigate = useNavigate();
    const [action, setAction] = useState<{ kind: "rename" | "assets" | "plan" | "delete"; episode: NarrationEpisode } | { kind: "prompts"; detail: NarrationDetail } | null>(null);
    const actionRequest = useRef(0);
    const [title, setTitle] = useState("");
    const client = useQueryClient();
    const { message } = App.useApp();
    async function openAction(kind: "rename" | "assets" | "plan" | "prompts" | "delete", episode: NarrationEpisode) {
        const request = ++actionRequest.current;
        if (kind !== "prompts") {
            setTitle(episode.title);
            setAction({ kind, episode });
            return;
        }
        try {
            const detail = await client.fetchQuery({ queryKey: ["narration", userId, "episode", episode.id], queryFn: ({ signal }) => getNarrationEpisode(episode.id, signal) });
            if (request !== actionRequest.current) return;
            setAction({ kind, detail });
        } catch (error) {
            if (request === actionRequest.current) void message.error(error instanceof Error ? error.message : "分集读取失败");
        }
    }
    const stepModel = (action?.kind === "assets" ? project.settings.models.bibleText : project.settings.models.scriptText) || project.settings.models.text;
    const [search, setSearch] = useState("");
    const [filter, setFilter] = useState("all");
    const listRef = useRef<HTMLDivElement>(null);
    const items = episodes.flatMap((episode, index) => {
        const summary = summaries[episode.id];
        return summary ? [{ episode, index, summary, ...narrationRailSummaryState(summary, episode.durationMs) }] : [];
    });
    const visible = items.filter(({ episode, index, status }) => (filter === "all" || status === filter) && matchesNarrationEpisodeSearch(index + 1, episode.title, search));
    const visibleIds = visible.map((item) => item.episode.id).join(",");
    useEffect(() => {
        listRef.current?.querySelector('[aria-current="true"]')?.scrollIntoView({ block: "nearest", inline: "nearest" });
    }, [activeEpisode, visibleIds]);
    return (
        <aside className="drama-rail narration-episodes" aria-label="集列表">
            <EpisodeRailHeader
                query={search}
                onQuery={setSearch}
                onSearchSubmit={() => {
                    if (visible[0]) {
                        onSelectEpisode?.();
                        navigate(`/narration/${projectId}/episodes/${visible[0].episode.id}?stage=${stage}`);
                    }
                }}
                searchLabel="搜索集号或标题"
                filters={filters.map(({ id, label }) => ({
                    key: id,
                    label,
                    count: id === "all" ? items.length : items.filter((item) => item.status === id).length,
                    alert: id === "attention" && items.some((item) => item.status === "attention"),
                }))}
                filter={filter}
                onFilter={setFilter}
                filtersLabel="分集制作状态"
                addLabel="上传 SRT 新增一集"
                addTitle={`上传 SRT 添加第 ${episodes.length + 1} 集`}
                addDisabled={busy}
                onAdd={onAdd}
            />
            <div ref={listRef} className={`drama-rail-list narration-rail-list thin-scrollbar${visible.length ? "" : " is-empty"}`}>
                {visible.map(({ episode, index, summary, status, tone, label }) => (
                    <div className={`narration-episode-entry drama-ep-row has-rename${activeEpisode === episode.id ? " is-current" : ""}`} key={episode.id}>
                        <EpisodeRailSelection
                            number={index + 1}
                            total={episodes.length}
                            title={episode.title}
                            tone={tone}
                            current={activeEpisode === episode.id}
                            onSelect={onSelectEpisode}
                            to={`/narration/${projectId}/episodes/${episode.id}?stage=${stage}`}
                            status={label}
                            progress={
                                <span className={`drama-pips is-sm is-${tone}`} aria-label="文案、资产、视频、成片进度">
                                    {(["copy", "assets", "studio", "final"] as const).map((step) => {
                                        const progress = narrationSummaryStage(summary, step);
                                        return (
                                            <span key={step} className="drama-pip" title={`${{ copy: "文案", assets: "资产", studio: "视频", final: "成片" }[step]}：${progress?.label || label}`}>
                                                <span className="drama-pip-fill" style={{ "--pip": progress?.state === "done" ? 1 : progress?.state === "active" ? 0.35 : 0 } as CSSProperties} />
                                            </span>
                                        );
                                    })}
                                </span>
                            }
                        />
                        <EpisodeRailActions
                            number={index + 1}
                            disabled={busy}
                            rename={{ run: () => void openAction("rename", episode), disabled: status === "running" }}
                            storyboard={
                                summary.assetsPrepared
                                    ? { label: "拆分分镜", run: () => void openAction("plan", episode), disabled: summary.planBlocked }
                                    : { label: "提取资产", run: () => void openAction("assets", episode), disabled: status === "running" }
                            }
                            prompts={{ label: "生成视频提示词", run: () => void openAction("prompts", episode), disabled: !summary.shots || summary.needsReview || status === "running" }}
                            insertBefore={{ run: () => onInsert(episode, "before") }}
                            insertAfter={{ run: () => onInsert(episode, "after") }}
                            remove={{ run: () => void openAction("delete", episode), disabled: status === "running" }}
                        />
                    </div>
                ))}
                {!visible.length && (
                    <div className="px-3 py-10 text-center text-[var(--fs-tiny)] text-foreground/40">
                        没有符合条件的分集
                        {(search.trim() || filter !== "all") && (
                            <Button
                                size="small"
                                type="text"
                                onClick={() => {
                                    setSearch("");
                                    setFilter("all");
                                }}
                            >
                                清除筛选
                            </Button>
                        )}
                    </div>
                )}
                {filter === "all" && !search.trim() ? (
                    <button className="drama-rail-add" type="button" disabled={busy} onClick={onAdd}>
                        <Plus className="size-3.5" />
                        添加第 {episodes.length + 1} 集
                    </button>
                ) : null}
            </div>
            {action?.kind === "prompts" ? (
                <NarrationPromptBatchModal detail={action.detail} disabled={busy} model={project.settings.models.promptText || project.settings.models.text} onClose={() => setAction(null)} />
            ) : (
                <AppModal
                    title={action ? { rename: "修改名称", assets: "提取资产", plan: "拆分分镜", delete: "删除本集" }[action.kind] : "分集操作"}
                    open={!!action}
                    onCancel={() => {
                        if (!busy) setAction(null);
                    }}
                    confirmLoading={busy}
                    okText={action?.kind === "delete" ? "删除" : "确定"}
                    okButtonProps={{
                        danger: action?.kind === "delete",
                        disabled: !action || (action.kind === "rename" && !title.trim()) || ((action.kind === "plan" || action.kind === "assets") && !stepModel),
                    }}
                    onOk={() =>
                        run(
                            async () => {
                                if (!action) return;
                                const { kind, episode } = action;
                                if (kind === "rename") {
                                    const updated = await updateNarrationEpisode(episode.id, { revision: episode.revision, title: title.trim() });
                                    client.setQueryData(["narration", userId, "episode", episode.id], updated);
                                } else if (kind === "delete") {
                                    await deleteNarrationEpisode(episode.id);
                                    onDeleted(episode.id);
                                } else {
                                    if (!stepModel) throw new Error("请先在顶部模型设置中选择文本模型");
                                    await generateNarrationTask(episode.id, { revision: episode.revision, kind, idempotencyKey: crypto.randomUUID() });
                                }
                                setAction(null);
                            },
                            { episodeId: action?.kind === "plan" || action?.kind === "assets" ? action.episode.id : null },
                        )
                    }
                >
                    {action?.kind === "rename" ? (
                        <Input aria-label="集名称" autoFocus value={title} maxLength={120} disabled={busy} onChange={(event) => setTitle(event.target.value)} onFocus={(event) => event.currentTarget.select()} />
                    ) : action?.kind === "delete" ? (
                        <p>确定删除“{action.episode.title}”？本集文案、分镜及任务关联将被移除，此操作不可撤销。</p>
                    ) : (
                        <div className="narration-fields">
                            <p>{action?.kind === "assets" ? "从本集 SRT 提取资产，保留已有设定和参考图。" : "使用本集资产拆分分镜。完成后请手动生成视频提示词。"}本步调用文本模型，按渠道规则计费。</p>
                            {!stepModel && <p role="alert">请先在顶部模型设置中选择文本模型。</p>}
                        </div>
                    )}
                </AppModal>
            )}
        </aside>
    );
}
