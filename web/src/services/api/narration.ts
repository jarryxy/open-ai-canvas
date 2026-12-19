import { http } from "./request";
import type { NarrationStoryboard } from "@/lib/narration/storyboard";
import type { DramaAssetSettings, DramaSkillRef } from "./drama";
import type { ThinkingRequest } from "@/lib/text-thinking";
import type { GenerationTask } from "./task-center";

export type NarrationModelChoice = { logicalModelId?: string; provider?: string; model?: string; label?: string; config?: Record<string, unknown> };
export type NarrationModelKey = "text" | "bibleText" | "scriptText" | "promptText" | "image" | "video" | "characterImage" | "sceneImage" | "propImage";
export type NarrationSettings = {
    soundMode?: "silent" | "audible";
    storyboard?: NarrationStoryboard;
    worldNotes?: string;
    storyboardRules?: string;
    videoContinuity?: "smart" | "parallel" | "scene_tail";
    videoResolution?: string;
    referenceLimit?: number;
    models: Partial<Record<NarrationModelKey, NarrationModelChoice>>;
    concurrency: number;
    skills?: Partial<Record<"bible" | "script" | "prompt", DramaSkillRef>>;
    textThinking?: Partial<Record<"bible" | "script" | "prompt", ThinkingRequest>>;
    assets?: DramaAssetSettings;
};
export type NarrationProject = { id: string; name: string; style: string; aspectRatio: string; revision: number; status: "idle" | "running" | "paused"; settings: NarrationSettings; canvasId?: string; createdAt: string; updatedAt: string };
export type NarrationEpisode = { id: string; projectId: string; title: string; fileName: string; revision: number; durationMs: number; createdAt: string; updatedAt: string };
export type NarrationCue = { id: string; startMs: number; endMs: number; text: string };
export type NarrationAssetVersion = { id: string; resourceId: string; source: string; prompt: string; createdAt: string; taskId?: string };
export type NarrationAsset = {
    id: string;
    kind: string;
    name: string;
    description: string;
    imagePrompt: string;
    resourceId?: string;
    category?: string;
    aliases?: string[];
    parentId?: string;
    lookName?: string;
    voiceInstructions?: string;
    voiceProfileId?: string;
    voiceSampleResourceId?: string;
    imageStyle?: string;
    locked?: boolean;
    version?: number;
    versions?: NarrationAssetVersion[];
    sourceProjectId?: string;
    sourceAssetId?: string;
};
export type NarrationAssetView = NarrationAsset & {
    taskId?: string;
    canCancel?: boolean;
    writeFailed?: boolean;
    usage: { episodeId: string; episodeTitle: string; shotId: string; stale: boolean }[];
    episodeId: string;
    status: "draft" | "ready" | "busy" | "pending" | "failed";
    error?: string;
};
type NarrationVisual = { id: string; startMs: number; endMs: number; cueIds: string[]; action: string; imagePrompt: string; assetIds: string[]; sceneIds?: string[]; shotSize?: string; camera?: string; transition?: string };
export type NarrationSpatialState = { cameraSide?: string; characters?: { name: string; position?: string; screenPosition?: string; facing?: string; gaze?: string; pose?: string; holding?: string }[] };
export type NarrationFrame = NarrationVisual & { movement?: string; link?: "match" | "reframe" | "reset"; startState?: NarrationSpatialState; endState?: NarrationSpatialState };
export type NarrationShot = NarrationVisual & {
    videoPrompt: string;
    promptStatus?: "missing" | "ready" | "review";
    promptSource?: "ai" | "manual" | "rewrite" | "imported";
    videoStatus?: "missing" | "ready" | "review" | "stale";
    previousPrompt?: string;
    continuity?: "smart" | "scene_tail" | "reframe" | "restart";
    frames?: NarrationFrame[];
    referenceAssetIds?: string[];
    resourceId?: string;
    sourceInMs?: number;
    assetsStale?: boolean;
};
export type NarrationVideoTake = { id: string; resourceId: string; source: string; taskId?: string; durationMs: number; contentDurationMs?: number; model?: string; createdAt: string };
export type NarrationTask = {
    id: string;
    episodeId: string;
    kind: string;
    revision: number;
    targetId?: string;
    targetIds?: string[];
    taskId: string;
    applied: boolean;
    applyError?: string;
    task?: GenerationTask;
    billing: NonNullable<GenerationTask["billing"]> | null;
};
export type NarrationFinal = { resourceId: string; renderHash: string; savedAt: string; source?: "timeline" | "storyboard"; durationMs?: number };
export type NarrationFinalInput = { resourceId: string; renderHash: string; source: "timeline" | "storyboard"; durationMs: number; expectedStateHash: string };
export type NarrationDetail = {
    videoRequestSeconds?: Record<string, number>;
    videoDialogueWarnings?: Record<string, string>;
    videoPredecessors?: Record<string, string>;
    continuityPlan?: Record<string, { mode: "scene_tail" | "reframe" | "restart"; reason: string }>;
    mentionNames?: Record<string, Record<string, string>>;
    videoTakes?: Record<string, NarrationVideoTake[]>;
    assetOperation?: { queued: number; skipped: number; failed: string[] };
    approved?: boolean;
    final?: NarrationFinal;
    finalHistory?: NarrationFinal[];
    finalStale: boolean;
    renderHash: string;
    mediaReleased?: boolean;
    sampleApproved?: boolean;
    assetsPrepared?: boolean;
    episode: NarrationEpisode;
    stateHash: string;
    cues: NarrationCue[];
    warnings: string[];
    shots: NarrationShot[];
    assets: NarrationAsset[];
    cut: Record<string, unknown>;
    tasks: NarrationTask[];
    needsReview: boolean;
};
const projectPath = (id: string) => `/narration/projects/${encodeURIComponent(id)}`;
const episodePath = (id: string) => `/narration/episodes/${encodeURIComponent(id)}`;
export type NarrationTextKind = "assets" | "plan" | "prompts";
export type NarrationExportInput = {
    kind: NarrationTextKind;
    revision: number;
    expectedStateHash?: string;
    targetIds?: string[];
    instruction?: string;
    includeProtected?: boolean;
};
export type NarrationExportRecord = Omit<NarrationExportInput, "expectedStateHash"> & {
    id: string;
    episodeId: string;
    createdAt: string;
    appliedAt?: string;
    stale: boolean;
};
export type NarrationPromptExport = NarrationExportRecord & { prompt: string };
export type NarrationImportPreview = {
    previewHash: string;
    assets?: NarrationAsset[];
    reusedIds?: string[];
    shots?: NarrationShot[];
    previous?: Record<string, string>;
    replaced?: number;
};
const exportsPath = (id: string) => `${episodePath(id)}/prompt-exports`;
const exportPath = (id: string, exportId: string) => `${exportsPath(id)}/${encodeURIComponent(exportId)}`;
export const exportNarrationPrompt = (id: string, input: NarrationExportInput) => http.post<NarrationPromptExport>(exportsPath(id), input);
export const listNarrationExports = (id: string, kind: NarrationTextKind, signal?: AbortSignal) => http.get<NarrationExportRecord[]>(exportsPath(id), { params: { kind }, signal });
export const getNarrationExport = (id: string, exportId: string, signal?: AbortSignal) => http.get<NarrationPromptExport>(exportPath(id, exportId), { signal });
export const previewNarrationImport = (id: string, exportId: string, text: string) => http.post<NarrationImportPreview>(`${exportPath(id, exportId)}/preview`, { text });
export const applyNarrationImport = (id: string, exportId: string, text: string, previewHash: string) => http.post<{ previewHash: string }>(`${exportPath(id, exportId)}/apply`, { text, previewHash });
export const getNarrationAssets = (id: string, signal?: AbortSignal) => http.get<NarrationAssetView[]>(`${projectPath(id)}/assets`, { signal });
export const getNarrationAssetStates = (id: string, ids: string[], signal?: AbortSignal) => http.post<NarrationAssetView[]>(`${projectPath(id)}/assets/status`, { ids }, { signal });
export const getNarrationQueuePage = (id: string, history: boolean, before: string, signal?: AbortSignal) =>
    http.get<{ rows: (NarrationTask & { targetLabel?: string })[]; next: string }>(`${projectPath(id)}/queue`, { params: { scope: history ? "history" : "current", before: before || undefined }, signal });
