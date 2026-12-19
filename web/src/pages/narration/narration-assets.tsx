import { AssetEditorDialog, AssetEditorLayout } from "@/components/assets/asset-editor-dialog";
import { CastCategoryInput, castCategories } from "../projects/studio/cast-category";
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { App, Checkbox, Button, Input, Popconfirm, Popover, Select, Switch } from "antd";
import { AlertCircle, Brush, FolderOpen, Gem, ImageIcon, Lock, MapPinned, Maximize2, Pencil, Plus, RefreshCw, SlidersHorizontal, Search, Shirt, Upload, UserRound } from "lucide-react";
import { AssetWorkspaceHeader, AssetCard, AssetLookSwitcher, AssetLookList, AssetLookRow } from "@/components/assets/asset-workspace";
import { AssetImageFields } from "@/components/assets/asset-image-fields";
import { AppModal } from "@/components/ui/product/app-modal";
import { AssetEditorField as Field } from "@/components/assets/asset-editor-field";
import { WorkspaceState, WorkspaceNoResultsState } from "@/components/layout/workspace-state";
import { resourceFileUrl } from "@/services/api/resources";
import { NarrationBatchBar, type useAssetBatch } from "./narration-asset-batch";
import type { NarrationProject, NarrationAsset, NarrationAssetView, NarrationDetail } from "@/services/api/narration";
import { narrationAssetStatus } from "@/lib/narration/asset-status";
import { composeDramaStyleId, DEFAULT_DRAMA_STYLE_ID, DRAMA_STYLES, DRAMA_STYLE_FORMS, DRAMA_STYLE_THEMES, findDramaStyle } from "@/lib/drama/drama-styles";
import { StyleCompositionPicker } from "../projects/style-picker";
import "./narration-assets.css";

type Props = {
    project?: NarrationProject;
    batch?: ReturnType<typeof useAssetBatch>;
    detail?: NarrationDetail;
    episode?: NarrationDetail["episode"];
    busy: boolean;
    operationBusy?: boolean;
    generationBlocked?: (asset: NarrationAsset) => boolean;
    canGenerate: boolean;
    imageModelControl: ReactNode | ((asset: NarrationAsset) => ReactNode);
    planningControls?: ReactNode;
    toolbar?: ReactNode;
    assets?: NarrationAssetView[];
    characterRatio?: string;
    focusAssetId?: string;
    onFocus?: (id: string) => void;
    renderVersions?: (asset: NarrationAsset, dirty: boolean) => ReactNode;
    renderVoice?: (asset: NarrationAsset, disabled: boolean) => ReactNode;
    renderVoicePreview?: (asset: NarrationAsset) => ReactNode;
    voiceToolbar?: ReactNode;
    onCreate?: (kind: string, parentId?: string) => void;
    onLock?: (asset: NarrationAsset, locked: boolean) => Promise<void>;
    renderExtras?: (asset: NarrationAsset, dirty: boolean) => ReactNode;
    renderImpact?: (asset: NarrationAsset, dirty: boolean) => ReactNode;
    onLibrary?: (asset: NarrationAsset) => void;
    onOpenCanvas?: (asset: NarrationAsset) => Promise<void>;
    onRebuildPrompt?: (asset: NarrationAsset) => Promise<string>;
    onDirtyChange?: (dirty: boolean) => void;
    onSave: (asset: NarrationAsset, revision: number) => Promise<void>;
    onUpload: (asset: NarrationAsset, file: File, revision: number) => Promise<void>;
    onGenerate: (asset: NarrationAsset, revision: number) => Promise<void>;
};
const kinds = [
    { id: "character", label: "角色", icon: UserRound, description: "外貌描述" },
    { id: "look", label: "造型", icon: Shirt, description: "外貌描述" },
    { id: "prop", label: "道具", icon: Gem, description: "外形描述" },
    { id: "scene", label: "场景", icon: MapPinned, description: "环境描述" },
];
const statusLabels = { draft: "未生成", busy: "生成中", failed: "生成失败", pending: "正在保存结果", ready: "已就绪" };
const imageStyles = [...DRAMA_STYLE_FORMS.flatMap((form) => DRAMA_STYLE_THEMES.map((theme) => findDramaStyle(composeDramaStyleId(form.id, theme.id))!)), ...DRAMA_STYLES];

