import { CastVoicePreview, CharacterVoiceField, CharacterBatchVoiceDialog, type CharacterVoiceActions } from "@/components/assets/character-voice";
import { ProductionTakeList } from "@/components/production/take-list";
import { useRef, useState, type ReactNode } from "react";
import { App, Button, Checkbox, Input, Popconfirm, Select } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router";
import { Inbox, Link2, Play } from "lucide-react";
import { AppModal } from "@/components/ui/product/app-modal";
import { ProjectAssetWorkspace } from "@/components/assets/asset-workspace";
import { WorkspaceErrorState, WorkspaceLoadingState } from "@/components/layout/workspace-state";
import { AssetEditorField as Field } from "@/components/assets/asset-editor-field";
import { useUserStore } from "@/stores/use-user-store";
import { resourceFileUrl, uploadResourceFile } from "@/services/api/resources";
import {
    getNarrationAssets,
    getNarrationAssetStates,
    mutateNarrationAsset,
    mutateNarrationProjectAsset,
    generateNarrationAssets,
    rebuildNarrationAssetPrompt,
    type NarrationAsset,
    type NarrationAssetMutation,
    type NarrationAssetView,
    type NarrationDetail,
    type NarrationProject,
} from "@/services/api/narration";
import { openNarrationCanvasPath } from "@/services/narration-canvas";
import { useAssetBatch } from "./narration-asset-batch";
import NarrationAssets from "./narration-assets";
import NarrationAssetAudit from "./narration-asset-audit";
import { NarrationAssetImport, NarrationAssetLibraryPicker } from "./narration-asset-picker";
import { narrationImageGenerationBlocked } from "@/lib/narration/task-conflicts";

