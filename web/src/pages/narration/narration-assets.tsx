import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { App, AutoComplete, Button, Input, Popconfirm, Select, Switch } from "antd";
import { AlertCircle, ArrowLeft, Brush, FolderOpen, Gem, ImageIcon, Lock, MapPinned, Maximize2, Pencil, Plus, RefreshCw, Search, Shirt, Upload, UserRound } from "lucide-react";
import { AppModal } from "@/components/ui/product/app-modal";
import { AssetEditorField as Field } from "@/components/assets/asset-editor-field";
import { WorkspaceState, WorkspaceNoResultsState } from "@/components/layout/workspace-state";
import { resourceFileUrl } from "@/services/api/resources";
import type { NarrationAsset, NarrationAssetView, NarrationDetail } from "@/services/api/narration";
import { narrationAssetStatus } from "@/lib/narration/asset-status";
import { composeDramaStyleId, DEFAULT_DRAMA_STYLE_ID, DRAMA_STYLES, DRAMA_STYLE_FORMS, DRAMA_STYLE_THEMES, findDramaStyle } from "@/lib/drama/drama-styles";
import { StyleCompositionPicker } from "../projects/style-picker";
import "./narration-assets.css";

type Props = {
    detail: NarrationDetail;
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
    detail,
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
}: Props) {
    const { message } = App.useApp();
    const [kind, setKind] = useState("character");
    const [filter, setFilter] = useState("all");
    const [search, setSearch] = useState("");
    const [category, setCategory] = useState<string>();
    const [scope, setScope] = useState("project");
    const [focusedId, setFocusedId] = useState("");
    const [mobileDetail, setMobileDetail] = useState(false);
    const [previewing, setPreviewing] = useState(false);
    const [pending, setPending] = useState<"save" | "upload" | "generate" | "prompt" | "canvas" | null>(null);
    const [error, setError] = useState("");
    const [draft, setDraft] = useState<{ asset: NarrationAsset; original: NarrationAsset; revision: number } | null>(null);
    const dirty = !!draft && JSON.stringify(draft.asset) !== JSON.stringify(draft.original);
    useEffect(() => onDirtyChange?.(dirty), [dirty, onDirtyChange]);
    useEffect(() => () => onDirtyChange?.(false), [onDirtyChange]);
    const fileInput = useRef<HTMLInputElement>(null);
    const inProgress = useRef(false);
    const lastFocus = useRef("");
    useEffect(() => {
        if (!focusAssetId || lastFocus.current === focusAssetId) return;
        const asset = detail.assets.find((a) => a.id === focusAssetId);
        if (!asset) return;
        lastFocus.current = focusAssetId;
        setKind(asset.parentId ? "look" : asset.kind);
        setCategory(undefined);
        setScope("project");
        setSearch("");
        setFilter("all");
        setFocusedId(asset.id);
        setDraft(null);
        setMobileDetail(true);
    }, [focusAssetId, detail.assets]);
    const statuses = new Map(detail.assets.map((asset) => [asset.id, assets?.find((a) => a.id === asset.id)?.status || narrationAssetStatus(detail, asset)]));
    const categoryOf = (asset: NarrationAsset) => (asset.parentId ? detail.assets.find((a) => a.id === asset.parentId)?.category : asset.category) || "";
    const inKind = (asset: NarrationAsset) => (kind === "look" ? !!asset.parentId : asset.kind === kind && !asset.parentId);
    const ofKind = detail.assets.filter((asset) => inKind(asset) && (category === undefined || categoryOf(asset) === category) && (scope === "project" || assets?.find((a) => a.id === asset.id)?.usage.some((u) => u.episodeId === detail.episode.id)));
    const ratio = (asset: NarrationAsset) => (asset.kind === "character" ? characterRatio.replace(":", " / ") : "16 / 9");
    const ratioStyle = (asset: NarrationAsset) => ({ "--drama-cast-ratio": ratio(asset) }) as CSSProperties;
    const [ratioWidth, ratioHeight] = (kind === "character" || kind === "look" ? characterRatio : "16:9").split(":").map(Number);
    const orientation = ratioWidth > ratioHeight ? "is-wide" : ratioWidth < ratioHeight ? "is-tall" : "is-square";
    const categories = [...new Set(detail.assets.filter(inKind).map(categoryOf).filter(Boolean))];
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
    const active = detail.assets.find((asset) => asset.id === (focusedId || draft?.asset.id) && visible.some((v) => v.id === asset.id || v.id === asset.parentId)) || (dirty ? draft?.original : visible[0]);
    const locked = busy || pending !== null || (active ? ["busy", "pending"].includes(statuses.get(active.id) || "") : false);
    const generationLocked = generationBlocked && active && !dirty ? generationBlocked(active) || pending !== null || ["busy", "pending"].includes(statuses.get(active.id) || "") : locked;
    const currentDraftAsset = detail.assets.find((asset) => asset.id === draft?.asset.id);
    const stale = !!draft && (draft.revision !== detail.episode.revision || !currentDraftAsset || (dirty && JSON.stringify(currentDraftAsset) !== JSON.stringify(draft.original)));
    const activeStatus = active ? statuses.get(active.id) || (active.resourceId ? "ready" : "draft") : undefined;
    const activeKind = kinds.find((item) => item.id === (active?.parentId ? "look" : active?.kind));
    const parent = detail.assets.find((asset) => asset.id === active?.parentId);
    const parentReady = !active?.parentId || (!!parent?.resourceId && statuses.get(parent.id) === "ready");
    const looks = detail.assets.filter((asset) => asset.parentId === active?.id);
    const selectedStyle = imageStyles.find((style) => style.prompt === draft?.asset.imageStyle);

    useEffect(() => {
        if (!dirty) {
            setDraft(active ? { asset: { ...active }, original: { ...active }, revision: detail.episode.revision } : null);
        }
    }, [active?.id, active?.version, active?.name, active?.description, active?.imagePrompt, active?.resourceId, detail.episode.revision, dirty]);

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
        if (active?.id !== asset.id) setDraft({ asset: { ...asset }, original: { ...asset }, revision: detail.episode.revision });
        setMobileDetail(true);
        setError("");
    }
    function reloadDraft() {
        const latest = detail.assets.find((asset) => asset.id === active?.id) || visible[0];
        setFocusedId(latest?.id || "");
        setDraft(latest ? { asset: { ...latest }, original: { ...latest }, revision: detail.episode.revision } : null);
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
        <div className={`drama-view drama-cast-layout narration-assets${mobileDetail ? " is-detail" : ""}`}>
            <section className="drama-view-main narration-assets-main" aria-label="作品资产">
                <div className="drama-view-head">
                    <div className="drama-tabs" role="tablist" aria-label="设定类型">
                        {kinds.map((item) => (
                            <button
                                key={item.id}
                                type="button"
                                role="tab"
                                className="drama-tab"
                                aria-selected={kind === item.id}
                                onClick={() => {
                                    if (item.id === kind || !canSwitch()) return;
                                    setKind(item.id);
                                    setCategory(undefined);
                                    setFilter("all");
                                    setFocusedId("");
                                    setDraft(null);
                                    setError("");
                                }}
                            >
                                {item.label}
                                <span className="drama-tab-count">{detail.assets.filter((asset) => (item.id === "look" ? !!asset.parentId : asset.kind === item.id && !asset.parentId)).length}</span>
                            </button>
                        ))}
                    </div>
                    <Select
                        aria-label="筛选创作分类"
                        className="drama-category-filter"
                        showSearch
                        optionFilterProp="label"
                        value={category}
                        placeholder="全部创作分类"
                        allowClear
                        options={[{ value: "", label: "未分类" }, ...categories.map((value) => ({ value, label: value }))]}
                        onChange={(value) => {
                            if (canSwitch()) {
                                setCategory(value);
                                setFocusedId("");
                            }
                        }}
                    />
                    <div className="drama-filters" role="group" aria-label="参考图状态">
                        {filters.map((item) => (
                            <button
                                className={`drama-filter${item.id === "failed" && item.count ? " is-alert" : ""}`}
                                key={item.id}
                                type="button"
                                aria-pressed={filter === item.id}
                                onClick={() => {
                                    if (canSwitch()) {
                                        setFilter(item.id);
                                        setFocusedId("");
                                    }
                                }}
                            >
                                {item.label}
                                <b>{item.count}</b>
                            </button>
                        ))}
                    </div>
                    <div className="drama-cast-toolbar">
                        {toolbar}
                        {onCreate ? (
                            <Button icon={<Plus size={16} />} disabled={busy || pending !== null || dirty} onClick={() => onCreate(kind)}>
                                新增设定
                            </Button>
                        ) : null}
                    </div>
                </div>
                <div className="drama-view-scroll thin-scrollbar">
                    <div className="narration-assets-tools">
                        <Select
                            aria-label="资产范围"
                            value={scope}
                            options={[
                                { value: "project", label: "全部作品资产" },
                                { value: "episode", label: "本集引用" },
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
                    <div className={`drama-cast-grid ${orientation}`}>
                        {visible.map((asset) => (
                            <article className="drama-cast-card narration-assets-card" key={asset.id} aria-current={active?.id === asset.id || active?.parentId === asset.id}>
                                <button className="narration-assets-card-select" type="button" aria-label={`编辑${asset.name}`} onClick={() => selectAsset(asset)}>
                                    <div className="drama-cast-card-media" style={ratioStyle(asset)}>
                                        <AssetImage asset={asset} />
                                        <span className={`narration-assets-state is-${statuses.get(asset.id)}`}>{statusLabels[statuses.get(asset.id)!]}</span>
                                        {asset.locked ? (
                                            <span className="drama-shot-flags">
                                                <span className="drama-flag is-lock">
                                                    <Lock size={12} />
                                                </span>
                                            </span>
                                        ) : null}
                                    </div>
                                    <div className="drama-cast-card-body">
                                        <strong>{asset.name}</strong>
                                        {categoryOf(asset) ? <span className="drama-category-badge">{categoryOf(asset)}</span> : null}
                                        <span>{asset.parentId ? `${detail.assets.find((a) => a.id === asset.parentId)?.name || asset.name} · ${asset.imageStyle ? "独立风格" : "沿用作品风格"}` : asset.aliases?.join("、") || asset.description || "—"}</span>
                                    </div>
                                </button>
                                <Button className="narration-assets-card-edit" type="text" size="small" icon={<Pencil size={13} />} aria-label={`修改${asset.name}设定`} onClick={() => selectAsset(asset)} />
                                {!asset.parentId && detail.assets.some((a) => a.parentId === asset.id) ? (
                                    <div className="drama-cast-look-switcher" role="group" aria-label={`${asset.name}的造型`}>
                                        {[asset, ...detail.assets.filter((a) => a.parentId === asset.id)].map((look) => (
                                            <button
                                                type="button"
                                                key={look.id}
                                                title={look.id === asset.id ? "基础造型" : look.lookName || look.name}
                                                aria-label={`切换到${look.id === asset.id ? "基础造型" : look.lookName || look.name}`}
                                                aria-pressed={active?.id === look.id}
                                                onClick={() => selectAsset(look)}
                                            >
                                                {look.resourceId ? <img src={resourceFileUrl(look.resourceId)} alt={look.lookName || "基础造型"} /> : <Shirt size={16} />}
                                            </button>
                                        ))}
                                    </div>
                                ) : null}
                            </article>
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
            <aside className="drama-view-side narration-assets-side thin-scrollbar" aria-label="资产设定详情">
                <Button className="narration-assets-back" type="text" icon={<ArrowLeft size={15} />} onClick={() => setMobileDetail(false)}>
                    返回资产
                </Button>
                {active && draft ? (
                    <div className="drama-editor">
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
                        <div className="drama-editor-row">
                            <span className="drama-eyebrow">{activeKind?.label || "资产"}设定</span>
                            {onLock ? (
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
                            ) : null}
                        </div>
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
                        <span className={`narration-assets-state is-${activeStatus}`}>{statusLabels[activeStatus!]}</span>
                        <Field label={active.parentId ? "造型名称" : "名称"}>
                            <Input aria-label="资产名称" value={draft.asset.name} maxLength={120} disabled={locked} onChange={(event) => setDraft({ ...draft, asset: { ...draft.asset, name: event.target.value } })} />
                        </Field>
                        {draft.asset.parentId ? (
                            <p className="drama-editor-note">所属角色：{detail.assets.find((a) => a.id === draft.asset.parentId)?.name}</p>
                        ) : (
                            <Field label="创作分类">
                                <AutoComplete value={draft.asset.category || ""} options={categories.map((value) => ({ value }))} disabled={locked} onChange={(category) => setDraft({ ...draft, asset: { ...draft.asset, category } })}>
                                    <Input maxLength={32} aria-label="创作分类" />
                                </AutoComplete>
                            </Field>
                        )}
                        {draft.asset.kind === "character" && !draft.asset.parentId ? (
                            <Field label="别名与称呼">
                                <Select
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
                        <Field label={activeKind?.description || "描述"}>
                            <Input.TextArea
                                aria-label="资产描述"
                                autoSize={{ minRows: 4, maxRows: 9 }}
                                value={draft.asset.description}
                                disabled={locked}
                                onChange={(event) => setDraft({ ...draft, asset: { ...draft.asset, description: event.target.value } })}
                            />
                        </Field>
                        <div className="drama-cast-image-fields">
                            <label className="drama-switch-label">
                                <Switch
                                    size="small"
                                    checked={!!draft.asset.imageStyle}
                                    disabled={locked}
                                    onChange={(checked) => setDraft({ ...draft, asset: { ...draft.asset, imageStyle: checked ? findDramaStyle(DEFAULT_DRAMA_STYLE_ID)!.prompt : "" } })}
                                />
                                为此设定单独设置风格
                            </label>
                            {draft.asset.imageStyle ? (
                                <>
                                    <StyleCompositionPicker
                                        value={selectedStyle?.id || DEFAULT_DRAMA_STYLE_ID}
                                        disabled={locked}
                                        onChange={(id) => {
                                            const style = findDramaStyle(id);
                                            if (style) setDraft({ ...draft, asset: { ...draft.asset, imageStyle: style.prompt } });
                                        }}
                                    />
                                    {!selectedStyle ? (
                                        <Input.TextArea
                                            aria-label="独立图像风格"
                                            value={draft.asset.imageStyle}
                                            maxLength={1000}
                                            autoSize={{ minRows: 2, maxRows: 5 }}
                                            disabled={locked}
                                            onChange={(event) => setDraft({ ...draft, asset: { ...draft.asset, imageStyle: event.target.value } })}
                                        />
                                    ) : null}
                                </>
                            ) : (
                                <small className="drama-editor-note">沿用作品风格；穿越、幼年或不同世界的造型可在此单独选择。</small>
                            )}
                            <div className="drama-field-label">
                                <span>参考图生成提示词</span>
                                {onRebuildPrompt ? (
                                    <Button
                                        size="small"
                                        type="text"
                                        icon={<RefreshCw size={14} />}
                                        loading={pending === "prompt"}
                                        disabled={operationBusy || pending !== null || stale || !draft.asset.description.trim()}
                                        onClick={() => {
                                            const snapshot = draft;
                                            setPending("prompt");
                                            void onRebuildPrompt(snapshot.asset)
                                                .then((imagePrompt) => setDraft((current) => (current === snapshot ? { ...current, asset: { ...current.asset, imagePrompt } } : current)))
                                                .catch((reason: unknown) => setError(reason instanceof Error ? reason.message : "编排提示词失败"))
                                                .finally(() => setPending(null));
                                        }}
                                    >
                                        重新编排提示词
                                    </Button>
                                ) : null}
                            </div>
                            <Input.TextArea
                                aria-label="参考图提示词"
                                autoSize={{ minRows: 3, maxRows: 8 }}
                                maxLength={12000}
                                placeholder="留空按外观、风格和参考图方案自动编排；也可填写自己的生图要求"
                                value={draft.asset.imagePrompt}
                                disabled={locked}
                                onChange={(event) => setDraft({ ...draft, asset: { ...draft.asset, imagePrompt: event.target.value } })}
                            />
                            <small className="drama-editor-note">编排不调用模型；保存设定后，点击生成才开始生图。</small>
                        </div>
                        <Field label="图片模型">{typeof imageModelControl === "function" ? imageModelControl(active) : imageModelControl}</Field>
                        {onCreate && active.kind === "character" && !active.parentId ? (
                            <Field label="造型 · 妆造" hint={`角色本体即基础造型；额外妆造最多 6 套（${looks.length}/6）`}>
                                <div className="drama-looks">
                                    {looks.map((look) => (
                                        <button type="button" className="drama-look" key={look.id} aria-label={`编辑造型 ${look.name}`} onClick={() => selectAsset(look)}>
                                            <span className="drama-look-thumb">{look.resourceId ? <img src={resourceFileUrl(look.resourceId)} alt={look.name} /> : <Shirt size={16} />}</span>
                                            <span className="drama-look-body">
                                                <b>{look.lookName || look.name}</b>
                                                <small>{statusLabels[statuses.get(look.id)!]}</small>
                                            </span>
                                            <Pencil size={14} />
                                        </button>
                                    ))}
                                    <Button size="small" icon={<Plus size={14} />} disabled={locked || dirty || looks.length >= 6} onClick={() => onCreate("look", active.id)}>
                                        添加造型
                                    </Button>
                                </div>
                            </Field>
                        ) : null}
                        {renderImpact?.(active, dirty)}
                        <div className="drama-editor-actions">
                            <Button disabled={!dirty || locked || stale || !draft.asset.name.trim()} loading={pending === "save"} onClick={() => void mutate("save")}>
                                保存设定
                            </Button>
                            <Button icon={<Upload size={15} />} loading={pending === "upload"} disabled={locked || stale || dirty} onClick={() => fileInput.current?.click()}>
                                上传形象图
                            </Button>
                            {onLibrary ? (
                                <Button className="drama-editor-wide" icon={<FolderOpen size={15} />} disabled={locked || stale || dirty} onClick={() => onLibrary(active)}>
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
                                    {active.resourceId ? (dirty ? "保存并重新生成" : "重新生成") : dirty ? "保存并生成参考图" : "生成参考图"}
                                </Button>
                            </Popconfirm>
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
                            {dirty ? (
                                <Button className="drama-editor-wide" disabled={operationBusy || pending !== null} onClick={reloadDraft}>
                                    取消修改
                                </Button>
                            ) : null}
                        </div>
                        {renderExtras?.(active, dirty)}
                        {dirty ? <p className="drama-editor-note">上传参考图前请先保存；生成参考图会先保存当前设定。</p> : null}
                    </div>
                ) : (
                    <WorkspaceState compact title="选择一个设定查看详情" description="在资产列表中选择角色、场景或道具。" />
                )}
            </aside>
            <AppModal title={active ? `${active.name} · 参考图` : "参考图"} open={previewing && !!active?.resourceId} onCancel={() => setPreviewing(false)} footer={null} width={1000}>
                {active?.resourceId ? <img className="narration-assets-preview" src={resourceFileUrl(active.resourceId)} alt={`${active.name}参考图`} /> : null}
            </AppModal>
        </div>
    );
}
