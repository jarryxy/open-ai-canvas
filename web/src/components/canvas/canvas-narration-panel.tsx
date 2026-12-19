import { useEffect, useRef, useState } from "react";
import { App, Button, Popconfirm, Select, Spin } from "antd";
import { ArrowLeft, Brush, LocateFixed, RefreshCw } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { getNarrationProject, getNarrationEpisode, type NarrationDetail } from "@/services/api/narration";
import { adoptNarrationCanvas, ensureNarrationCanvasAssets, prepareNarrationCanvas } from "@/services/narration-canvas";
import { saveRemoteUserDataNow } from "@/services/user-data-sync";
import { useCanvasStore } from "@/stores/canvas/use-canvas-store";
import { useUserStore } from "@/stores/use-user-store";
import { projectNarrationTarget, syncNarrationNode, narrationSourceSignature, type NarrationProjectionTarget } from "@/lib/canvas/narration-canvas-projection";
import { mediaVersionAdoptBlock } from "@/lib/canvas/canvas-media-versions";
import { buildNarrationPrevisDraft } from "@/lib/canvas/narration-previs";
import { CanvasNodeType, type CanvasNodeData, type CanvasConnection } from "@/types/canvas";
import "./canvas-narration-panel.css";

type Props = {
    projectId: string;
    canvasId: string;
    episodeId?: string;
    loaded: boolean;
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
    selectedIds: Set<string>;
    setNodes: (update: CanvasNodeData[] | ((nodes: CanvasNodeData[]) => CanvasNodeData[])) => void;
    setConnections: (update: CanvasConnection[] | ((connections: CanvasConnection[]) => CanvasConnection[])) => void;
    onFocus: (ids: string[]) => void;
    onLocate: (id: string) => void;
    onOpenEditor: (nodeId: string, editor: "previs" | "timeline") => void;
};

