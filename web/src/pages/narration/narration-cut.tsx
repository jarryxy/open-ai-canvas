import { useEffect, useRef, useState } from "react";
import { Alert, Button, Checkbox, InputNumber } from "antd";
import { WorkspaceState } from "@/components/layout/workspace-state";
import { ArrowDownToLine, AudioLines, Captions, Film, Pause, Play, Ratio, Redo2, Save, SkipBack, SkipForward, StepBack, StepForward, Undo2, Upload, VolumeX, ZoomIn, ZoomOut } from "lucide-react";
import { assertCurrentUserSession, captureUserSession } from "@/lib/user-scope";
import { resourceFileUrl, uploadResourceFile } from "@/services/api/resources";
import type { NarrationFinal } from "@/services/api/narration";
import type { NarrationClip, NarrationCue, NarrationCutSettings } from "@/lib/narration/cut";
import NarrationCutPreview from "./narration-cut-preview";
import type { NarrationStoryboard } from "@/lib/narration/storyboard";
import { narrationTransitions, narrationFadeOverlay } from "@/lib/narration/transitions";
import { narrationClipFrames } from "@/lib/narration/cut";
import "../projects/studio/episode-cut.css";
import "./narration-cut.css";

const defaults: NarrationCutSettings = { trims: {}, audioOffsetMs: 0, volume: 1, captions: true };
function settingsSignature(cut?: NarrationCutSettings) {
    const value = { ...defaults, ...cut };
    return JSON.stringify([Object.entries(value.trims).sort(([a], [b]) => a.localeCompare(b)), value.audioResourceId || "", value.audioName || "", value.audioOffsetMs, value.volume, value.captions]);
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
    clips,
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
    onOpenStudio?: () => void;
    needsReview?: boolean;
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
    const [panel, setPanel] = useState<"picture" | "audio" | "captions">("picture");
    const [dock, setDock] = useState<"timeline" | "properties">("timeline");
    const [previewMode, setPreviewMode] = useState<"edit" | "rendered">(savedFinal ? "rendered" : "edit");
    const [zoom, setZoom] = useState(1);
    const [history, setHistory] = useState<{ past: NarrationCutSettings[]; future: NarrationCutSettings[] }>({ past: [], future: [] });
    const controller = useRef<AbortController | null>(null);
    const operation = useRef(0);
    const conflictRef = useRef(false);
    const observedSnapshot = useRef("");
    const inFlightSave = useRef<{ sourceKey: string; cutKey: string } | null>(null);
    const audioInput = useRef<HTMLInputElement>(null);
    const sourceKey = JSON.stringify([episodeId, clips, subtitles, aspectRatio, durationMs, storyboard]);
    const initialKey = settingsSignature(initialCut);
    const snapshotKey = JSON.stringify([sourceKey, revision, initialKey, renderHash]);
    const renderedUrl = rendered?.url || (savedFinal ? resourceFileUrl(savedFinal.resourceId) : "");
    const position = Math.min(head, durationMs);
    const activeIndex = position >= durationMs ? clips.length - 1 : clips.findIndex((clip) => clip.startMs <= position && clip.endMs > position);
    const activeClip = clips[activeIndex];
    const transition = activeClip
        ? narrationFadeOverlay(narrationTransitions(clips, storyboard)[activeIndex], narrationClipFrames(activeClip.startMs, activeClip.endMs), Math.max(0, Math.floor((position * 30) / 1000) - Math.round((activeClip.startMs * 30) / 1000)))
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
    const voiceStart = Math.max(0, settings.audioOffsetMs);
    const voiceEnd = Math.min(durationMs, (audioDurationMs ?? durationMs) + settings.audioOffsetMs);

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
        const next = { ...settings, ...patch };
        if (JSON.stringify(next) === JSON.stringify(settings)) return;
        inFlightSave.current = null;
        setHistory((current) => ({ past: [...current.past.slice(-49), settings], future: [] }));
        setSettings(next);
        setDirty(true);
        setRendered(undefined);
        setPreviewMode("edit");
        setPlaying(false);
        setSeekSerial((value) => value + 1);
        setError("");
    }
    function travel(direction: "undo" | "redo") {
        const next = (direction === "undo" ? history.past : history.future).at(-1);
        if (!next || disabled) return;
        inFlightSave.current = null;
        setHistory(direction === "undo" ? { past: history.past.slice(0, -1), future: [...history.future, settings] } : { past: [...history.past, settings], future: history.future.slice(0, -1) });
        setSettings(next);
        setDirty(true);
        setRendered(undefined);
        setPreviewMode("edit");
        setPlaying(false);
        setSeekSerial((value) => value + 1);
    }
    function seek(ms: number) {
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
    function preview() {
        if (disabled || !canPreview) return;
        void work("正在准备成片预览…", async (signal) => {
            let audio: Blob | undefined;
            if (settings.audioResourceId) {
                const response = await fetch(resourceFileUrl(settings.audioResourceId), { credentials: "include", signal });
                if (!response.ok) throw new Error(`读取配音失败（${response.status}）`);
                audio = await response.blob();
            }
            const { renderNarrationCut } = await import("@/lib/narration/render");
            const blob = await renderNarrationCut({
                clips,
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
    function openPanel(value: typeof panel) {
        setPanel(value);
        setDock("properties");
    }
    const trackStyle = (start: number, end: number) => ({ left: `${(100 * Math.max(0, start)) / (durationMs || 1)}%`, width: `${(100 * Math.max(0, Math.min(durationMs, end) - Math.max(0, start))) / (durationMs || 1)}%` });

    return (
        <section
            className="narration-cut"
            aria-label="本集剪辑工作区"
            data-dock={dock}
            tabIndex={-1}
            onKeyDown={(event) => {
                if (disabled || event.defaultPrevented || event.nativeEvent.isComposing || (event.target as HTMLElement).closest("input,textarea,select,video,audio,[role=combobox],[contenteditable=true]")) return;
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
                    <h2 title={title}>{title}</h2>
                    <div className="cut-meta">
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
                    <Button size="small" type={rendered ? "default" : "primary"} icon={<Film size={14} />} aria-label="生成成片预览" title="生成成片预览" disabled={disabled || !canPreview} onClick={preview}>
                        <span className="cut-action-label">生成成片预览</span>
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
            {busy && (
                <div className="narration-cut-progress" role="status">
                    <span className="narration-cut-progress-dot" />
                    <strong>{busy}</strong>
                    {canCancel && (
                        <Button size="small" onClick={() => controller.current?.abort()}>
                            取消
                        </Button>
                    )}
                </div>
            )}
            <div className="narration-cut-workbody">
                <div className="narration-cut-viewer">
                    <div className="narration-cut-viewer-head">
                        <span>{previewMode === "rendered" ? "成片预览" : "剪辑预览"}</span>
                        <div>
                            {renderedUrl && (
                                <Button
                                    size="small"
                                    type="text"
                                    onClick={() => {
                                        setPlaying(false);
                                        setPreviewMode((value) => (value === "edit" ? "rendered" : "edit"));
                                    }}
                                >
                                    {previewMode === "rendered" ? "返回剪辑" : "查看成片"}
                                </Button>
                            )}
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
                            transition={transition}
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
                    <div className="narration-cut-transport">
                        <div>
                            <Button type="text" size="small" icon={<SkipBack size={16} />} aria-label="上一个镜头" disabled={disabled || activeIndex <= 0} onClick={() => seek(clips[activeIndex - 1].startMs)} />
                            <Button type="text" size="small" icon={<StepBack size={16} />} aria-label="上一帧" disabled={disabled || position <= 0} onClick={() => seek(position - 1000 / 30)} />
                            <Button type="text" size="small" icon={playing ? <Pause size={18} /> : <Play size={18} />} aria-label={playing ? "暂停预览" : "播放预览"} disabled={disabled || (!playing && !canPlay)} onClick={togglePlayback} />
                            <Button type="text" size="small" icon={<StepForward size={16} />} aria-label="下一帧" disabled={disabled || position >= durationMs} onClick={() => seek(position + 1000 / 30)} />
                            <Button type="text" size="small" icon={<SkipForward size={16} />} aria-label="下一个镜头" disabled={disabled || activeIndex < 0 || activeIndex >= clips.length - 1} onClick={() => seek(clips[activeIndex + 1].startMs)} />
                        </div>
                        <span className="narration-cut-time">
                            <output aria-label="当前播放时间">{timecode(position)}</output>
                            <span> / {timecode(durationMs)}</span>
                        </span>
                        <span className="narration-cut-muted-source">
                            <VolumeX size={13} />
                            素材原声关闭
                        </span>
                    </div>
                </div>
                <div className="narration-cut-mobile-dock" role="group" aria-label="剪辑区视图">
                    <button type="button" aria-pressed={dock === "timeline"} onClick={() => setDock("timeline")}>
                        时间线
                    </button>
                    <button type="button" aria-pressed={dock === "properties"} onClick={() => setDock("properties")}>
                        属性
                    </button>
                </div>
                <aside className="narration-cut-inspector" aria-label="剪辑属性">
                    <div className="narration-cut-panel-tabs" role="group" aria-label="剪辑属性类别">
                        {(
                            [
                                { id: "picture", label: "画面", icon: Film },
                                { id: "audio", label: "配音", icon: AudioLines },
                                { id: "captions", label: "字幕", icon: Captions },
                            ] as const
                        ).map(({ id, label, icon: Icon }) => (
                            <button key={id} type="button" aria-pressed={panel === id} onClick={() => setPanel(id)}>
                                <Icon size={14} />
                                {label}
                            </button>
                        ))}
                    </div>
                    <div className="narration-cut-properties thin-scrollbar">
                        {panel === "picture" &&
                            (activeClip ? (
                                <>
                                    <h3>{activeClip.title}</h3>
                                    <div className="narration-cut-property-meta">
                                        <span>
                                            {timecode(activeClip.startMs)} — {timecode(activeClip.endMs)}
                                        </span>
                                        <strong>{((activeClip.endMs - activeClip.startMs) / 1000).toFixed(2)} 秒</strong>
                                    </div>
                                    <label className="narration-cut-field">
                                        素材取用起点（秒）
                                        <InputNumber
                                            aria-label={`${activeClip.title}素材取用起点`}
                                            min={0}
                                            step={0.1}
                                            disabled={disabled}
                                            value={(settings.trims[activeClip.id] ?? 0) / 1000}
                                            onChange={(value) => value !== null && change({ trims: { ...settings.trims, [activeClip.id]: Math.round(value * 1000) } })}
                                        />
                                    </label>
                                    <p className="narration-cut-hint">取用起点只裁切视频素材，镜头时长和 SRT 时间保持不变。</p>
                                    {!activeClip.url && (
                                        <Alert
                                            type="warning"
                                            title="本镜头尚无视频"
                                            action={
                                                onOpenStudio && (
                                                    <Button size="small" onClick={onOpenStudio}>
                                                        去片场
                                                    </Button>
                                                )
                                            }
                                        />
                                    )}
                                </>
                            ) : (
                                <WorkspaceState
                                    compact
                                    title="选择镜头查看画面属性"
                                    description="在时间线中选择要调整的镜头。"
                                    action={
                                        onOpenStudio && (
                                            <Button size="small" onClick={onOpenStudio}>
                                                去片场制作镜头
                                            </Button>
                                        )
                                    }
                                />
                            ))}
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
                <section className="narration-cut-timeline" aria-label="剪辑时间线">
                    <header className="narration-cut-tools">
                        <h3>时间线</h3>
                        <span>
                            {clips.length} 镜 · {readyCount} 个视频就绪
                        </span>
                        <div className="narration-cut-actions">
                            <Button size="small" type="text" icon={<Undo2 size={15} />} aria-label="撤销剪辑修改" title="撤销" disabled={disabled || !history.past.length} onClick={() => travel("undo")} />
                            <Button size="small" type="text" icon={<Redo2 size={15} />} aria-label="重做剪辑修改" title="重做" disabled={disabled || !history.future.length} onClick={() => travel("redo")} />
                            <Button size="small" type="text" icon={<ZoomOut size={15} />} aria-label="缩小时间线" disabled={zoom === 1} onClick={() => setZoom(zoom / 2)} />
                            <output>{zoom}×</output>
                            <Button size="small" type="text" icon={<ZoomIn size={15} />} aria-label="放大时间线" disabled={zoom === 8} onClick={() => setZoom(zoom * 2)} />
                        </div>
                    </header>
                    <div className="narration-cut-track-scroll thin-scrollbar">
                        <div className="narration-cut-tracks" style={{ width: `calc(${zoom * 100}% - ${(zoom - 1) * 64}px)`, minWidth: Math.max(400, clips.length * 48 * zoom) }}>
                            <div className="narration-cut-lane-title">时间</div>
                            <div className="narration-cut-ruler">
                                <div className="narration-cut-ticks" aria-hidden>
                                    {Array.from({ length: zoom * 4 + 1 }, (_, index) => (
                                        <span key={index}>{timecode((index * durationMs) / (zoom * 4)).slice(0, 5)}</span>
                                    ))}
                                </div>
                                <input type="range" aria-label="时间线播放头" min={0} max={durationMs || 1} step={1} value={position} disabled={disabled || !durationMs} onChange={(event) => seek(Number(event.target.value))} />
                            </div>
                            <div className="narration-cut-lane-title">
                                <Film size={14} />
                                画面
                            </div>
                            <div className="narration-cut-lane narration-cut-picture-lane">
                                {clips.map((clip) => (
                                    <button
                                        type="button"
                                        key={clip.id}
                                        style={trackStyle(clip.startMs, clip.endMs)}
                                        aria-label={`选择${clip.title}`}
                                        aria-pressed={activeClip?.id === clip.id}
                                        data-missing={!clip.url}
                                        onClick={() => {
                                            seek(clip.startMs);
                                            openPanel("picture");
                                        }}
                                    >
                                        <Film size={15} />
                                        <strong>{clip.title}</strong>
                                        <small>{clip.url ? `${((clip.endMs - clip.startMs) / 1000).toFixed(1)}s` : "暂无视频"}</small>
                                    </button>
                                ))}
                                <span className="narration-cut-playhead" style={{ left: `${(100 * position) / (durationMs || 1)}%` }} aria-hidden />
                            </div>
                            <div className="narration-cut-lane-title">
                                <AudioLines size={14} />
                                配音
                            </div>
                            <div
                                className="narration-cut-lane narration-cut-audio-lane"
                                onDragOver={(event) => {
                                    if (!disabled && event.dataTransfer.types.includes("Files")) event.preventDefault();
                                }}
                                onDrop={(event) => {
                                    event.preventDefault();
                                    const file = event.dataTransfer.files[0];
                                    if (!disabled && file) uploadAudio(file);
                                }}
                            >
                                {settings.audioResourceId && audioDurationMs !== undefined && voiceEnd > voiceStart ? (
                                    <button type="button" style={trackStyle(voiceStart, voiceEnd)} onClick={() => openPanel("audio")}>
                                        <AudioLines size={15} />
                                        <span>{settings.audioName || "外部配音"}</span>
                                    </button>
                                ) : (
                                    <button className="narration-cut-lane-add" type="button" disabled={disabled} onClick={() => (settings.audioResourceId ? openPanel("audio") : audioInput.current?.click())}>
                                        <Upload size={13} />
                                        {settings.audioResourceId ? (audioDurationMs === undefined ? "正在读取配音时长…" : "配音位于本集范围之外") : "导入外部配音"}
                                    </button>
                                )}
                            </div>
                            <div className="narration-cut-lane-title">
                                <Captions size={14} />
                                字幕
                            </div>
                            <div className="narration-cut-lane narration-cut-caption-lane" data-hidden={!settings.captions}>
                                {subtitles.map((cue) => (
                                    <button
                                        key={cue.id}
                                        type="button"
                                        title={cue.text}
                                        aria-label={`定位字幕：${cue.text}`}
                                        style={trackStyle(cue.startMs, cue.endMs)}
                                        onClick={() => {
                                            seek(cue.startMs);
                                            openPanel("captions");
                                        }}
                                    >
                                        <span>{cue.text}</span>
                                    </button>
                                ))}
                            </div>
                        </div>
                    </div>
                </section>
            </div>
        </section>
    );
}
