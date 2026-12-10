import { SegmentedControl } from "@/components/ui/base/segmented-control";
import { CutTransport, CutPanelTabs, ProductionTaskProgress } from "@/components/production/cut-controls";
import { appendEditHistory, travelEditHistory } from "@/lib/edit-history";
import { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Checkbox, InputNumber } from "antd";
import { PanelLeftClose, PanelLeftOpen, ArrowDownToLine, AudioLines, Captions, ChevronRight, Film, Ratio, Save, Upload, VolumeX } from "lucide-react";
import { assertCurrentUserSession, captureUserSession } from "@/lib/user-scope";
import { resourceFileUrl, uploadResourceFile } from "@/services/api/resources";
import type { NarrationFinal } from "@/services/api/narration";
import type { NarrationClip, NarrationCue, NarrationCutSettings } from "@/lib/narration/cut";
import NarrationCutPreview from "./narration-cut-preview";
import type { NarrationStoryboard } from "@/lib/narration/storyboard";
import { narrationEditedTransitions, narrationFadeOverlay } from "@/lib/narration/transitions";
import { narrationClipFrames } from "@/lib/narration/cut";
import "../projects/studio/episode-cut.css";
import "./narration-cut.css";

import localforage from "localforage";
import { probeMediaDurationMs } from "@/lib/media-metadata";
import { downloadCutFile } from "@/services/drama-cut-media";
import { narrationEditClips, editNarrationClips, validateNarrationEdits } from "@/lib/narration/cut-editor";
import type { NarrationEditClip } from "@/lib/narration/cut";
import type { CutFraming } from "@/lib/drama/episode-cut";
import { NarrationCutTools, type NarrationCutPanel, type NarrationImportKind } from "./narration-cut-tools";
import { NarrationCutTimeline } from "./narration-cut-timeline";
import { NarrationJianyingPanel } from "./narration-jianying-panel";
import { narrationStoryboardSettings } from "@/lib/narration/storyboard-export";
import { readNarrationMedia } from "@/services/narration-media";
const drafts = localforage.createInstance({ name: "yingce", storeName: "narration_cuts" });

const defaults: NarrationCutSettings = { trims: {}, audioOffsetMs: 0, volume: 1, captions: true, audioResourceId: undefined, audioName: undefined, editClips: undefined, audioTracks: undefined, overlay: undefined };
function settingsSignature(cut?: NarrationCutSettings) {
    const value = { ...defaults, ...cut };
    return JSON.stringify([Object.entries(value.trims).sort(([a], [b]) => a.localeCompare(b)), value.audioResourceId || "", value.audioName || "", value.audioOffsetMs, value.volume, value.captions, value.editClips, value.audioTracks, value.overlay]);
}
function timecode(ms: number) {
    const seconds = Math.max(0, ms) / 1000;
    return `${Math.floor(seconds / 60)
        .toString()
        .padStart(2, "0")}:${Math.floor(seconds % 60)
        .toString()
        .padStart(2, "0")}.${Math.floor((seconds % 1) * 1000)
        .toString()
        .padStart(3, "0")}`;
}

