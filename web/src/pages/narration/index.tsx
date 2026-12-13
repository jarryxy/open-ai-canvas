import { SegmentedControl } from "@/components/ui/base/segmented-control";
import { isTypingTarget } from "../projects/studio/use-studio";
import { narrationSummaryStage } from "@/lib/narration/progress";
import { progressFillStyle } from "@/lib/progress-fill";
import { ShotTextField } from "@/components/production/script-controls";
import { narrationNeedsPolling, narrationEpisodeProgress } from "@/lib/narration/progress";
import { narrationPendingWrites, narrationPlanGenerationBlocked, narrationPromptOnly } from "@/lib/narration/task-conflicts";
import { submitNarrationVideos } from "@/lib/narration/video-batch";
import { applyNarrationShotEdit, selectNarrationShotCues } from "@/lib/narration/cue-editing";
import { NarrationReviewActions } from "./narration-review-actions";
import { NarrationSegmentShots } from "./narration-segment-shots";
import { NarrationPromptBatchButton } from "./narration-prompt-batch";
import { NarrationPromptRewrite } from "./narration-prompt-rewrite";
import { narrationPromptStatus } from "@/lib/narration/review";
import { NarrationCueEditor } from "./narration-cue-editor";
import { lazy, Suspense, useEffect, useRef, useState, type ChangeEvent } from "react";
import { App, Button, Input, InputNumber, Popconfirm, Select, Upload as AntUpload } from "antd";
import { ArrowLeft, Clapperboard, Film, LayoutDashboard, Pencil, ScrollText, Brush, Upload, UsersRound } from "lucide-react";
import { Link, useNavigate, useBlocker, useParams, useSearchParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AppModal } from "@/components/ui/product/app-modal";
import { useUserStore } from "@/stores/use-user-store";
import { useGlobalAgentStore } from "@/stores/use-global-agent-store";
import { uploadResourceFile } from "@/services/api/resources";
import * as api from "@/services/api/narration";
import { WorkspacePage } from "@/components/layout/workspace-page";
import { WorkspaceErrorState, WorkspaceLoadingState, WorkspaceState } from "@/components/layout/workspace-state";
import { StudioOpening } from "../projects/studio/studio-opening";
import NarrationOverview from "./narration-overview";
import NarrationLibrary from "./narration-library";
import NarrationEpisodeRail from "./narration-episode-rail";
import { NarrationQueue } from "./narration-queue";
import NarrationCopyView from "./narration-copy-view";
import NarrationAssets from "./narration-project-assets";
import NarrationStudioView from "./narration-studio-view";
import { readNarrationVideo } from "./narration-upload";
import { openNarrationCanvasPath } from "@/services/narration-canvas";
import { NarrationTopbar } from "./narration-topbar";
import { NarrationInbox } from "./narration-inbox";
import { NarrationSettingsPanel, NarrationBatchSettings } from "./narration-settings";
import { NarrationAssetTransfer } from "./narration-asset-transfer";
import { NarrationModelPicker, useNarrationModels } from "./narration-model-picker";
import { narrationChoiceKey, narrationModelOptions } from "@/lib/narration/model-choice";
import "../projects/drama.css";
import "./narration.css";
import "./narration-workbench.css";

const NarrationFinalView = lazy(() => import("./narration-final-view"));

