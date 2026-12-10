import { EpisodeRailActions, EpisodeRailHeader, EpisodeRailSelection } from "@/components/production/episode-rail";
import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { BookOpenText, Grid3x3, List, Plus } from "lucide-react";

import type { DramaEpisodeRow, RewriteDramaEpisodeInput } from "@/services/api/drama";

import { episodeStatusText, episodeTone, StagePips, STAGE_LABEL } from "../drama-shared";

type Filter = "all" | "ready" | "attention" | "active" | "done";

const FILTERS: Array<{ key: Filter; label: string }> = [
    { key: "all", label: "全部" },
    { key: "ready", label: "待生成" },
    { key: "attention", label: "待处理" },
    { key: "active", label: "制作中" },
    { key: "done", label: "已完成" },
];

function matchesFilter(episode: DramaEpisodeRow, filter: Filter) {
    const tone = episodeTone(episode);
    if (filter === "ready") return tone === "ready";
    if (filter === "attention") return tone === "error" || tone === "review";
    if (filter === "active") return tone === "active";
    if (filter === "done") return tone === "done";
    return true;
}

type EpisodeRewriteAction = (episode: DramaEpisodeRow, scope: RewriteDramaEpisodeInput["scope"]) => void;

export function EpisodeRail({
    episodes,
    currentId,
    planning,
    reservedChapters = 0,
    onSelect,
    onAdd,
    onRename,
    onRewrite,
    onInsert,
    onDelete,
    onPickChapters,
}: {
    episodes: DramaEpisodeRow[];
    currentId: string;
    planning: boolean;
    /** 导入时未加入制作的原著章节数；大于 0 时提供“继续选章”入口。 */
    reservedChapters?: number;
    onSelect: (id: string) => void;
    onAdd: () => void;
    onRename?: (episode: DramaEpisodeRow) => void;
    onRewrite?: EpisodeRewriteAction;
    /** 在某一集前或后插入新的一集；不传时列表行不显示插入入口。 */
    onInsert?: (episode: DramaEpisodeRow, position: "before" | "after") => void;
    onDelete?: (episode: DramaEpisodeRow) => void;
    onPickChapters?: () => void;
}) {
    const nextNumber = (episodes[episodes.length - 1]?.number || 0) + 1;
    const hasMenu = Boolean(onRename || onRewrite || onInsert || onDelete);
    const [filter, setFilter] = useState<Filter>("all");
    const [query, setQuery] = useState("");
    const [matrix, setMatrix] = useState(() => localStorage.getItem("drama-rail-matrix") === "1");
    const deferredQuery = useDeferredValue(query.trim());
    const listRef = useRef<HTMLDivElement>(null);
    const counts = useMemo(() => Object.fromEntries(FILTERS.map((item) => [item.key, episodes.filter((episode) => matchesFilter(episode, item.key)).length])) as Record<Filter, number>, [episodes]);
    const visible = useMemo(
        () =>
            episodes.filter((episode) => {
                if (!matchesFilter(episode, filter)) return false;
                if (!deferredQuery) return true;
                return String(episode.number) === deferredQuery.replace(/^第|集$/g, "") || episode.title.includes(deferredQuery) || episode.synopsis.includes(deferredQuery);
            }),
        [deferredQuery, episodes, filter],
    );
    const virtualizer = useVirtualizer({ count: visible.length, getScrollElement: () => listRef.current, estimateSize: () => 62, overscan: 10 });
    const currentIndex = visible.findIndex((episode) => episode.id === currentId);

    useEffect(() => {
        localStorage.setItem("drama-rail-matrix", matrix ? "1" : "0");
    }, [matrix]);
    // 切换集时让当前集保持在可视范围内，长列表里不会“丢失”位置。
    useEffect(() => {
        if (!matrix && currentIndex >= 0) virtualizer.scrollToIndex(currentIndex, { align: "auto" });
    }, [currentId, currentIndex, matrix, virtualizer]);

    return (
        <aside className="drama-rail" aria-label="分集">
            <EpisodeRailHeader
                query={query}
                onQuery={setQuery}
                onSearchSubmit={() => {
                    if (visible[0]) onSelect(visible[0].id);
                }}
                searchLabel="搜索分集"
                filters={FILTERS.filter((item) => item.key !== "ready" || counts.ready || filter === "ready").map((item) => ({ ...item, count: counts[item.key], alert: item.key === "attention" && !!counts.attention }))}
                filter={filter}
                onFilter={setFilter}
                filtersLabel="筛选分集"
                addLabel={`添加第 ${nextNumber} 集`}
                addTitle={`添加第 ${nextNumber} 集：粘贴或导入下一集的原文、剧本或分镜`}
                onAdd={onAdd}
            >
                {onPickChapters ? (
                    <Tooltip title={reservedChapters > 0 ? `原著章节：还有 ${reservedChapters} 章未加入制作，勾选后建成新的集` : "原著章节：查看全部章节与所在集"}>
                        <button type="button" className="drama-title-edit !h-8 !w-8" aria-label="原著章节" onClick={onPickChapters}>
                            <BookOpenText className="size-4" />
                        </button>
                    </Tooltip>
                ) : null}
                <Tooltip title={matrix ? "列表视图" : "矩阵视图：一屏看清全剧进度"}>
                    <button type="button" className="drama-title-edit !h-8 !w-8" aria-pressed={matrix} aria-label="切换矩阵视图" onClick={() => setMatrix((value) => !value)}>
                        {matrix ? <List className="size-4" /> : <Grid3x3 className="size-4" />}
                    </button>
                </Tooltip>
            </EpisodeRailHeader>
            {matrix ? (
                <div className="drama-rail-list thin-scrollbar">
                    <div className="drama-matrix">
                        <div className="drama-matrix-legend">
                            <span>
                                <i style={{ background: "var(--status-success)" }} />
                                完成
                            </span>
                            <span>
                                <i style={{ background: "var(--workspace-accent)" }} />
                                制作中
                            </span>
                            <span>
                                <i className="is-ready" />
                                待生成
                            </span>
                            <span>
                                <i style={{ background: "var(--status-warning)" }} />
                                待审阅
                            </span>
                            <span>
                                <i style={{ background: "var(--status-error)" }} />
                                失败
                            </span>
                        </div>
                        <div className="drama-matrix-grid">
                            {visible.map((episode) => (
                                <Tooltip key={episode.id} title={`第 ${episode.number} 集 · ${episode.title} · ${episodeStatusText(episode)}`} mouseEnterDelay={0.25}>
                                    <button
                                        type="button"
                                        className={`drama-cell is-${episodeTone(episode)}`}
                                        aria-current={episode.id === currentId}
                                        aria-label={`第 ${episode.number} 集 ${STAGE_LABEL[episode.stage]}`}
                                        onClick={() => onSelect(episode.id)}
                                    >
                                        {episode.number}
                                    </button>
                                </Tooltip>
                            ))}
                        </div>
                    </div>
                </div>
            ) : (
                <div ref={listRef} className="drama-rail-list thin-scrollbar">
                    {visible.length ? (
                        <div className="relative w-full" style={{ height: virtualizer.getTotalSize() }}>
                            {virtualizer.getVirtualItems().map((item) => {
                                const episode = visible[item.index];
                                const tone = episodeTone(episode);
                                return (
                                    <div
                                        key={episode.id}
                                        className={`absolute left-0 top-0 w-full pb-[2px] ${hasMenu ? "drama-ep-row" : ""} ${onRename ? "has-rename" : ""} ${episode.id === currentId ? "is-current" : ""}`}
                                        style={{ height: item.size, transform: `translateY(${item.start}px)` }}
                                    >
                                        <EpisodeRailSelection
                                            number={episode.number}
                                            total={episodes.length}
                                            title={episode.title}
                                            tone={tone}
                                            current={episode.id === currentId}
                                            onSelect={() => onSelect(episode.id)}
                                            status={episodeStatusText(episode)}
                                            progress={<StagePips episode={episode} />}
                                        />
                                        <EpisodeRailActions
                                            number={episode.number}
                                            rename={onRename ? { run: () => onRename(episode) } : undefined}
                                            storyboard={onRewrite && !episode.passthrough ? { run: () => onRewrite(episode, "storyboard_and_prompts") } : undefined}
                                            prompts={onRewrite && !episode.passthrough ? { run: () => onRewrite(episode, "prompts"), disabled: !episode.shotCount } : undefined}
                                            insertBefore={onInsert ? { run: () => onInsert(episode, "before") } : undefined}
                                            insertAfter={onInsert ? { run: () => onInsert(episode, "after") } : undefined}
                                            remove={onDelete ? { run: () => onDelete(episode) } : undefined}
                                            showDeleteButton
                                        />
                                    </div>
                                );
                            })}
                        </div>
                    ) : (
                        <div className="px-3 py-10 text-center text-[var(--fs-tiny)] text-foreground/40">没有符合条件的分集</div>
                    )}
                    {planning ? <div className="px-3 py-3 text-center text-[var(--fs-micro)] text-foreground/40">后续章节正在分集…</div> : null}
                    {!planning && filter === "all" && !deferredQuery && reservedChapters > 0 && onPickChapters ? (
                        <button type="button" className="drama-rail-add is-accent" onClick={onPickChapters}>
                            <BookOpenText className="size-3.5" />
                            原著还有 {reservedChapters} 章 · 继续选章
                        </button>
                    ) : null}
                    {!planning && filter === "all" && !deferredQuery ? (
                        <button type="button" className="drama-rail-add" onClick={onAdd}>
                            <Plus className="size-3.5" />
                            添加第 {nextNumber} 集
                        </button>
                    ) : null}
                </div>
            )}
        </aside>
    );
}
