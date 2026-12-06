import { useDeferredValue, useState } from "react";
import { Button, Dropdown, Popconfirm } from "antd";
import { ArrowUpRight, Clapperboard, ExternalLink, FileText, MoreHorizontal, Plus, Trash2 } from "lucide-react";
import { Link } from "react-router";
import { CollectionToolbar } from "@/components/layout/collection-toolbar";
import { PageHeader } from "@/components/layout/workspace-page";
import { WorkspaceErrorState, WorkspaceLoadingState, WorkspaceNoResultsState } from "@/components/layout/workspace-state";
import { ListSearchInput } from "@/components/ui/base/list-search-input";
import { RelativeTime } from "@/components/ui/product/relative-time";
import type { NarrationProjectListItem } from "@/services/api/narration";
import { formatCredits, MediaThumb } from "../projects/drama-shared";
import "./narration-library.css";

const STATUS_LABELS = { idle: "待制作", running: "制作中", paused: "已暂停" };
const STATUS_FILTERS = ["all", "running", "paused", "idle"] as const;
const PIPELINE = ["上传 SRT 文案", "建立角色、道具与场景", "规划分镜与提示词", "生成镜头视频", "合成成片"];

export default function NarrationLibrary({
    projects,
    loading,
    error,
    busy,
    onCreate,
    onRetry,
    onDelete,
}: {
    projects: NarrationProjectListItem[];
    loading: boolean;
    error: Error | null;
    busy: boolean;
    onCreate: () => void;
    onRetry: () => void;
    onDelete: (id: string) => Promise<void>;
}) {
    const [keyword, setKeyword] = useState("");
    const [deleteId, setDeleteId] = useState<string | null>(null);
    const [status, setStatus] = useState<(typeof STATUS_FILTERS)[number]>("all");
    const search = useDeferredValue(keyword.trim().toLocaleLowerCase());
    const counts = { all: projects.length, idle: 0, running: 0, paused: 0 };
    for (const project of projects) counts[project.status]++;
    const visible = projects.filter((project) => (status === "all" || project.status === status) && project.name.toLocaleLowerCase().includes(search));
    const reset = () => {
        setKeyword("");
        setStatus("all");
    };

    if (loading) return <WorkspaceLoadingState label="正在读取作品" />;
    if (error) return <WorkspaceErrorState description={error.message || "作品列表暂时无法读取。"} onRetry={onRetry} />;

    return (
        <div className="narration-library drama-root">
            <div className="studio-band">
                <PageHeader
                    title="文案解说"
                    description="上传 SRT 文案，按字幕时间规划分镜、生成画面并合成解说视频。"
                    meta={<span className="app-projects-header-meta">{projects.length} 部</span>}
                    actions={
                        projects.length ? (
                            <Button type="primary" icon={<Plus size={16} />} disabled={busy} onClick={onCreate}>
                                新建作品
                            </Button>
                        ) : undefined
                    }
                />
                {projects.length > 0 && (
                    <CollectionToolbar label="文案解说浏览工具" active={Boolean(keyword.trim() || status !== "all")} onReset={reset}>
                        <ListSearchInput value={keyword} placeholder="搜索作品名" aria-label="搜索作品名" onValueChange={setKeyword} />
                        <div className="narration-library-filters" role="group" aria-label="按状态筛选">
                            {STATUS_FILTERS.map((value) => {
                                if (value !== "all" && !counts[value] && status !== value) return null;
                                return (
                                    <button key={value} type="button" aria-pressed={status === value} onClick={() => setStatus(value)}>
                                        {value !== "all" && <i className={`narration-library-dot is-${value}`} />}
                                        {value === "all" ? "全部" : STATUS_LABELS[value]}
                                        <span>{counts[value]}</span>
                                    </button>
                                );
                            })}
                        </div>
                    </CollectionToolbar>
                )}
            </div>
            {!projects.length ? (
                <section className="narration-library-hero" aria-labelledby="narration-library-intro">
                    <span className="narration-library-hero-icon">
                        <FileText size={28} />
                    </span>
                    <h2 id="narration-library-intro">从一份文案，开始做解说视频</h2>
                    <p>创建作品后，每集上传一份 SRT 字幕。按文案与时间规划角色、场景和分镜，生成镜头视频，再配上解说音频合成成片。</p>
                    <Button type="primary" size="large" icon={<Plus size={16} />} disabled={busy} onClick={onCreate}>
                        新建文案解说作品
                    </Button>
                    <ol className="narration-library-steps">
                        {PIPELINE.map((step, index) => (
                            <li key={step}>
                                <b>{index + 1}</b>
                                {step}
                            </li>
                        ))}
                    </ol>
                </section>
            ) : visible.length ? (
                <div className="drama-library-grid">
                    {visible.map((project) => (
                        <article className={`drama-library-card is-${project.status}`} key={project.id}>
                            <Link className="drama-library-open" to={`/narration/${project.id}`} viewTransition aria-label={`进入《${project.name}》制作台`}>
                                <NarrationCover project={project} />
                                <span className={`drama-chip drama-library-badge is-${project.status}`}>
                                    <span className="drama-dot" />
                                    {STATUS_LABELS[project.status]}
                                </span>
                                <div className="drama-library-body">
                                    <h3 title={project.name}>{project.name}</h3>
                                    <div className="drama-library-meta">
                                        <span title={project.style}>{project.style}</span>
                                        <span>{project.aspectRatio}</span>
                                        <RelativeTime value={project.updatedAt} />
                                    </div>
                                    <div className="drama-library-progress">
                                        <span className="drama-library-progress-text">
                                            <b>{project.episodeCount ? `${project.doneCount}/${project.episodeCount} 集成片` : "等待上传文案"}</b>
                                            {project.spentMicrocredits ? <span>{formatCredits(project.spentMicrocredits)} 积分</span> : null}
                                        </span>
                                        {project.episodeCount > 0 && (
                                            <span className="drama-library-segments" aria-hidden>
                                                {Array.from({ length: Math.min(20, project.episodeCount) }, (_, index) => (
                                                    <span key={index}>
                                                        <i style={{ transform: `scaleX(${Math.min(1, Math.max(0, (project.doneCount * Math.min(20, project.episodeCount)) / project.episodeCount - index))})` }} />
                                                    </span>
                                                ))}
                                            </span>
                                        )}
                                    </div>
                                    <span className="drama-library-entry">
                                        <span>进入制作台</span>
                                        <ArrowUpRight size={14} />
                                    </span>
                                </div>
                            </Link>
                            <div className="drama-library-menu">
                                <Popconfirm
                                    title="删除这个文案解说作品？"
                                    description="请先删除作品内的集。删除作品不会清理被引用的资源。"
                                    open={deleteId === project.id}
                                    onOpenChange={(open) => {
                                        if (!open) setDeleteId(null);
                                    }}
                                    onConfirm={async () => {
                                        await onDelete(project.id);
                                        setDeleteId(null);
                                    }}
                                    okButtonProps={{ disabled: busy }}
                                >
                                    <Dropdown
                                        trigger={["click"]}
                                        placement="bottomRight"
                                        menu={{
                                            items: [
                                                {
                                                    key: "open",
                                                    icon: <ExternalLink className="size-3.5" />,
                                                    label: (
                                                        <Link to={`/narration/${project.id}`} viewTransition>
                                                            打开制作台
                                                        </Link>
                                                    ),
                                                },
                                                { type: "divider" },
                                                { key: "delete", danger: true, disabled: busy, icon: <Trash2 className="size-3.5" />, label: "删除作品", onClick: () => setDeleteId(project.id) },
                                            ],
                                        }}
                                    >
                                        <button type="button" className="product-icon-button" aria-label={`${project.name} 更多操作`}>
                                            <MoreHorizontal />
                                        </button>
                                    </Dropdown>
                                </Popconfirm>
                            </div>
                        </article>
                    ))}
                </div>
            ) : (
                <WorkspaceNoResultsState icon="projects" query={keyword} description="换一个作品名，或清除状态筛选。" onClear={reset} />
            )}
        </div>
    );
}

function NarrationCover({ project }: { project: NarrationProjectListItem }) {
    const covers = (project.coverResourceIds || []).slice(0, 4);
    return (
        <div className={`drama-library-cover ${covers.length ? `is-${covers.length}` : "is-empty"}`} aria-hidden="true">
            {covers.length ? (
                covers.map((id, index) => (
                    <span key={`${id}:${index}`}>
                        <MediaThumb resourceId={id} alt="" />
                    </span>
                ))
            ) : (
                <>
                    <span className="drama-library-glyph">{project.name.slice(0, 1)}</span>
                    <Clapperboard className="drama-library-empty-icon" />
                </>
            )}
        </div>
    );
}
