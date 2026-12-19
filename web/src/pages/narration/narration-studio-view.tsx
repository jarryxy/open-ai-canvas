import type { NarrationJob } from "@/services/api/narration";
import { NarrationContinuityBatch } from "./narration-continuity";
import { BoardLayoutControl, PipelineTableHead, previewBoxStyle, useBoardLayout } from "@/components/production/board-layout";
import "../projects/studio/pipeline-board.css";
import { ProductionSegmentStatus } from "@/components/production/segment-status";
import { memo, useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { App, Button, Checkbox, Dropdown, Input, Popconfirm, Popover } from "antd";
import { AlertCircle, Box, ChevronDown, Brush, Check, ChevronLeft, ChevronRight, FileText, Film, Library, Settings, ListFilter, Image as ImageIcon, Pencil, Play, Search, Upload, Video } from "lucide-react";
import { SegmentNavigation, StoryboardCard, StoryboardPagination, storyboardPage, STORYBOARD_PAGE_SIZE } from "@/components/production/storyboard-card";
import { StoryboardThumbnail, useStoryboardThumbnailVisibility, type ObserveStoryboardCard } from "@/components/production/storyboard-thumbnail";
import { AppModal } from "@/components/ui/product/app-modal";
import { WorkspaceState, WorkspaceNoResultsState } from "@/components/layout/workspace-state";
import { resourceFileUrl, resolveResourceVariantUrl } from "@/services/api/resources";
import { narrationMentions } from "@/lib/narration/mentions";
import type { NarrationDetail, NarrationModelChoice, NarrationSettings, NarrationShot, NarrationVideoTake, NarrationRewritePatch } from "@/services/api/narration";
import { narrationGenerationSeconds } from "@/lib/narration/model-duration";
import { narrationChoiceKey, narrationModelOptions } from "@/lib/narration/model-choice";
import { useNarrationModels } from "./narration-model-picker";
import { mergeNarrationSegments, narrationFrames, narrationReferenceIds, narrationSceneIds, splitNarrationSegment } from "@/lib/narration/segments";

import { NarrationSegmentShots } from "./narration-segment-shots";
import { NarrationStudioReview, useNarrationReview } from "./narration-studio-review";
import { ProductionTakeList } from "@/components/production/take-list";
import { NarrationVideoControls } from "./narration-video-controls";
import { narrationPromptReady, narrationPromptStatus } from "@/lib/narration/review";
import { narrationPromptState } from "@/lib/narration/prompt";
import { useGlobalAgentStore } from "@/stores/use-global-agent-store";
import type { NarrationCanvasEditor } from "@/services/narration-canvas";
import { latestNarrationTask } from "@/lib/narration/progress";
import { narrationPendingWrites, narrationPromptOnly, narrationShotGenerationBlocked } from "@/lib/narration/task-conflicts";
import { NarrationPromptBatchButton } from "./narration-prompt-batch";
import "./narration-studio-view.css";
import { useSearchParams } from "react-router";

export type NarrationStudioViewProps = {
    detail: NarrationDetail;
    episodeNumber?: number;
    busy: boolean;
    aspectRatio: string;
    videoModelControl: ReactNode;
    onSettings?: () => void;
    referenceLimit?: number;
    batchWaiting?: number;
    videoJobs?: NarrationJob[];
    onStopBatch?: () => void;
    onBatchGenerate?: (shots: NarrationShot[], revision: number) => Promise<void>;
    workflowContinuity?: NarrationSettings["videoContinuity"];
    soundMode?: NarrationSettings["soundMode"];
    defaultVideoModel?: NarrationModelChoice;
    promptModel?: NarrationModelChoice;
    storyboard?: NarrationSettings["storyboard"];
    onSaveSegments: (shots: NarrationShot[], revision: number) => Promise<void>;
    onRestore: (shot: NarrationShot, take: NarrationVideoTake) => Promise<void>;
    onOpenCanvas: (shot: NarrationShot, target?: NarrationCanvasEditor) => Promise<void>;
    planningControls?: ReactNode;
    canGenerate: boolean;
    onSave: (shot: NarrationShot, revision: number, rewrite?: NarrationRewritePatch) => Promise<void>;
    onGenerate: (shot: NarrationShot, revision: number) => Promise<void>;
    onUpload: (shot: NarrationShot, file: File, revision: number) => Promise<void>;
    onOpenCopy?: (shot: NarrationShot) => void;
    onDirtyChange?: (dirty: boolean) => void;
    onOpenAssets?: (assetId?: string) => void;
};

type StateId = "pending" | "busy" | "ready" | "review" | "stale" | "failed";
const FILTERS: { id: "all" | StateId; label: string }[] = [
    { id: "all", label: "全部" },
    { id: "pending", label: "待生成视频" },
    { id: "busy", label: "生成中" },
    { id: "ready", label: "视频已生成" },
    { id: "review", label: "待核对" },
    { id: "stale", label: "旧版视频" },
    { id: "failed", label: "失败" },
];

function time(ms: number) {
    return `${String(Math.floor(ms / 60000)).padStart(2, "0")}:${String(Math.floor(ms / 1000) % 60).padStart(2, "0")}.${String(ms % 1000).padStart(3, "0")}`;
}

function taskState(detail: NarrationDetail, shot: NarrationShot): { id: StateId; label: string; error?: string } {
    const prompt = narrationPromptState(detail, shot);
    if (prompt.busy) return { id: "busy", label: prompt.label };
    if (prompt.error) return { id: "failed", label: prompt.label, error: prompt.error };
    const binding = latestNarrationTask(detail, "video", shot.id);
    const status = !binding?.applied ? binding?.task?.status : undefined;
    if (detail.needsReview) return { id: "review", label: "分镜待核对" };
    if (!binding?.applied && binding?.applyError) return { id: "failed", label: "回写失败", error: binding.applyError };
    if (status === "queued") return { id: "busy", label: "排队中" };
    if (status === "running") return { id: "busy", label: "生成中" };
    if (status === "failed") return { id: "failed", label: "生成失败", error: binding?.task?.error };
    if (status === "cancelled") return { id: "failed", label: "已取消，可重试" };
    if (status === "succeeded" && !binding?.applied) return { id: "busy", label: "正在保存结果" };
    if (narrationPromptStatus(shot) === "review") return { id: "review", label: "提示词待核对" };
    if (shot.videoStatus === "review") return { id: "review", label: "视频待核对" };
    if (shot.videoStatus === "stale" || (!shot.videoStatus && shot.assetsStale)) return { id: "stale", label: "旧版视频" };
    return shot.resourceId ? { id: "ready", label: "视频已生成" } : { id: "pending", label: "待生成视频" };
}

function matchesState(filter: "all" | StateId, detail: NarrationDetail, shot: NarrationShot, state: ReturnType<typeof taskState>) {
    if (filter === "review") return state.id === filter || detail.needsReview || narrationPromptStatus(shot) === "review" || shot.videoStatus === "review";
    if (filter === "stale") return shot.videoStatus === "stale" || (!shot.videoStatus && !!shot.assetsStale);
    return filter === "all" || state.id === filter;
}

function Status({ state }: { state: ReturnType<typeof taskState> }) {
    return <ProductionSegmentStatus tone={state.id === "review" ? "stale" : state.id === "pending" ? "none" : state.id} label={state.label} detail={state.error} />;
}

export default function NarrationStudioView({
    detail,
    episodeNumber = 1,
    busy,
    aspectRatio,
    videoModelControl,
    onSettings,
    batchWaiting,
    videoJobs = [],
    onStopBatch,
    onBatchGenerate,
    workflowContinuity,
    soundMode = "silent",
    defaultVideoModel,
    referenceLimit,
    promptModel,
    storyboard,
    planningControls,
    canGenerate,
    onSave,
    onSaveSegments,
    onRestore,
    onOpenCanvas,
    onGenerate,
    onUpload,
    onOpenAssets,
    onOpenCopy,
    onDirtyChange,
}: NarrationStudioViewProps) {
    const [searchParams] = useSearchParams();
    const requestedShot = searchParams.get("shot");
    const { message } = App.useApp();
    const catalog = useNarrationModels();
    const videoOption = narrationModelOptions(catalog.data).find((item) => item.capability === "video" && narrationChoiceKey(item.choice) === narrationChoiceKey(defaultVideoModel));
    const maxSeconds = videoOption?.duration?.max || Math.max(0, ...(videoOption?.duration?.values || []).map(Number).filter(Number.isFinite));
    function requestSeconds(shot: NarrationShot) {
        const seconds = detail.videoRequestSeconds?.[shot.id];
        if (seconds === undefined) return "";
        return seconds > 0 ? `${seconds}s` : "超出当前档位";
    }
    function exceedsModelDuration(durationMs: number) {
        if (!videoOption) return false;
        try {
            narrationGenerationSeconds(durationMs, videoOption.duration, storyboard);
            return false;
        } catch {
            return true;
        }
    }
    const [layout, setLayout] = useBoardLayout("narration-board-layout");
    const [focusedId, setFocusedId] = useState(detail.shots[0]?.id || "");
    const [search, setSearch] = useState("");
    const [filter, setFilter] = useState<"all" | StateId>("all");
    const [editor, setEditor] = useState<{ draft: NarrationShot; original: NarrationShot; revision: number; hash: string } | null>(null);
    const [includeExisting, setIncludeExisting] = useState(false);
    const [pending, setPending] = useState(false);
    const [error, setError] = useState("");
    const [mediaError, setMediaError] = useState(false);
    const [previewTake, setPreviewTake] = useState<NarrationVideoTake>();
    const review = useNarrationReview(detail);
    const reviewVideo = useRef<HTMLVideoElement>(null);
    const operation = useRef(false);
    const uploadInput = useRef<HTMLInputElement>(null);
    const gridRef = useRef<HTMLDivElement>(null);
    const { attachGrid, observeCard } = useStoryboardThumbnailVisibility(gridRef);
    const focused = detail.shots.find((shot) => shot.id === focusedId) || detail.shots[0];
    const current = editor ? detail.shots.find((shot) => shot.id === editor.draft.id) : undefined;
    const dirty = !!editor && JSON.stringify(editor.draft) !== JSON.stringify(editor.original);
    useEffect(() => {
        onDirtyChange?.(dirty);
        return () => onDirtyChange?.(false);
    }, [dirty, onDirtyChange]);
    useEffect(() => setIncludeExisting(false), [detail.episode.id]);
    const promptOnly = !!editor && narrationPromptOnly(editor.original, editor.draft);
    const stale = !!editor && (editor.revision !== detail.episode.revision || (!promptOnly && editor.hash !== detail.stateHash) || !current || JSON.stringify(current) !== JSON.stringify(editor.original));
    const operationBusy = busy || pending;
    const writes = narrationPendingWrites(detail);
    const queued = new Map(videoJobs.map((job) => [job.targetId, job]));
    function shotState(detail: NarrationDetail, shot: NarrationShot): ReturnType<typeof taskState> {
        const job = queued.get(shot.id);
        if (job?.status === "queued") return { id: "busy", label: "排队中" };
        if (job?.status === "dispatching") return { id: "busy", label: "提交中" };
        if (job?.status === "failed") return { id: "failed", label: "提交失败", error: job.error };
        return taskState(detail, shot);
    }
    const locked = operationBusy || writes.length > 0 || !!batchWaiting;
    const promptLocked =
        operationBusy || stale || !!detail.needsReview || queued.get(current?.id)?.status === "dispatching" || (dirty && !promptOnly && locked) || writes.some((task) => task.kind !== "video" || !task.targetId || task.targetId === current?.id);
    const shotIndex = editor ? detail.shots.findIndex((shot) => shot.id === editor.draft.id) : -1;
    const focusedIndex = focused ? detail.shots.indexOf(focused) : -1;
    const assetsById = useMemo(() => new Map(detail.assets.map((asset) => [asset.id, asset])), [detail.assets]);
    const cuesById = useMemo(() => new Map(detail.cues.map((cue) => [cue.id, cue])), [detail.cues]);
    const rows = detail.shots.map((shot, index) => ({ shot, index, state: shotState(detail, shot) }));
    const visible = rows.filter(
        ({ shot, index, state }) =>
            review.matches(index) &&
            matchesState(filter, detail, shot, state) &&
            `${index + 1} ${shot.action} ${shot.videoPrompt} ${narrationReferenceIds(shot)
                .map((id) => assetsById.get(id)?.name || "")
                .join(" ")}`
                .toLocaleLowerCase()
                .includes(search.trim().toLocaleLowerCase()),
    );
    const {
        page,
        count: pageCount,
        items: pageRows,
    } = storyboardPage(
        visible,
        visible.findIndex(({ shot }) => shot.id === focused?.id),
    );
    const cardActions = useRef({ openShot, setFocusedId, generationButton, navigate: (id: string, direction: number) => {} });
    cardActions.current = {
        openShot,
        setFocusedId,
        generationButton,
        navigate: (id, direction) => {
            const position = visible.findIndex((item) => item.shot.id === id);
            const next = visible[Math.max(0, Math.min(visible.length - 1, position + direction))];
            if (!next) return;
            setFocusedId(next.shot.id);
            requestAnimationFrame(() => {
                Array.from(gridRef.current?.querySelectorAll<HTMLElement>("[data-shot-id]") || [])
                    .find((card) => card.dataset.shotId === next.shot.id)
                    ?.focus();
            });
        },
    };
    const ready = rows.filter(({ state }) => state.id === "ready").length;
    const promptReady = detail.shots.filter((shot) => narrationPromptReady(detail, shot)).length;

    useEffect(() => {
        setFocusedId(detail.shots[0]?.id || "");
        setEditor(null);
        setSearch("");
        setFilter("all");
        setError("");
    }, [detail.episode.id]);

    useEffect(() => {
        if (!requestedShot) return;
        const shot = detail.shots.find((s) => s.id === requestedShot);
        if (shot) {
            setFocusedId(shot.id);
            setEditor({ draft: { ...shot, assetIds: [...shot.assetIds], cueIds: [...shot.cueIds] }, original: shot, revision: detail.episode.revision, hash: detail.stateHash });
        }
    }, [requestedShot, detail.episode.id]);

    useEffect(() => {
        setMediaError(false);
        setPreviewTake(undefined);
    }, [editor?.draft.id, current?.resourceId]);
    useEffect(() => setMediaError(false), [previewTake?.id]);

    useEffect(() => {
        if (!editor || dirty || pending || !current) return;
        if (editor.revision === detail.episode.revision && editor.hash === detail.stateHash && JSON.stringify(current) === JSON.stringify(editor.original)) return;
        setEditor({ draft: { ...current, assetIds: [...current.assetIds], cueIds: [...current.cueIds] }, original: current, revision: detail.episode.revision, hash: detail.stateHash });
    }, [current, detail.episode.revision, detail.stateHash, dirty, pending, editor]);

    function guardDraft() {
        if (!dirty) return true;
        void message.warning("当前镜头有未保存的修改，请先保存或取消编辑。");
        return false;
    }

    function openShot(shot: NarrationShot) {
        if (pending || !guardDraft()) return;
        setFocusedId(shot.id);
        setEditor({ draft: { ...shot, assetIds: [...shot.assetIds], cueIds: [...shot.cueIds] }, original: shot, revision: detail.episode.revision, hash: detail.stateHash });
        setError("");
    }

    function closeEditor() {
        if (pending || !guardDraft()) return;
        setEditor(null);
        setError("");
    }

    async function perform(task: () => Promise<void>, propagate = false) {
        if (operation.current) {
            if (propagate) throw new Error("正在保存，请稍后重试");
            return;
        }
        operation.current = true;
        setPending(true);
        setError("");
        try {
            await task();
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "操作失败，请重试");
            if (propagate) throw reason;
        } finally {
            operation.current = false;
            setPending(false);
        }
    }

    const cueText = (shot: NarrationShot) => (detail.needsReview ? "SRT 已替换，本镜头的文案关联待核对。" : shot.cueIds.map((id) => cuesById.get(id)?.text || "（未匹配的字幕）").join("\n") || "未关联文案");
    const shotTitle = (shot: NarrationShot) =>
        narrationSceneIds(shot, detail.assets)
            .map((id) => assetsById.get(id)?.name)
            .filter(Boolean)
            .join(" / ") || `第 ${detail.shots.findIndex((item) => item.id === shot.id) + 1} 段`;
    const available = rows
        .filter(
            ({ shot, state }) =>
                state.id !== "busy" &&
                (!shot.resourceId || (includeExisting && (shot.videoStatus === "review" || shot.videoStatus === "stale" || (!shot.videoStatus && shot.assetsStale)))) &&
                narrationPromptReady(detail, shot) &&
                !narrationShotGenerationBlocked(detail, shot),
        )
        .map((row) => row.shot);
    const audioLabel = soundMode === "audible" ? "有声" : "静音";
    const batchSeconds = available.every((shot) => detail.videoRequestSeconds?.[shot.id]) ? available.reduce((sum, shot) => sum + (detail.videoRequestSeconds?.[shot.id] ?? 0), 0) : 0;
    const shortDialogues = available.filter((shot) => detail.videoDialogueWarnings?.[shot.id]).length;
    const batchPrompts = <NarrationPromptBatchButton key={detail.episode.id} studio detail={detail} model={promptModel} disabled={operationBusy || dirty || !!batchWaiting || writes.some((task) => task.kind !== "video" || !task.targetId)} />;
    const batchContinuity = (
        <NarrationContinuityBatch
            followsSmart={workflowContinuity === "smart"}
            key={detail.episode.id + detail.episode.revision + detail.stateHash}
            detail={detail}
            disabled={locked || dirty || !!detail.needsReview}
            save={(shots) => perform(() => onSaveSegments(shots, detail.episode.revision), true)}
        />
    );
    const batchVideos = batchWaiting ? (
        <Button disabled={operationBusy} size="small" onClick={onStopBatch}>
            停止后续提交 · 排队中 {batchWaiting} 段
        </Button>
    ) : (
        onBatchGenerate && (
            <>
                <Checkbox checked={includeExisting} onChange={(event) => setIncludeExisting(event.target.checked)}>
                    重拍需核对或旧版的视频
                </Checkbox>
                <Popconfirm
                    title={`批量生成 ${available.length} 段视频？`}
                    description={`${audioLabel}模式${batchSeconds ? `，预计请求 ${batchSeconds} 秒` : ""}。将生成 ${available.filter((s) => !s.resourceId).length} 段缺失视频，重拍 ${available.filter((s) => s.resourceId).length} 段已有视频。${shortDialogues ? `其中 ${shortDialogues} 段对白可能超出时长，建议先核对。` : ""}按作品并发数后台排队，关联段等待前镜采用。使用已保存的提示词，按实际模型用量计费。关闭页面后仍会继续。`}
                    onConfirm={() => perform(() => onBatchGenerate(available, detail.episode.revision))}
                >
                    <Button type="primary" size="small" icon={<Play size={13} />} disabled={operationBusy || !canGenerate || detail.needsReview || !available.length}>
                        批量生成视频{available.length ? " · " + available.length : ""}
                    </Button>
                </Popconfirm>
            </>
        )
    );
    function generationButton(shot: NarrationShot, revision: number, extraDisabled = false) {
        const state = shotState(detail, shot);
        if (narrationPromptStatus(shot) === "review")
            return (
                <Button size="small" disabled={pending || extraDisabled} onClick={() => openShot(shot)}>
                    核对提示词
                </Button>
            );
        return (
            <Popconfirm
                title={`生成第 ${detail.shots.findIndex((item) => item.id === shot.id) + 1} 段视频？`}
                description={`${audioLabel}模式${detail.videoRequestSeconds?.[shot.id] ? `，预计请求 ${detail.videoRequestSeconds[shot.id]} 秒` : ""}，按渠道规则计费。原分镜时间不变，可在成片页调整取用区间。${detail.videoDialogueWarnings?.[shot.id] || ""}`}
                onConfirm={() => perform(() => onGenerate(shot, revision))}
            >
                <Button
                    size="small"
                    type={shot.resourceId ? "default" : "primary"}
                    icon={<Play size={13} />}
                    disabled={operationBusy || narrationShotGenerationBlocked(detail, shot) || !canGenerate || extraDisabled || detail.needsReview || state.id === "busy" || !shot.videoPrompt.trim()}
                >
                    {state.id === "busy" ? state.label : shot.resourceId ? "重新生成" : "生成视频"}
                </Button>
            </Popconfirm>
        );
    }

    const nextSegment = detail.shots[shotIndex + 1];
    const crossesScenes = !!current && !!nextSegment && new Set([...narrationSceneIds(current, detail.assets), ...narrationSceneIds(nextSegment, detail.assets)]).size > 1;
    const mergeTooLong = !!current && !!nextSegment && exceedsModelDuration(nextSegment.endMs - current.startMs);
    const mergedRefCount = current && nextSegment ? new Set([...narrationReferenceIds(current), ...narrationReferenceIds(nextSegment)]).size : 0;
    const referenceWarning = referenceLimit && mergedRefCount > referenceLimit ? `两段共关联 ${mergedRefCount} 个参考资产，作品设置上限为 ${referenceLimit}，请核对合并后的参考顺序。` : "";
    function promptPreview(shot: NarrationShot) {
        const body = shot.videoPrompt;
        const { matches } = narrationMentions(body, detail.mentionNames?.[shot.id] ?? {}, [], soundMode === "audible");
        const selected = new Set(narrationReferenceIds(shot));
        const parts = [];
        let start = 0;
        for (const { offset, text, name, id } of matches) {
            const asset = assetsById.get(id);
            parts.push(body.slice(start, offset));
            parts.push(
                asset?.resourceId && selected.has(id) ? (
                    <mark className="drama-sdx-mention" key={offset} title={asset.name}>
                        <img className="inline-block size-4 rounded-sm object-cover align-middle" loading="lazy" src={resourceFileUrl(asset.resourceId)} alt="" />@{name}
                    </mark>
                ) : (
                    name
                ),
            );
            start = offset + text.length;
        }
        return [...parts, body.slice(start)];
    }
    function references(shot: NarrationShot) {
        return (
            <div className="narration-studio-references">
                {narrationReferenceIds(shot).map((id) => {
                    const asset = assetsById.get(id);
                    return (
                        <button
                            key={id}
                            type="button"
                            onClick={() => {
                                if (guardDraft()) onOpenAssets?.(id);
                            }}
                            disabled={!onOpenAssets}
                            title={asset?.name || "未匹配资产"}
                        >
                            <span>{asset?.resourceId ? <img loading="lazy" src={resourceFileUrl(asset.resourceId)} alt={asset.name} /> : <ImageIcon size={18} />}</span>
                            <span>{asset?.name || "未匹配资产"}</span>
                        </button>
                    );
                })}
            </div>
        );
    }

    return (
        <section className="narration-studio-view" data-layout={layout} aria-label="本集片场">
            <div className={layout === "pipeline" ? "narration-studio-board drama-sheet" : "narration-studio-board"}>
                {layout === "pipeline" ? (
                    <div className="drama-sheet-tools">
                        <BoardLayoutControl value={layout} onChange={setLayout} />
                        <span className="drama-sheet-divider" />
                        <Dropdown
                            trigger={["click"]}
                            menu={{
                                selectedKeys: [filter],
                                items: FILTERS.map(({ id, label }) => ({ key: id, label: label + " · " + (id === "all" ? rows.length : rows.filter((r) => matchesState(id, detail, r.shot, r.state)).length) })),
                                onClick: ({ key }) => setFilter(key as typeof filter),
                            }}
                        >
                            <button type="button" className="drama-sheet-tool" aria-label="筛选生成段状态">
                                <ListFilter size={14} />
                                {FILTERS.find((f) => f.id === filter)?.label}
                            </button>
                        </Dropdown>
                        {review.selector}
                        {batchContinuity}
                        {batchPrompts}
                        {onSettings && (
                            <button type="button" className="drama-sheet-tool" onClick={onSettings}>
                                <Settings size={14} />
                                批产设置
                            </button>
                        )}
                        <Popover
                            trigger="click"
                            content={
                                <div className="narration-asset-options">
                                    <Input aria-label="搜索镜头" placeholder="段号、动作或场景" value={search} onChange={(e) => setSearch(e.target.value)} allowClear />
                                    {videoModelControl}
                                </div>
                            }
                        >
                            <button type="button" className="drama-sheet-tool" aria-label="搜索与模型">
                                <Search size={14} />
                                搜索与模型
                            </button>
                        </Popover>
                        <span className="drama-sheet-tools-space" />
                        <StoryboardPagination page={page} count={pageCount} onPage={(next) => setFocusedId(visible[next * STORYBOARD_PAGE_SIZE].shot.id)} />
                        <button type="button" className="drama-sheet-tool" disabled={!onOpenAssets} onClick={() => onOpenAssets?.()}>
                            <Library size={14} />
                            资产库
                        </button>
                        {batchVideos}
                    </div>
                ) : (
                    <>
                        <div className="narration-studio-toolbar">
                            <BoardLayoutControl value={layout} onChange={setLayout} />
                            <span>
                                <b>{detail.shots.length}</b> 段 · {detail.shots.reduce((n, s) => n + narrationFrames(s).length, 0)} 镜
                            </span>
                            <span>{(detail.episode.durationMs / 1000).toFixed(1)} 秒</span>
                            <span className="narration-studio-meter">
                                提示词 <progress value={promptReady} max={Math.max(1, detail.shots.length)} /> {promptReady}/{detail.shots.length}
                            </span>
                            <span className="narration-studio-meter">
                                视频 <progress value={ready} max={Math.max(1, detail.shots.length)} /> {ready}/{detail.shots.length}
                            </span>
                            <div className="narration-studio-model">{videoModelControl}</div>
                            {batchVideos}
                            <StoryboardPagination page={page} count={pageCount} onPage={(next) => setFocusedId(visible[next * STORYBOARD_PAGE_SIZE].shot.id)} />
                        </div>
                        <div className="narration-studio-filters">
                            <Input aria-label="搜索镜头" placeholder="段号、动作或场景" prefix={<Search size={14} />} value={search} onChange={(event) => setSearch(event.target.value)} allowClear />
                            {review.selector}
                            {batchContinuity}
                            {batchPrompts}
                            <div role="group" aria-label="生成段状态筛选">
                                {FILTERS.map(({ id, label }) => (
                                    <button type="button" className="drama-filter" key={id} aria-pressed={filter === id} onClick={() => setFilter(id)}>
                                        {label} <b>{id === "all" ? rows.length : rows.filter(({ shot, state }) => matchesState(id, detail, shot, state)).length}</b>
                                    </button>
                                ))}
                            </div>
                        </div>
                    </>
                )}
                <div className="narration-studio-scroll thin-scrollbar">
                    {!editor && error && (
                        <div role="alert" className="narration-studio-error">
                            <AlertCircle size={15} />
                            {error}
                        </div>
                    )}
                    {!detail.shots.length ? (
                        <WorkspaceState icon="projects" title="本集还没有分镜" description="先按本集 SRT 规划画面与动作。" action={<div className="narration-studio-planning">{planningControls}</div>} />
                    ) : !visible.length ? (
                        <WorkspaceNoResultsState
                            icon="projects"
                            query={search}
                            title="没有匹配的镜头"
                            onClear={() => {
                                setSearch("");
                                setFilter("all");
                                review.clear();
                            }}
                        />
                    ) : layout === "pipeline" ? (
                        <div ref={attachGrid} className="drama-sheet-list" aria-label="分镜流水线">
                            <PipelineTableHead scriptLabel="动作与原字幕" />
                            {pageRows.map(({ shot, index, state }) => (
                                <article className="drama-sheet-row" key={shot.id} data-active={focused?.id === shot.id} onFocus={() => setFocusedId(shot.id)} onClick={() => setFocusedId(shot.id)} aria-label={`第 ${index + 1} 段`}>
                                    <div className="drama-sheet-id">
                                        <strong>{String(index + 1).padStart(2, "0")}</strong>
                                        <small>{((shot.endMs - shot.startMs) / 1000).toFixed(1)} 秒</small>
                                    </div>
                                    <div className="drama-sheet-version">
                                        <PipelineVideoCover key={`${shot.resourceId}:${shot.sourceInMs ?? 0}`} shot={shot} index={index} aspectRatio={aspectRatio} observeCard={observeCard} onOpen={() => openShot(shot)} />
                                        <Status state={state} />
                                    </div>
                                    <div className="drama-sheet-refs">
                                        {references(shot)}
                                        <button className="drama-sheet-tool" type="button" onClick={() => openShot(shot)}>
                                            管理参考资产
                                        </button>
                                    </div>
                                    <button type="button" className="drama-sheet-dialogue" onClick={() => openShot(shot)}>
                                        <span className="drama-sheet-dialogue-text">{shot.videoPrompt ? promptPreview(shot) : "编辑视频提示词"}</span>
                                    </button>
                                    <div className="drama-sheet-script">
                                        <button type="button" className="drama-sheet-dialogue" onClick={() => openShot(shot)}>
                                            <b>{shot.action || "编辑动作"}</b>
                                            <span className="drama-sheet-dialogue-text">
                                                {shot.cueIds
                                                    .map((id) => cuesById.get(id)?.text)
                                                    .filter(Boolean)
                                                    .join(" ")}
                                            </span>
                                        </button>
                                    </div>
                                    <div className="drama-sheet-actions">
                                        {generationButton(shot, detail.episode.revision)}
                                        <button type="button" className="drama-sheet-tool" aria-label={`编辑第 ${index + 1} 段`} onClick={() => openShot(shot)}>
                                            <Pencil size={14} />
                                            详情
                                        </button>
                                    </div>
                                </article>
                            ))}
                        </div>
                    ) : (
                        <div className={`narration-studio-grid ${aspectRatio === "16:9" || aspectRatio === "4:3" ? "is-landscape" : ""}`} ref={attachGrid} role="list" aria-label="分镜卡片">
                            {pageRows.map(({ shot, index, state }) => (
                                <NarrationStoryboardCard
                                    key={shot.id}
                                    shot={shot}
                                    index={index}
                                    stateId={state.id}
                                    stateLabel={state.label}
                                    stateError={state.error}
                                    focused={focused?.id === shot.id}
                                    assetsById={assetsById}
                                    cuesById={cuesById}
                                    observeCard={observeCard}
                                    actions={cardActions}
                                    aspectRatio={aspectRatio}
                                    requestSeconds={requestSeconds(shot)}
                                    maxSeconds={maxSeconds}
                                    modelLabel={defaultVideoModel?.label || "作品默认模型"}
                                    durationMs={detail.videoTakes?.[shot.id]?.find((take) => take.resourceId === shot.resourceId)?.durationMs || 0}
                                    revision={detail.episode.revision}
                                    generationDisabled={operationBusy || narrationShotGenerationBlocked(detail, shot) || !canGenerate || detail.needsReview}
                                />
                            ))}
                        </div>
                    )}
                </div>
            </div>
            {layout === "grid" && (
                <aside className="narration-studio-inspector" aria-label="生成段检查器">
                    <header>
                        <div>
                            <span>生成段检查器</span>
                            <h3>{focused ? `第 ${focusedIndex + 1} 段` : "当前工作"}</h3>
                        </div>
                        {focused && <Status state={shotState(detail, focused)} />}
                    </header>
                    <div className="narration-studio-inspector-scroll thin-scrollbar">
                        {!focused ? (
                            <p className="narration-studio-note">生成分镜后，在这里查看画面、提示词和参考资产。</p>
                        ) : (
                            <>
                                <section>
                                    <div className="narration-studio-block-head">
                                        <Film size={14} />
                                        画面与动作
                                    </div>
                                    <p>{focused.action || "尚未填写画面动作"}</p>
                                    <div className="narration-studio-inspector-actions">
                                        <Button size="small" icon={<ChevronLeft size={14} />} aria-label="检查上一镜头" disabled={focusedIndex <= 0} onClick={() => setFocusedId(detail.shots[focusedIndex - 1].id)} />
                                        <Button size="small" onClick={() => openShot(focused)} icon={<Play size={13} />}>
                                            打开镜头
                                        </Button>
                                        <Button size="small" icon={<ChevronRight size={14} />} aria-label="检查下一镜头" disabled={focusedIndex >= detail.shots.length - 1} onClick={() => setFocusedId(detail.shots[focusedIndex + 1].id)} />
                                    </div>
                                </section>
                                <section>
                                    <div className="narration-studio-block-head">
                                        <FileText size={14} />
                                        视频提示词
                                        <Button size="small" type="text" icon={<Pencil size={13} />} onClick={() => openShot(focused)}>
                                            编辑
                                        </Button>
                                    </div>
                                    <p className="narration-studio-prompt">{focused.videoPrompt ? promptPreview(focused) : "尚未填写视频提示词"}</p>
                                </section>
                                <section>
                                    <div className="narration-studio-block-head">
                                        <ImageIcon size={14} />
                                        参考资产<span>{narrationReferenceIds(focused).length} 项</span>
                                    </div>
                                    {narrationReferenceIds(focused).length ? references(focused) : <p className="narration-studio-note">当前镜头没有关联资产。</p>}
                                </section>
                                <section>
                                    <div className="narration-studio-block-head">
                                        <FileText size={14} />
                                        对应文案
                                    </div>
                                    <p>{cueText(focused)}</p>
                                </section>
                                <section>
                                    <div className="narration-studio-block-head">
                                        <Video size={14} />
                                        生成状态
                                    </div>
                                    <div className="narration-studio-state-grid">
                                        <span>
                                            视频
                                            <b>
                                                {focused.resourceId ? (
                                                    <>
                                                        <Check size={13} />
                                                        已采用素材
                                                    </>
                                                ) : (
                                                    "暂无素材"
                                                )}
                                            </b>
                                        </span>
                                        <span>
                                            画幅<b>{aspectRatio}</b>
                                        </span>
                                        <span>
                                            镜头时长<b>{((focused.endMs - focused.startMs) / 1000).toFixed(1)} 秒</b>
                                        </span>
                                        <span>
                                            声音<b>外部配音</b>
                                        </span>
                                    </div>
                                    {shotState(detail, focused).error && (
                                        <div role="alert" className="narration-studio-error">
                                            {shotState(detail, focused).error}
                                        </div>
                                    )}
                                </section>
                            </>
                        )}
                    </div>
                </aside>
            )}
            <AppModal open={!!editor} onCancel={closeEditor} title={null} footer={null} closable={false} flush centered width="min(1360px, calc(100vw - 48px))" rootClassName="drama-root drama-sd-root" aria-label="镜头制作详情">
                {editor && (
                    <div className="drama-sd">
                        <header className="drama-sd-head">
                            <div className="min-w-0">
                                <div className="drama-eyebrow">
                                    第 {episodeNumber} 集 · 第 {shotIndex + 1} / {detail.shots.length} 段 · 全集镜头 {detail.shots.slice(0, shotIndex).reduce((sum, shot) => sum + narrationFrames(shot).length, 0) + 1}–
                                    {detail.shots.slice(0, shotIndex).reduce((sum, shot) => sum + narrationFrames(shot).length, 0) + narrationFrames(editor.draft).length}
                                </div>
                                <div className="drama-sd-title">
                                    <h2>{shotTitle(editor.draft)}</h2>
                                    <span className="drama-sdx-total">总时长 {((editor.draft.endMs - editor.draft.startMs) / 1000).toFixed(1)}s</span>
                                    {current && <Status state={shotState(detail, current)} />}
                                </div>
                            </div>
                            <div className="drama-sd-nav">
                                {onOpenCopy && current && (
                                    <Button disabled={dirty || stale || operationBusy} onClick={() => onOpenCopy(current)}>
                                        定位文案
                                    </Button>
                                )}
                                <Dropdown
                                    trigger={["click"]}
                                    menu={{
                                        items: [
                                            { key: "previs", label: "3D 导演台", icon: <Box className="size-4" />, onClick: () => void perform(() => onOpenCanvas(editor.draft, "previs")) },
                                            { key: "timeline", label: "动画时间轴", icon: <Film className="size-4" />, onClick: () => void perform(() => onOpenCanvas(editor.draft, "timeline")) },
                                            { key: "canvas", label: "自由画布", icon: <Brush className="size-4" />, onClick: () => void perform(() => onOpenCanvas(editor.draft, "canvas")) },
                                        ],
                                    }}
                                    disabled={operationBusy || dirty || stale}
                                >
                                    <Button icon={<Brush className="size-4" />} loading={pending} disabled={operationBusy || dirty || stale}>
                                        精修镜头 <ChevronDown className="size-3.5" />
                                    </Button>
                                </Dropdown>
                                <SegmentNavigation
                                    disabled={pending}
                                    previousDisabled={shotIndex <= 0}
                                    nextDisabled={shotIndex < 0 || shotIndex >= detail.shots.length - 1}
                                    onPrevious={() => openShot(detail.shots[shotIndex - 1])}
                                    onNext={() => openShot(detail.shots[shotIndex + 1])}
                                    onClose={closeEditor}
                                />
                            </div>
                        </header>
                        {error && (
                            <div role="alert" className="narration-studio-error">
                                <AlertCircle size={15} />
                                {error}
                            </div>
                        )}
                        {stale && (
                            <div role="alert" className="narration-studio-warning">
                                本集已更新。请取消编辑后重新打开镜头，再继续保存或生成。
                            </div>
                        )}
                        <div className="drama-sdx-body">
                            <div className="drama-sdx-main thin-scrollbar">
                                <NarrationVideoControls
                                    key={`controls:${editor.draft.id}`}
                                    detail={detail}
                                    shot={editor.draft}
                                    audible={soundMode === "audible"}
                                    defaultModel={defaultVideoModel}
                                    promptModel={promptModel}
                                    aspectRatio={aspectRatio}
                                    disabled={operationBusy || narrationShotGenerationBlocked(detail, editor.draft) || dirty || stale}
                                    canGenerate={canGenerate}
                                    running={!!current && shotState(detail, current).id === "busy"}
                                    queued={!!current && queued.get(current.id)?.status === "queued"}
                                    editingDisabled={locked || stale}
                                    promptDisabled={promptLocked}
                                    dirty={dirty}
                                    onShotChange={(draft) => setEditor({ ...editor, draft })}
                                    onOpenAssets={onOpenAssets}
                                    onSave={(draft = editor.draft, rewrite) =>
                                        perform(async () => {
                                            await onSave(draft, editor.revision, rewrite);
                                            setEditor((value) => (value ? { ...value, draft, original: draft } : value));
                                        }, true)
                                    }
                                />
                                <NarrationSegmentShots
                                    key={`shots:${editor.draft.id}`}
                                    detail={detail}
                                    shot={editor.draft}
                                    disabled={locked || stale}
                                    onChange={(draft) => setEditor({ ...editor, draft })}
                                    onDiscuss={(frame) => {
                                        if (!guardDraft()) return;
                                        useGlobalAgentStore.getState().requestPrefill({
                                            text: `请读取这部文案解说的最新分镜并优化当前镜头，保留 SRT 文案和时间码。段 ID：${editor.draft.id}；镜头 ID：${frame.id}；动作：${frame.action}`,
                                            displayText: `讨论镜头 ${narrationFrames(editor.draft).findIndex((item) => item.id === frame.id) + 1}`,
                                            target: { canvasId: "", pageContext: { kind: "narration", projectId: detail.episode.projectId, episodeId: detail.episode.id, shotId: editor.draft.id, view: "studio" } },
                                        });
                                        setEditor(null);
                                    }}
                                    onSave={() =>
                                        perform(async () => {
                                            if (dirty) {
                                                await onSave(editor.draft, editor.revision);
                                                setEditor((value) => (value ? { ...value, original: value.draft } : value));
                                            }
                                        }, true)
                                    }
                                />
                                <details className="drama-sdx-section">
                                    <summary>调整生成段</summary>{" "}
                                    <div className="narration-video-actions">
                                        <Popconfirm
                                            title={crossesScenes ? "跨场合并这两段？" : "与下一段合并生成？"}
                                            description={`${crossesScenes ? "这两段涉及不同场景，合并后请核对切镜和场景参考。" : ""}${referenceWarning}保留逐镜内容与 SRT 时间。已有视频解除采用，原提示词可在新段恢复。合并后请重新生成或核对提示词。`}
                                            onConfirm={() =>
                                                perform(async () => {
                                                    await onSaveSegments(mergeNarrationSegments(detail.shots, shotIndex, detail.assets), editor.revision);
                                                    setEditor(null);
                                                })
                                            }
                                        >
                                            <Button
                                                size="small"
                                                title={mergeTooLong ? "合并后的时长超出当前模型档位" : undefined}
                                                disabled={locked || dirty || stale || detail.needsReview || mergeTooLong || !nextSegment || editor.draft.endMs !== nextSegment.startMs}
                                            >
                                                与下一段合并
                                            </Button>
                                        </Popconfirm>
                                        <Popconfirm
                                            title="按原分镜拆开本段？"
                                            description="每镜拆为一个生成段。SRT 时间轴不变，原段视频解除采用，新段可恢复原段提示词后核对，或重新生成提示词。"
                                            onConfirm={() =>
                                                perform(async () => {
                                                    await onSaveSegments(splitNarrationSegment(detail.shots, shotIndex), editor.revision);
                                                    setEditor(null);
                                                })
                                            }
                                        >
                                            <Button size="small" disabled={locked || dirty || stale || detail.needsReview || (editor.draft.frames?.length ?? 0) < 2}>
                                                按分镜拆段
                                            </Button>
                                        </Popconfirm>
                                    </div>
                                    <Button icon={<Upload size={15} />} disabled={locked || dirty || stale || detail.needsReview} onClick={() => uploadInput.current?.click()}>
                                        上传镜头视频
                                    </Button>
                                    <input
                                        ref={uploadInput}
                                        type="file"
                                        accept="video/*"
                                        hidden
                                        aria-label="上传镜头视频文件"
                                        disabled={locked || dirty || stale || detail.needsReview}
                                        onChange={(event) => {
                                            const file = event.target.files?.[0];
                                            event.target.value = "";
                                            if (file)
                                                void perform(async () => {
                                                    await onUpload(editor.draft, file, editor.revision);
                                                    setEditor(null);
                                                });
                                        }}
                                    />
                                </details>
                            </div>
                            <aside className="drama-sdx-side thin-scrollbar" aria-label="本段视频">
                                <div className="drama-sdx-side-head">
                                    <strong>第 {shotIndex + 1} 段视频</strong>
                                    {current && <Status state={shotState(detail, current)} />}
                                </div>
                                <div className={`drama-sg-video ${previewTake && previewTake.resourceId !== current?.resourceId ? "is-preview" : ""}`} style={{ aspectRatio: aspectRatio.replace(":", "/") }}>
                                    {(previewTake?.resourceId || current?.resourceId) && !mediaError ? (
                                        <video
                                            ref={reviewVideo}
                                            key={previewTake?.resourceId || current?.resourceId}
                                            controls
                                            muted={soundMode !== "audible"}
                                            playsInline
                                            preload="metadata"
                                            src={resourceFileUrl((previewTake?.resourceId || current?.resourceId)!)}
                                            aria-label="镜头视频预览"
                                            onError={() => setMediaError(true)}
                                        />
                                    ) : (
                                        <div className={`drama-sg-video-empty ${current && shotState(detail, current).id === "busy" ? "is-busy" : ""}`}>
                                            <Film className="size-5" />
                                            <span>{mediaError ? "视频暂时无法播放" : current ? shotState(detail, current).label : "待生成视频"}</span>
                                            <small>
                                                {(editor.draft.endMs - editor.draft.startMs) / 1000}s · {soundMode === "audible" ? "有声画面" : "静音画面"}，解说配音在成片中导入
                                            </small>
                                            {mediaError && (
                                                <Button size="small" onClick={() => setMediaError(false)}>
                                                    重试播放
                                                </Button>
                                            )}
                                        </div>
                                    )}
                                </div>
                                {current?.resourceId && !mediaError && (!previewTake || previewTake.resourceId === current.resourceId) && (
                                    <NarrationStudioReview
                                        detail={detail}
                                        index={shotIndex}
                                        issues={review.issues[shotIndex]}
                                        onToggle={review.toggle}
                                        onSeek={(ms) => {
                                            if (reviewVideo.current) reviewVideo.current.currentTime = ms / 1000;
                                        }}
                                    />
                                )}
                                {previewTake && previewTake.resourceId !== current?.resourceId && (
                                    <div className="drama-sdx-preview-banner" role="status">
                                        <span>
                                            正在预览 V{(detail.videoTakes?.[editor.draft.id]?.findIndex((take) => take.id === previewTake.id) ?? 0) + 1} · {previewTake.contentDurationMs ? `正片标记 ${previewTake.contentDurationMs / 1000} 秒` : "全段素材"}
                                            {previewTake.model ? ` · ${previewTake.model}` : ""}，当前版本未改
                                        </span>
                                        <Button size="small" onClick={() => setPreviewTake(undefined)}>
                                            回到当前版本
                                        </Button>
                                    </div>
                                )}
                                {current && shotState(detail, current).error && (
                                    <div role="alert" className="drama-sd-error">
                                        {shotState(detail, current).error}
                                    </div>
                                )}
                                <dl className="drama-sdx-facts">
                                    <div>
                                        <dt>当前版默认入片</dt>
                                        <dd>{current?.resourceId ? `${((current.endMs - current.startMs) / 1000).toFixed(2)} 秒` : "—"}</dd>
                                    </div>
                                    <div>
                                        <dt>上次花费</dt>
                                        <dd>
                                            {(() => {
                                                const billing = detail.tasks.find((task) => task.kind === "video" && task.targetId === editor.draft.id)?.billing;
                                                return billing?.status === "settled" && billing.chargedMicrocredits !== undefined ? `${(billing.chargedMicrocredits / 1000000).toLocaleString("zh-CN", { maximumFractionDigits: 2 })} 积分` : "—";
                                            })()}
                                        </dd>
                                    </div>
                                </dl>
                                {!!detail.videoTakes?.[editor.draft.id]?.length && (
                                    <ProductionTakeList
                                        takes={[...detail.videoTakes[editor.draft.id]].reverse().map((take, index) => ({
                                            ...take,
                                            version: detail.videoTakes![editor.draft.id].length - index,
                                            current: take.resourceId === current?.resourceId,
                                            sourceLabel: ({ generated: "生成", uploaded: "上传", canvas: "来自画布", existing: "原有素材", adopted: "采用" } as Record<string, string>)[take.source] || take.source,
                                            meta: `${take.contentDurationMs ? `正片标记 ${take.contentDurationMs / 1000} 秒` : "全段素材"} · 记录 ${(take.durationMs / 1000).toFixed(2)} 秒${take.model ? ` · ${take.model.replace(/^minimax-/i, "")}` : ""}`,
                                        }))}
                                        previewTakeId={previewTake?.id}
                                        previewLabel={(take) => `预览 V${take.version}`}
                                        onPreview={setPreviewTake}
                                        renderAction={(take) =>
                                            !take.current && (
                                                <Popconfirm
                                                    title="将此版本设为当前视频？"
                                                    description="只改本段当前版本，成片需要重新合成。不会重新生成，也不删除其他版本。"
                                                    okText="设为当前"
                                                    cancelText="取消"
                                                    onConfirm={() => perform(() => onRestore(editor.draft, take))}
                                                >
                                                    <Button type="link" size="small" className="drama-take-switch" loading={pending} disabled={locked || dirty || stale}>
                                                        设为当前
                                                    </Button>
                                                </Popconfirm>
                                            )
                                        }
                                    />
                                )}
                            </aside>
                        </div>
                        <footer className="narration-shot-dialog-foot" hidden={!dirty}>
                            <span>{dirty ? "有未保存的修改" : "已与本集分镜同步"}</span>
                            <Button
                                disabled={pending}
                                onClick={() => {
                                    setEditor(null);
                                    setError("");
                                }}
                            >
                                取消编辑
                            </Button>
                            <Button
                                type="primary"
                                loading={pending}
                                disabled={(promptOnly ? promptLocked : locked || stale) || !dirty}
                                onClick={() =>
                                    void perform(async () => {
                                        await onSave(editor.draft, editor.revision);
                                        setEditor(null);
                                    })
                                }
                            >
                                保存镜头
                            </Button>
                        </footer>
                    </div>
                )}
            </AppModal>
        </section>
    );
}