export default function NarrationCut({
    episodeId,
    revision,
    clips: sourceClips,
    subtitles,
    durationMs = Math.max(0, ...subtitles.map((cue) => cue.endMs)),
    aspectRatio = "9:16",
    initialCut,
    storyboard,
    onSave,
    renderHash,
    savedFinal,
    finalStale = false,
    onPublish,
    title = "本集剪辑",
    onOpenStudio,
    needsReview = false,
    onOpenCopy,
    onOpenShot,
    railCollapsed,
    onToggleRail,
    episodeNumber,
}: {
    episodeId: string;
    revision: number;
    clips: NarrationClip[];
    subtitles: NarrationCue[];
    durationMs?: number;
    aspectRatio?: string;
    initialCut?: NarrationCutSettings;
    storyboard?: NarrationStoryboard;
    onSave?: (cut: NarrationCutSettings) => Promise<void>;
    renderHash: string;
    savedFinal?: NarrationFinal;
    finalStale?: boolean;
    onPublish: (resourceId: string, renderHash: string, cut: NarrationCutSettings, signal: AbortSignal) => Promise<void>;
    title?: string;
    railCollapsed?: boolean;
    onToggleRail?: () => void;
    episodeNumber?: number;
    onOpenStudio?: () => void;
    needsReview?: boolean;
    onOpenCopy?: () => void;
    onOpenShot?: (id: string) => void;
}) {
    const [settings, setSettings] = useState<NarrationCutSettings>({ ...defaults, ...initialCut });
    const [dirty, setDirty] = useState(false);
    const [busy, setBusy] = useState("");
    const [canCancel, setCanCancel] = useState(true);
    const [conflict, setConflict] = useState(false);
    const [error, setError] = useState("");
    const [rendered, setRendered] = useState<{ url: string; blob: Blob; renderHash: string; cut: NarrationCutSettings; uploadKey: string; resourceId?: string }>();
    const [audioDurationMs, setAudioDurationMs] = useState<number>();
    const [head, setHead] = useState(0);
    const [seekSerial, setSeekSerial] = useState(0);
    const [playing, setPlaying] = useState(false);
    const [panel, setPanel] = useState<NarrationCutPanel>("picture");
    const [dock, setDock] = useState<"timeline" | "properties">("timeline");
    const [previewMode, setPreviewMode] = useState<"edit" | "rendered">(savedFinal ? "rendered" : "edit");
    const [copied, setCopied] = useState<NarrationEditClip>();
    const [framingPreview, setFramingPreview] = useState<CutFraming | null>(null);
    const [draftStatus, setDraftStatus] = useState("");
    const [draftOpen, setDraftOpen] = useState(false);
    const [recovered, setRecovered] = useState<{ sourceKey: string; cut: NarrationCutSettings }>();
    const [session] = useState(() => captureUserSession());
    const storageKey = JSON.stringify([session.scope, "narration", episodeId]);
    const draftWrites = useRef(Promise.resolve());
    const edits = useMemo(() => narrationEditClips(sourceClips, settings), [sourceClips, settings]);
    const clips = useMemo(
        () => edits.map((clip) => ({ ...clip, url: clip.resourceId ? resourceFileUrl(clip.resourceId) : !settings.editClips ? sourceClips.find((source) => source.id === clip.id)?.url || "" : "" })),
        [edits, settings.editClips, sourceClips],
    );
    const [history, setHistory] = useState<{ past: NarrationCutSettings[]; future: NarrationCutSettings[] }>({ past: [], future: [] });
    const controller = useRef<AbortController | null>(null);
    const operation = useRef(0);
    const conflictRef = useRef(false);
    const observedSnapshot = useRef("");
    const inFlightSave = useRef<{ sourceKey: string; cutKey: string } | null>(null);
    const audioInput = useRef<HTMLInputElement>(null);
    const sourceKey = JSON.stringify([episodeId, sourceClips, subtitles, aspectRatio, durationMs, storyboard]);
    const initialKey = settingsSignature(initialCut);
    const snapshotKey = JSON.stringify([sourceKey, revision, initialKey, renderHash]);
    const renderedUrl = rendered?.url || (savedFinal ? resourceFileUrl(savedFinal.resourceId) : "");
    const position = Math.min(head, durationMs);
    const activeIndex = position >= durationMs ? clips.length - 1 : clips.findIndex((clip) => clip.startMs <= position && clip.endMs > position);
    const activeClip = clips[activeIndex];
    const transition = activeClip
        ? narrationFadeOverlay(narrationEditedTransitions(clips, storyboard)[activeIndex], narrationClipFrames(activeClip.startMs, activeClip.endMs), Math.max(0, Math.floor((position * 30) / 1000) - Math.round((activeClip.startMs * 30) / 1000)))
        : undefined;
    const caption = settings.captions
        ? subtitles
              .filter((cue) => cue.startMs <= position && cue.endMs > position)
              .map((cue) => cue.text)
              .join("\n")
        : "";
    const readyCount = clips.filter((clip) => clip.url).length;
    const canPreview = !needsReview && clips.length > 0 && readyCount === clips.length;
    const playbackClip = position >= durationMs ? clips[0] : activeClip;
    const canPlay = Boolean(playbackClip?.url);
    const disabled = !!busy || conflict || needsReview;

    function loadSnapshot(ownSave = false) {
        if (!ownSave) {
            operation.current++;
            controller.current?.abort();
            setBusy("");
        }
        observedSnapshot.current = snapshotKey;
        conflictRef.current = false;
        setConflict(false);
        setSettings({ ...defaults, ...initialCut });
        setDirty(false);
        setRendered(undefined);
        setError("");
        setPlaying(false);
        setPreviewMode(savedFinal ? "rendered" : "edit");
        setHistory({ past: [], future: [] });
        setHead((current) => Math.min(current, durationMs));
    }
    useEffect(() => {
        if (snapshotKey === observedSnapshot.current) return;
        observedSnapshot.current = snapshotKey;
        const ownSave = inFlightSave.current?.sourceKey === sourceKey && inFlightSave.current?.cutKey === initialKey;
        if ((dirty && !ownSave) || conflictRef.current) {
            conflictRef.current = true;
            setConflict(true);
            setPlaying(false);
            setRendered(undefined);
            setPreviewMode("edit");
            if (!inFlightSave.current) {
                operation.current++;
                controller.current?.abort();
                setBusy("");
            }
            return;
        }
        if (ownSave) inFlightSave.current = null;
        loadSnapshot(ownSave);
        // 快照变化时保留未保存草稿；自身保存的回传按源数据和设置内容识别。
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [snapshotKey]);
    useEffect(
        () => () => {
            operation.current++;
            controller.current?.abort();
        },
        [],
    );
    const localRenderedUrl = rendered?.url;
    useEffect(
        () => () => {
            if (localRenderedUrl) URL.revokeObjectURL(localRenderedUrl);
        },
        [localRenderedUrl],
    );
    useEffect(() => setAudioDurationMs(undefined), [episodeId, settings.audioResourceId]);
    useEffect(() => {
        if (!needsReview) return;
        setPlaying(false);
        if (!inFlightSave.current) controller.current?.abort();
    }, [needsReview]);

    function change(patch: Partial<NarrationCutSettings>) {
        if (disabled) return;
        assertCurrentUserSession(session);
        const next = { ...settings, ...patch };
        try {
            validateNarrationEdits(narrationEditClips(sourceClips, next), durationMs);
        } catch (cause) {
            fail(cause instanceof Error ? cause.message : String(cause));
            return;
        }
        setFramingPreview(null);
        if (JSON.stringify(next) === JSON.stringify(settings)) return;
        inFlightSave.current = null;
        setHistory((current) => appendEditHistory({ ...current, present: settings }, next));
        setSettings(next);
        setDirty(true);
        setRendered(undefined);
        setPreviewMode("edit");
        setPlaying(false);
        setSeekSerial((value) => value + 1);
        setError("");
    }
    function travel(direction: "undo" | "redo") {
        if (disabled || !(direction === "undo" ? history.past : history.future).length) return;
        const next = travelEditHistory({ ...history, present: settings }, direction);
        inFlightSave.current = null;
        setHistory(next);
        setSettings(next.present);
        setDirty(true);
        setRendered(undefined);
        setPreviewMode("edit");
        setPlaying(false);
        setSeekSerial((value) => value + 1);
    }
    function seek(ms: number) {
        setFramingPreview(null);
        setError("");
        setHead(Math.max(0, Math.min(durationMs, ms)));
        setSeekSerial((value) => value + 1);
        setPlaying(false);
        setPreviewMode("edit");
    }
    function togglePlayback() {
        if (disabled) return;
        if (playing) {
            setPlaying(false);
            return;
        }
        if (!canPlay) return;
        setError("");
        setPreviewMode("edit");
        if (!playing && position >= durationMs) {
            setHead(0);
            setSeekSerial((value) => value + 1);
        }
        setPlaying((value) => !value);
    }
    function fail(message: string) {
        setPlaying(false);
        setError(message);
    }
    async function work(label: string, run: (signal: AbortSignal) => Promise<void>, cancellable = true) {
        if (needsReview || conflictRef.current || (controller.current && !controller.current.signal.aborted)) return;
        const id = ++operation.current,
            abort = new AbortController();
        controller.current = abort;
        const session = captureUserSession(),
            cancelSession = () => abort.abort();
        session.signal.addEventListener("abort", cancelSession, { once: true });
        setBusy(label);
        setCanCancel(cancellable);
        setPlaying(false);
        setError("");
        try {
            assertCurrentUserSession(session);
            await run(abort.signal);
            assertCurrentUserSession(session);
        } catch (cause) {
            if (id === operation.current) setError(abort.signal.aborted ? "操作已取消" : cause instanceof Error ? cause.message : "处理失败");
        } finally {
            session.signal.removeEventListener("abort", cancelSession);
            if (controller.current === abort) controller.current = null;
            if (id === operation.current) setBusy("");
        }
    }
    async function persistCut(next: NarrationCutSettings) {
        if (!onSave || conflictRef.current) return;
        const ownership = { sourceKey, cutKey: settingsSignature(next) };
        inFlightSave.current = ownership;
        setCanCancel(false);
        try {
            await onSave(next);
        } catch (cause) {
            if (inFlightSave.current === ownership) inFlightSave.current = null;
            throw cause;
        }
        if (!conflictRef.current) setDirty(false);
    }
    function uploadAudio(file: File) {
        if (disabled) return;
        if (!file.type.startsWith("audio/")) {
            setError("请选择音频文件");
            return;
        }
        setPanel("audio");
        setDock("properties");
        void work("正在上传配音…", async (signal) => {
            const uploaded = await uploadResourceFile(file, "audio", { fileName: file.name, signal });
            signal.throwIfAborted();
            const next = { ...settings, audioResourceId: uploaded.id, audioName: file.name };
            if (onSave) await persistCut(next);
            signal.throwIfAborted();
            if (conflictRef.current) return;
            setSettings(next);
            setDirty(!onSave);
            setRendered(undefined);
            setPreviewMode("edit");
            setPanel("audio");
            setDock("properties");
        });
    }
    function preview(download = false) {
        if (disabled || !canPreview) return;
        void work("正在准备成片预览…", async (signal) => {
            let audio: Blob | undefined;
            if (settings.audioResourceId) {
                const response = await readNarrationMedia(settings.audioResourceId, signal);
                if (!response.ok) throw new Error(`读取配音失败（${response.status}）`);
                audio = await response.blob();
            }
            const { renderNarrationCut } = await import("@/lib/narration/render");
            const blob = await renderNarrationCut({
                clips: sourceClips,
                cues: subtitles,
                durationMs,
                aspectRatio,
                storyboard,
                draft: { ...settings, audio },
                signal,
                progress: (label) => {
                    if (!signal.aborted) setBusy(label);
                },
            });
            signal.throwIfAborted();
            if (download) downloadCutFile(blob, `${title}.mp4`);
            setRendered({ url: URL.createObjectURL(blob), blob, renderHash, cut: structuredClone(settings), uploadKey: crypto.randomUUID() });
            setPreviewMode("rendered");
        });
    }
    function publish() {
        if (!rendered || disabled) return;
        void work("正在保存本集成片…", async (signal) => {
            if (rendered.renderHash !== renderHash) throw new Error("本集已修改，请重新生成成片后保存。");
            const session = captureUserSession();
            let resourceId = rendered.resourceId;
            if (!resourceId) {
                const resource = await uploadResourceFile(rendered.blob, "video", { fileName: `${title}.mp4`, durationMs, expectedUserId: session.userId, idempotencyKey: rendered.uploadKey, signal }, (loaded, total) => {
                    if (!signal.aborted) setBusy(total ? `正在上传成片 ${Math.floor((loaded / total) * 100)}%…` : "正在上传成片…");
                });
                resourceId = resource.id;
                setRendered({ ...rendered, resourceId });
            }
            signal.throwIfAborted();
            assertCurrentUserSession(session);
            inFlightSave.current = { sourceKey, cutKey: settingsSignature(rendered.cut) };
            setBusy("正在登记本集成片…");
            try {
                await onPublish(resourceId, rendered.renderHash, rendered.cut, signal);
                setDirty(false);
                setRendered(undefined);
                setPreviewMode("rendered");
            } catch (reason) {
                inFlightSave.current = null;
                throw reason;
            }
        });
    }
    function importMedia(file: File, kind: NarrationImportKind) {
        if (disabled) return;
        void work("正在导入剪辑素材…", async (signal) => {
            if ((kind === "voice" || kind === "ambience") && (settings.audioTracks?.length ?? 0) >= 32) throw new Error("最多添加 32 条补充音轨，请先移除不用的音轨");
            const mediaKind = kind === "video" || kind === "overlay" ? "video" : "audio";
            if (!file.type.startsWith(mediaKind + "/")) throw new Error("请选择正确的媒体文件");
            const mediaDuration = await probeMediaDurationMs(file);
            signal.throwIfAborted();
            if (!mediaDuration) throw new Error("无法读取媒体时长");
            if (kind === "video" && (!activeClip || mediaDuration + 50 < activeClip.endMs - activeClip.startMs)) throw new Error("素材不足以覆盖当前片段");
            const resource = await uploadResourceFile(file, mediaKind, { fileName: file.name, durationMs: mediaDuration, expectedUserId: session.userId, signal });
            signal.throwIfAborted();
            assertCurrentUserSession(session);
            if (kind === "video" && activeClip)
                change({
                    editClips: editNarrationClips(
                        edits,
                        { type: "replace", id: activeClip.id, source: { id: activeClip.id, startMs: activeClip.startMs, endMs: activeClip.endMs, title: file.name, resourceId: resource.id, sourceInMs: 0, sourceDurationMs: mediaDuration, speed: 1 } },
                        durationMs,
                    ),
                });
            else if (kind === "overlay")
                change({
                    overlay: {
                        videoResourceId: resource.id,
                        name: file.name,
                        sourceDurationMs: mediaDuration,
                        startMs: Math.min(position, durationMs - 1),
                        durationMs: Math.min(mediaDuration, durationMs - Math.min(position, durationMs - 1)),
                        corner: "tr",
                        scale: 0.35,
                    },
                });
            else if (kind !== "video")
                change({
                    audioTracks: [
                        ...(kind === "music" ? (settings.audioTracks ?? []).filter((track) => track.role !== "music") : (settings.audioTracks ?? [])),
                        { id: crypto.randomUUID(), audioResourceId: resource.id, name: file.name, durationMs: mediaDuration, role: kind, startMs: position >= durationMs ? 0 : position, sourceInMs: 0, volume: kind === "voice" ? 1 : 0.35 },
                    ],
                });
        });
    }
    function titleCard(text: string) {
        if (!activeClip) return;
        void work("正在制作黑底字卡…", async (signal) => {
            const file = await (await import("@/services/drama-cut-render")).createCutTitleCard(text, activeClip.endMs - activeClip.startMs, aspectRatio, signal);
            signal.throwIfAborted();
            const resource = await uploadResourceFile(file, "video", { fileName: file.name, durationMs: activeClip.endMs - activeClip.startMs, expectedUserId: session.userId, signal });
            signal.throwIfAborted();
            change({
                editClips: editNarrationClips(
                    edits,
                    {
                        type: "replace",
                        id: activeClip.id,
                        source: { id: activeClip.id, title: file.name, startMs: activeClip.startMs, endMs: activeClip.endMs, resourceId: resource.id, sourceDurationMs: activeClip.endMs - activeClip.startMs, sourceInMs: 0, speed: 1 },
                    },
                    durationMs,
                ),
            });
        });
    }
    function exportProject() {
        void work("正在打包剪辑工程…", async (signal) => {
            const { exportNarrationCutProject } = await import("@/services/narration-cut-export");
            const blob = await exportNarrationCutProject({ clips: sourceClips, cues: subtitles, settings, durationMs, aspectRatio, storyboard, storageKey, signal, progress: setBusy });
            signal.throwIfAborted();
            downloadCutFile(blob, `${title}.timeline`);
        });
    }
    function exportStoryboard() {
        void work("正在按分镜合成…", async (signal) => {
            const { renderNarrationCut } = await import("@/lib/narration/render");
            const blob = await renderNarrationCut({
                clips: sourceClips,
                cues: subtitles,
                draft: narrationStoryboardSettings(sourceClips),
                durationMs,
                aspectRatio,
                storyboard,
                signal,
                progress: (label) => {
                    if (!signal.aborted) setBusy(label);
                },
            });
            signal.throwIfAborted();
            assertCurrentUserSession(session);
            downloadCutFile(blob, `${title}-分镜版.mp4`);
        });
    }
    useEffect(() => {
        let live = true;
        setRecovered(undefined);
        setDraftStatus("");
        void drafts
            .getItem<{ sourceKey: string; cut: NarrationCutSettings }>(storageKey)
            .then((draft) => {
                if (live && draft && settingsSignature(draft.cut) !== initialKey) setRecovered(draft);
            })
            .catch(() => {
                if (live) setDraftStatus("本机草稿读取失败");
            });
        return () => {
            live = false;
        };
    }, [storageKey]);
    useEffect(() => {
        if (!dirty || conflict || needsReview) return;
        const payload = { sourceKey, cut: settings };
        draftWrites.current = draftWrites.current
            .catch(() => {})
            .then(async () => {
                assertCurrentUserSession(session);
                await drafts.setItem(storageKey, payload);
            })
            .then(
                () => setDraftStatus("本机草稿已保存"),
                () => setDraftStatus("本机草稿保存失败，请保存到服务端"),
            );
    }, [settings, dirty, conflict, needsReview, sourceKey, storageKey, session]);

    function openPanel(value: typeof panel) {
        setPanel(value);
        setDock("properties");
    }

    return (
        <section
            className="narration-cut"
            aria-label="本集剪辑工作区"
            data-dock={dock}
            tabIndex={-1}
            onKeyDown={(event) => {
                if (disabled || event.defaultPrevented || event.nativeEvent.isComposing || (event.target as HTMLElement).closest("input,textarea,select,video,audio,[role=combobox],[role=slider],[contenteditable=true]")) return;
                if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "z") {
                    event.preventDefault();
                    travel(event.shiftKey ? "redo" : "undo");
                } else if (event.code === "Space" && !(event.target as HTMLElement).closest("button")) {
                    event.preventDefault();
                    togglePlayback();
                } else if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
                    event.preventDefault();
                    seek(position + (event.key === "ArrowRight" ? 1 : -1) * (1000 / 30) * (event.shiftKey ? 10 : 1));
                }
            }}
        >
            <header className="cut-toolbar">
                <div className="cut-heading">
                    <div className="cut-heading-title">
                        {onToggleRail && (
                            <Button
                                size="small"
                                type="text"
                                className="cut-rail-toggle"
                                icon={railCollapsed ? <PanelLeftOpen /> : <PanelLeftClose />}
                                aria-label={railCollapsed ? "展开剧集栏" : "收起剧集栏"}
                                title={railCollapsed ? "展开剧集栏" : "收起剧集栏"}
                                aria-pressed={railCollapsed}
                                onClick={onToggleRail}
                            />
                        )}
                        <h2 title={title}>{title}</h2>
                    </div>
                    <div className="cut-meta">
                        {episodeNumber && <span>第 {episodeNumber} 集</span>}
                        <span>
                            <Ratio size={14} />
                            {aspectRatio}
                        </span>
                        <span className="cut-save narration-cut-save-state" role="status">
                            {conflict ? "剪辑版本待核对" : dirty ? "有未保存修改" : "剪辑设置已同步"}
                        </span>
                    </div>
                </div>
                <div className="cut-actions">
                    <Button size="small" disabled={disabled || !canPreview} onClick={exportProject}>
                        下载工程
                    </Button>
                    {onSave && (
                        <Button
                            size="small"
                            icon={<Save size={14} />}
                            aria-label="保存剪辑"
                            title="保存剪辑"
                            disabled={disabled || !dirty}
                            onClick={() =>
                                void work(
                                    "正在保存剪辑…",
                                    async () => {
                                        await persistCut(settings);
                                    },
                                    false,
                                )
                            }
                        >
                            <span className="cut-action-label">保存剪辑</span>
                        </Button>
                    )}
                    <Button size="small" type={rendered ? "default" : "primary"} icon={<Film size={14} />} aria-label="生成成片预览" title="生成成片预览" disabled={disabled || !canPreview} onClick={() => preview(true)}>
                        <span className="cut-action-label">本机导出 MP4</span>
                    </Button>
                    {rendered && (
                        <Button size="small" type="primary" icon={<Save size={14} />} disabled={disabled} onClick={publish}>
                            保存本集成片
                        </Button>
                    )}
                    {renderedUrl && (
                        <Button size="small" icon={<ArrowDownToLine size={14} />} aria-label="下载 MP4" title="下载 MP4" href={renderedUrl} download={`文案解说-${episodeId}.mp4`}>
                            <span className="cut-action-label">下载 MP4</span>
                        </Button>
                    )}
                </div>
            </header>
            <input
                ref={audioInput}
                type="file"
                accept="audio/*"
                aria-label="导入外部配音文件"
                hidden
                onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    if (file) uploadAudio(file);
                }}
            />
            {settings.audioResourceId && <audio hidden preload="metadata" src={resourceFileUrl(settings.audioResourceId)} onLoadedMetadata={(event) => setAudioDurationMs(event.currentTarget.duration * 1000)} />}
            {recovered && (
                <Alert
                    type="info"
                    title={recovered.sourceKey === sourceKey ? "发现未同步的本机剪辑草稿" : "本机草稿对应的源内容已变化，请先核对分镜"}
                    action={
                        <>
                            <Button
                                disabled={disabled || recovered.sourceKey !== sourceKey}
                                onClick={() => {
                                    change({ ...defaults, ...recovered.cut });
                                    setRecovered(undefined);
                                }}
                            >
                                恢复草稿
                            </Button>
                            <Button
                                onClick={() => {
                                    setRecovered(undefined);
                                    void drafts.removeItem(storageKey).catch(() => setDraftStatus("本机草稿清理失败"));
                                }}
                            >
                                忽略草稿
                            </Button>
                        </>
                    }
                />
            )}
            {draftStatus && (
                <span role="status" className="cut-save">
                    {draftStatus}
                </span>
            )}
            {error && <Alert type="error" showIcon title={error} closable onClose={() => setError("")} />}
            {savedFinal && <Alert type={finalStale || dirty ? "warning" : "success"} showIcon title={finalStale || dirty ? "已有成片未包含最新修改，请重新生成并保存" : "本集成片已保存，刷新后可继续查看和下载"} />}
            {conflict && (
                <Alert
                    type="warning"
                    showIcon
                    title="本集内容已更新，本地剪辑修改已保留"
                    description="请先核对当前草稿。重新载入会放弃未保存修改，并读取最新镜头与剪辑设置。"
                    action={
                        <Button
                            size="small"
                            disabled={!!busy}
                            onClick={() => {
                                inFlightSave.current = null;
                                loadSnapshot();
                            }}
                        >
                            重新载入剪辑
                        </Button>
                    }
                />
            )}
            {busy && <ProductionTaskProgress label={busy} onCancel={canCancel ? () => controller.current?.abort() : undefined} cancelLabel="取消" />}
            {renderedUrl && (
                <SegmentedControl<"rendered" | "edit">
                    size="sm"
                    className="cut-mode"
                    ariaLabel="预览版本"
                    value={previewMode}
                    options={[
                        { value: "rendered", label: "原始成片" },
                        { value: "edit", label: "剪辑预览" },
                    ]}
                    onChange={(mode) => {
                        if (!disabled) {
                            setPlaying(false);
                            setPreviewMode(mode);
                        }
                    }}
                />
            )}
            <div className="narration-cut-workbody">
                <div className="narration-cut-viewer">
                    <div className="narration-cut-viewer-head">
                        <span>{previewMode === "rendered" ? "成片预览" : "剪辑预览"}</span>
                        <div>
                            {onOpenStudio && (
                                <Button size="small" type="text" onClick={onOpenStudio}>
                                    去片场
                                </Button>
                            )}
                        </div>
                    </div>
                    {previewMode === "rendered" && renderedUrl ? (
                        <div className="narration-cut-rendered">
                            <video controls playsInline src={renderedUrl} aria-label="成片预览" />
                        </div>
                    ) : (
                        <NarrationCutPreview
                            durationMs={durationMs}
                            transition={transition}
                            editClip={edits[activeIndex]}
                            framingPreview={framingPreview}
                            clip={activeClip}
                            position={position}
                            seekSerial={seekSerial}
                            playing={playing}
                            settings={settings}
                            caption={caption}
                            aspectRatio={aspectRatio}
                            onTime={(ms) => {
                                setHead(Math.min(durationMs, ms));
                                if (ms >= durationMs) setPlaying(false);
                                else {
                                    const nextClip = clips.find((clip) => clip.startMs <= ms && clip.endMs > ms);
                                    if (!nextClip?.url) fail(nextClip ? `「${nextClip.title}」暂无视频，预览已暂停。请在片场完成该镜头后继续播放。` : "当前位置暂无视频，预览已暂停。");
                                }
                            }}
                            onError={fail}
                            onAudioDuration={setAudioDurationMs}
                        />
                    )}
                    <CutTransport
                        className="narration-cut-transport"
                        playing={playing}
                        plainPlay
                        previous={{ label: "上一个镜头", disabled: disabled || activeIndex <= 0, onClick: () => seek(clips[activeIndex - 1].startMs) }}
                        back={{ label: "上一帧", disabled: disabled || position <= 0, onClick: () => seek(position - 1000 / 30) }}
                        play={{ label: playing ? "暂停预览" : "播放预览", disabled: disabled || (!playing && !canPlay), onClick: togglePlayback }}
                        forward={{ label: "下一帧", disabled: disabled || position >= durationMs, onClick: () => seek(position + 1000 / 30) }}
                        next={{ label: "下一个镜头", disabled: disabled || activeIndex < 0 || activeIndex >= clips.length - 1, onClick: () => seek(clips[activeIndex + 1].startMs) }}
                        time={
                            <span className="narration-cut-time">
                                <output aria-label="当前播放时间">{timecode(position)}</output>
                                <span> / {timecode(durationMs)}</span>
                            </span>
                        }
                    >
                        <span className="narration-cut-muted-source">
                            <VolumeX size={13} />
                            素材原声关闭
                        </span>
                    </CutTransport>
                </div>
                <CutPanelTabs
                    className="narration-cut-mobile-dock"
                    label="剪辑区视图"
                    value={dock}
                    onChange={setDock}
                    items={[
                        { id: "timeline", label: "时间线" },
                        { id: "properties", label: "属性" },
                    ]}
                />
                <aside className="narration-cut-inspector" aria-label="剪辑属性">
                    <CutPanelTabs
                        className="narration-cut-panel-tabs"
                        label="剪辑属性类别"
                        value={panel}
                        onChange={setPanel}
                        items={(
                            [
                                ["picture", "画面", Film],
                                ["clip", "精剪", Film],
                                ["audio", "混音", AudioLines],
                                ["captions", "字幕", Captions],
                                ["overlay", "画中画", Film],
                                ["assets", "素材", Film],
                            ] as const
                        ).map(([id, label, Icon]) => ({ id, label, icon: <Icon size={14} /> }))}
                    />
                    <div className="narration-cut-properties thin-scrollbar">
                        <NarrationCutTools
                            panel={panel}
                            clips={edits}
                            sources={sourceClips}
                            active={edits[activeIndex]}
                            position={position}
                            durationMs={durationMs}
                            settings={settings}
                            disabled={disabled}
                            copied={copied}
                            onCopy={setCopied}
                            onChange={change}
                            onImport={importMedia}
                            onTitleCard={titleCard}
                            onOpenShot={onOpenShot}
                            framingPreview={framingPreview}
                            onFramingPreview={(value) => {
                                setPlaying(false);
                                setFramingPreview(value);
                            }}
                            onMix={() => preview()}
                        />
                        {panel === "audio" && (
                            <>
                                <h3>外部配音</h3>
                                <Button icon={<Upload size={14} />} disabled={disabled} onClick={() => audioInput.current?.click()}>
                                    {settings.audioResourceId ? "替换外部配音" : "导入外部配音"}
                                </Button>
                                {settings.audioResourceId ? (
                                    <>
                                        <p className="narration-cut-file-name">{settings.audioName || "外部配音"}</p>
                                        <label className="narration-cut-field">
                                            配音偏移（秒）
                                            <InputNumber aria-label="配音偏移（秒）" disabled={disabled} step={0.1} value={settings.audioOffsetMs / 1000} onChange={(value) => value !== null && change({ audioOffsetMs: Math.round(value * 1000) })} />
                                        </label>
                                        <label className="narration-cut-field">
                                            配音音量（%）
                                            <InputNumber aria-label="配音音量（%）" disabled={disabled} min={0} max={100} value={Math.round(settings.volume * 100)} onChange={(value) => value !== null && change({ volume: value / 100 })} />
                                        </label>
                                        <p className="narration-cut-hint">正值延后配音，负值跳过开头。播放预览时会按偏移与画面对齐。</p>
                                        {audioDurationMs !== undefined && Math.abs(audioDurationMs + settings.audioOffsetMs - durationMs) > 100 && (
                                            <Alert
                                                type="warning"
                                                showIcon
                                                title={`配音结束于 ${((audioDurationMs + settings.audioOffsetMs) / 1000).toFixed(2)} 秒`}
                                                description={audioDurationMs + settings.audioOffsetMs > durationMs ? "配音超过画面将阻止导出，请调整文件或字幕时间。" : "剩余画面没有配音，请核对本集内容。"}
                                            />
                                        )}
                                        <Button
                                            disabled={disabled}
                                            onClick={() => {
                                                change({ audioResourceId: undefined, audioName: undefined });
                                                setAudioDurationMs(undefined);
                                            }}
                                        >
                                            移除配音
                                        </Button>
                                    </>
                                ) : (
                                    <p className="narration-cut-hint">导入本集外部配音，随后调整入点与音量。</p>
                                )}
                            </>
                        )}
                        {panel === "captions" && (
                            <>
                                <h3>SRT 字幕</h3>
                                <div className="narration-cut-actions">
                                    <Button
                                        onClick={() => {
                                            const time = (ms: number) => {
                                                const value = Math.round(ms);
                                                return `${Math.floor(value / 3600000)
                                                    .toString()
                                                    .padStart(2, "0")}:${Math.floor((value / 60000) % 60)
                                                    .toString()
                                                    .padStart(2, "0")}:${Math.floor((value / 1000) % 60)
                                                    .toString()
                                                    .padStart(2, "0")},${(value % 1000).toString().padStart(3, "0")}`;
                                            };
                                            downloadCutFile(new Blob([subtitles.map((cue, index) => `${index + 1}\n${time(cue.startMs)} --> ${time(cue.endMs)}\n${cue.text}\n`).join("\n")], { type: "application/x-subrip" }), `${title}.srt`);
                                        }}
                                    >
                                        导出 SRT
                                    </Button>
                                    {onOpenCopy && <Button onClick={onOpenCopy}>查看或替换源 SRT</Button>}
                                </div>
                                <Checkbox disabled={disabled} checked={settings.captions} onChange={(event) => change({ captions: event.target.checked })}>
                                    成片显示字幕
                                </Checkbox>
                                <p className="narration-cut-hint">字幕正文与时间来自本集 SRT，可在文案页替换文件。</p>
                                <div className="narration-cut-cue-list">
                                    {subtitles.map((cue, index) => (
                                        <button key={cue.id} type="button" aria-pressed={cue.startMs <= position && cue.endMs > position} onClick={() => seek(cue.startMs)}>
                                            <span>
                                                {index + 1} · {timecode(cue.startMs)}
                                            </span>
                                            <p>{cue.text}</p>
                                        </button>
                                    ))}
                                </div>
                            </>
                        )}
                    </div>
                </aside>
                <NarrationCutTimeline
                    clips={edits}
                    settings={settings}
                    cues={subtitles}
                    duration={durationMs}
                    position={position}
                    activeId={activeClip?.id}
                    storageKey={storageKey}
                    disabled={disabled}
                    canUndo={!!history.past.length}
                    canRedo={!!history.future.length}
                    audioDurationMs={audioDurationMs}
                    onSeek={seek}
                    onPanel={openPanel}
                    onChange={change}
                    onHistory={travel}
                    onError={fail}
                />
            </div>
            {sourceClips.length > 0 && (
                <details className="cut-original">
                    <summary>
                        <ChevronRight />
                        分镜合成与剪映导出
                    </summary>
                    <div className="cut-original-body">
                        <p>
                            使用本集分镜顺序与原 SRT 时间。{sourceClips.some((clip) => !clip.url) && "请先补齐缺段视频，保持字幕与画面同步。"}
                            {sourceClips.some((clip) => clip.stale) && "部分镜头沿用旧版视频。"}
                        </p>
                        <div className="cut-actions">
                            <Button size="small" disabled={disabled || sourceClips.some((clip) => !clip.url)} onClick={exportStoryboard}>
                                按分镜在本机合成 MP4
                            </Button>
                            <Button size="small" disabled={disabled} aria-expanded={draftOpen} onClick={() => setDraftOpen(!draftOpen)}>
                                导出剪映草稿
                            </Button>
                        </div>
                        {draftOpen && !disabled && <NarrationJianyingPanel title={title} input={{ episodeId, renderHash }} onClose={() => setDraftOpen(false)} />}
                    </div>
                </details>
            )}
        </section>
    );
}