function download(blob: Blob, name: string) {
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = name;
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function validateSrt(file: File) {
    if (!file.name.toLowerCase().endsWith(".srt")) throw new Error("请选择 SRT 字幕文件");
    if (file.size > 2 * 1024 * 1024) throw new Error("字幕文件不能超过 2 MB");
}

async function readSrt(file: File) {
    validateSrt(file);
    return file.text();
}

export default function NarrationPage() {
    const { projectId, episodeId } = useParams();
    const navigate = useNavigate();
    const [search, setSearch] = useSearchParams();
    const stages = [
        { id: "overview", label: "总览", icon: LayoutDashboard },
        { id: "copy", label: "文案", icon: ScrollText },
        { id: "assets", label: "资产", icon: UsersRound },
        { id: "studio", label: "片场", icon: Clapperboard },
        { id: "final", label: "成片", icon: Film },
    ];
    const stage = stages.some((item) => item.id === search.get("stage")) ? search.get("stage")! : "overview";
    const view = search.get("view") === "inbox" ? "inbox" : search.get("view") === "settings" ? "settings" : undefined;
    const tab = stages.find((item) => item.id === stage)!.label;
    const [editorDirty, setEditorDirty] = useState(false);
    const blocker = useBlocker(editorDirty);
    useEffect(() => {
        if (blocker.state === "blocked") {
            void message.warning("当前段有未保存的修改，请先保存或取消编辑。");
            blocker.reset();
        }
    }, [blocker]);
    const [batchSettings, setBatchSettings] = useState(false);
    const [mobilePane, setMobilePane] = useState<"episodes" | "production">("production");
    const [railCollapsed, setRailCollapsed] = useState(false);
    function openStage(label: string, targetId?: string) {
        setMobilePane("production");
        const next = new URLSearchParams(search);
        next.set("stage", stages.find((item) => item.label === label)?.id || "overview");
        next.delete("view");
        next.delete("shot");
        next.delete("assets");
        next.delete("asset");
        if (targetId) next.set(label === "资产" ? "asset" : "shot", targetId);
        setSearch(next);
    }
    function openView(view: "inbox" | "settings") {
        const next = new URLSearchParams(search);
        next.set("view", view);
        setSearch(next);
    }
    const queryClient = useQueryClient();
    const userId = useUserStore((state) => state.user?.id);
    const { message } = App.useApp();
    const [busy, setBusy] = useState(false);
    const mutationInProgress = useRef(false);
    const [projectDialog, setProjectDialog] = useState(false);
    const [projectForm, setProjectForm] = useState({ name: "", style: "写实电影感", aspectRatio: "16:9" });
    const [episodeDialog, setEpisodeDialog] = useState(false);
    const [episodeTitle, setEpisodeTitle] = useState("");
    const [episodeFile, setEpisodeFile] = useState<File | null>(null);
    const [episodeInsertion, setEpisodeInsertion] = useState<{ anchorEpisodeId: string; position: "before" | "after" } | null>(null);
    const [assetDialog, setAssetDialog] = useState<"export" | "import" | null>(null);
    const projects = useQuery({ queryKey: ["narration", userId, "projects"], queryFn: ({ signal }) => api.listNarrationProjects(signal), enabled: !!userId && !projectId });
    const project = useQuery({
        queryKey: ["narration", userId, "project", projectId],
        queryFn: ({ signal }) => api.getNarrationWorkbench(projectId!, signal),
        enabled: !!userId && !!projectId,
        refetchInterval: (query) => (query.state.data?.project.status === "running" || (query.state.data?.counts.running || 0) > 0 ? 2500 : 10000),
    });
    const showAssetLibrary = !view && stage === "assets" && search.get("assets") !== "episodes";
    useEffect(() => {
        if (!userId || !projectId || !showAssetLibrary) return;
        void queryClient.prefetchQuery({ queryKey: ["narration", userId, "assets", projectId], queryFn: ({ signal }) => api.getNarrationAssets(projectId, signal), staleTime: 10000 });
    }, [userId, projectId, showAssetLibrary, queryClient]);
    const activeEpisode = project.data?.episodes.find((episode) => episode.id === episodeId)?.id || project.data?.episodes[0]?.id;
    const progressEpisodes = project.data && (view || (stage !== "overview" && stage !== "final")) ? project.data.episodes : [];
    const progressLoaded = !!project.data?.progress;
    const finished = Object.values(project.data?.progress || {}).filter((summary) => narrationSummaryStage(summary, "final").state === "done").length;
    useEffect(() => {
        if (!activeEpisode || view || !["copy", "studio", "final"].includes(stage)) return;
        const switchEpisode = (event: KeyboardEvent) => {
            if (event.defaultPrevented || isTypingTarget(event.target) || event.metaKey || event.ctrlKey || event.altKey || document.querySelector('[role="dialog"]') || !["[", "]"].includes(event.key)) return;
            const episodes = project.data?.episodes || [];
            const next = episodes[episodes.findIndex((item) => item.id === activeEpisode) + (event.key === "]" ? 1 : -1)];
            if (!next) return;
            event.preventDefault();
            setMobilePane("production");
            navigate(`/narration/${projectId}/episodes/${next.id}?stage=${stage}`);
        };
        window.addEventListener("keydown", switchEpisode);
        return () => window.removeEventListener("keydown", switchEpisode);
    }, [activeEpisode, project.data?.episodes, projectId, view, stage, navigate]);
    async function run(operation: () => Promise<unknown>, options?: { throwOnError?: boolean; episodeId?: string | null }) {
        if (mutationInProgress.current) {
            if (options?.throwOnError) throw new Error("当前操作尚未完成，请稍后再试。");
            return;
        }
        mutationInProgress.current = true;
        setBusy(true);
        try {
            await operation();
            void refreshScope(options?.episodeId === undefined ? activeEpisode : options.episodeId);
        } catch (error) {
            if (options?.throwOnError) throw error;
            void message.error(error instanceof Error ? error.message : "操作失败，请重试");
        } finally {
            mutationInProgress.current = false;
            setBusy(false);
        }
    }
    const currentProject = project.data?.project;
    const refreshScope = (target: string | null | undefined) =>
        Promise.all([
            queryClient.invalidateQueries({ queryKey: projectId ? ["narration", userId, "project", projectId] : ["narration", userId, "projects"] }),
            ...(projectId ? [queryClient.invalidateQueries({ queryKey: ["narration", userId, "queue", projectId] })] : []),
            ...(target ? [queryClient.invalidateQueries({ queryKey: ["narration", userId, "episode", target] })] : []),
        ]).then(() => undefined);
    const changed = () => refreshScope(activeEpisode);
    const retry = (scope: api.NarrationRetryScope) => run(() => api.retryNarration(projectId!, currentProject!.revision, scope));
    function addEpisode() {
        setEpisodeInsertion(null);
        setEpisodeTitle(`第 ${(project.data?.episodes.length || 0) + 1} 集`);
        setEpisodeFile(null);
        setEpisodeDialog(true);
    }
    if (projectId && project.isLoading) return <StudioOpening backTo="/narration" />;
    if (projectId && project.isError)
        return (
            <WorkspacePage>
                <WorkspaceErrorState title="作品读取失败" description={project.error.message || "未能读取作品数据。"} actionLabel="重新读取" onRetry={() => void project.refetch()} />
            </WorkspacePage>
        );
    const stageContent =
        currentProject &&
        (activeEpisode ? (
            <Episode
                key={`${userId}:${activeEpisode}`}
                id={activeEpisode}
                episode={project.data!.episodes.find((e) => e.id === activeEpisode)!}
                progress={project.data?.progress?.[activeEpisode]}
                episodeNumber={(project.data?.episodes.findIndex((item) => item.id === activeEpisode) ?? 0) + 1}
                project={currentProject}
                tab={tab}
                onSettings={() => setBatchSettings(true)}
                setTab={openStage}
                onDirtyChange={setEditorDirty}
                railCollapsed={railCollapsed}
                onToggleRail={() => setRailCollapsed((previous) => !previous)}
                run={run}
                busy={busy}
            />
        ) : tab === "资产" ? (
            <NarrationAssets project={currentProject} busy={busy} canGenerate={false} imageModelControl={null} planningControls={<Button onClick={addEpisode}>上传本集 SRT</Button>} />
        ) : (
            <WorkspaceState
                icon="projects"
                title="上传本集 SRT"
                description="每一集对应一份字幕文件，文案内容只读显示。"
                action={
                    <Button type="primary" onClick={addEpisode}>
                        上传 SRT
                    </Button>
                }
            />
        ));
    return (
        <WorkspacePage fluid={!!projectId} scroll={!projectId} className={!projectId ? "studio-collection-page" : undefined}>
            <div className={`narration-page ${projectId ? "drama-root drama-studio" : ""}`}>
                {projectId && (
                    <header className="drama-topbar">
                        <div className="drama-topbar-context">
                            <Link to="/narration" viewTransition className="drama-topbar-icon" aria-label="返回文案解说作品列表" title="返回作品列表">
                                <ArrowLeft className="size-4" />
                            </Link>
                            <div className="drama-topbar-title">
                                <h1 title={currentProject?.name}>{currentProject?.name || "文案解说"}</h1>
                                {currentProject && (view || stage !== "final") && (
                                    <span className={`drama-chip is-${currentProject.status}`}>
                                        <span className="drama-dot" />
                                        <span>{{ idle: "待制作", running: "制作中", paused: "已暂停" }[currentProject.status]}</span>
                                    </span>
                                )}
                            </div>
                            {!!progressEpisodes.length && (
                                <div className="drama-topbar-progress">
                                    <span className="drama-meter" aria-label="成片进度">
                                        <span style={progressFillStyle(progressLoaded ? (100 * finished) / progressEpisodes.length : 0)} />
                                    </span>
                                    <span>
                                        {progressLoaded ? finished : "—"}/{progressEpisodes.length} 集成片
                                    </span>
                                    <span>· {progressEpisodes.length} 份 SRT</span>
                                </div>
                            )}
                        </div>
                        {projectId && (
                            <nav className="drama-stage-nav" aria-label="制作工序">
                                {stages.map(({ id, label, icon: Icon }) => (
                                    <button
                                        type="button"
                                        className="drama-stage-nav-item"
                                        key={id}
                                        aria-current={!view && stage === id ? "page" : undefined}
                                        disabled={id !== "overview" && id !== "assets" && !activeEpisode}
                                        onClick={() => openStage(label)}
                                    >
                                        <Icon size={14} />
                                        {label}
                                    </button>
                                ))}
                            </nav>
                        )}
                        {project.data && (
                            <NarrationTopbar
                                workbench={project.data}
                                episodeId={activeEpisode}
                                view={view || (stage as "overview" | "copy" | "assets" | "studio" | "final")}
                                busy={busy}
                                onView={(view) => (view === "settings" ? setBatchSettings(true) : openView(view))}
                                onOpenFinal={() => openStage("成片")}
                                onPackage={setAssetDialog}
                                onRetry={retry}
                                onChanged={changed}
                                onError={(error) => void message.error(error instanceof Error ? error.message : "操作失败")}
                            />
                        )}
                    </header>
                )}
                {!projectId && (
                    <NarrationLibrary
                        projects={projects.data || []}
                        loading={projects.isLoading}
                        error={projects.error}
                        busy={busy}
                        onCreate={() => {
                            setProjectForm({ name: "", style: "写实电影感", aspectRatio: "16:9" });
                            setProjectDialog(true);
                        }}
                        onRetry={() => void projects.refetch()}
                        onDelete={(id) => run(() => api.deleteNarrationProject(id))}
                    />
                )}
                {currentProject && batchSettings && (
                    <NarrationBatchSettings
                        key={`batch-settings-${currentProject.id}`}
                        project={currentProject}
                        onChanged={changed}
                        onClose={() => setBatchSettings(false)}
                        onAdvanced={() => {
                            setBatchSettings(false);
                            openView("settings");
                        }}
                    />
                )}
                {currentProject && view === "settings" && <NarrationSettingsPanel key={currentProject.id} project={currentProject} busy={busy} onChanged={changed} />}
                {project.data && view === "inbox" && (
                    <NarrationInbox
                        workbench={project.data}
                        busy={busy}
                        onRetry={retry}
                        onOpen={(item) => navigate(`/narration/${projectId}/episodes/${item.episodeId}?stage=${item.stage}`)}
                        onApply={(item) => run(() => api.applyNarrationTask(item.episodeId, item.taskId!, item.revision))}
                    />
                )}
                {project.data && !view && stage === "overview" && (
                    <NarrationOverview
                        workbench={project.data}
                        busy={busy}
                        onOpen={(id, nextStage) => navigate(`/narration/${projectId}/episodes/${id}?stage=${nextStage}`)}
                        onAdd={addEpisode}
                        onSettings={() => openView("settings")}
                        onInbox={() => openView("inbox")}
                        onAuditAssets={() => {
                            setMobilePane("production");
                            navigate(`/narration/${projectId}?stage=assets&assets=episodes`);
                        }}
                        onRetry={() => retry("all")}
                        onAskAgent={(text) => useGlobalAgentStore.getState().requestPrefill({ text, target: { canvasId: "", pageContext: { kind: "narration", projectId: project.data!.project.id, view: "overview" } } })}
                    />
                )}
                {currentProject && !view && stage === "assets" && stageContent}
                {currentProject && !view && stage !== "overview" && stage !== "assets" && (
                    <div className={activeEpisode ? `drama-body is-inspector-hidden${stage === "final" && railCollapsed && mobilePane === "production" ? " is-rail-hidden" : ""}` : "narration-content"} data-mobile-pane={mobilePane}>
                        {activeEpisode && (
                            <div className="drama-mobile-tabs">
                                <SegmentedControl
                                    block
                                    size="sm"
                                    ariaLabel="切换集列表与制作区"
                                    value={mobilePane}
                                    onChange={setMobilePane}
                                    options={[
                                        { label: `剧集 · ${project.data?.episodes.length}`, value: "episodes" },
                                        { label: "制作", value: "production" },
                                    ]}
                                />
                            </div>
                        )}
                        {activeEpisode && (
                            <NarrationEpisodeRail
                                episodes={project.data?.episodes || []}
                                summaries={project.data?.progress || {}}
                                project={currentProject}
                                projectId={projectId!}
                                activeEpisode={activeEpisode}
                                onSelectEpisode={() => setMobilePane("production")}
                                stage={stage}
                                userId={userId}
                                busy={busy}
                                run={run}
                                onAdd={addEpisode}
                                onDeleted={(id) => {
                                    if (id === activeEpisode) navigate(`/narration/${projectId}?stage=${stage}`);
                                }}
                                onInsert={(episode, position) => {
                                    const index = project.data?.episodes.findIndex((item) => item.id === episode.id) ?? 0;
                                    setEpisodeInsertion({ anchorEpisodeId: episode.id, position });
                                    setEpisodeTitle(`第 ${index + (position === "after" ? 2 : 1)} 集`);
                                    setEpisodeFile(null);
                                    setEpisodeDialog(true);
                                }}
                            />
                        )}
                        <main className={`drama-main narration-content is-workbench ${stage === "copy" ? "is-copy" : ""}`}>{stageContent}</main>
                    </div>
                )}
                {project.data && (
                    <NarrationQueue
                        key={`${userId}:${projectId}`}
                        workbench={project.data}
                        userId={userId}
                        busy={busy}
                        run={run}
                        onOpenInbox={() => openView("inbox")}
                        onLocate={(id, stage) => navigate(`/narration/${projectId}/episodes/${id}?stage=${stage}`)}
                    />
                )}
                {projectId && (
                    <NarrationAssetTransfer
                        projectId={projectId}
                        mode={assetDialog}
                        onClose={() => setAssetDialog(null)}
                        onChanged={async () => {
                            await Promise.all([changed(), queryClient.invalidateQueries({ queryKey: ["narration", userId, "assets", projectId] })]);
                        }}
                    />
                )}
                <AppModal
                    title={currentProject ? "作品设置" : "新建文案解说作品"}
                    open={projectDialog}
                    onCancel={() => setProjectDialog(false)}
                    confirmLoading={busy}
                    okButtonProps={{ disabled: !projectForm.name.trim() }}
                    onOk={() =>
                        run(async () => {
                            if (currentProject) await api.updateNarrationProject(currentProject.id, projectForm);
                            else {
                                const created = await api.createNarrationProject(projectForm);
                                navigate(`/narration/${created.id}`);
                            }
                            setProjectDialog(false);
                        })
                    }
                >
                    <div className="narration-fields">
                        <label>
                            作品名称
                            <Input aria-label="作品名称" maxLength={120} value={projectForm.name} onChange={(event) => setProjectForm({ ...projectForm, name: event.target.value })} />
                        </label>
                        <label>
                            画幅
                            <Select
                                value={projectForm.aspectRatio}
                                onChange={(aspectRatio) => setProjectForm({ ...projectForm, aspectRatio })}
                                options={[
                                    { value: "16:9", label: "16:9 横屏" },
                                    { value: "9:16", label: "9:16 竖屏" },
                                    { value: "1:1", label: "1:1 方形" },
                                ]}
                            />
                        </label>
                        <label>
                            视觉风格
                            <Input value={projectForm.style} onChange={(event) => setProjectForm({ ...projectForm, style: event.target.value })} maxLength={2000} />
                        </label>
                    </div>
                </AppModal>
                <AppModal
                    title={episodeInsertion ? `上传 SRT，在${episodeInsertion.position === "before" ? "前" : "后"}面插入一集` : "上传 SRT 新增一集"}
                    open={episodeDialog}
                    onCancel={() => setEpisodeDialog(false)}
                    confirmLoading={busy}
                    okButtonProps={{ disabled: !episodeFile || !episodeTitle.trim() }}
                    onOk={() =>
                        run(async () => {
                            if (!episodeFile || !projectId) return;
                            const detail = await api.createNarrationEpisode(projectId, { title: episodeTitle.trim(), fileName: episodeFile.name, srt: await readSrt(episodeFile), ...episodeInsertion });
                            setEpisodeDialog(false);
                            navigate(`/narration/${projectId}/episodes/${detail.episode.id}?stage=copy`);
                        })
                    }
                >
                    <div className="narration-fields">
                        <label>
                            集名称
                            <Input aria-label="集名称" value={episodeTitle} maxLength={120} disabled={busy} onChange={(event) => setEpisodeTitle(event.target.value)} />
                        </label>
                        <div className="narration-srt-field">
                            <span id="narration-srt-label">SRT 字幕文件</span>
                            <AntUpload.Dragger
                                accept=".srt"
                                aria-labelledby="narration-srt-label"
                                multiple={false}
                                showUploadList={false}
                                disabled={busy}
                                beforeUpload={(file) => {
                                    try {
                                        validateSrt(file);
                                        setEpisodeFile(file);
                                    } catch (error) {
                                        void message.error(error instanceof Error ? error.message : "文件选择失败");
                                    }
                                    return AntUpload.LIST_IGNORE;
                                }}
                            >
                                <div className="narration-srt-selection">
                                    <Upload size={24} aria-hidden="true" />
                                    <span className="narration-srt-filename" aria-live="polite">
                                        {episodeFile?.name || "点击选择或拖入 SRT 文件"}
                                    </span>
                                    <span className="narration-muted">{episodeFile ? `${Math.max(1, Math.ceil(episodeFile.size / 1024))} KB · 点击或拖入可更换` : "支持 UTF-8 SRT，文件不超过 2 MB"}</span>
                                </div>
                            </AntUpload.Dragger>
                        </div>
                        <p className="narration-muted">原文和时间码将用于分镜制作。</p>
                    </div>
                </AppModal>
            </div>
        </WorkspacePage>
    );
}

type Runner = (operation: () => Promise<unknown>, options?: { throwOnError?: boolean }) => Promise<void>;
function Episode({
    id,
    episode,
    progress,
    episodeNumber,
    project,
    tab,
    setTab,
    run,
    busy,
    onSettings,
    railCollapsed,
    onToggleRail,
    onDirtyChange,
}: {
    id: string;
    episode: api.NarrationEpisode;
    progress?: api.NarrationProgressSummary;
    episodeNumber: number;
    project: api.NarrationProject;
    tab: string;
    onSettings: () => void;
    setTab: (tab: string, assetId?: string) => void;
    onDirtyChange: (dirty: boolean) => void;
    railCollapsed: boolean;
    onToggleRail: () => void;
    run: Runner;
    busy: boolean;
}) {
    const navigate = useNavigate();
    const { message } = App.useApp();
    const userId = useUserStore((state) => state.user?.id);
    const queryClient = useQueryClient();
    const [renaming, setRenaming] = useState(false);
    const [title, setTitle] = useState("");
    const [shotEdit, setShotEdit] = useState<api.NarrationShot | null>(null);
    const [originalEdit, setOriginalEdit] = useState<api.NarrationShot | null>(null);
    const batchRef = useRef<AbortController | null>(null);
    const [waiting, setWaiting] = useState(0);
    useEffect(() => {
        setWaiting(0);
        return () => {
            batchRef.current?.abort();
            batchRef.current = null;
        };
    }, [id, tab, userId, project.revision]);
    const [prepareForId, setPrepareForId] = useState("");
    const copyDirty = !!shotEdit && JSON.stringify(shotEdit) !== JSON.stringify(originalEdit);
    useEffect(() => {
        if (tab !== "文案") return;
        onDirtyChange(copyDirty);
        return () => onDirtyChange(false);
    }, [copyDirty, tab, onDirtyChange]);
    const [editorRevision, setEditorRevision] = useState(0);
    const [editorHash, setEditorHash] = useState("");
    const [searchParams] = useSearchParams();
    useEffect(() => {
        setShotEdit(null);
    }, [tab]);
    const pendingKinds = [...(progress?.active || []), ...(progress?.applying || [])];
    const editingAssets = pendingKinds.some((kind) => kind === "assets" || kind === "plan");
    const wasEditing = useRef(false);
    useEffect(() => {
        if (wasEditing.current && !editingAssets) void queryClient.invalidateQueries({ queryKey: ["narration", userId, "assets", project.id] });
        wasEditing.current = editingAssets;
    }, [editingAssets, project.id, queryClient, userId]);
    const hasPending = !progress || pendingKinds.length > 0;
    const needAssetConflicts = !progress || pendingKinds.some((kind) => kind !== "image");
    const query = useQuery({
        enabled: tab !== "资产" || (needAssetConflicts && searchParams.get("assets") !== "episodes"),
        queryKey: ["narration", userId, "episode", id],
        queryFn: ({ signal }) => api.getNarrationEpisode(id, signal),
        refetchInterval: ({ state: { data } }) => {
            if (!data || !narrationNeedsPolling(data)) return false;
            if (tab === "资产" && searchParams.get("assets") !== "episodes") {
                const pending = narrationPendingWrites(data);
                const catalogue = queryClient.getQueryData<api.NarrationAssetView[]>(["narration", userId, "assets", project.id]);
                if (pending.length && catalogue && pending.every((t) => t.kind === "image" && catalogue.some((a) => a.id === t.targetId && (a.status === "busy" || a.status === "pending")))) return false;
            }
            return 2500;
        },
    });
    const catalog = useNarrationModels();
    const data = query.data;
    const savedCopyShot = data?.shots.find((s) => s.id === shotEdit?.id);
    useEffect(() => {
        if (tab !== "文案" || copyDirty || !data || !savedCopyShot || !shotEdit || busy || (editorHash === data.stateHash && editorRevision === data.episode.revision)) return;
        setOriginalEdit(savedCopyShot);
        setShotEdit({ ...savedCopyShot });
        setEditorRevision(data.episode.revision);
        setEditorHash(data.stateHash);
    }, [tab, copyDirty, data, savedCopyShot, shotEdit, busy, editorHash, editorRevision]);
    const copyVideo = project.settings.models.video;
    const copyPreparation = useQuery({
        queryKey: ["narration", userId, "copy-video-prepare", id, shotEdit?.id, data?.stateHash, copyVideo],
        queryFn: ({ signal }) =>
            api.prepareNarrationVideo(
                id,
                { revision: data!.episode.revision, expectedStateHash: data!.stateHash, kind: "video", targetId: shotEdit!.id, logicalModelId: copyVideo?.logicalModelId, provider: copyVideo?.provider, model: copyVideo?.model, config: copyVideo?.config },
                signal,
            ),
        enabled: tab === "文案" && prepareForId === shotEdit?.id && !!userId && !!shotEdit && !!data && !data.needsReview,
        retry: false,
        staleTime: 30000,
    });
    const active = data && (narrationEpisodeProgress(data).active.length > 0 || narrationEpisodeProgress(data).applying.length > 0);
    const locked = busy || active;
    const models = narrationModelOptions(catalog.data);
    const modelIds = project.settings.models;
    function modelSelect(capability: "text" | "image" | "video", modelKey: api.NarrationModelKey = capability) {
        return (
            <fieldset className="narration-inline-model" disabled={busy}>
                <NarrationModelPicker
                    capability={capability}
                    value={modelIds[modelKey] || modelIds[capability]}
                    aspectRatio={project.aspectRatio}
                    onChange={(choice) => void run(() => api.updateNarrationSettings(project.id, { expectedRevision: project.revision, settings: { ...project.settings, models: { ...modelIds, [modelKey]: choice } } }))}
                />
            </fieldset>
        );
    }
    async function generate(kind: "assets" | "plan" | "prompts" | "image" | "video", targetId?: string, revision = tab === "资产" ? episode.revision : data?.episode.revision) {
        if (!data && kind !== "assets") return;
        const capability = kind === "plan" || kind === "assets" || kind === "prompts" ? "text" : kind;
        const asset = kind === "image" ? data?.assets.find((item) => item.id === targetId) : undefined;
        const referenceKey = asset ? ({ character: "characterImage", scene: "sceneImage", prop: "propImage" } as const)[asset.kind as "character" | "scene" | "prop"] : undefined;
        const textKey = kind === "assets" ? "bibleText" : kind === "plan" ? "scriptText" : kind === "prompts" ? "promptText" : undefined;
        const choice = (textKey && modelIds[textKey]) || (referenceKey && modelIds[referenceKey]) || modelIds[capability];
        const model = models.find((item) => narrationChoiceKey(item.choice) === narrationChoiceKey(choice) && item.available && item.capability === capability);
        if (!model || !choice) throw new Error("请先选择可用的生成模型");
        const shot = kind === "video" ? data?.shots.find((item) => item.id === targetId) : undefined;
        if (kind === "video" && !shot) throw new Error("镜头已变化，请刷新后重试");
        return api.generateNarrationTask(id, {
            revision: revision!,
            kind,
            targetId,
            logicalModelId: choice.logicalModelId,
            provider: choice.provider,
            model: choice.model,
            config: { ...choice.config, size: project.aspectRatio },
            idempotencyKey: crypto.randomUUID(),
        });
    }
    if (tab === "资产")
        return (
            <NarrationAssets
                project={project}
                episode={episode}
                detail={needAssetConflicts ? data : undefined}
                busy={busy || needAssetConflicts}
                generationBusy={busy || (needAssetConflicts && !data)}
                canGenerate={!!(modelIds.image || modelIds.characterImage || modelIds.sceneImage || modelIds.propImage)}
                imageModelControl={(asset) => modelSelect("image", `${asset.kind}Image` as api.NarrationModelKey)}
                planningControls={
                    <>
                        {modelSelect("text")}
                        <Popconfirm title="从本集 SRT 提取资产？" description="按模型计费，优先匹配已有名称和别名，保留已有设定和参考图。" onConfirm={() => run(() => generate("assets"))}>
                            <Button disabled={busy || hasPending || !(modelIds.bibleText || modelIds.text)}>提取资产</Button>
                        </Popconfirm>
                    </>
                }
            />
        );
    if (query.isLoading) return <WorkspaceLoadingState label="正在读取本集" rows={2} />;
    if (!data) return <WorkspaceErrorState title="本集读取失败" description={query.error?.message || "未能读取本集数据。"} actionLabel="重新读取" onRetry={() => void query.refetch()} />;
    async function replace(event: ChangeEvent<HTMLInputElement>) {
        const file = event.target.files?.[0];
        event.target.value = "";
        if (!file || !data) return;
        await run(async () => {
            await api.replaceNarrationSrt(id, { revision: data.episode.revision, fileName: file.name, srt: await readSrt(file) });
            setShotEdit(null);
        });
    }
    const save = (input: Parameters<typeof api.updateNarrationEpisode>[1]) => api.updateNarrationEpisode(id, { expectedStateHash: data.stateHash, ...input });
    const planningControls = (
        <>
            {modelSelect("text")}
            {(
                [
                    { kind: "assets", key: "bibleText", label: "提取资产" },
                    { kind: "plan", key: "scriptText", label: "拆分分镜" },
                ] as const
            ).map(({ kind, key, label }) => (
                <Popconfirm key={kind} title={`${label}？`} description="使用该步骤的模型、技能和思考等级，按渠道规则计费。生成成功并通过校验后自动采用。" onConfirm={() => run(() => generate(kind))}>
                    <Button disabled={busy || !(modelIds[key] || modelIds.text) || (kind === "plan" ? !data.assetsPrepared || narrationPlanGenerationBlocked(data) : active)}>{label}</Button>
                </Popconfirm>
            ))}
            <NarrationPromptBatchButton detail={data} model={modelIds.promptText || modelIds.text} disabled={!!locked} />
        </>
    );
    const staleEdit = !!shotEdit && (editorRevision !== data.episode.revision || editorHash !== data.stateHash);
    const saveShot = () =>
        run(
            async () => {
                if (staleEdit) throw new Error("分镜已更新，请取消后重新打开。");
                if (shotEdit && copyDirty)
                    await save({
                        expectedStateHash: editorHash,
                        revision: editorRevision,
                        shots: applyNarrationShotEdit(data.shots, shotEdit, data.cues),
                    });
                setShotEdit(null);
            },
            { throwOnError: true },
        );
    const shotFields = shotEdit && (
        <div className="narration-fields">
            <p className="narration-muted">调整切点时，相邻镜头边界同步移动，字幕时间不变。</p>
            <NarrationCueEditor key={shotEdit.id} cueIds={shotEdit.cueIds} cues={data.cues} disabled={!!locked || staleEdit} onApply={(ids) => setShotEdit(selectNarrationShotCues(data.shots, shotEdit, ids, data.cues))} />
            <div className="narration-shot-times">
                <label>
                    开始时间（秒）
                    <InputNumber
                        aria-label="开始时间（秒）"
                        disabled={locked || data.shots[0]?.id === shotEdit.id}
                        min={0}
                        max={data.episode.durationMs / 1000}
                        step={0.1}
                        value={shotEdit.startMs / 1000}
                        onChange={(value) => value !== null && setShotEdit({ ...shotEdit, startMs: Math.round(value * 1000) })}
                    />
                </label>
                <label>
                    结束时间（秒）
                    <InputNumber
                        aria-label="结束时间（秒）"
                        disabled={locked || data.shots[data.shots.length - 1]?.id === shotEdit.id}
                        min={0}
                        max={data.episode.durationMs / 1000}
                        step={0.1}
                        value={shotEdit.endMs / 1000}
                        onChange={(value) => value !== null && setShotEdit({ ...shotEdit, endMs: Math.round(value * 1000) })}
                    />
                </label>
            </div>
            <NarrationSegmentShots detail={data} shot={shotEdit} disabled={!!locked || staleEdit} onChange={setShotEdit} onSave={saveShot} />
            <details className="border-t border-border pt-2">
                <summary className="cursor-pointer">完整视频提示词 · {{ ready: "已同步", missing: "未撰写", review: "待核对" }[narrationPromptStatus(shotEdit)]}</summary>
                <NarrationReviewActions detail={data} shot={shotEdit} disabled={!!locked || staleEdit || copyDirty || data.needsReview} />
                <ShotTextField label="视频提示词" value={shotEdit.videoPrompt} disabled={!!locked || staleEdit} rows={5} onChange={(videoPrompt) => setShotEdit({ ...shotEdit, videoPrompt })} />
            </details>
            <div
                onClickCapture={(event) => {
                    if ((event.target as Element).closest("summary")) setPrepareForId(shotEdit.id);
                }}
            >
                <NarrationPromptRewrite
                    key={shotEdit.id}
                    detail={data}
                    shot={shotEdit}
                    model={modelIds.promptText || modelIds.text}
                    prepared={copyPreparation.data}
                    applyDisabled={!!locked || staleEdit}
                    onApply={(candidate) =>
                        run(
                            async () => {
                                await api.updateNarrationEpisode(id, candidate.patch);
                                setShotEdit(null);
                            },
                            { throwOnError: true },
                        )
                    }
                />
                {copyPreparation.isError && prepareForId === shotEdit.id && (
                    <p role="alert">
                        {copyPreparation.error.message}{" "}
                        <Button size="small" onClick={() => void copyPreparation.refetch()}>
                            重新读取参考素材
                        </Button>
                    </p>
                )}
            </div>
            {staleEdit && <p role="alert">分镜已更新，请取消后重新打开。</p>}
        </div>
    );
    const shotEditor = (
        <div className="narration-copy-editor" aria-label="编辑镜头">
            {shotFields}
            <div className="narration-actions">
                <Button type="primary" disabled={locked || staleEdit} loading={busy} onClick={() => void saveShot().catch((err) => message.error(err instanceof Error ? err.message : "保存失败"))}>
                    保存镜头
                </Button>
                <Button disabled={busy} onClick={() => setShotEdit(null)}>
                    取消
                </Button>
            </div>
        </div>
    );
    return (
        <>
            {tab !== "成片" && (
                <div className="drama-ep-header narration-episode-header">
                    <div className="drama-ep-heading">
                        <span className="drama-eyebrow narration-episode-heading-number">第 {episodeNumber} 集</span>
                        <h2 title={data.episode.title}>{data.episode.title}</h2>
                        <Button
                            type="text"
                            icon={<Pencil size={15} />}
                            aria-label="修改集名称"
                            disabled={locked}
                            onClick={() => {
                                setTitle(data.episode.title);
                                setEditorRevision(data.episode.revision);
                                setRenaming(true);
                            }}
                        />
                        <p className="narration-episode-heading-meta">
                            {data.shots.length} 段 · {data.shots.reduce((n, s) => n + (s.frames?.length || 1), 0)} 镜 · {(data.episode.durationMs / 1000).toFixed(1)} 秒
                        </p>
                    </div>
                    <Button
                        size="small"
                        type="text"
                        icon={<Brush size={15} />}
                        disabled={busy}
                        onClick={() =>
                            void run(async () => {
                                navigate(await openNarrationCanvasPath(project, id));
                            })
                        }
                    >
                        在画布中精修
                    </Button>
                </div>
            )}
            {query.error && <WorkspaceErrorState compact title="本集更新失败" description={query.error.message} actionLabel="重新读取" onRetry={() => void query.refetch()} />}
            {data.needsReview && (
                <div className="narration-notice" role="alert">
                    SRT 已更新，已有分镜与视频保留。请重新规划或核对镜头内容和时间后保存分镜，再继续制作。
                </div>
            )}
            {tab === "文案" && (
                <NarrationCopyView
                    detail={data}
                    busy={!!locked}
                    requestedShot={searchParams.get("shot") || undefined}
                    onOpenStudio={(shot) => {
                        if (copyDirty) {
                            void message.warning("当前段有未保存的修改，请先保存或取消。");
                            return;
                        }
                        setTab("片场", shot.id);
                    }}
                    replacingDisabled={busy || copyDirty}
                    onEditShot={(shot) => {
                        if (shotEdit?.id !== shot.id) {
                            if (copyDirty) {
                                void message.warning("当前镜头有未保存的修改，请先保存或取消。");
                                return false;
                            }
                            setEditorRevision(data.episode.revision);
                            setOriginalEdit(shot);
                            setEditorHash(data.stateHash);
                            setPrepareForId("");
                            setShotEdit({ ...shot });
                        }
                        return true;
                    }}
                    onReplace={(event) => void replace(event)}
                    onDownload={() => void run(async () => download(await api.downloadNarrationSrt(id), data.episode.fileName))}
                    planningControls={planningControls}
                    editingShotId={shotEdit?.id}
                    shotEditor={shotEditor}
                />
            )}
            {tab === "片场" && (
                <NarrationStudioView
                    episodeNumber={episodeNumber}
                    detail={data}
                    busy={busy}
                    aspectRatio={project.aspectRatio}
                    canGenerate={!!modelIds.video}
                    videoModelControl={modelSelect("video")}
                    referenceLimit={project.settings.referenceLimit}
                    workflowContinuity={project.settings.videoContinuity}
                    defaultVideoModel={modelIds.video}
                    promptModel={modelIds.promptText || modelIds.text}
                    storyboard={project.settings.storyboard}
                    onSaveSegments={(shots, revision) => run(() => save({ revision, shots }), { throwOnError: true })}
                    onRestore={(shot, take) => run(() => api.restoreNarrationVideo(id, { revision: data.episode.revision, expectedStateHash: data.stateHash, targetId: shot.id, takeId: take.id }), { throwOnError: true })}
                    onOpenCanvas={async (shot, target) => {
                        const path = await openNarrationCanvasPath(project, id, shot.id, target);
                        navigate(path);
                    }}
                    planningControls={planningControls}
                    onDirtyChange={onDirtyChange}
                    onOpenCopy={(shot) => setTab("文案", shot.id)}
                    onOpenAssets={(assetId) => setTab("资产", assetId)}
                    onSave={(shot, revision, rewrite) =>
                        run(
                            async () => {
                                const original = data.shots.find((s) => s.id === shot.id);
                                const updated = await (rewrite
                                    ? api.updateNarrationEpisode(id, rewrite)
                                    : original && narrationPromptOnly(original, shot)
                                      ? save({ revision, expectedStateHash: data.stateHash, promptEdit: { targetId: shot.id, videoPrompt: shot.videoPrompt } })
                                      : save({ revision, shots: applyNarrationShotEdit(data.shots, shot, data.cues) }));
                                queryClient.setQueryData(["narration", userId, "episode", id], updated);
                            },
                            { throwOnError: true },
                        )
                    }
                    onSettings={onSettings}
                    batchWaiting={waiting}
                    onStopBatch={() => {
                        batchRef.current?.abort();
                        void message.info("已停止后续提交，已提交的任务继续生成");
                    }}
                    onBatchGenerate={async (shots, revision) => {
                        if (batchRef.current) return;
                        const control = new AbortController();
                        batchRef.current = control;
                        setWaiting(shots.length);
                        const refresh = async () => {
                            await new Promise((resolve) => setTimeout(resolve, 2500));
                            control.signal.throwIfAborted();
                            const fresh = await query.refetch({ throwOnError: true });
                            if (!fresh.data) throw new Error("无法读取本集进度");
                            return fresh.data;
                        };
                        void submitNarrationVideos(
                            data,
                            shots,
                            control.signal,
                            async (shot) => (await generate("video", shot.id, revision))?.id || "",
                            refresh,
                            (n) => {
                                if (!control.signal.aborted) setWaiting(n);
                            },
                        )
                            .then(({ submitted, failures }) => {
                                if (control.signal.aborted) return;
                                if (failures.length) void message.error(`已提交 ${submitted} 段，跳过 ${failures.length} 段。${failures.slice(0, 3).join("；")}`);
                                else void message.success(`已提交 ${submitted} 段视频`);
                            })
                            .catch((err) => {
                                if (!control.signal.aborted) void message.error(err instanceof Error ? err.message : "批量提交中断");
                            })
                            .finally(() => {
                                if (batchRef.current === control) {
                                    batchRef.current = null;
                                    setWaiting(0);
                                    void query.refetch();
                                    void queryClient.invalidateQueries({ queryKey: ["narration", userId, "project", project.id] });
                                }
                            });
                    }}
                    onGenerate={(shot, revision) => run(() => generate("video", shot.id, revision), { throwOnError: true })}
                    onUpload={(shot, file, revision) =>
                        run(
                            async () => {
                                if (revision !== data.episode.revision) throw new Error("本集内容已更新，请重新打开镜头后上传。");
                                const metadata = await readNarrationVideo(file);
                                if (metadata.durationMs < shot.endMs - shot.startMs) throw new Error("视频时长不足以覆盖当前镜头，请上传更长的视频。");
                                const resource = await uploadResourceFile(file, "video", { fileName: file.name, expectedUserId: userId, ...metadata });
                                const trims = { ...((data.cut.trims || {}) as Record<string, number>) };
                                delete trims[shot.id];
                                await save({ revision, shots: data.shots.map((item) => (item.id === shot.id ? { ...shot, resourceId: resource.id, sourceInMs: 0, assetsStale: false } : item)), cut: { ...data.cut, trims } });
                            },
                            { throwOnError: true },
                        )
                    }
                />
            )}
            {tab === "成片" && (
                <Suspense fallback={<WorkspaceLoadingState label="正在打开成片工作区" />}>
                    <NarrationFinalView
                        project={project}
                        detail={data}
                        episodeNumber={episodeNumber}
                        railCollapsed={railCollapsed}
                        onToggleRail={onToggleRail}
                        onPublish={async (input, signal) => {
                            const saved = await api.saveNarrationFinal(id, input, signal);
                            queryClient.setQueryData(["narration", userId, "episode", id], saved);
                            void queryClient.invalidateQueries({ queryKey: ["narration", userId, "project", project.id] });
                        }}
                        onOpenStudio={() => setTab("片场")}
                        onOpenShot={(shotId) => navigate(`/narration/${project.id}/episodes/${id}?stage=studio&shot=${encodeURIComponent(shotId)}`)}
                    />
                </Suspense>
            )}
            <AppModal
                title="修改集名称"
                open={renaming}
                onCancel={() => setRenaming(false)}
                confirmLoading={busy}
                okButtonProps={{ disabled: !title.trim() }}
                onOk={() =>
                    run(async () => {
                        await save({ revision: editorRevision, title });
                        setRenaming(false);
                    })
                }
            >
                <Input aria-label="集名称" value={title} onChange={(event) => setTitle(event.target.value)} maxLength={120} />
            </AppModal>
        </>
    );
}