export type NarrationAssetMutation = {
    action: "create" | "save" | "adopt" | "delete" | "restore" | "link" | "merge" | "voice";
    voice?: { voiceProfileId?: string; sampleResourceId?: string; voiceName?: string; clear?: boolean };
    episodeId: string;
    asset: NarrationAsset;
    versionId?: string;
    sourceProjectId?: string;
    sourceAssetId?: string;
    targetAssetId?: string;
    regenerate?: boolean;
};
export const mutateNarrationAsset = (id: string, input: NarrationAssetMutation) => http.post<NarrationDetail>(`${projectPath(id)}/assets`, input);
export const mutateNarrationProjectAsset = (id: string, input: Omit<NarrationAssetMutation, "episodeId">) => http.post<NarrationAssetView[]>(`${projectPath(id)}/assets`, input);
export const rebuildNarrationAssetPrompt = (id: string, asset: NarrationAsset) => http.post<{ imagePrompt: string }>(`${projectPath(id)}/assets/image-prompt`, { asset });
export const generateNarrationAssets = (id: string, input: { ids: string[]; mode: "missing" | "failed" | "regenerate"; episodeId?: string }) =>
    http.post<{ queued: number; queuedIds?: string[]; taskId?: string; canCancel?: boolean; skipped: number; failed: string[] }>(`${projectPath(id)}/assets/generate`, input);
