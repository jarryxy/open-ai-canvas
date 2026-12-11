import { EpisodeRailActions, EpisodeRailHeader, EpisodeRailSelection } from "@/components/production/episode-rail";
import { narrationPlanGenerationBlocked } from "@/lib/narration/task-conflicts";
import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Button, Input } from "antd";
import { Plus } from "lucide-react";
import { useNavigate } from "react-router";
import { useNarrationEpisodes } from "./use-narration-episodes";
import { narrationStageProgress } from "@/lib/narration/progress";
import { matchesNarrationEpisodeSearch, narrationEpisodeRailState } from "@/lib/narration/episode-rail";
import { deleteNarrationEpisode, generateNarrationTask, updateNarrationEpisode, type NarrationDetail, type NarrationEpisode, type NarrationProject } from "@/services/api/narration";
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
    projectId: string;
    activeEpisode?: string;
    stage: string;
    userId?: string;
    busy: boolean;
    onAdd: () => void;
    onSelectEpisode?: () => void;
    project: NarrationProject;
    run: (operation: () => Promise<unknown>) => Promise<void>;
    onInsert: (episode: NarrationEpisode, position: "before" | "after") => void;
    onDeleted: (id: string) => void;
}) {
    const navigate = useNavigate();
    const [action, setAction] = useState<{ kind: "rename" | "plan" | "prompts" | "delete"; detail: NarrationDetail } | null>(null);
    const [title, setTitle] = useState("");
    function openAction(kind: "rename" | "plan" | "prompts" | "delete", detail: NarrationDetail) {
        setTitle(detail.episode.title);
        setAction({ kind, detail });
    }
    const [search, setSearch] = useState("");
    const [filter, setFilter] = useState("all");
    const listRef = useRef<HTMLDivElement>(null);
    const details = useNarrationEpisodes(episodes, userId, true);
    const items = episodes.map((episode, index) => {
        const query = details[index];
        const detail = query.data;
        const total = detail?.shots.length || 0;
        const state = narrationEpisodeRailState(detail, query.isError);
        return { episode, index, query, detail, total, ...state };
    });
    const visible = items.filter(({ episode, index, status }) => (filter === "all" || status === filter) && matchesNarrationEpisodeSearch(index + 1, episode.title, search));
    const unresolved = items.filter((item) => item.status === "unknown");
    const errors = unresolved.filter((item) => item.query.isError);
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
                    count: id === "all" ? items.length : unresolved.length ? "—" : items.filter((item) => item.status === id).length,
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
            {unresolved.length > 0 && (
                <div className="px-3 py-2 text-[var(--fs-tiny)] text-foreground/60" role={errors.length ? "alert" : "status"}>
                    {errors.length ? `${errors.length} 集进度读取失败，状态计数暂不完整` : "正在读取分集进度…"}
                    {errors.length > 0 && (
                        <Button size="small" type="text" onClick={() => errors.forEach((item) => void item.query.refetch())}>
                            重试进度
                        </Button>
                    )}
                </div>
            )}
            <div ref={listRef} className={`drama-rail-list narration-rail-list thin-scrollbar${visible.length ? "" : " is-empty"}`}>
                {visible.map(({ episode, index, query, detail, total, status, tone, label }) => (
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
                                        const progress = detail && !query.isError ? narrationStageProgress(detail, step) : undefined;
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
                            rename={{ run: () => detail && openAction("rename", detail), disabled: !detail || query.isError || status === "running" }}
                            storyboard={{ run: () => detail && openAction("plan", detail), disabled: !detail || query.isError || narrationPlanGenerationBlocked(detail) || project.status === "paused" }}
                            prompts={{ run: () => detail && openAction("prompts", detail), disabled: !detail || query.isError || !total || detail.needsReview || status === "running" || project.status === "paused" }}
                            insertBefore={{ run: () => onInsert(episode, "before") }}
                            insertAfter={{ run: () => onInsert(episode, "after") }}
                            remove={{ run: () => detail && openAction("delete", detail), disabled: !detail || query.isError || status === "running" }}
                        />
                        {query.isError && (
                            <Button size="small" type="text" onClick={() => void query.refetch()}>
                                重试进度
                            </Button>
                        )}
                    </div>
                ))}
                {!visible.length && !unresolved.length && (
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
                <NarrationPromptBatchModal
                    detail={items.find((item) => item.episode.id === action.detail.episode.id)?.detail ?? action.detail}
                    disabled={busy || project.status === "paused"}
                    model={project.settings.models.promptText || project.settings.models.text}
                    onClose={() => setAction(null)}
                />
            ) : (
                <AppModal
                    title={action ? { rename: "修改名称", plan: "重做分镜及视频提示词", delete: "删除本集" }[action.kind] : "分集操作"}
                    open={!!action}
                    onCancel={() => {
                        if (!busy) setAction(null);
                    }}
                    confirmLoading={busy}
                    okText={action?.kind === "delete" ? "删除" : "确定"}
                    okButtonProps={{
                        danger: action?.kind === "delete",
                        disabled: !action || (action.kind === "rename" && !title.trim()) || (action.kind === "plan" && !(project.settings.models.scriptText || project.settings.models.text)),
                    }}
                    onOk={() =>
                        run(async () => {
                            if (!action) return;
                            const { kind, detail } = action;
                            if (kind === "rename") await updateNarrationEpisode(detail.episode.id, { revision: detail.episode.revision, title: title.trim() });
                            else if (kind === "delete") {
                                await deleteNarrationEpisode(detail.episode.id);
                                onDeleted(detail.episode.id);
                            } else {
                                if (!(project.settings.models.scriptText || project.settings.models.text)) throw new Error("请先在顶部模型设置中选择文本模型");
                                await generateNarrationTask(detail.episode.id, { revision: detail.episode.revision, kind, idempotencyKey: crypto.randomUUID() });
                            }
                            setAction(null);
                        })
                    }
                >
                    {action?.kind === "rename" ? (
                        <Input aria-label="集名称" autoFocus value={title} maxLength={120} disabled={busy} onChange={(event) => setTitle(event.target.value)} onFocus={(event) => event.currentTarget.select()} />
                    ) : action?.kind === "delete" ? (
                        <p>确定删除“{action.detail.episode.title}”？本集文案、分镜及任务关联将被移除，此操作不可撤销。</p>
                    ) : (
                        <div className="narration-fields">
                            <p>使用已确认资产重新拆分分镜，采用后需要重新生成视频提示词。将调用作品设置中的文本模型，按渠道规则计费，生成成功并通过校验后自动采用。</p>
                            {!(project.settings.models.scriptText || project.settings.models.text) && <p role="alert">请先在顶部模型设置中选择文本模型。</p>}
                        </div>
                    )}
                </AppModal>
            )}
        </aside>
    );
}
