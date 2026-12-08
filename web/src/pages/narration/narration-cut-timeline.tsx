import { Fragment, useState } from "react";
import { Button } from "antd";
import { Redo2, Undo2, ZoomIn, ZoomOut } from "lucide-react";
import { NarrationCutFilmstrip } from "./narration-cut-filmstrip";
import { CutTimedBlock, CutWaveform } from "../projects/studio/cut-track-block";
import { snapCutTime, useCutTrackDrag } from "../projects/studio/cut-track-drag";
import { editNarrationClips, narrationMediaClip } from "@/lib/narration/cut-editor";
import type { NarrationCue, NarrationCutSettings, NarrationEditClip } from "@/lib/narration/cut";
import type { NarrationCutPanel } from "./narration-cut-tools";

function Boundary({ clip, next, duration, anchors, disabled, onMove }: { clip: NarrationEditClip; next?: NarrationEditClip; duration: number; anchors: number[]; disabled: boolean; onMove: (ms: number) => void }) {
    const drag = useCutTrackDrag(disabled || !next);
    const [preview, setPreview] = useState<number | null>(null);
    if (!next) return null;
    return (
        <button
            type="button"
            className="narration-cut-boundary"
            aria-label={`调整${clip.title}结束边界`}
            disabled={disabled}
            style={{ left: `${(100 * (preview ?? clip.endMs)) / duration}%` }}
            title="拖动调整相邻片段边界，Alt 暂停吸附"
            onPointerDown={(event) => {
                const at = (point: { delta: number; width: number; alt: boolean }) =>
                    Math.round(snapCutTime(clip.endMs + (point.delta * duration) / point.width, clip.startMs + 100, next.endMs - 100, point.alt ? [] : anchors, (8 * duration) / point.width));
                drag.begin(event, event.currentTarget.parentElement!, { preview: (point) => setPreview(at(point)), commit: (point) => onMove(at(point)), clear: () => setPreview(null) });
            }}
            onKeyDown={(event) => {
                if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
                    event.preventDefault();
                    event.stopPropagation();
                    onMove(Math.round(clip.endMs + ((event.key === "ArrowRight" ? 1 : -1) * 1000) / 30));
                }
            }}
        />
    );
}