export type NarrationProjectListItem = NarrationProject & { coverResourceIds?: string[]; episodeCount: number; doneCount: number; spentMicrocredits: number; heldMicrocredits: number };
export const listNarrationProjects = (signal?: AbortSignal) => http.get<NarrationProjectListItem[]>("/narration/projects", { signal });
export const createNarrationProject = (input: Pick<NarrationProject, "name" | "style" | "aspectRatio">) => http.post<NarrationProject>("/narration/projects", input);
export const getNarrationProject = (id: string, signal?: AbortSignal) => http.get<{ project: NarrationProject; episodes: NarrationEpisode[] }>(projectPath(id), { signal });
export const updateNarrationProject = (id: string, input: Pick<NarrationProject, "name" | "style" | "aspectRatio">) => http.patch<NarrationProject>(projectPath(id), input);
export const deleteNarrationProject = (id: string) => http.delete(projectPath(id));
export const createNarrationEpisode = (id: string, input: { title: string; fileName: string; srt: string; anchorEpisodeId?: string; position?: "before" | "after" }) => http.post<NarrationDetail>(`${projectPath(id)}/episodes`, input);
export const getNarrationEpisode = (id: string, signal?: AbortSignal) => http.get<NarrationDetail>(episodePath(id), { signal });
export const saveNarrationFinal = (id: string, input: NarrationFinalInput, signal?: AbortSignal) => http.post<NarrationDetail>(`${episodePath(id)}/final`, input, { signal });
export type NarrationRewriteMode = "prompt" | "smart" | "redesign";
export type NarrationRewrite = { mode: NarrationRewriteMode; targetId: string; candidate: string; video?: NarrationModelChoice; referenceIds: string[] };
export type NarrationRewritePatch = { revision: number; expectedStateHash: string; rewrite: NarrationRewrite };
export const previewNarrationRewrite = (id: string, input: NarrationRewritePatch, signal: AbortSignal) => http.post<NarrationShot>(`${episodePath(id)}/prompt-rewrite-preview`, input, { signal });
export const updateNarrationEpisode = (
    id: string,
    input:
        | NarrationRewritePatch
        | { revision: number; expectedStateHash: string; promptEdit: { targetId: string; videoPrompt: string } }
        | { revision: number; expectedStateHash?: string; voiceSamples?: Record<string, string>; title?: string; shots?: NarrationShot[]; assets?: NarrationAsset[]; cut?: Record<string, unknown> },
) => http.patch<NarrationDetail>(episodePath(id), input);
export type NarrationReviewAction = "confirm-prompt" | "confirm-video" | "restore-prompt";
export const reviewNarrationShot = (id: string, input: { revision: number; expectedStateHash: string } & ({ targetId: string; action: NarrationReviewAction } | { action: "confirm-prompts" })) =>
    http.post<NarrationDetail>(`${episodePath(id)}/review`, input);
