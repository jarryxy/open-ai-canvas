import { useState } from "react";
import { Button, Input } from "antd";
import { useQuery } from "@tanstack/react-query";
import { AlertCircle, ArrowUpRight, Clapperboard, ImageIcon, Search } from "lucide-react";
import { CanvasImagePreview } from "@/components/canvas/canvas-image-preview";
import { WorkspaceErrorState, WorkspaceLoadingState, WorkspaceNoResultsState, WorkspaceState } from "@/components/layout/workspace-state";
import { narrationAssetUsage, type NarrationAssetPreview } from "@/lib/narration/asset-usage";
import { getNarrationEpisode, getNarrationProject } from "@/services/api/narration";
import { resourceFileUrl } from "@/services/api/resources";
import { useUserStore } from "@/stores/use-user-store";
import "../projects/studio/project-asset-audit.css";
import "../projects/studio/asset-kind.css";

const kinds: Record<string, string> = { character: "角色", scene: "环境", prop: "道具", image: "附加素材" };
export default function NarrationAssetAudit({ projectId, episodeId, onOpenAsset, onOpenShot }: { projectId: string; episodeId: string; onOpenAsset: (id: string) => void; onOpenShot: (episodeId: string, shotId: string) => void }) {
    const userId = useUserStore((s) => s.user?.id);
    const [selected, setSelected] = useState(episodeId);
    const [search, setSearch] = useState("");
    const [kind, setKind] = useState("all");
    const [issuesOnly, setIssuesOnly] = useState(false);
    const [preview, setPreview] = useState<NarrationAssetPreview>();
    const project = useQuery({ queryKey: ["narration", userId, "asset-project-episodes", projectId], queryFn: ({ signal }) => getNarrationProject(projectId, signal) });
    const episodes = project.data?.episodes || [];
    const activeId = episodes.find((e) => e.id === selected)?.id || episodes.find((e) => e.id === episodeId)?.id || episodes[0]?.id;
    const query = useQuery({ queryKey: ["narration", userId, "episode", activeId], queryFn: ({ signal }) => getNarrationEpisode(activeId!, signal), enabled: !!activeId, refetchInterval: 4000 });
    const detail = query.data?.episode.id === activeId ? query.data : undefined;
    const usage = detail ? narrationAssetUsage(detail) : [];
    const all = [...new Map(usage.flatMap((entry) => entry.assets).map((asset) => [asset.id, asset])).values()];
    const visible = usage
        .map((entry) => ({ ...entry, visible: entry.assets.filter((asset) => (kind === "all" || asset.kind === kind) && (!issuesOnly || asset.issue) && asset.name.toLocaleLowerCase().includes(search.trim().toLocaleLowerCase())) }))
        .filter((entry) => entry.visible.length || (!entry.assets.length && kind === "all" && !issuesOnly && !search.trim()));
    const clear = () => {
        setSearch("");
        setKind("all");
        setIssuesOnly(false);
    };
    return (
        <section className="drama-asset-audit" aria-label="按集核查资产">
            <div className="drama-audit-intro">
                <div>
                    <h2>分集资产配置</h2>
                    <p>逐段核对人物、环境与道具，查看镜头配置和选用的参考图。</p>
                </div>
                <span className="drama-audit-note">选择一集读取配置 · 共 {episodes.length} 集</span>
            </div>
            <nav className="drama-audit-episodes thin-scrollbar" aria-label="选择核查的集">
                {episodes.map((episode, index) => (
                    <button
                        type="button"
                        key={episode.id}
                        className="drama-audit-episode"
                        aria-pressed={episode.id === activeId}
                        onClick={() => {
                            setSelected(episode.id);
                            setPreview(undefined);
                        }}
                    >
                        <span>第 {index + 1} 集</span>
                        <strong>{episode.title || episode.fileName}</strong>
                        <small>{episode.id === activeId ? "当前核查" : "点击查看"}</small>
                    </button>
                ))}
            </nav>
            {project.isError && !project.data ? (
                <WorkspaceErrorState title="分集读取失败" description={project.error.message} onRetry={() => void project.refetch()} />
            ) : project.isLoading ? (
                <WorkspaceLoadingState label="正在读取分集" />
            ) : !episodes.length ? (
                <WorkspaceState compact title="还没有可核查的分集" />
            ) : query.isError && !detail ? (
                <WorkspaceErrorState title="本集资产配置读取失败" description={query.error.message} onRetry={() => void query.refetch()} />
            ) : !detail ? (
                <WorkspaceLoadingState label="正在读取本集资产配置" />
            ) : (
                <>
                    <div className="drama-audit-toolbar">
                        <Input aria-label="搜索本集资产" placeholder="搜索本集资产" prefix={<Search size={16} />} value={search} allowClear onChange={(event) => setSearch(event.target.value)} />
                        <div className="drama-audit-filters" role="group" aria-label="资产类型">
                            {["all", ...Object.keys(kinds)].map((value) => (
                                <button type="button" key={value} aria-pressed={kind === value} onClick={() => setKind(value)}>
                                    {value === "all" ? "全部" : kinds[value]}
                                    <span>{value === "all" ? all.length : all.filter((a) => a.kind === value).length}</span>
                                </button>
                            ))}
                        </div>
                        <Button aria-pressed={issuesOnly} icon={<AlertCircle size={16} />} onClick={() => setIssuesOnly(!issuesOnly)}>
                            只看待核查
                        </Button>
                    </div>
                    <div className="drama-audit-content thin-scrollbar" aria-busy={query.isFetching}>
                        {query.isError || project.isError ? (
                            <div className="drama-audit-notice" role="alert">
                                <span>刷新失败，以下为上次读取的配置。</span>
                                <Button
                                    size="small"
                                    onClick={() => {
                                        void query.refetch();
                                        void project.refetch();
                                    }}
                                >
                                    重试
                                </Button>
                            </div>
                        ) : null}
                        <p className="drama-audit-note">以下展示当前配置；历史视频可能使用不同版本。模型是否附图请进入对应剧情段查看。</p>
                        {visible.map(({ shot, frames, visible: assets }, index) => (
                            <section key={shot.id} className="drama-audit-segment" aria-label={`第 ${detail.shots.indexOf(shot) + 1} 段资产配置`}>
                                <header className="drama-audit-segment-head">
                                    <span className="drama-audit-segment-index">{String(detail.shots.indexOf(shot) + 1).padStart(2, "0")}</span>
                                    <div className="drama-audit-segment-heading">
                                        <h3>{shot.action || `第 ${index + 1} 段`}</h3>
                                        <span>
                                            {frames.length} 个镜头 · {(shot.endMs - shot.startMs) / 1000} 秒{shot.assetsStale ? " · 参考图已变化，视频待更新" : ""}
                                        </span>
                                    </div>
                                    <Button icon={<ArrowUpRight size={16} />} onClick={() => onOpenShot(detail.episode.id, shot.id)}>
                                        进入剧情段
                                    </Button>
                                </header>
                                {assets.length ? (
                                    <div className="drama-audit-assets">
                                        {assets.map((asset) => (
                                            <article key={asset.id} className="drama-audit-asset">
                                                <button type="button" className="drama-audit-asset-media" disabled={!asset.asset?.resourceId} aria-label={`预览${asset.name}`} onClick={() => setPreview(asset.asset)}>
                                                    {asset.asset?.resourceId ? <img src={resourceFileUrl(asset.asset.resourceId)} alt={asset.name} /> : <ImageIcon size={24} />}
                                                </button>
                                                <div className="drama-audit-asset-body">
                                                    <div className="drama-audit-asset-title">
                                                        <strong>{asset.name}</strong>
                                                        {asset.asset ? <Button type="text" size="small" icon={<ArrowUpRight size={14} />} aria-label={`打开${asset.name}的资产设定`} onClick={() => onOpenAsset(asset.id)} /> : null}
                                                    </div>
                                                    <span className="drama-audit-asset-meta">
                                                        <span className="drama-asset-kind" data-asset-kind={asset.kind}>
                                                            {kinds[asset.kind]}
                                                        </span>
                                                        <small>{asset.issue || "已选为本段参考"}</small>
                                                    </span>
                                                </div>
                                            </article>
                                        ))}
                                    </div>
                                ) : (
                                    <p className="drama-audit-note">本段尚未配置资产或参考图，可进入剧情段补充。</p>
                                )}
                                <details className="drama-audit-shot-details">
                                    <summary>
                                        <Clapperboard size={16} />
                                        查看 {frames.length} 个镜头的资产配置
                                    </summary>
                                    {frames.map((frame, frameIndex) => (
                                        <div key={frame.id} className="drama-audit-shot">
                                            <div className="drama-audit-shot-description">
                                                <strong>
                                                    镜头 {frameIndex + 1} · {frame.action}
                                                </strong>
                                                <span>{frame.assetIds.map((id) => detail.assets.find((a) => a.id === id)?.name || `${id}（已缺失）`).join("、") || "未配置镜头资产"}</span>
                                            </div>
                                        </div>
                                    ))}
                                </details>
                            </section>
                        ))}
                        {!visible.length ? usage.length ? <WorkspaceNoResultsState compact title="没有符合筛选的资产" query={search || undefined} onClear={clear} /> : <WorkspaceState compact title="本集还没有分镜资产配置" /> : null}
                    </div>
                </>
            )}
            {preview?.resourceId ? <CanvasImagePreview storageKey={`resource:${preview.resourceId}`} alt={preview.name} onClose={() => setPreview(undefined)} /> : null}
        </section>
    );
}