export function NarrationCutTimeline({
    clips,
    settings,
    cues,
    duration,
    position,
    activeId,
    storageKey,
    disabled,
    canUndo,
    canRedo,
    audioDurationMs,
    onSeek,
    onPanel,
    onChange,
    onHistory,
    onError,
}: {
    clips: NarrationEditClip[];
    settings: NarrationCutSettings;
    cues: NarrationCue[];
    duration: number;
    position: number;
    activeId?: string;
    storageKey: string;
    disabled: boolean;
    canUndo: boolean;
    canRedo: boolean;
    audioDurationMs?: number;
    onSeek: (ms: number) => void;
    onPanel: (panel: NarrationCutPanel) => void;
    onChange: (patch: Partial<NarrationCutSettings>) => void;
    onHistory: (direction: "undo" | "redo") => void;
    onError: (message: string) => void;
}) {
    const [zoom, setZoom] = useState(1),
        [snap, setSnap] = useState(true);
    const [dragged, setDragged] = useState("");
    const anchors = snap ? [0, duration, position, ...clips.map((clip) => clip.endMs), ...cues.map((cue) => cue.startMs)] : [];
    const style = (start: number, end: number) => ({ left: `${(100 * start) / duration}%`, width: `${(100 * (end - start)) / duration}%` });
    function edit(value: Parameters<typeof editNarrationClips>[1]) {
        try {
            onChange({ editClips: editNarrationClips(clips, value, duration) });
        } catch (error) {
            onError(error instanceof Error ? error.message : String(error));
        }
    }
    return (
        <section className="narration-cut-timeline" aria-label="剪辑时间线">
            <header className="narration-cut-tools">
                <h3>时间线</h3>
                <span>{clips.length} 段 · SRT 时间锁定</span>
                <div className="narration-cut-actions">
                    <Button size="small" aria-pressed={snap} onClick={() => setSnap(!snap)}>
                        吸附
                    </Button>
                    <Button size="small" aria-label="撤销剪辑修改" icon={<Undo2 size={15} />} disabled={disabled || !canUndo} onClick={() => onHistory("undo")} />
                    <Button size="small" aria-label="重做剪辑修改" icon={<Redo2 size={15} />} disabled={disabled || !canRedo} onClick={() => onHistory("redo")} />
                    <Button size="small" aria-label="缩小时间线" icon={<ZoomOut size={15} />} disabled={zoom === 1} onClick={() => setZoom(zoom / 2)} />
                    <output>{zoom}×</output>
                    <Button size="small" aria-label="放大时间线" icon={<ZoomIn size={15} />} disabled={zoom === 8} onClick={() => setZoom(zoom * 2)} />
                </div>
            </header>
            <div className="narration-cut-track-scroll thin-scrollbar">
                <div className="narration-cut-tracks narration-cut-multitrack" style={{ minWidth: Math.max(400, clips.length * 64 * zoom) }}>
                    <div className="narration-cut-lane-title">时间</div>
                    <div className="narration-cut-ruler">
                        <div className="narration-cut-ticks">
                            {Array.from({ length: 5 }, (_, i) => (
                                <span key={i}>{((duration * i) / 4000).toFixed(1)}s</span>
                            ))}
                        </div>
                        <input aria-label="时间线播放头" type="range" min={0} max={duration || 1} value={position} disabled={disabled} onChange={(e) => onSeek(Number(e.target.value))} />
                    </div>
                    <div className="narration-cut-lane-title">画面</div>
                    <div className="narration-cut-lane narration-cut-picture-lane">
                        {clips.map((clip, i) => (
                            <Fragment key={clip.id}>
                                <button
                                    type="button"
                                    style={style(clip.startMs, clip.endMs)}
                                    aria-label={`选择${clip.title}`}
                                    aria-pressed={clip.id === activeId}
                                    draggable={!disabled}
                                    onDragStart={() => setDragged(clip.id)}
                                    onDragEnd={() => setDragged("")}
                                    onDragOver={(e) => {
                                        if (!disabled && dragged) e.preventDefault();
                                    }}
                                    onDrop={(e) => {
                                        e.preventDefault();
                                        if (!disabled && dragged && dragged !== clip.id) edit({ type: "swap", id: dragged, otherId: clip.id });
                                        setDragged("");
                                    }}
                                    onClick={() => {
                                        onSeek(clip.startMs);
                                        onPanel("clip");
                                    }}
                                >
                                    {clip.resourceId && <NarrationCutFilmstrip clip={clip} storageKey={storageKey} />}
                                    <strong>{clip.title}</strong>
                                    <small>{((clip.endMs - clip.startMs) / 1000).toFixed(2)}s</small>
                                </button>
                                <Boundary clip={clip} next={clips[i + 1]} duration={duration} anchors={anchors} disabled={disabled} onMove={(endMs) => edit({ type: "boundary", id: clip.id, endMs })} />
                            </Fragment>
                        ))}
                        <span className="narration-cut-playhead" style={{ left: `${(100 * position) / duration}%` }} />
                    </div>
                    <div className="narration-cut-lane-title">关键帧</div>
                    <div className="narration-cut-lane narration-cut-key-lane">
                        {clips.flatMap((clip) =>
                            (clip.framingKeys ?? [])
                                .filter((key) => key.sourceMs >= (clip.sourceInMs ?? 0) && key.sourceMs <= narrationMediaClip(clip).outMs)
                                .map((key) => {
                                    const time = clip.startMs + (key.sourceMs - (clip.sourceInMs ?? 0)) / (clip.speed ?? 1);
                                    return (
                                        <button
                                            key={`${clip.id}-${key.sourceMs}`}
                                            type="button"
                                            aria-label={`定位构图关键帧 ${(time / 1000).toFixed(2)}秒`}
                                            style={{ left: `${(100 * time) / duration}%` }}
                                            onClick={() => {
                                                onSeek(time);
                                                onPanel("picture");
                                            }}
                                        >
                                            ◆
                                        </button>
                                    );
                                }),
                        )}
                    </div>
                    <div className="narration-cut-lane-title">主配音</div>
                    <div className="narration-cut-lane narration-cut-audio-lane">
                        {settings.audioResourceId && audioDurationMs ? (
                            <CutTimedBlock
                                start={settings.audioOffsetMs}
                                length={audioDurationMs}
                                minStart={-audioDurationMs + 1}
                                maxStart={duration - 1}
                                duration={duration}
                                anchors={anchors}
                                disabled={disabled}
                                className=""
                                label="移动主配音"
                                onMove={(audioOffsetMs) => onChange({ audioOffsetMs })}
                                onOpen={() => onPanel("audio")}
                            >
                                <span>{settings.audioName}</span>
                                <CutWaveform storageKey={storageKey} asset={{ id: settings.audioResourceId, origin: "episode", name: settings.audioName || "主配音", durationMs: audioDurationMs }} from={0} to={audioDurationMs} />
                            </CutTimedBlock>
                        ) : (
                            <button type="button" className="narration-cut-lane-add" onClick={() => onPanel("audio")}>
                                导入外部配音
                            </button>
                        )}
                    </div>
                    {(settings.audioTracks ?? []).map((track) => (
                        <Fragment key={track.id}>
                            <div className="narration-cut-lane-title">{{ music: "配乐", voice: "补充配音", ambience: "环境声" }[track.role]}</div>
                            <div className="narration-cut-lane narration-cut-audio-lane">
                                <CutTimedBlock
                                    start={track.startMs}
                                    length={track.durationMs - track.sourceInMs}
                                    maxStart={duration - 1}
                                    duration={duration}
                                    anchors={anchors}
                                    className=""
                                    label={`移动${track.name}`}
                                    disabled={disabled}
                                    onMove={(startMs) => onChange({ audioTracks: settings.audioTracks?.map((item) => (item.id === track.id ? { ...item, startMs } : item)) })}
                                    onOpen={() => onPanel("audio")}
                                >
                                    <span>{track.name}</span>
                                    <CutWaveform storageKey={storageKey} asset={{ id: track.audioResourceId, origin: "episode", name: track.name, durationMs: track.durationMs }} from={track.sourceInMs} to={track.durationMs} />
                                </CutTimedBlock>
                            </div>
                        </Fragment>
                    ))}
                    {settings.overlay && (
                        <>
                            <div className="narration-cut-lane-title">画中画</div>
                            <div className="narration-cut-lane">
                                <CutTimedBlock
                                    start={settings.overlay.startMs}
                                    length={settings.overlay.durationMs}
                                    maxStart={Math.max(0, duration - settings.overlay.durationMs)}
                                    duration={duration}
                                    anchors={anchors}
                                    className=""
                                    label="移动画中画"
                                    disabled={disabled}
                                    onMove={(startMs) => onChange({ overlay: { ...settings.overlay!, startMs } })}
                                    onOpen={() => onPanel("overlay")}
                                >
                                    {settings.overlay.name}
                                </CutTimedBlock>
                            </div>
                        </>
                    )}
                    <div className="narration-cut-lane-title">SRT 字幕</div>
                    <div className="narration-cut-lane narration-cut-caption-lane" data-hidden={!settings.captions}>
                        {cues.map((cue) => (
                            <button
                                key={cue.id}
                                type="button"
                                style={style(cue.startMs, cue.endMs)}
                                title={cue.text}
                                onClick={() => {
                                    onSeek(cue.startMs);
                                    onPanel("captions");
                                }}
                            >
                                {cue.text}
                            </button>
                        ))}
                    </div>
                </div>
            </div>
        </section>
    );
}