export const replaceNarrationSrt = (id: string, input: { revision: number; fileName: string; srt: string }) => http.post<NarrationDetail>(`${episodePath(id)}/srt`, input);
export const deleteNarrationEpisode = (id: string) => http.delete(episodePath(id));
export const downloadNarrationSrt = (id: string) => http.raw<Blob>({ url: `${episodePath(id)}/srt`, method: "GET", responseType: "blob" }).then((result) => result.data);
export type NarrationGenerationInput = {
    expectedSoundMode?: NarrationSettings["soundMode"];
    useCurrentPrompt?: boolean;
    targetIds?: string[];
    includeProtected?: boolean;
    instruction?: string;
    fillMissing?: boolean;
    revision: number;
    expectedStateHash?: string;
    kind: "assets" | "plan" | "prompts" | "image" | "video";
    targetId?: string;
    logicalModelId?: string;
    provider?: string;
    model?: string;
    config?: Record<string, unknown>;
    idempotencyKey: string;
};
export type NarrationVideoPreparation = {
    header?: string;
    prompt: string;
    mode: string;
    config: Record<string, unknown>;
    choice: NarrationModelChoice;
    references: { id: string; name?: string; storageKey: string; role?: string }[];
    referenceAudios?: { id: string; name: string; storageKey: string; durationMs: number; mimeType: string }[];
};
export const prepareNarrationVideo = (id: string, input: Omit<NarrationGenerationInput, "idempotencyKey">, signal?: AbortSignal) => http.post<NarrationVideoPreparation>(`${episodePath(id)}/video-prepare`, input, { signal });
export const prepareNarrationPromptRewrite = (id: string, input: { revision: number; expectedStateHash: string; targetId: string; rewriteMode?: NarrationRewriteMode }, signal?: AbortSignal) =>
    http.post<{ prompt: string; thinkingLevel: ThinkingRequest }>(`${episodePath(id)}/prompt-rewrite-prepare`, input, { signal });
export const restoreNarrationVideo = (id: string, input: { revision: number; expectedStateHash: string; targetId: string; takeId: string }) => http.post<NarrationDetail>(`${episodePath(id)}/video-restore`, input);
export const generateNarrationTask = (id: string, input: NarrationGenerationInput) => http.post<GenerationTask>(`${episodePath(id)}/tasks`, input);
export const applyNarrationTask = (id: string, taskId: string, revision: number) => http.post<NarrationDetail>(`${episodePath(id)}/tasks/${encodeURIComponent(taskId)}/apply`, { revision });