type Props = {
    project: NarrationProject;
    detail?: NarrationDetail;
    episode?: NarrationDetail["episode"];
    busy: boolean;
    generationBusy?: boolean;
    canGenerate: boolean;
    imageModelControl: ReactNode | ((asset: NarrationAsset) => ReactNode);
    planningControls: ReactNode;
};
export default function NarrationProjectAssets(props: Props) {
    const { project, detail } = props;
    const episode = props.episode ?? detail?.episode;
    const { message } = App.useApp();
    const userId = useUserStore((s) => s.user?.id);
    const client = useQueryClient();
    const navigate = useNavigate();
    const [params, setParams] = useSearchParams();
    const [editorDirty, setEditorDirty] = useState(false);
    const view = params.get("assets") === "episodes" ? "episodes" : "library";
    const setView = (value: "library" | "episodes") => {
        if (editorDirty) {
            void message.warning("当前设定有未保存的修改，请先保存或取消。");
            return;
        }
        if (flight.current) return;
        setParams(
            (current) => {
                const next = new URLSearchParams(current);
                next.delete("asset");
                if (value === "episodes") next.set("assets", value);
                else next.delete("assets");
                return next;
            },
            { replace: true },
        );
    };
    const [pending, setPending] = useState(false);
    const flight = useRef(false);
    const [error, setError] = useState("");
    const [creating, setCreating] = useState<NarrationAsset>();
    const [batchVoice, setBatchVoice] = useState(false);
    const [creatingLook, setCreatingLook] = useState(false);
    const [importing, setImporting] = useState(false);
    const [library, setLibrary] = useState<NarrationAsset>();
    const [preview, setPreview] = useState<{ resourceId: string; title: string }>();
    const [regenerate, setRegenerate] = useState(false);
    const [merging, setMerging] = useState<NarrationAsset>();
    const [mergeTarget, setMergeTarget] = useState("");
    const focusAssetId = params.get("asset") || "";
    function focusAsset(id: string) {
        setParams(
            (current) => {
                const next = new URLSearchParams(current);
                next.delete("assets");
                if (id) next.set("asset", id);
                else next.delete("asset");
                return next;
            },
            { replace: true },
        );
    }
    const batch = useAssetBatch(project.id, view === "library");
    const assetsKey = ["narration", userId, "assets", project.id];
    const query = useQuery({
        queryKey: assetsKey,
        queryFn: ({ signal }) => getNarrationAssets(project.id, signal),
        enabled: view === "library",
        staleTime: 10000,
        refetchInterval: ({ state }) => (state.data?.some((asset) => asset.status === "busy" || asset.status === "pending") ? false : 30000),
        refetchOnWindowFocus: true,
    });
    const assets = query.data || [];
    const activeIds = assets
        .filter((a) => a.status === "busy" || a.status === "pending")
        .map((a) => a.id)
        .sort();
    useQuery({
        queryKey: ["narration", userId, "asset-status", project.id, activeIds],
        enabled: view === "library" && activeIds.length > 0,
        refetchInterval: 2500,
        queryFn: async ({ signal }) => {
            const before = client.getQueryData<NarrationAssetView[]>(assetsKey);
            const updates = await getNarrationAssetStates(project.id, activeIds, signal);
            if (!signal.aborted && before) {
                const originals = new Map(before.map((row) => [row.id, row]));
                const byId = new Map(updates.map((row) => [row.id, row]));
                client.setQueryData<NarrationAssetView[]>(assetsKey, (rows) =>
                    rows?.flatMap((row) => {
                        if (originals.get(row.id) !== row || !activeIds.includes(row.id)) return [row];
                        const update = byId.get(row.id);
                        return update ? [{ ...row, ...update, usage: row.usage, episodeId: row.episodeId, error: update.error, taskId: update.taskId, canCancel: update.canCancel, writeFailed: update.writeFailed }] : [];
                    }),
                );
            }
            if (detail && updates.some((a) => a.status !== "busy" && a.status !== "pending" && detail.tasks.some((t) => t.kind === "image" && t.targetId === a.id && !t.applied && t.revision === detail.episode.revision))) {
                void client.invalidateQueries({ queryKey: ["narration", userId, "episode", detail.episode.id] });
            }
            return updates.length;
        },
    });
    const refresh = async () => {
        await Promise.all([
            client.invalidateQueries({ queryKey: assetsKey }),
            client.invalidateQueries({ queryKey: ["narration", userId, "project", project.id] }),
            ...(detail ? [client.invalidateQueries({ queryKey: ["narration", userId, "episode", detail.episode.id] })] : []),
        ]);
    };
    async function run(fn: () => Promise<void>, propagate = false, refreshAfter = true) {
        if (flight.current) {
            if (propagate) throw new Error("操作进行中，请稍后再试");
            return;
        }
        flight.current = true;
        setPending(true);
        setError("");
        try {
            await fn();
            if (refreshAfter) void refresh();
        } catch (e) {
            setError(e instanceof Error ? e.message : "操作失败");
            if (propagate) throw e;
        } finally {
            flight.current = false;
            setPending(false);
        }
    }
    async function mutate(action: NarrationAssetMutation["action"], asset: NarrationAsset, extra: Partial<NarrationAssetMutation> = {}) {
        if (!episode) {
            const updated = await mutateNarrationProjectAsset(project.id, { action, asset, ...extra });
            client.setQueryData(["narration", userId, "assets", project.id], updated);
            return { assets: updated };
        }
        const result = await mutateNarrationAsset(project.id, { action, episodeId: episode.id, asset, ...extra });
        client.setQueryData(["narration", userId, "episode", episode.id], result);
        if (result.assetOperation) {
            void message.info(`设定已保存，已提交 ${result.assetOperation.queued} 个镜头，失败 ${result.assetOperation.failed.length} 项`);
            if (result.assetOperation.failed.length) setError(result.assetOperation.failed.join("\n"));
        }
        return result;
    }
    const voiceActions: CharacterVoiceActions<NarrationAsset> = {
        source: "narration-character-voice",
        defaultInstructions: (asset) => "根据角色设定使用自然口语：" + (asset.description.trim() || asset.name),
        emptyLabel: "未指定声音样本",
        clearedLabel: "已清除角色声音",
        bind: (asset, selection) => setVoice(asset, selection),
        clear: (asset) => setVoice(asset, { clear: true }),
    };
    async function setVoice(asset: NarrationAsset, voice: NarrationAssetMutation["voice"]) {
        const updated = await mutateNarrationProjectAsset(project.id, { action: "voice", asset, voice });
        client.setQueryData(["narration", userId, "assets", project.id], updated);
        return { affectedSegments: 0 };
    }
    const imageBlocked = (id: string) => !episode || (detail ? narrationImageGenerationBlocked(detail, id, assets) : activeIds.includes(id));
    function acknowledge(id: string, receipt: { taskId?: string; canCancel?: boolean }) {
        void client.cancelQueries({ queryKey: assetsKey, exact: true });
        client.setQueryData<NarrationAssetView[]>(assetsKey, (rows) => rows?.map((row) => (id === row.id ? { ...row, status: "busy", error: undefined, canCancel: receipt.canCancel, taskId: receipt.taskId, writeFailed: false } : row)));
        void client.invalidateQueries({ queryKey: ["narration", userId, "project", project.id] });
    }
    const locked = props.busy || pending;
    const generationBusy = (props.generationBusy ?? props.busy) || pending;
    const mergeBlocked = locked || [merging?.id, mergeTarget].some((id) => assets.some((asset) => asset.id === id && (asset.status === "busy" || asset.status === "pending")));
    return (
        <>
            <ProjectAssetWorkspace value={view} onChange={setView}>
                {view === "episodes" ? (
                    <NarrationAssetAudit
                        projectId={project.id}
                        episodeId={episode?.id || ""}
                        onOpenAsset={focusAsset}
                        onOpenShot={(episodeId, shotId) => navigate(`/narration/${project.id}/episodes/${episodeId}?stage=studio&shot=${encodeURIComponent(shotId)}`)}
                    />
                ) : query.isLoading ? (
                    <WorkspaceLoadingState label="正在读取作品资产" rows={2} />
                ) : query.isError && !query.data ? (
                    <WorkspaceErrorState title="作品资产读取失败" description={query.error.message} onRetry={() => void query.refetch()} />
                ) : (
                    <NarrationAssets
                        {...props}
                        detail={detail}
                        episode={episode}
                        assets={assets}
                        project={project}
                        batch={batch}
                        busy={locked}
                        operationBusy={generationBusy}
                        generationBlocked={(asset) => generationBusy || imageBlocked(asset.id)}
                        characterRatio={project.settings.assets?.characterRatio}
                        focusAssetId={focusAssetId}
                        onFocus={focusAsset}
                        onDirtyChange={setEditorDirty}
                        voiceToolbar={
                            <Button disabled={!assets.some((a) => a.kind === "character" && !a.parentId)} icon={<Play size={15} />} onClick={() => setBatchVoice(true)}>
                                批量生成音色
                            </Button>
                        }
                        renderVoice={(asset, disabled) => <CharacterVoiceField cast={asset} disabled={disabled} actions={voiceActions} onChanged={() => void refresh()} />}
                        renderVoicePreview={(asset) => <CastVoicePreview resourceId={asset.voiceSampleResourceId} name={asset.name} />}
                        onSave={(a) =>
                            run(async () => {
                                await mutate("save", a, { regenerate });
                            }, true)
                        }
                        onUpload={(a, file) =>
                            run(async () => {
                                const resource = await uploadResourceFile(file, "image", { fileName: file.name, expectedUserId: userId });
                                await mutate("adopt", { ...a, resourceId: resource.id }, { regenerate });
                            }, true)
                        }
                        onGenerate={async (asset) => {
                            if (imageBlocked(asset.id)) throw new Error("当前资产有相关任务正在运行或回写，请稍后重试");
                            const episodeId = assets.find((row) => row.id === asset.id)?.episodeId;
                            const result = await generateNarrationAssets(project.id, { ids: [asset.id], mode: "regenerate", episodeId });
                            if (result.queued !== 1) {
                                void client.invalidateQueries({ queryKey: assetsKey, exact: true });
                                throw new Error(result.failed.join("\n") || "当前资产已跳过，请检查锁定和任务状态");
                            }
                            acknowledge(asset.id, result);
                        }}
                        onLock={(a, value) =>
                            run(async () => {
                                await mutate("save", { ...a, locked: value });
                            }, true)
                        }
                        onCreate={(kind, parentId) => {
                            setCreatingLook(kind === "look");
                            setCreating({ id: "", kind: kind === "look" ? "character" : kind, parentId, name: "", description: "", imagePrompt: "" });
                        }}
                        toolbar={
                            <>
                                <Button icon={<Link2 size={16} />} disabled={locked} onClick={() => setImporting(true)}>
                                    关联已有作品素材
                                </Button>
                                {assets.some((a) => a.status === "failed") ? (
                                    <Button icon={<Inbox size={16} />} onClick={() => navigate(`/narration/${project.id}?view=inbox`)}>
                                        查看失败原因 · {assets.filter((a) => a.status === "failed").length}
                                    </Button>
                                ) : null}
                            </>
                        }
                        onLibrary={setLibrary}
                        onRebuildPrompt={(a) => rebuildNarrationAssetPrompt(project.id, a).then((result) => result.imagePrompt)}
                        onOpenCanvas={
                            episode
                                ? (a) =>
                                      run(async () => {
                                          await mutate("link", a, { sourceProjectId: project.id, sourceAssetId: a.id });
                                          navigate(`${await openNarrationCanvasPath(project, episode.id)}&narrationAsset=${encodeURIComponent(a.id)}`);
                                      }, true)
                                : undefined
                        }
                        renderImpact={(a) => {
                            const view = assets.find((v) => v.id === a.id);
                            return (
                                <div className="drama-editor-impact">
                                    <Checkbox checked={regenerate} disabled={locked} onChange={(e) => setRegenerate(e.target.checked)}>
                                        让引用它的镜头视频重新生成（按模型计费）
                                    </Checkbox>
                                    <span>
                                        {new Set(view?.usage.map((u) => u.episodeId)).size} 集 · {view?.usage.length || 0} 个镜头
                                    </span>
                                </div>
                            );
                        }}
                        planningControls={
                            <>
                                {props.planningControls}
                                {error ? (
                                    <div className="narration-assets-error" role="alert">
                                        {error}
                                    </div>
                                ) : null}
                            </>
                        }
                        renderVersions={(a, dirty) => {
                            const disabled = locked || dirty;
                            const view = assets.find((item) => item.id === a.id);
                            const mediaBusy = view?.status === "busy" || view?.status === "pending";
                            return (
                                <ProductionTakeList
                                    takes={[...(a.versions || [])].reverse().map((v, index) => ({
                                        ...v,
                                        version: (a.versions?.length || 0) - index,
                                        current: v.resourceId === a.resourceId,
                                        sourceLabel: v.source,
                                        thumbnail: <img src={resourceFileUrl(v.resourceId)} alt={v.source} />,
                                    }))}
                                    limit={a.versions?.length || 6}
                                    empty={<span>暂无参考图版本</span>}
                                    onPreview={(v) => setPreview({ resourceId: v.resourceId, title: `${a.name} · ${v.source}` })}
                                    renderAction={(v) => (
                                        <Popconfirm
                                            title="恢复这个版本？"
                                            description="恢复后自动锁定，并标记受影响镜头。"
                                            onConfirm={() =>
                                                run(async () => {
                                                    await mutate("restore", a, { versionId: v.id });
                                                })
                                            }
                                        >
                                            <Button size="small" disabled={disabled || mediaBusy || v.current}>
                                                恢复
                                            </Button>
                                        </Popconfirm>
                                    )}
                                />
                            );
                        }}
                        renderExtras={(a, dirty) => {
                            const view = assets.find((v) => v.id === a.id);
                            const disabled = locked || dirty;
                            const mediaBusy = view?.status === "busy" || view?.status === "pending";
                            return (
                                <>
                                    {view?.error ? (
                                        <div className="narration-assets-error" role="alert">
                                            {view.error}
                                        </div>
                                    ) : null}
                                    <div className="narration-assets-usage">
                                        <strong>
                                            引用于 {new Set(view?.usage.map((u) => u.episodeId)).size} 集 · {view?.usage.length || 0} 个镜头
                                        </strong>
                                        {view?.usage.map((u) => (
                                            <Button
                                                type="link"
                                                key={`${u.episodeId}:${u.shotId}`}
                                                disabled={generationBusy || dirty}
                                                onClick={() => navigate(`/narration/${project.id}/episodes/${u.episodeId}?stage=studio&shot=${encodeURIComponent(u.shotId)}`)}
                                            >
                                                {u.episodeTitle} · {u.shotId}
                                                {u.stale ? " · 待更新" : ""}
                                            </Button>
                                        ))}
                                    </div>
                                    <div className="drama-editor-actions">
                                        <Popconfirm
                                            title={`删除「${a.name}」？`}
                                            description={a.parentId ? "引用这套造型的镜头将回到角色基础造型，已有视频标记为待更新。原媒体文件保留。" : "有镜头引用或所属造型时不能删除。原媒体文件保留。"}
                                            onConfirm={() =>
                                                run(async () => {
                                                    await mutate("delete", a, { regenerate });
                                                    focusAsset("");
                                                })
                                            }
                                        >
                                            <Button danger disabled={disabled || mediaBusy}>
                                                {a.parentId ? "删除造型" : "删除设定"}
                                            </Button>
                                        </Popconfirm>
                                    </div>
                                    <div className="narration-assets-versions">
                                        <Button
                                            disabled={disabled || a.locked || mediaBusy}
                                            onClick={() => {
                                                setMerging(a);
                                                setMergeTarget("");
                                            }}
                                        >
                                            合并重复资产
                                        </Button>
                                    </div>
                                </>
                            );
                        }}
                    />
                )}
            </ProjectAssetWorkspace>
            <AppModal
                title={creatingLook ? "新增角色造型" : "新增设定"}
                open={!!creating}
                confirmLoading={pending}
                onCancel={() => !pending && setCreating(undefined)}
                okButtonProps={{ disabled: !creating?.name.trim() || !creating?.description.trim() || (creatingLook && !creating.parentId) }}
                onOk={() =>
                    void run(async () => {
                        if (!creating) return;
                        const result = await mutate("create", { ...creating, lookName: creating.parentId ? creating.name : undefined });
                        focusAsset(result.assets.find((a) => !assets.some((v) => v.id === a.id))?.id || "");
                        setCreating(undefined);
                    })
                }
            >
                {creating ? (
                    <div className="narration-fields">
                        {creatingLook ? (
                            <Field label="所属角色">
                                <Select
                                    aria-label="所属角色"
                                    value={creating.parentId}
                                    options={assets.filter((a) => a.kind === "character" && !a.parentId).map((a) => ({ value: a.id, label: a.name }))}
                                    onChange={(parentId) => setCreating({ ...creating, parentId })}
                                />
                            </Field>
                        ) : (
                            <Field label="类型">
                                <Select
                                    value={creating.kind}
                                    options={[
                                        { value: "character", label: "角色" },
                                        { value: "prop", label: "道具" },
                                        { value: "scene", label: "场景" },
                                    ]}
                                    onChange={(kind) => setCreating({ ...creating, kind })}
                                />
                            </Field>
                        )}
                        <Field label="名称">
                            <Input aria-label="新设定名称" maxLength={120} value={creating.name} onChange={(e) => setCreating({ ...creating, name: e.target.value })} />
                        </Field>
                        {!creatingLook ? (
                            <Field label="创作分类">
                                <Input aria-label="新设定创作分类" maxLength={32} value={creating.category || ""} onChange={(e) => setCreating({ ...creating, category: e.target.value })} />
                            </Field>
                        ) : null}
                        {!creatingLook && creating.kind === "character" ? (
                            <Field label="别名与称呼">
                                <Select mode="tags" open={false} aria-label="新设定别名与称呼" value={creating.aliases || []} tokenSeparators={[",", "，", "、"]} onChange={(aliases) => setCreating({ ...creating, aliases })} />
                            </Field>
                        ) : null}
                        <Field label="外观描述">
                            <Input.TextArea value={creating.description} onChange={(e) => setCreating({ ...creating, description: e.target.value })} />
                        </Field>
                        <Field label="参考图生成提示词" hint="留空按外观、风格和参考图方案自动编排">
                            <Input.TextArea aria-label="新设定参考图提示词" maxLength={12000} value={creating.imagePrompt} autoSize={{ minRows: 3, maxRows: 8 }} onChange={(e) => setCreating({ ...creating, imagePrompt: e.target.value })} />
                        </Field>
                        {error ? <p role="alert">{error}</p> : null}
                    </div>
                ) : null}
            </AppModal>
            <AppModal
                title="合并重复资产"
                open={!!merging}
                confirmLoading={pending}
                okText="确认合并"
                okButtonProps={{ disabled: !mergeTarget || mergeBlocked }}
                onCancel={() => !pending && setMerging(undefined)}
                onOk={() =>
                    void run(async () => {
                        if (!merging || mergeBlocked) return;
                        await mutate("merge", merging, { targetAssetId: mergeTarget });
                        setMerging(undefined);
                        focusAsset(mergeTarget);
                    })
                }
            >
                <p>将「{merging?.name}」的所有镜头引用与所属造型转移到目标资产。采用目标设定及参考图，旧参考图保留在历史版本中；已有视频标记为待更新。</p>
                <Select
                    aria-label="合并到资产"
                    className="w-full"
                    value={mergeTarget || undefined}
                    placeholder="选择保留的资产"
                    options={assets.filter((a) => a.id !== merging?.id && a.kind === merging?.kind && (a.parentId || "") === (merging?.parentId || "")).map((a) => ({ value: a.id, label: a.name, disabled: a.status === "busy" || a.status === "pending" }))}
                    onChange={setMergeTarget}
                />
                {error ? <p role="alert">{error}</p> : null}
            </AppModal>
            <AppModal title={preview?.title || "参考图版本"} open={!!preview} onCancel={() => setPreview(undefined)} footer={null} width={1000}>
                {preview ? <img className="narration-assets-preview" src={resourceFileUrl(preview.resourceId)} alt={preview.title} /> : null}
            </AppModal>
            {batchVoice && <CharacterBatchVoiceDialog casts={assets} actions={voiceActions} onChanged={() => void refresh()} onClose={() => setBatchVoice(false)} />}
            {importing ? <NarrationAssetImport projectId={project.id} episodeId={episode?.id || ""} onClose={() => setImporting(false)} onChanged={refresh} /> : null}
            {library ? (
                <NarrationAssetLibraryPicker
                    asset={library}
                    onClose={() => setLibrary(undefined)}
                    onPick={async (resourceId) => {
                        await mutate("adopt", { ...library, resourceId }, { regenerate });
                        await refresh();
                    }}
                />
            ) : null}
        </>
    );
}