function PipelineVideoCover({ shot, index, aspectRatio, observeCard, onOpen }: { shot: NarrationShot; index: number; aspectRatio: string; observeCard: ObserveStoryboardCard; onOpen: () => void }) {
    const [visible, setVisible] = useState(() => typeof IntersectionObserver === "undefined");
    const [failed, setFailed] = useState(false);
    const attach = useCallback((button: HTMLButtonElement | null) => (button ? observeCard(button, setVisible) : undefined), [observeCard]);
    return (
        <button ref={attach} className="drama-sheet-take-card" style={previewBoxStyle(aspectRatio)} type="button" onClick={onOpen} aria-label={shot.resourceId ? `预览第 ${index + 1} 段视频并查看历史版本` : `打开第 ${index + 1} 段待生成视频`}>
            {!shot.resourceId ? (
                <>
                    <Film size={14} />
                    <small>待生成视频</small>
                </>
            ) : failed ? (
                <Film size={14} aria-label="封面暂不可用" />
            ) : (
                visible && (
                    <video
                        aria-hidden
                        className="absolute inset-0 size-full object-cover pointer-events-none"
                        src={resolveResourceVariantUrl(`resource:${shot.resourceId}`, "playback")}
                        muted
                        playsInline
                        preload="metadata"
                        onLoadedMetadata={({ currentTarget: video }) => {
                            // Seek just past zero so metadata-only loading also decodes a cover frame.
                            const start = Math.max(0.001, (shot.sourceInMs ?? 0) / 1000);
                            video.currentTime = start < video.duration ? start : 0;
                        }}
                        onError={() => setFailed(true)}
                    />
                )
            )}
        </button>
    );
}