function AssetImage({ asset }: { asset: NarrationAsset }) {
    const [failed, setFailed] = useState(false);
    useEffect(() => setFailed(false), [asset.resourceId]);
    const Icon = kinds.find((kind) => kind.id === asset.kind)?.icon || ImageIcon;
    return asset.resourceId && !failed ? (
        <img src={resourceFileUrl(asset.resourceId)} alt={`${asset.name}参考图`} loading="lazy" onError={() => setFailed(true)} />
    ) : (
        <span className="narration-assets-placeholder">
            <Icon size={30} />
            <span>{failed ? "参考图加载失败" : "暂无参考图"}</span>
        </span>
    );
}

export default function NarrationAssets({
    project,
    batch,
    detail,
    episode = detail?.episode,
    busy,
    operationBusy = busy,
    generationBlocked,
    canGenerate,
    imageModelControl,
    planningControls,
    toolbar,
    onSave,
    onUpload,
    onGenerate,
    assets,
    characterRatio = "16:9",
    onCreate,
    onLock,
    renderExtras,
    renderImpact,
    onLibrary,
    onOpenCanvas,
    onRebuildPrompt,
    onDirtyChange,
    focusAssetId,
    onFocus,
    renderVersions,
    renderVoice,
    renderVoicePreview,
    voiceToolbar,
}: Props) {
    const { message, modal } = App.useApp();
    const [kind, setKind] = useState("character");
    const [filter, setFilter] = useState("all");
    const [search, setSearch] = useState("");
    const [category, setCategory] = useState<string>();
    const [scope, setScope] = useState("project");
    const [localFocus, setLocalFocus] = useState(focusAssetId || "");
    const focusedId = onFocus ? focusAssetId : localFocus;
    const setFocusedId = onFocus || setLocalFocus;
    const [previewing, setPreviewing] = useState(false);
    const [pending, setPending] = useState<"save" | "upload" | "generate" | "prompt" | "canvas" | null>(null);
    const [error, setError] = useState("");
    const [draft, setDraft] = useState<{ asset: NarrationAsset; original: NarrationAsset; revision: number } | null>(null);
    const dirty = !!draft && JSON.stringify(draft.asset) !== JSON.stringify(draft.original);
    useEffect(() => onDirtyChange?.(dirty), [dirty, onDirtyChange]);
    useEffect(() => () => onDirtyChange?.(false), [onDirtyChange]);
    const fileInput = useRef<HTMLInputElement>(null);
    const inProgress = useRef(false);
    const catalogue = assets || detail?.assets || [];
    const revision = episode?.revision || 0;
    const assetsById = new Map(catalogue.map((asset) => [asset.id, asset]));
    const looksByParent = new Map<string, NarrationAsset[]>();
    for (const asset of catalogue) {
        if (!asset.parentId) continue;
        const looks = looksByParent.get(asset.parentId);
        if (looks) looks.push(asset);
        else looksByParent.set(asset.parentId, [asset]);
    }
    const selected = assetsById.get(focusedId || "");
    useEffect(() => {
        if (selected) setKind(selected.parentId ? "look" : selected.kind);
        setError("");
        setPreviewing(false);
    }, [selected?.id]);
    const viewById = new Map(assets?.map((asset) => [asset.id, asset]));

    const statuses = new Map(catalogue.map((asset) => [asset.id, batch?.pending.has(asset.id) ? "busy" : viewById.get(asset.id)?.status || (detail ? narrationAssetStatus(detail, asset) : asset.resourceId ? "ready" : "draft")]));
    const categoryOf = (asset: NarrationAsset) => (asset.parentId ? assetsById.get(asset.parentId)?.category : asset.category) || "";
    const inKind = (asset: NarrationAsset) => (kind === "look" ? !!asset.parentId : asset.kind === kind && !asset.parentId);
    const ofKind = catalogue.filter((asset) => inKind(asset) && (category === undefined || categoryOf(asset) === category) && (scope === "project" || viewById.get(asset.id)?.usage.some((u) => u.episodeId === episode?.id)));
    const ratio = (asset: NarrationAsset) => (asset.kind === "character" ? characterRatio.replace(":", " / ") : "16 / 9");
    const ratioStyle = (asset: NarrationAsset) => ({ "--drama-cast-ratio": ratio(asset) }) as CSSProperties;
    const [ratioWidth, ratioHeight] = (kind === "character" || kind === "look" ? characterRatio : "16:9").split(":").map(Number);
    const orientation = ratioWidth > ratioHeight ? "is-wide" : ratioWidth < ratioHeight ? "is-tall" : "is-square";
    const categories = castCategories(kind === "look" ? "character" : (kind as "character" | "scene" | "prop"), catalogue);
    const filters = [
        { id: "all", label: "全部", count: ofKind.length },
        { id: "failed", label: "失败", count: ofKind.filter((asset) => statuses.get(asset.id) === "failed").length },
        { id: "busy", label: "生成中", count: ofKind.filter((asset) => statuses.get(asset.id) === "busy" || statuses.get(asset.id) === "pending").length },
        { id: "locked", label: "已锁定", count: ofKind.filter((asset) => asset.locked).length },
    ];
    const visible = ofKind.filter(
        (asset) =>
            (filter === "all" || (filter === "locked" ? asset.locked : statuses.get(asset.id) === filter || (filter === "busy" && statuses.get(asset.id) === "pending"))) &&
            `${asset.name} ${asset.description} ${(asset.aliases || []).join(" ")}`.toLocaleLowerCase().includes(search.trim().toLocaleLowerCase()),
    );
    const active = selected || (dirty && focusedId === draft?.asset.id ? draft?.original : undefined);
    const locked = busy || pending !== null || (active ? ["busy", "pending"].includes(statuses.get(active.id) || "") : false);
    const generationLocked = generationBlocked && active && !dirty ? generationBlocked(active) || pending !== null || ["busy", "pending"].includes(statuses.get(active.id) || "") : locked;
    const currentDraftAsset = assetsById.get(draft?.asset.id || "");
    const stale =
        !!draft && (!currentDraftAsset || (draft.original.version !== undefined ? currentDraftAsset.version !== draft.original.version : dirty && (draft.revision !== revision || JSON.stringify(currentDraftAsset) !== JSON.stringify(draft.original))));
    const activeStatus = active ? statuses.get(active.id) || (active.resourceId ? "ready" : "draft") : undefined;
    const activeKind = kinds.find((item) => item.id === (active?.parentId ? "look" : active?.kind));
    const parent = assetsById.get(active?.parentId || "");
    const parentReady = !active?.parentId || (!!parent?.resourceId && statuses.get(parent.id) === "ready");
    const looks = looksByParent.get(active?.id || "") || [];
    const selectedStyle = imageStyles.find((style) => style.prompt === draft?.asset.imageStyle);

    useEffect(() => {
        if (!dirty) {
            setDraft(active ? { asset: { ...active }, original: { ...active }, revision } : null);
        }
    }, [active?.id, active?.version, active?.name, active?.description, active?.imagePrompt, active?.resourceId, revision, dirty]);

    function canSwitch() {
        if (pending !== null) return false;
        if (dirty) {
            void message.warning("当前设定有未保存的修改，请先保存或取消。");
            return false;
        }
        return true;
    }
    function selectAsset(asset: NarrationAsset) {
        if (active?.id !== asset.id && !canSwitch()) return;
        setFocusedId(asset.id);
        if (active?.id !== asset.id) setDraft({ asset: { ...asset }, original: { ...asset }, revision });

        setError("");
    }
    function closeEditor() {
        if (pending || inProgress.current) return;
        const close = () => {
            setFocusedId("");
            setDraft(null);
            setError("");
            setPreviewing(false);
        };
        if (dirty) modal.confirm({ title: "放弃未保存的设定修改？", okText: "放弃修改", cancelText: "继续编辑", onOk: close });
        else close();
    }
    function reloadDraft() {
        const latest = assetsById.get(active?.id || "");
        setFocusedId(latest?.id || "");
        setDraft(latest ? { asset: { ...latest }, original: { ...latest }, revision } : null);
        setError("");
    }
    async function mutate(operation: "save" | "upload" | "generate", file?: File) {
        if (!draft || (operation === "generate" ? generationLocked : locked) || inProgress.current) return;
        if (operation !== "save" && dirty) {
            if (operation === "upload") {
                void message.warning("请先保存设定，再上传参考图。");
                return;
            }
        }
        inProgress.current = true;
        setPending(operation);
        setError("");
        try {
            const asset = { ...draft.asset, name: draft.asset.name.trim() };
            if (operation === "save") {
                await onSave(asset, draft.revision);
                setDraft({ asset, original: { ...asset }, revision: draft.revision });
                void message.success("设定已保存");
            } else if (operation === "upload" && file) {
                await onUpload(asset, file, draft.revision);
                void message.success("参考图已上传");
            } else if (operation === "generate") {
                if (dirty) {
                    await onSave(asset, draft.revision);
                    setDraft({ asset, original: { ...asset }, revision: draft.revision });
                }
                await onGenerate(asset, draft.revision);
                void message.success("参考图生成任务已提交");
            }
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "操作失败，请重试");
        } finally {
            inProgress.current = false;
            setPending(null);
        }
    }

    return (
        <div className="drama-view drama-cast-layout narration-assets">
            <section className="drama-view-main narration-assets-main" aria-label="作品资产">
                <AssetWorkspaceHeader
                    tabs={kinds.map((item) => ({ ...item, count: catalogue.filter((asset) => (item.id === "look" ? !!asset.parentId : asset.kind === item.id && !asset.parentId)).length }))}
                    kind={kind}
                    onKind={(value) => {
                        if (value === kind || !canSwitch()) return;
                        setKind(value);
                        setCategory(undefined);
                        setFilter("all");
                        setFocusedId("");
                        setDraft(null);
                        setError("");
                    }}
                    categories={categories}
                    category={category}
                    onCategory={(value) => {
                        if (canSwitch()) {
                            setCategory(value);
                            setFocusedId("");
                        }
                    }}
                    filters={filters}
                    filter={filter}
                    onFilter={(value) => {
                        if (canSwitch()) {
                            setFilter(value);
                            setFocusedId("");
                        }
                    }}
                    filterTools={
                        <Popover
                            trigger="click"
                            placement="bottomLeft"
                            content={
                                <div className="narration-asset-options">
                                    {" "}
                                    <div className="narration-assets-tools">
                                        <Select
                                            aria-label="资产范围"
                                            value={scope}
                                            options={[
                                                { value: "project", label: "全部作品资产" },
                                                { value: "episode", label: "本集引用", disabled: !episode },
                                            ]}
                                            onChange={(value) => {
                                                if (canSwitch()) {
                                                    setScope(value);
                                                    setFocusedId("");
                                                }
                                            }}
                                        />
                                        <Input
                                            className="narration-assets-search"
                                            aria-label="搜索资产"
                                            placeholder="搜索名称、别名或描述"
                                            prefix={<Search size={14} />}
                                            value={search}
                                            onChange={(event) => {
                                                if (canSwitch()) setSearch(event.target.value);
                                            }}
                                            allowClear
                                        />
                                    </div>
                                    {planningControls ? <div className="narration-assets-planning">{planningControls}</div> : null}
                                </div>
                            }
                        >
                            <Button type="text" size="small" icon={<SlidersHorizontal size={14} />} aria-label="资产筛选与制作操作">
                                更多操作{scope === "episode" || search ? " · 已筛选" : ""}
                            </Button>
                        </Popover>
                    }
                    toolbar={
                        <>
                            {kind === "character" && voiceToolbar}
                            {toolbar}
                            {onCreate && (
                                <Button type="primary" icon={<Plus size={16} />} disabled={busy || pending !== null || dirty} onClick={() => onCreate(kind)}>
                                    新增设定
                                </Button>
                            )}
                        </>
                    }
                />
                {project && assets && batch && <NarrationBatchBar key={project.id} batch={batch} project={project} assets={assets} visible={visible} kind={kind} episodeId={episode?.id} disabled={busy || dirty || !!pending || !episode} />}
                <div className="drama-view-scroll thin-scrollbar">
                    <div className={`drama-cast-grid ${orientation}`}>
                        {visible.map((asset) => (
                            <AssetCard
                                key={asset.id}
                                name={asset.lookName || asset.name}
                                category={categoryOf(asset)}
                                selected={batch?.selecting ? batch.ids.includes(asset.id) : active?.id === asset.id || active?.parentId === asset.id}
                                className="narration-assets-card"
                                locked={asset.locked}
                                onSelect={() => (batch?.selecting ? batch.toggle(asset.id) : selectAsset(asset))}
                                mediaStyle={ratioStyle(asset)}
                                media={
                                    <>
                                        <AssetImage asset={asset} />
                                        {["busy", "pending", "failed"].includes(statuses.get(asset.id) || "") && (
                                            <div className={`drama-shot-placeholder ${statuses.get(asset.id) === "failed" ? "" : "is-busy"}`}>{batch?.pending.get(asset.id) || statusLabels[statuses.get(asset.id)!]}</div>
                                        )}
                                    </>
                                }
                                description={asset.parentId ? `${assetsById.get(asset.parentId)?.name || asset.name} · ${asset.imageStyle ? "独立风格" : "沿用作品风格"}` : asset.description || asset.aliases?.join("、") || "暂无外观描述"}
                            >
                                {batch?.selecting && (
                                    <Checkbox checked={batch.ids.includes(asset.id)} onChange={() => batch.toggle(asset.id)}>
                                        选择{asset.lookName || asset.name}
                                    </Checkbox>
                                )}
                                {!asset.parentId && catalogue.some((a) => a.parentId === asset.id) && (
                                    <AssetLookSwitcher
                                        name={asset.name}
                                        looks={[asset, ...(looksByParent.get(asset.id) || [])].map((look) => ({
                                            id: look.id,
                                            name: look.id === asset.id ? "基础造型" : look.lookName || look.name,
                                            selected: active?.id === look.id,
                                            onSelect: () => selectAsset(look),
                                            thumbnail: look.resourceId ? <img src={resourceFileUrl(look.resourceId)} alt={look.lookName || "基础造型"} /> : undefined,
                                        }))}
                                    />
                                )}
                                {asset.kind === "character" && !asset.parentId && (
                                    <div className="drama-cast-card-foot">
                                        {renderVoicePreview?.(asset)}
                                        {looksByParent.has(asset.id) && <small className="drama-cast-look-count">{looksByParent.get(asset.id)?.length} 套造型</small>}
                                    </div>
                                )}
                            </AssetCard>
                        ))}
                    </div>
                    {!visible.length ? (
                        search || filter !== "all" ? (
                            <WorkspaceNoResultsState
                                compact
                                query={search}
                                title="没有符合筛选的设定"
                                onClear={() => {
                                    setSearch("");
                                    setFilter("all");
                                }}
                            />
                        ) : (
                            <WorkspaceState compact title={kind === "look" ? "选择角色后可添加造型，或从已有作品关联素材" : `可新增${kinds.find((item) => item.id === kind)?.label}，也可从已有作品关联素材`} />
                        )
                    ) : null}
                </div>
            </section>
            <AssetEditorDialog open={!!active && !!draft && draft.asset.id === active.id} name={active?.name || "设定"} onClose={closeEditor} closeDisabled={pending !== null}>
                {active && draft && draft.asset.id === active.id && (
                    <AssetEditorLayout
                        name={active.lookName || active.name}
                        kind={activeKind?.label || "资产"}
                        linked={!!active.sourceProjectId}
                        closeDisabled={pending !== null}
                        onClose={closeEditor}
                        lock={
                            onLock ? (
                                <label className="drama-switch-label">
                                    <Lock size={14} />
                                    锁定形象
                                    <Switch
                                        size="small"
                                        checked={!!active.locked}
                                        disabled={locked || dirty || !active.resourceId}
                                        onChange={(value) => {
                                            setPending("save");
                                            void onLock(active, value)
                                                .catch((e: unknown) => setError(e instanceof Error ? e.message : "锁定失败"))
                                                .finally(() => setPending(null));
                                        }}
                                    />
                                </label>
                            ) : null
                        }
                        media={
                            <>
                                <div className="drama-cast-hero" style={ratioStyle(active)}>
                                    <AssetImage asset={active} />
                                    {active.resourceId ? (
                                        <button className="drama-cast-hero-zoom" type="button" aria-label={`放大查看${active.name}的参考图`} onClick={() => setPreviewing(true)}>
                                            <span className="drama-cast-hero-zoom-hint" aria-hidden="true">
                                                <Maximize2 size={16} />
                                            </span>
                                        </button>
                                    ) : null}
                                </div>
                                <div className="drama-editor-actions">
                                    <Popconfirm
                                        title={`${active.resourceId ? "重新生成" : "生成"}${active.name}参考图？`}
                                        description="将调用所选图片模型，按渠道规则计费；生成成功并通过校验后自动采用。"
                                        disabled={generationLocked || stale || active.locked || !canGenerate || !parentReady || !draft.asset.name.trim() || !draft.asset.description.trim()}
                                        onConfirm={() => mutate("generate")}
                                    >
                                        <Button
                                            className="drama-editor-wide"
                                            type="primary"
                                            icon={<RefreshCw size={15} />}
                                            loading={pending === "generate"}
                                            title={!parentReady ? "请先生成或上传角色本体图" : undefined}
                                            disabled={generationLocked || stale || active.locked || !canGenerate || !parentReady || !draft.asset.name.trim() || !draft.asset.description.trim()}
                                        >
                                            {activeStatus === "busy" || activeStatus === "pending" ? statusLabels[activeStatus] : active.resourceId ? (dirty ? "保存并重新生成" : "重新生成") : dirty ? "保存并生成参考图" : "生成参考图"}
                                        </Button>
                                    </Popconfirm>
                                    {batch?.cancelButton(viewById.get(active.id))}
                                    <Button icon={<Upload size={15} />} loading={pending === "upload"} disabled={locked || stale || dirty} onClick={() => fileInput.current?.click()}>
                                        上传形象图
                                    </Button>
                                    {onLibrary ? (
                                        <Button icon={<FolderOpen size={15} />} disabled={locked || stale || dirty} onClick={() => onLibrary(active)}>
                                            从素材库选择
                                        </Button>
                                    ) : null}
                                    <input
                                        ref={fileInput}
                                        type="file"
                                        hidden
                                        accept="image/png,image/jpeg,image/webp"
                                        aria-label="上传资产参考图"
                                        disabled={locked || stale || dirty}
                                        onChange={(event) => {
                                            const file = event.target.files?.[0];
                                            event.target.value = "";
                                            if (!file) return;
                                            if (!["image/png", "image/jpeg", "image/webp"].includes(file.type)) {
                                                setError("请选择 PNG、JPG 或 WebP 图片");
                                                return;
                                            }
                                            if (file.size > 20 * 1024 * 1024) {
                                                setError("图片不能超过 20 MB");
                                                return;
                                            }
                                            void mutate("upload", file);
                                        }}
                                    />
                                    {onOpenCanvas ? (
                                        <Button
                                            className="drama-editor-wide"
                                            icon={<Brush size={15} />}
                                            disabled={operationBusy || pending !== null || stale || dirty}
                                            loading={pending === "canvas"}
                                            onClick={() => {
                                                setPending("canvas");
                                                void onOpenCanvas(active)
                                                    .catch((reason: unknown) => setError(reason instanceof Error ? reason.message : "打开画布失败"))
                                                    .finally(() => setPending(null));
                                            }}
                                        >
                                            在画布中精修
                                        </Button>
                                    ) : null}
                                </div>
                                <p className="drama-editor-note">上传、采用或恢复的参考图会自动锁定，旧图保留在版本记录中。</p>
                                {renderVersions?.(active, dirty)}
                            </>
                        }
                        footer={
                            <>
                                <span />{" "}
                                <div className="drama-cast-modal-foot-actions">
                                    {dirty && (
                                        <Button disabled={operationBusy || pending !== null} onClick={reloadDraft}>
                                            取消修改
                                        </Button>
                                    )}
                                    <Button disabled={pending !== null} onClick={closeEditor}>
                                        关闭
                                    </Button>
                                    <Button type="primary" disabled={!dirty || locked || stale || !draft.asset.name.trim()} loading={pending === "save"} onClick={() => void mutate("save")}>
                                        保存设定
                                    </Button>
                                </div>
                            </>
                        }
                    >
                        {stale ? (
                            <div className="narration-assets-error" role="alert">
                                本集已更新，请重新载入设定后再保存。
                                <Popconfirm title="重新载入最新设定？" description="当前未保存的修改将被替换。" onConfirm={reloadDraft}>
                                    <Button size="small">重新载入</Button>
                                </Popconfirm>
                            </div>
                        ) : null}
                        {error ? (
                            <div className="narration-assets-error" role="alert">
                                <AlertCircle size={15} />
                                {error}
                            </div>
                        ) : null}
                        <div className="drama-cast-modal-row">
                            <Field label={active.parentId ? "造型名称" : "名称"}>
                                <Input aria-label="资产名称" value={draft.asset.name} maxLength={120} disabled={locked} onChange={(event) => setDraft({ ...draft, asset: { ...draft.asset, name: event.target.value } })} />
                            </Field>
                            {draft.asset.parentId ? (
                                <Field label="创作分类">
                                    <p className="drama-editor-note">{parent?.category || "随角色分类"}</p>
                                </Field>
                            ) : (
                                <Field label="创作分类">
                                    <CastCategoryInput values={categories} value={draft.asset.category || ""} disabled={locked} onChange={(category) => setDraft({ ...draft, asset: { ...draft.asset, category } })} />
                                </Field>
                            )}
                        </div>
                        {draft.asset.kind === "character" && !draft.asset.parentId ? (
                            <Field label="别名与称呼" hint="用于识别文案中的角色称呼">
                                <Select
                                    className="w-full"
                                    suffixIcon={null}
                                    placeholder="输入后回车"
                                    mode="tags"
                                    open={false}
                                    aria-label="别名与称呼"
                                    value={draft.asset.aliases || []}
                                    disabled={locked}
                                    tokenSeparators={[",", "，", "、"]}
                                    onChange={(aliases) => setDraft({ ...draft, asset: { ...draft.asset, aliases } })}
                                />
                            </Field>
                        ) : null}
                        <Field label={activeKind?.description || "描述"} hint="用于参考图与分镜视频提示词">
                            <Input.TextArea
                                aria-label="资产描述"
                                autoSize={{ minRows: 4, maxRows: 9 }}
                                value={draft.asset.description}
                                disabled={locked}
                                onChange={(event) => setDraft({ ...draft, asset: { ...draft.asset, description: event.target.value } })}
                            />
                        </Field>
                        <AssetImageFields
                            ownStyle={!!draft.asset.imageStyle}
                            onOwnStyle={(checked) => setDraft({ ...draft, asset: { ...draft.asset, imageStyle: checked ? findDramaStyle(DEFAULT_DRAMA_STYLE_ID)!.prompt : "" } })}
                            stylePicker={(disabled) => (
                                <>
                                    <StyleCompositionPicker
                                        value={selectedStyle?.id || DEFAULT_DRAMA_STYLE_ID}
                                        disabled={disabled}
                                        onChange={(id) => {
                                            const style = findDramaStyle(id);
                                            if (style) setDraft({ ...draft, asset: { ...draft.asset, imageStyle: style.prompt } });
                                        }}
                                    />
                                    {!selectedStyle && (
                                        <Input.TextArea
                                            aria-label="独立图像风格"
                                            value={draft.asset.imageStyle}
                                            maxLength={1000}
                                            autoSize={{ minRows: 2, maxRows: 5 }}
                                            disabled={disabled}
                                            onChange={(event) => setDraft({ ...draft, asset: { ...draft.asset, imageStyle: event.target.value } })}
                                        />
                                    )}
                                </>
                            )}
                            prompt={draft.asset.imagePrompt}
                            promptLabel="参考图提示词"
                            onPrompt={(imagePrompt) => setDraft((current) => (current ? { ...current, asset: { ...current.asset, imagePrompt } } : current))}
                            disabled={locked}
                            rebuildDisabled={operationBusy || stale || !draft.asset.description.trim()}
                            snapshot={JSON.stringify(draft)}
                            onBuildingChange={(building) => setPending(building ? "prompt" : null)}
                            onError={setError}
                            onRebuild={onRebuildPrompt ? () => onRebuildPrompt(draft.asset) : undefined}
                        />
                        {draft.asset.kind === "character" && !draft.asset.parentId && renderVoice && (
                            <>
                                <Field label="声线" hint={project?.settings.soundMode === "audible" ? "有对白时参考角色声线。支持图音参考的模型可同时使用已绑定的声音样本。" : "留空时按角色设定生成试听样本，分镜保持静音"}>
                                    <Input aria-label="声线" maxLength={1000} disabled={locked} value={draft.asset.voiceInstructions || ""} onChange={(e) => setDraft({ ...draft, asset: { ...draft.asset, voiceInstructions: e.target.value } })} />
                                </Field>
                                <Field label="声音样本">{renderVoice(active, locked || stale || dirty)}</Field>
                            </>
                        )}
                        <Field label="图片模型">{typeof imageModelControl === "function" ? imageModelControl(active) : imageModelControl}</Field>
                        {onCreate && active.kind === "character" && !active.parentId ? (
                            <AssetLookList count={looks.length}>
                                {looks.map((look) => (
                                    <AssetLookRow
                                        key={look.id}
                                        name={look.lookName || look.name}
                                        media={
                                            <button type="button" className="drama-look-thumb" aria-label={`编辑造型 ${look.name}`} onClick={() => selectAsset(look)}>
                                                {look.resourceId ? <img src={resourceFileUrl(look.resourceId)} alt={look.name} /> : <Shirt size={16} />}
                                            </button>
                                        }
                                        detail={<small>{statusLabels[statuses.get(look.id)!]}</small>}
                                        actions={<Button type="text" size="small" icon={<Pencil size={14} />} aria-label={`修改造型 ${look.name}`} onClick={() => selectAsset(look)} />}
                                    />
                                ))}
                                <Button size="small" icon={<Plus size={14} />} disabled={locked || dirty || looks.length >= 6} onClick={() => onCreate("look", active.id)}>
                                    添加造型
                                </Button>
                            </AssetLookList>
                        ) : null}
                        {renderImpact?.(active, dirty)}
                        {renderExtras?.(active, dirty)}
                    </AssetEditorLayout>
                )}
            </AssetEditorDialog>
            <AppModal title={active ? `${active.name} · 参考图` : "参考图"} open={previewing && !!active?.resourceId} onCancel={() => setPreviewing(false)} footer={null} width={1000}>
                {active?.resourceId ? <img className="narration-assets-preview" src={resourceFileUrl(active.resourceId)} alt={`${active.name}参考图`} /> : null}
            </AppModal>
        </div>
    );
}