export function CanvasNarrationPanel({ projectId, canvasId, episodeId, loaded, nodes, connections, selectedIds, setNodes, setConnections, onFocus, onLocate, onOpenEditor }: Props) {
    const [searchParams] = useSearchParams();
    const requestedAsset = searchParams.get("narrationAsset");
    const requestedShot = searchParams.get("narrationShot");
    const requestedEditor = searchParams.get("narrationEditor");
    const [entryError, setEntryError] = useState("");
    const [entryRetry, setEntryRetry] = useState(0);
    const userId = useUserStore((state) => state.user?.id);
    const { message } = App.useApp();
    const client = useQueryClient();
    const project = useQuery({ queryKey: ["narration", userId, "canvas-project", projectId], queryFn: ({ signal }) => getNarrationProject(projectId, signal), enabled: !!userId && !!projectId });
    const [selectedEpisode, setSelectedEpisode] = useState(episodeId || "");
    const currentEpisode = project.data?.episodes.find((episode) => episode.id === selectedEpisode)?.id || project.data?.episodes[0]?.id || "";
    useEffect(() => setSelectedEpisode(episodeId || ""), [episodeId, projectId]);
    const detail = useQuery({ queryKey: ["narration", userId, "episode", currentEpisode], queryFn: ({ signal }) => getNarrationEpisode(currentEpisode, signal), enabled: !!userId && !!currentEpisode });
    const [busy, setBusy] = useState(false);
    const [target, setTarget] = useState("");
    const [adoption, setAdoption] = useState<{ episodeId: string; label: string; request: Parameters<typeof adoptNarrationCanvas>[1] } | null>(null);
    const autoProjected = useRef("");
    const active = useRef({ canvasId, projectId, userId, currentEpisode });
    active.current = { canvasId, projectId, userId, currentEpisode };
    const live = useRef({ nodes, connections });
    live.current = { nodes, connections };
    const inFlight = useRef(false);
    const mounted = useRef(true);
    useEffect(() => {
        mounted.current = true;
        return () => {
            mounted.current = false;
        };
    }, []);
    const [collapsed, setCollapsed] = useState(false);

    const selected = nodes.find((node) => selectedIds.has(node.id) && (node.type === CanvasNodeType.Image || node.type === CanvasNodeType.Video));
    const resourceId = selected?.metadata?.storageKey?.startsWith("resource:") ? selected.metadata.storageKey.slice(9) : "";
    const adoptBlocked = mediaVersionAdoptBlock(selected);
    const valid = project.data?.project && (project.data.project as { canvasId?: string }).canvasId === canvasId;
    const targets =
        selected?.type === CanvasNodeType.Image
            ? detail.data?.assets.map((asset) => ({ value: `asset:${asset.id}`, label: asset.name }))
            : detail.data?.shots.map((shot, i) => ({ value: `shot:${shot.id}`, label: `镜头 ${i + 1} · ${(shot.endMs - shot.startMs) / 1000}s` }));

    useEffect(() => {
        const ref = selected?.metadata?.narrationRef || nodes.find((n) => n.id === selected?.parentId)?.metadata?.narrationRef;
        setTarget(
            ref?.episodeId === currentEpisode && ref.projectId === projectId && (ref.kind === "asset" || ref.kind === "shot" || (ref.kind === "group" && selected?.type === CanvasNodeType.Video))
                ? `${ref.kind === "group" ? "shot" : ref.kind}:${ref.targetId}`
                : "",
        );
    }, [selected?.id, currentEpisode]);

    async function projectEpisode(data: NarrationDetail, only?: NarrationProjectionTarget, sync?: "media" | "settings") {
        if (inFlight.current || !valid || !project.data) return false;
        inFlight.current = true;
        setBusy(true);
        const scope = active.current;
        const isCurrent = () => mounted.current && active.current.canvasId === scope.canvasId && active.current.projectId === scope.projectId && active.current.currentEpisode === scope.currentEpisode && useUserStore.getState().user?.id === scope.userId;
        try {
            const targets: NarrationProjectionTarget[] = only ? [only] : [...data.assets.map((a) => ({ kind: "asset" as const, id: a.id })), ...data.shots.map((s) => ({ kind: "shot" as const, id: s.id }))];
            const focusIds: string[] = [];
            const failures: string[] = [];
            for (const target of targets) {
                try {
                    const prepared = await prepareNarrationCanvas(data.episode.id, data.episode.revision, target.kind === "asset" ? "image" : "video", target.id);
                    if (!isCurrent()) return false;
                    const item = target.kind === "asset" ? data.assets.find((a) => a.id === target.id)! : data.shots.find((s) => s.id === target.id)!;
                    const assets = await ensureNarrationCanvasAssets(projectId, [
                        { resourceId: item.resourceId || "", title: target.id },
                        ...prepared.references.map((r) => ({ resourceId: r.storageKey.replace(/^resource:/, ""), title: r.name || "续接首帧" })),
                        ...(prepared.referenceAudios ?? []).map((r) => ({ resourceId: r.storageKey.replace(/^resource:/, ""), title: r.name })),
                    ]);
                    if (!isCurrent()) return false;
                    if (sync === "media" && !item.resourceId) throw new Error("制作台尚无可同步的素材");
                    let result = sync === "media" ? { ...live.current, focusIds: [] as string[] } : projectNarrationTarget({ project: project.data.project, data, target, prepared, assets, ...live.current, refreshReferences: sync === "settings" });
                    if (sync && selected) {
                        const current = result.nodes.find((n) => n.id === selected.id);
                        const block = mediaVersionAdoptBlock(current);
                        if (!current || block === "locked" || block === "loading") throw new Error("节点已锁定或正在生成、上传");
                        result = {
                            ...result,
                            nodes: result.nodes.map((n) => (n.id === selected.id ? syncNarrationNode(n, prepared, item.resourceId, assets.get(item.resourceId || ""), sync, narrationSourceSignature(project.data!.project, data, target)) : n)),
                        };
                    }
                    live.current = result;
                    setNodes(result.nodes);
                    setConnections(result.connections);
                    focusIds.push(...result.focusIds);
                } catch (error) {
                    failures.push(`${target.id}：${error instanceof Error ? error.message : "投送失败"}`);
                }
            }
            if (focusIds.length && !sync && isCurrent())
                requestAnimationFrame(() => {
                    if (isCurrent()) onFocus(focusIds);
                });
            if (failures.length) void message.warning(failures.join("；"));
            if (!targets.length) void message.info("本集尚无资产或分镜，请先在文案页生成方案");
            return failures.length === 0;
        } finally {
            inFlight.current = false;
            setBusy(false);
        }
    }
    useEffect(() => {
        const key = `${canvasId}:${episodeId}:${requestedAsset || ""}:${requestedShot || ""}:${requestedEditor || ""}`;
        if (!loaded || !valid || !detail.data || !episodeId || autoProjected.current === key) return;
        void projectEpisode(detail.data, requestedAsset ? { kind: "asset", id: requestedAsset } : requestedShot ? { kind: "shot", id: requestedShot } : undefined).then((ok) => {
            if (!ok) return;
            autoProjected.current = key;
            if (requestedShot && (requestedEditor === "previs" || requestedEditor === "timeline")) {
                try {
                    const data = detail.data!;
                    const shot = data.shots.find((item) => item.id === requestedShot);
                    const source = live.current.nodes.find(
                        (node) => node.metadata?.narrationRef?.kind === "shot" && node.metadata.narrationRef.targetId === requestedShot && node.metadata.narrationRef.episodeId === data.episode.id && !node.metadata.previsSceneId,
                    );
                    const canvas = useCanvasStore.getState().projects.find((item) => item.id === canvasId);
                    if (!shot || !source || !canvas || !project.data) throw new Error("镜头投送尚未完成，请重新打开精修入口");
                    const draft = buildNarrationPrevisDraft(data, shot, project.data.project.aspectRatio, source, live.current.nodes, canvas.previsScenes || [], live.current.connections);
                    if (!draft.existing) {
                        const nextNodes = [...live.current.nodes, draft.node];
                        const refs = new Set([...(draft.node.metadata?.referenceAssetNodeIds || []), draft.node.metadata?.videoStartFrameNodeId].filter(Boolean));
                        const nextConnections = [...live.current.connections, ...[...refs].map((id) => ({ id: crypto.randomUUID(), fromNodeId: id!, toNodeId: draft.node.id }))];
                        live.current = { nodes: nextNodes, connections: nextConnections };
                        setNodes(nextNodes);
                        setConnections(nextConnections);
                        useCanvasStore.getState().updateProject(canvasId, { previsScenes: [...(canvas.previsScenes || []), draft.scene] });
                        message.info("已带入本段镜头脚本与参考图；3D 布局从空场景开始，请安排站位与机位");
                    }
                    onOpenEditor(draft.node.id, requestedEditor);
                } catch (reason) {
                    setEntryError(reason instanceof Error ? reason.message : "打开精修失败");
                }
            }
        });
    }, [loaded, valid, detail.data?.episode.id, canvasId, episodeId, requestedAsset, requestedShot, requestedEditor, entryRetry]);

    function locateOrProject(target: NarrationProjectionTarget) {
        const found = nodes.find(
            (n) =>
                n.metadata?.narrationRef?.projectId === projectId && n.metadata.narrationRef.episodeId === currentEpisode && n.metadata.narrationRef.kind === (target.kind === "shot" ? "group" : "asset") && n.metadata.narrationRef.targetId === target.id,
        );
        if (found) onLocate(found.id);
        else if (detail.data) void projectEpisode(detail.data, target);
    }
    const isPlaced = (kind: "asset" | "group", id: string) =>
        nodes.some((n) => n.metadata?.narrationRef?.projectId === projectId && n.metadata.narrationRef.episodeId === currentEpisode && n.metadata.narrationRef.kind === kind && n.metadata.narrationRef.targetId === id);
    const selectedRef = selected?.metadata?.narrationRef;
    const syncTarget: NarrationProjectionTarget | undefined =
        selectedRef?.projectId === projectId && selectedRef.episodeId === currentEpisode && (selectedRef.kind === "asset" || selectedRef.kind === "shot") ? { kind: selectedRef.kind, id: selectedRef.targetId } : undefined;

    async function adopt() {
        if (!adoption || busy) return;
        const { request, episodeId: targetEpisode } = adoption;
        const current = nodes.find((node) => node.id === request.nodeId);
        if (current?.metadata?.storageKey !== `resource:${request.resourceId}` || mediaVersionAdoptBlock(current)) {
            void message.error("所选画布节点已变化，请重新确认采用");
            return;
        }
        setBusy(true);
        try {
            useCanvasStore.getState().updateProject(canvasId, { nodes });
            await saveRemoteUserDataNow(canvasId);
            if (useUserStore.getState().user?.id !== userId) throw new Error("账号已切换，请重新确认采用");
            const result = await adoptNarrationCanvas(targetEpisode, request);
            setNodes((items) =>
                items.map((node) =>
                    node.id === request.nodeId
                        ? { ...node, metadata: { ...node.metadata, narrationRef: { projectId, episodeId: targetEpisode, targetId: request.targetId, kind: request.kind, revision: result.episode.revision, resourceId: request.resourceId } } }
                        : node,
                ),
            );
            await client.invalidateQueries({ queryKey: ["narration", userId] });
            void message.success("已采用到文案解说制作台");
        } catch (error) {
            void message.error(error instanceof Error ? error.message : "采用失败");
        } finally {
            setBusy(false);
        }
    }

    if (collapsed)
        return (
            <aside className="canvas-narration-panel is-collapsed">
                <Button aria-label="展开文案解说侧栏" onClick={() => setCollapsed(false)}>
                    展开
                </Button>
            </aside>
        );
    return (
        <aside className="canvas-narration-panel" aria-label="文案解说精修" data-canvas-no-zoom data-canvas-wheel-scroll>
            <Button type="text" onClick={() => setCollapsed(true)}>
                收起侧栏
            </Button>
            <Link to={`/narration/${projectId}${currentEpisode ? `/episodes/${currentEpisode}` : ""}?stage=studio`}>
                <ArrowLeft size={14} />
                返回文案解说
            </Link>
            <h2>
                <Brush size={16} />
                {project.data?.project.name || "文案精修"}
            </h2>
            {(project.isLoading || detail.isLoading) && <Spin />}
            {entryError && (
                <p role="alert">
                    {entryError}
                    <Button
                        size="small"
                        disabled={busy}
                        onClick={() => {
                            setEntryError("");
                            autoProjected.current = "";
                            setEntryRetry((value) => value + 1);
                        }}
                    >
                        重试打开精修
                    </Button>
                </p>
            )}
            {(project.error || detail.error) && <p role="alert">{project.error?.message || detail.error?.message}</p>}
            {project.data && !valid && <p role="alert">此画布未关联到当前作品，请从文案解说的精修入口打开。</p>}
            <Select aria-label="精修集" value={currentEpisode || undefined} options={project.data?.episodes.map((episode, i) => ({ value: episode.id, label: `第 ${i + 1} 集 · ${episode.title}` }))} onChange={setSelectedEpisode} />
            <Button icon={<LocateFixed size={14} />} disabled={!valid || !detail.data || busy} loading={busy} onClick={() => detail.data && void projectEpisode(detail.data)}>
                投送／补齐本集
            </Button>
            <Button type="text" icon={<RefreshCw size={14} />} onClick={() => void detail.refetch()}>
                刷新制作台内容
            </Button>
            <section className="canvas-narration-list" aria-label="本集资产与镜头">
                <strong>资产</strong>
                {detail.data?.assets.map((asset) => (
                    <Button key={asset.id} type="text" disabled={busy} onClick={() => locateOrProject({ kind: "asset", id: asset.id })}>
                        {({ character: "角色", scene: "场景", prop: "道具" } as Record<string, string>)[asset.kind] || "资产"} · {asset.name} · {isPlaced("asset", asset.id) ? "定位" : "投送"}
                    </Button>
                ))}
                <strong>镜头</strong>
                {detail.data?.shots.map((shot, i) => (
                    <Button key={shot.id} type="text" disabled={busy} onClick={() => locateOrProject({ kind: "shot", id: shot.id })}>
                        镜头 {i + 1} · {(shot.endMs - shot.startMs) / 1000} 秒 · {isPlaced("group", shot.id) ? "定位" : "投送"}
                    </Button>
                ))}
            </section>
            {syncTarget && detail.data && project.data && (
                <div className="canvas-narration-adopt">
                    {(selectedRef?.sourceSignature !== narrationSourceSignature(project.data.project, detail.data, syncTarget) ||
                        selectedRef?.resourceId !== (syncTarget.kind === "asset" ? detail.data.assets.find((a) => a.id === syncTarget.id)?.resourceId : detail.data.shots.find((s) => s.id === syncTarget.id)?.resourceId)) && (
                        <p role="status">制作台内容有更新，可选择同步。</p>
                    )}
                    {(["media", "settings"] as const).map((mode) => (
                        <Popconfirm key={mode} title={mode === "media" ? "替换为制作台最新素材？旧素材保留在版本中。" : "替换当前提示词与生成设置？本地编辑将被覆盖。"} onConfirm={() => projectEpisode(detail.data!, syncTarget, mode)}>
                            <Button disabled={busy || adoptBlocked === "locked" || adoptBlocked === "loading"}>{mode === "media" ? "同步最新素材" : "同步提示词与设置"}</Button>
                        </Popconfirm>
                    ))}
                </div>
            )}
            <div className="canvas-narration-adopt">
                <strong>采用精修结果</strong>
                <p>{selected ? `已选：${selected.title}` : "在画布中选中一张图片或一段视频"}</p>
                <Select aria-label="采用到制作台目标" placeholder="选择采用目标" value={target || undefined} onChange={setTarget} options={targets} disabled={!valid || !resourceId || busy || detail.data?.needsReview} />
                {detail.data?.needsReview && <p role="alert">SRT 已更新，请先重新规划分镜。</p>}
                {adoptBlocked === "loading" && <p role="status">节点正在生成或上传，完成后可采用。</p>}
                <Popconfirm
                    title={`采用到${adoption?.label || "制作台"}？`}
                    description="将更新目标的已选素材，SRT 和镜头时间保持不变。"
                    onConfirm={adopt}
                    onOpenChange={(open) => {
                        if (!open) {
                            setAdoption(null);
                            return;
                        }
                        const [kind, targetId] = target.split(":");
                        if (!selected || !detail.data || !resourceId || (kind !== "asset" && kind !== "shot")) return;
                        setAdoption({
                            episodeId: detail.data.episode.id,
                            label: targets?.find((item) => item.value === target)?.label || targetId,
                            request: { revision: detail.data.episode.revision, expectedStateHash: detail.data.stateHash, canvasId, nodeId: selected.id, resourceId, kind, targetId },
                        });
                    }}
                >
                    <Button type="primary" disabled={!valid || !resourceId || !!adoptBlocked || !targets?.some((item) => item.value === target) || busy || detail.data?.needsReview}>
                        采用到制作台
                    </Button>
                </Popconfirm>
            </div>
        </aside>
    );
}