export type NarrationRetryScope = "all" | "images" | "videos" | "plan";
export type NarrationInboxItem = {
    id: string;
    kind: "review" | "failed" | "result";
    stage: "copy" | "assets" | "studio" | "final";
    episodeId: string;
    episodeTitle: string;
    targetId?: string;
    taskId?: string;
    jobId?: string;
    title: string;
    message: string;
    revision: number;
};
export type NarrationJob = {
    id: string;
    batchId?: string;
    targetLabel?: string;
    wait?: string;
    episodeId: string;
    revision: number;
    kind: string;
    targetId?: string;
    taskId?: string;
    status: string;
    error?: string;
    attempt?: number;
    createdAt?: string;
    updatedAt?: string;
};
export const queueNarrationVideos = (id: string, input: { revision: number; expectedStateHash: string; expectedRevision: number; targetIds: string[] }) => http.post<NarrationJob[]>(`${episodePath(id)}/video-batches`, input);
export const cancelNarrationVideos = (id: string, batchId: string, input: { all: true } | { jobId: string }) => http.post<number>(`${episodePath(id)}/video-batches/${encodeURIComponent(batchId)}/cancel`, input);
export type NarrationProgressSummary = {
    shots: number;
    assets: number;
    images: number;
    videos: number;
    staleVideos: number;
    prompts: number;
    written: number;
    reviewPrompts: number;
    textReady: boolean;
    needsReview: boolean;
    approved: boolean;
    assetsPrepared: boolean;
    final?: NarrationFinal;
    finalStale: boolean;
    planBlocked: boolean;
    active: string[];
    applying: string[];
    failed: string[];
    writeErrors: string[];
};
export type NarrationWorkbench = {
    progress?: Record<string, NarrationProgressSummary>;
    queue?: { running: number; queued: number; succeeded: number; spent: number; held: number; billingKnown: boolean };
    project: NarrationProject;
    episodes: NarrationEpisode[];
    inbox: NarrationInboxItem[];
    counts: { queued: number; running: number; failed: number; awaitingReview: number };
    jobs: NarrationJob[];
};
export const getNarrationWorkbench = (id: string, signal?: AbortSignal) => http.get<NarrationWorkbench>(`${projectPath(id)}/workbench`, { signal });
export const updateNarrationSettings = (id: string, input: { expectedRevision: number; settings: NarrationSettings; name?: string; style?: string; aspectRatio?: string }) => http.patch<NarrationWorkbench>(`${projectPath(id)}/settings`, input);
export const retryNarration = (id: string, expectedRevision: number, scope: NarrationRetryScope, retryId?: string) => http.post<NarrationWorkbench>(`${projectPath(id)}/retry-failed`, { expectedRevision, scope, ...(retryId ? { retryId } : {}) });
export type ImageBatchInput = { ids: string[]; mode: "missing" | "failed" | "regenerate"; concurrency: number; models: NarrationSettings["models"] };
export type ImageBatchItem = { id: string; targetId: string; parentId?: string; name: string; status: string; error?: string; canCancel: boolean; episodeId: string; revision: number; taskId?: string };
export type ImageBatch = { id: string; status: string; items: ImageBatchItem[]; finishedAt?: string; concurrency: number };
const batchPath = (project: string) => projectPath(project) + "/asset-batches";
export const getImageBatch = (project: string, signal?: AbortSignal) => http.get<ImageBatch | null>(batchPath(project), { signal });
export const previewImageBatch = (project: string, input: ImageBatchInput, signal?: AbortSignal) =>
    http.post<{ count: number; added: string[]; skipped: Record<string, number>; hash: string; amount: number; known: boolean }>(batchPath(project) + "/preview", input, { signal });
export const submitImageBatch = (project: string, input: ImageBatchInput, requestKey: string, previewHash: string) => http.post<ImageBatch>(batchPath(project), { ...input, requestKey, previewHash });
export const controlImageBatch = (project: string, batch: string, action: "pause" | "resume" | "cancel", ids?: string[], keepLooks = false) =>
    http.post<ImageBatch>(batchPath(project) + "/" + encodeURIComponent(batch) + "/" + action, { ids, all: !ids, keepLooks });
export const cancelNarrationImage = (project: string, asset: string, taskId: string) => http.post<boolean>(projectPath(project) + "/assets/" + encodeURIComponent(asset) + "/cancel-generation", { taskId });
