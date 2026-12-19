import { narrationReferenceIds } from "@/lib/narration/segments";
import { ReferenceAssetCard, ReferencePreviewTile, ReferenceGroupHeader } from "@/components/assets/reference-board";
import { useRef, useState } from "react";
import { App, Button, Input, Select } from "antd";
import { Library, Upload, Search, RotateCcw } from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { SegmentedControl } from "@/components/ui/base/segmented-control";
import { CanvasImagePreview } from "@/components/canvas/canvas-image-preview";
import { AppDrawer } from "@/components/ui/product/app-drawer";
import { resourceFileUrl, uploadResourceFile } from "@/services/api/resources";
import { getNarrationProject, getNarrationAssets, mutateNarrationAsset, updateNarrationEpisode, type NarrationAsset, type NarrationDetail, type NarrationShot, type NarrationVideoPreparation } from "@/services/api/narration";
import { useUserStore } from "@/stores/use-user-store";
import { NarrationAssetLibraryPicker } from "./narration-asset-picker";
import "../projects/studio/asset-kind.css";

const labels: Record<string, string> = { character: "角色", scene: "环境", prop: "道具", image: "素材" };
export function NarrationSegmentAssets({
    detail,
    shot,
    prepared,
    disabled,
    dirty,
    onOpenAssets,
    onSave,
}: {
    detail: NarrationDetail;
    shot: NarrationShot;
    prepared?: NarrationVideoPreparation;
    disabled: boolean;
    dirty: boolean;
    onOpenAssets?: (assetId?: string) => void;
    onSave: (ids?: string[]) => Promise<void>;
}) {
    const [open, setOpen] = useState(false),
        [library, setLibrary] = useState(false),
        [pending, setPending] = useState(false);
    const [query, setQuery] = useState("");
    const [kind, setKind] = useState("all");
    const [source, setSource] = useState("episode");
    const [sourceEpisode, setSourceEpisode] = useState(detail.episode.id);
    const [preview, setPreview] = useState<{ resourceId: string; name: string }>();
    const [error, setError] = useState("");
    const [uploadDraft, setUploadDraft] = useState<{ resourceId: string; name: string }>();
    const input = useRef<HTMLInputElement>(null);
    const client = useQueryClient();
    const userId = useUserStore((s) => s.user?.id);
    const { message } = App.useApp();
    const selectedIds = narrationReferenceIds(shot);
    const assets = selectedIds.map((id) => detail.assets.find((a) => a.id === id)).filter((a) => !!a);
    const projectAssets = useQuery({ queryKey: ["narration", userId, "assets", detail.episode.projectId], queryFn: ({ signal }) => getNarrationAssets(detail.episode.projectId, signal), enabled: open && !!userId });
    const allAssets = [...new Map([...(Array.isArray(projectAssets.data) ? projectAssets.data : []), ...detail.assets].map((asset) => [asset.id, asset])).values()];
    const projectInfo = useQuery({
        queryKey: ["narration", userId, "asset-project-episodes", detail.episode.projectId],
        queryFn: ({ signal }) => getNarrationProject(detail.episode.projectId, signal),
        enabled: open && source === "episode-images" && !!userId,
    });
    const shown =
        source === "project"
            ? allAssets
            : source === "episode-images"
              ? (Array.isArray(projectAssets.data) ? projectAssets.data : []).filter((asset) => asset.resourceId && (asset.episodeId === sourceEpisode || asset.usage?.some((usage) => usage.episodeId === sourceEpisode)))
              : detail.assets;
    const assetKind = (asset: NarrationAsset) => (asset.category === "material" ? "image" : asset.kind);
    const activeKinds = [...new Set(assets.map(assetKind))];
    const groupOrder = [...activeKinds, ...Object.keys(labels).filter((kind) => !activeKinds.includes(kind))];
    const filtered = shown.filter((asset) => (kind === "all" || assetKind(asset) === kind) && [asset.name, asset.lookName, ...(asset.aliases || [])].join(" ").toLowerCase().includes(query.toLowerCase()));
    const busy = disabled || pending;
    async function save(ids?: string[]) {
        setPending(true);
        setError("");
        try {
            await onSave(ids);
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "保存失败");
        } finally {
            setPending(false);
        }
    }
    async function toggle(asset: NarrationAsset) {
        if (detail.assets.some((item) => item.id === asset.id)) return save(selectedIds.includes(asset.id) ? selectedIds.filter((id) => id !== asset.id) : [...selectedIds, asset.id]);
        setPending(true);
        setError("");
        try {
            const result = await mutateNarrationAsset(detail.episode.projectId, { action: "link", episodeId: detail.episode.id, asset, sourceProjectId: detail.episode.projectId, sourceAssetId: asset.id });
            const linked = result.assets.find((item) => item.id === asset.id || item.sourceAssetId === asset.id);
            if (!linked) throw new Error("关联资产未返回，请刷新重试");
            await updateNarrationEpisode(detail.episode.id, {
                revision: result.episode.revision,
                expectedStateHash: result.stateHash,
                shots: result.shots.map((item) => (item.id === shot.id ? { ...item, referenceAssetIds: [...new Set([...narrationReferenceIds(item), linked.id])] } : item)),
            });
            void Promise.all([
                client.invalidateQueries({ queryKey: ["narration", userId, "episode", detail.episode.id] }),
                client.invalidateQueries({ queryKey: ["narration", userId, "project", detail.episode.projectId] }),
                client.invalidateQueries({ queryKey: ["narration", userId, "queue", detail.episode.projectId] }),
                client.invalidateQueries({ queryKey: ["narration", userId, "assets", detail.episode.projectId] }),
            ]);
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "关联失败");
        } finally {
            setPending(false);
        }
    }
    function omittedReason(asset: NarrationAsset) {
        if (!asset.resourceId) return "暂无参考图";
        if (!prepared) return "待计算";
        if (prepared.config.narrationFirstFramePending) return "等待上一段尾帧";
        if (prepared.config.narrationOperation === "text_to_video") return "仅使用文字描述";
        if (prepared.config.narrationOperation === "image_to_video") return "仅发送续接首帧";
        return "超出发送上限";
    }
    const card = (asset: NarrationAsset, _index: number, ordered = false) => {
        const group = assets.filter((item) => assetKind(item) === assetKind(asset));
        const index = group.findIndex((item) => item.id === asset.id);
        const move = (direction: number) => {
            const ids = [...selectedIds];
            const left = ids.indexOf(asset.id),
                right = ids.indexOf(group[index + direction].id);
            [ids[left], ids[right]] = [ids[right], ids[left]];
            void save(ids);
        };
        return (
            <ReferenceAssetCard
                key={asset.id}
                name={`${asset.name}${asset.lookName ? ` · ${asset.lookName}` : ""}`}
                kind={labels[assetKind(asset)]}
                assetKind={assetKind(asset)}
                resourceId={asset.resourceId}
                media={asset.resourceId ? <img src={resourceFileUrl(asset.resourceId)} alt={asset.name} /> : <span>暂无{labels[assetKind(asset)]}图片</span>}
                checked={selectedIds.includes(asset.id)}
                disabled={busy || dirty}
                openDisabled={dirty || pending}
                note={prepared?.references.some((ref) => ref.id === asset.id) ? "随请求发送" : selectedIds.includes(asset.id) ? omittedReason(asset) : "未选用参考图"}
                onToggle={() => void toggle(asset)}
                onOpen={onOpenAssets ? () => onOpenAssets(asset.id) : undefined}
                onPreview={setPreview}
                moveLabels={["上移", "下移"]}
                onRaise={ordered && index > 0 ? () => move(-1) : undefined}
                onLower={ordered && index >= 0 && index < group.length - 1 ? () => move(1) : undefined}
            />
        );
    };
    const frame = prepared?.references.find((ref) => ref.id === "continuation");
    async function add(resourceId: string, name = `参考素材 ${assets.length + 1}`) {
        if (assets.some((asset) => asset.resourceId === resourceId)) {
            message.info("本段已添加这张参考图");
            return;
        }
        const created = await mutateNarrationAsset(detail.episode.projectId, { action: "create", episodeId: detail.episode.id, asset: { id: "", kind: "prop", name, category: "material", description: "参考图片", imagePrompt: "参考图片" } });
        const asset = created.assets.find((item) => !detail.assets.some((old) => old.id === item.id));
        if (!asset) throw new Error("未找到新增素材，请刷新项目资产窗口");
        const id = asset.id;
        const result = await mutateNarrationAsset(detail.episode.projectId, { action: "save", episodeId: detail.episode.id, asset: { ...asset, resourceId } });
        await updateNarrationEpisode(detail.episode.id, {
            revision: result.episode.revision,
            expectedStateHash: result.stateHash,
            shots: result.shots.map((item) => (item.id === shot.id ? { ...item, referenceAssetIds: [...narrationReferenceIds(item), id] } : item)),
        });
        void Promise.all([
            client.invalidateQueries({ queryKey: ["narration", userId, "episode", detail.episode.id] }),
            client.invalidateQueries({ queryKey: ["narration", userId, "project", detail.episode.projectId] }),
            client.invalidateQueries({ queryKey: ["narration", userId, "queue", detail.episode.projectId] }),
            client.invalidateQueries({ queryKey: ["narration", userId, "assets", detail.episode.projectId] }),
        ]);
    }
    return (
        <section className="drama-sdx-section narration-segment-assets" aria-label="本段参考资产">
            <div className="drama-sdx-section-head">
                <strong>本段资产</strong>
                <span className="drama-sdx-count">
                    {assets.length} 项 · 随请求发送 {prepared ? prepared.references.length : "—"} 张
                </span>
                <small>
                    {dirty ? "调整未保存" : shot.referenceAssetIds ? "手动指定" : "按镜头自动取"}
                    {Number(prepared?.config.narrationReferenceCapacity) > 0 ? ` · 本段最多发送 ${prepared?.config.narrationReferenceCapacity} 张` : ""}
                    {Number(prepared?.config.narrationModelMaxImages) > 0 ? ` · 模型上限 ${prepared?.config.narrationModelMaxImages} 张（含首帧）` : ""}
                </small>
                {shot.referenceAssetIds !== undefined && (
                    <Button size="small" type="text" icon={<RotateCcw size={14} />} disabled={busy || dirty} onClick={() => void save(undefined)}>
                        恢复自动参考
                    </Button>
                )}
            </div>
            <div className="drama-sdx-assets-foot">
                <Button size="small" icon={<Library size={14} />} aria-expanded={open} onClick={() => setOpen(true)}>
                    项目资产窗口
                </Button>
                <Button size="small" icon={<Library size={14} />} disabled={disabled || dirty || pending} onClick={() => setLibrary(true)}>
                    从素材库导入
                </Button>
                <Button size="small" icon={<Upload size={14} />} disabled={disabled || dirty || pending} loading={pending} onClick={() => input.current?.click()}>
                    上传图片
                </Button>
                <Button size="small" type="text" disabled={dirty || pending} onClick={() => onOpenAssets?.()}>
                    按集核查
                </Button>
            </div>
            {error && (
                <p role="alert" className="drama-sg-note is-error">
                    {error}
                </p>
            )}
            {uploadDraft && !pending && (
                <div className="drama-sdx-assets-foot" role="status">
                    <span>「{uploadDraft.name}」尚未添加到本段</span>
                    <Button
                        size="small"
                        onClick={async () => {
                            setPending(true);
                            try {
                                await add(uploadDraft.resourceId, uploadDraft.name);
                                setUploadDraft(undefined);
                            } catch (reason) {
                                setError(reason instanceof Error ? reason.message : "添加失败");
                            } finally {
                                setPending(false);
                            }
                        }}
                    >
                        重试添加
                    </Button>
                    <Button size="small" type="text" onClick={() => setUploadDraft(undefined)}>
                        取消添加
                    </Button>
                </div>
            )}
            {assets.length ? (
                <div className="drama-reference-strip" aria-label="本段资产预览">
                    {assets.map((asset) => {
                        const index = prepared?.references.findIndex((ref) => ref.id === asset.id) ?? -1;
                        return (
                            <ReferencePreviewTile
                                key={asset.id}
                                name={asset.name}
                                kind={assetKind(asset)}
                                kindLabel={labels[assetKind(asset)]}
                                media={asset.resourceId ? <img src={resourceFileUrl(asset.resourceId)} alt={asset.name} /> : <Library size={20} />}
                                ariaLabel={`放大查看${asset.name}`}
                                onPreview={asset.resourceId ? () => setPreview({ resourceId: asset.resourceId!, name: asset.name }) : undefined}
                                label={index >= 0 ? `参考图 ${index + 1}` : undefined}
                                note={index < 0 ? omittedReason(asset) : undefined}
                            />
                        );
                    })}
                </div>
            ) : (
                <p className="drama-sdx-hint">本段尚未选择参考资产。打开项目资产窗口，或导入已有图片。</p>
            )}
            <div className="drama-sdx-frame-note">
                {frame && (
                    <button type="button" aria-label="预览上一段尾帧" onClick={() => setPreview({ resourceId: frame.storageKey.replace(/^resource:/, ""), name: "上一段尾帧" })}>
                        <img src={resourceFileUrl(frame.storageKey.replace(/^resource:/, ""))} alt="上一段尾帧" />
                    </button>
                )}
                <span>
                    {prepared?.config.narrationFirstFramePending
                        ? "等待上一同场景段视频生成"
                        : frame
                          ? prepared?.config.narrationContinuity === "reframe"
                              ? "空间参考：前镜尾帧，按本段构图起拍"
                              : "首帧：上一同场景段尾帧"
                          : detail.shots[0]?.id === shot.id
                            ? "开场段：无首帧，按提示词与参考图生成"
                            : "本段独立生成，按提示词与参考图起幅"}
                </span>
            </div>
            <details className="drama-reference-settings">
                <summary>参考顺序与角色音色</summary>
                <p className="drama-sdx-hint">{String(prepared?.config.videoGenerateAudio) === "true" ? "角色对白与现场声随视频生成。" : ""}解说配音在成片中导入。</p>
                {groupOrder.map((key) => {
                    const label = labels[key];
                    const groupIndex = activeKinds.indexOf(key);
                    const moveGroup = (direction: number) => {
                        const groups = [...activeKinds];
                        [groups[groupIndex], groups[groupIndex + direction]] = [groups[groupIndex + direction], groups[groupIndex]];
                        void save(groups.flatMap((kind) => assets.filter((asset) => assetKind(asset) === kind).map((asset) => asset.id)));
                    };
                    return (
                        <section key={key} className="drama-sdx-asset-group" aria-label={`${label}参考`}>
                            <ReferenceGroupHeader
                                kind={key}
                                label={label}
                                count={assets.filter((asset) => assetKind(asset) === key).length}
                                disabled={busy || dirty}
                                onRaise={groupIndex > 0 ? () => moveGroup(-1) : undefined}
                                onLower={groupIndex >= 0 && groupIndex < activeKinds.length - 1 ? () => moveGroup(1) : undefined}
                            />
                            {assets.map((asset, index) => (assetKind(asset) === key ? card(asset, index, true) : null))}
                        </section>
                    );
                })}
            </details>
            <AppDrawer
                open={open}
                onClose={() => setOpen(false)}
                title="项目资产 · 选择本段参考"
                size="min(1040px, 100vw)"
                rootClassName="drama-root drama-asset-drawer"
                extra={
                    <Button
                        disabled={dirty || pending}
                        onClick={() => {
                            setOpen(false);
                            onOpenAssets?.();
                        }}
                    >
                        按集核查
                    </Button>
                }
            >
                <div className="drama-root drama-sdx-asset-menu" aria-label="搜索参考资产">
                    <Input allowClear value={query} prefix={<Search size={14} />} placeholder="搜索人物、别名、造型、场景或道具" aria-label="搜索资产" onChange={(event) => setQuery(event.target.value)} />
                    <SegmentedControl<string>
                        ariaLabel="资产分类"
                        value={kind}
                        onChange={setKind}
                        options={[
                            { value: "all", label: `全部 ${shown.length}` },
                            ...Object.entries(labels).map(([value, label]) => ({
                                value,
                                label: (
                                    <>
                                        <span className="drama-asset-kind" data-asset-kind={value}>
                                            {label}
                                        </span>
                                        <span className="app-segmented-count">{shown.filter((asset) => assetKind(asset) === value).length}</span>
                                    </>
                                ),
                            })),
                        ]}
                    />
                    {projectAssets.error && (
                        <p role="alert" className="drama-sg-note is-error">
                            {projectAssets.error.message}
                            <Button size="small" onClick={() => void projectAssets.refetch()}>
                                重试
                            </Button>
                        </p>
                    )}
                    {source === "episode-images" && (
                        <Select aria-label="参考图片来源分集" value={sourceEpisode} options={projectInfo.data?.episodes?.map((episode) => ({ value: episode.id, label: episode.title }))} onChange={setSourceEpisode} loading={projectInfo.isFetching} />
                    )}
                    {projectInfo.error && (
                        <p role="alert" className="drama-sg-note is-error">
                            {projectInfo.error.message}
                            <Button size="small" onClick={() => void projectInfo.refetch()}>
                                重试
                            </Button>
                        </p>
                    )}
                    <div className="drama-sdx-asset-menu-results">
                        {filtered.map((asset, index) => card(asset, index))}
                        {!filtered.length && <p className="drama-sdx-hint">没有匹配的资产，请更换关键词或从素材库添加。</p>}
                    </div>
                    {error && (
                        <p role="alert" className="drama-sg-note is-error">
                            {error}
                        </p>
                    )}
                    <div className="drama-sdx-assets-foot">
                        <small>已添加 {assets.length} 项 · 点击卡片按钮添加或移除</small>
                        <Button size="small" onClick={() => setSource("project")} aria-pressed={source === "project"}>
                            从本项目导入
                        </Button>
                        <Button size="small" onClick={() => setSource("episode-images")} aria-pressed={source === "episode-images"}>
                            从分集图片导入
                        </Button>
                        <Button size="small" disabled={busy || dirty} onClick={() => setLibrary(true)}>
                            从素材库导入
                        </Button>
                        <Button size="small" disabled={busy || dirty} onClick={() => input.current?.click()}>
                            上传参考图
                        </Button>
                    </div>
                </div>
            </AppDrawer>
            {preview && <CanvasImagePreview storageKey={`resource:${preview.resourceId}`} alt={preview.name} onClose={() => setPreview(undefined)} />}
            {library && (
                <NarrationAssetLibraryPicker
                    asset={{ id: "", kind: "prop", name: "本段素材", description: "", imagePrompt: "" }}
                    onClose={() => setLibrary(false)}
                    onPick={async (resourceId) => {
                        setPending(true);
                        try {
                            await add(resourceId);
                        } finally {
                            setPending(false);
                        }
                    }}
                />
            )}
            <input
                ref={input}
                type="file"
                accept="image/*"
                hidden
                onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    if (!file) return;
                    if (!file.type.startsWith("image/") || file.size > 20 * 1024 * 1024) {
                        message.error("请选择不超过 20 MB 的图片");
                        return;
                    }
                    setPending(true);
                    void uploadResourceFile(file, "image", { fileName: file.name, expectedUserId: userId })
                        .then(async (resource) => {
                            const name = file.name.replace(/\.[^.]+$/, "");
                            setUploadDraft({ resourceId: resource.id, name });
                            await add(resource.id, name);
                            setUploadDraft(undefined);
                        })
                        .catch((error) => message.error(error.message))
                        .finally(() => setPending(false));
                }}
            />
        </section>
    );
}
