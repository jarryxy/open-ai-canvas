import { AssetAuditEpisodes, AssetAuditFilters, AssetAuditCard, AssetAuditSegment } from "@/components/assets/asset-audit";
import { useMemo, useState } from "react";
import { Button } from "antd";
import { useQuery } from "@tanstack/react-query";
import { ImageIcon } from "lucide-react";
import { CanvasImagePreview } from "@/components/canvas/canvas-image-preview";
import { WorkspaceErrorState, WorkspaceLoadingState, WorkspaceNoResultsState, WorkspaceState } from "@/components/layout/workspace-state";
import { narrationAssetUsage, type NarrationAssetPreview } from "@/lib/narration/asset-usage";
import { getNarrationEpisode, getNarrationWorkbench } from "@/services/api/narration";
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
    const project = useQuery({ queryKey: ["narration", userId, "project", projectId], queryFn: ({ signal }) => getNarrationWorkbench(projectId, signal), staleTime: Infinity });
    const episodes = project.data?.episodes || [];
    const activeId = episodes.find((e) => e.id === selected)?.id || episodes.find((e) => e.id === episodeId)?.id || episodes[0]?.id;
    const query = useQuery({
        queryKey: ["narration", userId, "episode", activeId],
        queryFn: ({ signal }) => getNarrationEpisode(activeId!, signal),
        enabled: !!activeId,
        refetchInterval: project.data?.progress?.[activeId || ""]?.active.length || project.data?.progress?.[activeId || ""]?.applying.length ? 4000 : false,
    });
    const detail = query.data?.episode.id === activeId ? query.data : undefined;
    const usage = useMemo(() => (detail ? narrationAssetUsage(detail) : []), [detail]);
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
            <AssetAuditEpisodes
                episodes={episodes.map((episode, index) => ({ id: episode.id, number: index + 1, title: episode.title || episode.fileName }))}
                selected={activeId}
                onSelect={(id) => {
                    setSelected(id);
                    setPreview(undefined);
                }}
            />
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
                    <AssetAuditFilters
                        search={search}
                        onSearch={setSearch}
                        kinds={["all", ...Object.keys(kinds)].map((id) => ({ id, label: id === "all" ? "全部" : kinds[id], count: id === "all" ? all.length : all.filter((a) => a.kind === id).length }))}
                        kind={kind}
                        onKind={setKind}
                        issuesOnly={issuesOnly}
                        onIssuesOnly={setIssuesOnly}
                    />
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
                            <AssetAuditSegment
                                key={shot.id}
                                number={detail.shots.indexOf(shot) + 1}
                                title={shot.action || `第 ${index + 1} 段`}
                                description={`${frames.length} 个镜头 · ${(shot.endMs - shot.startMs) / 1000} 秒${shot.assetsStale ? " · 已采用视频待核对" : ""}`}
                                onOpen={() => onOpenShot(detail.episode.id, shot.id)}
                                shotCount={frames.length}
                                assets={assets.map((asset) => (
                                    <AssetAuditCard
                                        key={asset.id}
                                        name={asset.name}
                                        kind={asset.kind}
                                        kindLabel={kinds[asset.kind]}
                                        media={asset.asset?.resourceId ? <img src={resourceFileUrl(asset.asset.resourceId)} alt={asset.name} /> : <ImageIcon size={24} />}
                                        onPreview={asset.asset?.resourceId ? () => setPreview(asset.asset) : undefined}
                                        onOpen={asset.asset ? () => onOpenAsset(asset.id) : undefined}
                                        issue={asset.issue}
                                        readyLabel="已选为本段参考"
                                    />
                                ))}
                                shots={frames.map((frame, frameIndex) => (
                                    <div key={frame.id} className="drama-audit-shot">
                                        <div className="drama-audit-shot-description">
                                            <strong>
                                                镜头 {frameIndex + 1} · {frame.action}
                                            </strong>
                                            <span>{frame.assetIds.map((id) => detail.assets.find((a) => a.id === id)?.name || `${id}（已缺失）`).join("、") || "未配置镜头资产"}</span>
                                        </div>
                                    </div>
                                ))}
                            />
                        ))}
                        {!visible.length ? usage.length ? <WorkspaceNoResultsState compact title="没有符合筛选的资产" query={search || undefined} onClear={clear} /> : <WorkspaceState compact title="本集还没有分镜资产配置" /> : null}
                    </div>
                </>
            )}
            {preview?.resourceId ? <CanvasImagePreview storageKey={`resource:${preview.resourceId}`} alt={preview.name} onClose={() => setPreview(undefined)} /> : null}
        </section>
    );
}