const NARRATION_CARD_CLASSES = {
    number: "narration-studio-number",
    title: "narration-studio-card-title",
    body: "narration-studio-card-body",
    cover: "narration-studio-cover",
    duration: "narration-cover-duration",
    play: "narration-studio-play",
    main: "narration-studio-card-main",
    meta: "narration-studio-card-meta",
};
const NarrationStoryboardCard = memo(function NarrationStoryboardCard({
    shot,
    index,
    stateId,
    stateLabel,
    stateError,
    focused,
    assetsById,
    cuesById,
    observeCard,
    actions,
    aspectRatio,
    requestSeconds,
    maxSeconds,
    modelLabel,
    durationMs,
    revision,
    generationDisabled,
}: {
    shot: NarrationShot;
    index: number;
    stateId: StateId;
    stateLabel: string;
    stateError?: string;
    focused: boolean;
    assetsById: Map<string, NarrationDetail["assets"][number]>;
    cuesById: Map<string, NarrationDetail["cues"][number]>;
    observeCard: ObserveStoryboardCard;
    actions: RefObject<{ openShot: (shot: NarrationShot) => void; setFocusedId: (id: string) => void; navigate: (id: string, direction: number) => void; generationButton: (shot: NarrationShot, revision: number, disabled?: boolean) => ReactNode }>;
    aspectRatio: string;
    requestSeconds: string;
    maxSeconds: number;
    modelLabel: string;
    durationMs: number;
    revision: number;
    generationDisabled: boolean;
}) {
    const state = { id: stateId, label: stateLabel, error: stateError };
    const sceneAssets = (shot.sceneIds ?? shot.assetIds).map((id) => assetsById.get(id)).filter((a) => a?.kind === "scene");
    const cover =
        sceneAssets.find((asset) => asset?.resourceId) ||
        narrationReferenceIds(shot)
            .map((id) => assetsById.get(id))
            .find((asset) => asset?.resourceId);
    return (
        <StoryboardCard
            observeCard={observeCard}
            classes={NARRATION_CARD_CLASSES}
            number={String(index + 1).padStart(2, "0")}
            title={sceneAssets.map((a) => a?.name).join(" / ") || `第 ${index + 1} 段`}
            article={{
                role: "listitem",
                tabIndex: 0,
                "aria-label": `第 ${index + 1} 段，${state.label}`,
                className: `narration-studio-card is-${state.id}`,
                "data-current": focused,
                "data-shot-id": shot.id,
                onClick: () => actions.current.setFocusedId(shot.id),
                onKeyDown: (event) => {
                    if (event.target !== event.currentTarget) return;
                    if (event.key === "Enter") {
                        event.preventDefault();
                        actions.current.openShot(shot);
                    } else if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
                        event.preventDefault();
                        actions.current.navigate(shot.id, event.key === "ArrowRight" ? 1 : -1);
                    }
                },
            }}
            trailing={
                <button className="narration-studio-inspect-button" type="button" aria-label={`查看第 ${index + 1} 段检查器`} aria-pressed={focused} onClick={() => actions.current.setFocusedId(shot.id)}>
                    检查
                </button>
            }
            coverResourceId={cover?.resourceId}
            coverAlt="镜头参考图"
            openLabel={`打开第 ${index + 1} 段`}
            onOpen={() => actions.current.openShot(shot)}
            aspectRatio={aspectRatio}
            hasVideo={Boolean(shot.resourceId)}
            duration={durationMs ? `${(durationMs / 1000).toFixed(1)}s` : undefined}
            meta={
                <>
                    <Status state={state} />
                    <span>
                        {narrationFrames(shot).length} 镜 · 分镜合计 {((shot.endMs - shot.startMs) / 1000).toFixed(1)}s
                    </span>
                    {requestSeconds && <span>请求时长 {requestSeconds}</span>}
                    {maxSeconds > 0 && <span>模型上限 {maxSeconds}s</span>}
                </>
            }
            footer={
                <>
                    <span>{modelLabel}</span>
                    <Button size="small" icon={<Pencil size={13} />} onClick={() => actions.current.openShot(shot)}>
                        编辑提示词
                    </Button>
                    {actions.current.generationButton(shot, revision, generationDisabled)}
                </>
            }
        >
            {(thumbnailsVisible) => (
                <>
                    {" "}
                    <div className="narration-card-references">
                        {narrationReferenceIds(shot).map((id) => {
                            const asset = assetsById.get(id);
                            return (
                                <button type="button" key={id} title={asset?.name || id} onClick={() => actions.current.openShot(shot)}>
                                    {asset?.resourceId && <StoryboardThumbnail resourceId={asset.resourceId} alt="" visible={thumbnailsVisible} />}
                                    <span>{asset?.resourceId ? (asset.kind === "scene" ? "场景" : asset.kind === "character" ? "角色" : asset.kind === "prop" ? "道具" : "素材") : "缺图"}</span>
                                </button>
                            );
                        })}
                    </div>
                    <button type="button" className="narration-studio-card-action" onClick={() => actions.current.openShot(shot)}>
                        {shot.action || "尚未填写画面动作"}
                    </button>
                    <ol className="narration-card-frames">
                        {narrationFrames(shot)
                            .slice(0, 3)
                            .map((frame, number) => (
                                <li key={frame.id}>
                                    <b>{number + 1}</b>
                                    <span>{frame.cueIds.map((id) => cuesById.get(id)?.text || "").join(" ") || frame.action}</span>
                                </li>
                            ))}
                        {narrationFrames(shot).length > 3 && <li>还有 {narrationFrames(shot).length - 3} 镜</li>}
                    </ol>
                </>
            )}
        </StoryboardCard>
    );
});
