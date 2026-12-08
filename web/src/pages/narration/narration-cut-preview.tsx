import { useEffect, useRef, useState } from "react";
import { Film } from "lucide-react";
import { resourceFileUrl } from "@/services/api/resources";
import { cutFramingAt, cutTransform, overlayPosition, type CutFraming } from "@/lib/drama/episode-cut";
import { musicFadeLength } from "@/lib/drama/cut-audio";
import { narrationMediaClip } from "@/lib/narration/cut-editor";
import type { NarrationAudioTrack, NarrationEditClip } from "@/lib/narration/cut";
import type { NarrationClip, NarrationCutSettings } from "@/lib/narration/cut";

export default function NarrationCutPreview({
    clip,
    position,
    seekSerial,
    playing,
    settings,
    caption,
    aspectRatio,
    transition,
    onTime,
    onError,
    onAudioDuration,
    editClip,
    framingPreview,
    durationMs,
}: {
    clip?: NarrationClip;
    editClip?: NarrationEditClip;
    framingPreview?: CutFraming | null;
    durationMs?: number;
    position: number;
    seekSerial: number;
    playing: boolean;
    settings: NarrationCutSettings;
    caption: string;
    aspectRatio: string;
    transition?: { color: string; opacity: number };
    onTime: (ms: number) => void;
    onError: (message: string) => void;
    onAudioDuration: (ms: number) => void;
}) {
    const video = useRef<HTMLVideoElement>(null);
    const audio = useRef<HTMLAudioElement>(null);
    const stage = useRef<HTMLDivElement>(null);
    const clock = useRef(position);
    clock.current = position;
    const callbacks = useRef({ onTime, onError, onAudioDuration });
    callbacks.current = { onTime, onError, onAudioDuration };
    const [size, setSize] = useState({ width: 0, height: 0 });
    const [readyMediaKey, setReadyMediaKey] = useState("");
    const trim = editClip?.sourceInMs ?? settings.trims[clip?.id || ""] ?? clip?.sourceInMs ?? 0;
    const speed = editClip?.speed ?? 1;
    const mediaClip = editClip ? narrationMediaClip(editClip) : undefined;
    const framing = framingPreview ?? (mediaClip ? cutFramingAt(mediaClip, trim + Math.max(0, position - (clip?.startMs ?? 0)) * speed) : { scale: 1, panX: 0, panY: 0 });
    const transform = cutTransform(framing);
    const effectiveTransition = transition;
    const overlay = settings.overlay;
    const inset = useRef<HTMLVideoElement>(null);
    const insetPosition = overlay ? overlayPosition({ ...overlay, asset: { id: overlay.videoResourceId, origin: "episode", name: overlay.name, durationMs: overlay.sourceDurationMs } }) : undefined;
    useEffect(() => {
        const video = inset.current;
        if (!video || !overlay) return;
        const time = (position - overlay.startMs) / 1000;
        const sync = () => {
            if (Math.abs(video.currentTime - Math.max(0, time)) > 0.12 || !playing) video.currentTime = Math.max(0, time);
            if (playing && time >= 0 && time < overlay.durationMs / 1000) void video.play().catch(() => onError("画中画预览失败"));
            else video.pause();
        };
        if (video.readyState >= 1) sync();
        else video.addEventListener("loadedmetadata", sync, { once: true });
        return () => video.removeEventListener("loadedmetadata", sync);
    }, [overlay, position, playing, seekSerial]);
    const ratio = aspectRatio === "16:9" ? 16 / 9 : aspectRatio === "1:1" ? 1 : 9 / 16;
    const width = Math.min(size.width, size.height * ratio);
    const audioSrc = settings.audioResourceId ? resourceFileUrl(settings.audioResourceId) : undefined;
    const mediaKey = `${clip?.id || ""}:${clip?.url || ""}:${seekSerial}`;

    function pauseAudio() {
        audio.current?.pause();
        setReadyMediaKey("");
    }
    function resumeAudioWhenReady(element: HTMLVideoElement) {
        if (playing && element.readyState >= 2 && !element.seeking && !element.paused) setReadyMediaKey(mediaKey);
    }

    useEffect(() => {
        const element = stage.current;
        if (!element) return;
        const observer = new ResizeObserver(([entry]) => setSize({ width: entry.contentRect.width, height: entry.contentRect.height }));
        observer.observe(element);
        return () => observer.disconnect();
    }, []);

    useEffect(() => {
        const element = video.current;
        audio.current?.pause();
        setReadyMediaKey("");
        if (!element || !clip?.url) return;
        let live = true;
        function sync() {
            if (!element || !clip || !live) return;
            element.playbackRate = speed;
            const target = (trim + Math.max(0, clock.current - clip.startMs) * speed) / 1000;
            if (Math.abs(element.currentTime - target) > 0.002) element.currentTime = target;
            if (playing)
                void element.play().catch((reason) => {
                    if (live && reason?.name !== "AbortError") callbacks.current.onError("预览播放失败，请检查源视频。");
                });
            else element.pause();
        }
        if (element.readyState >= 1) sync();
        else element.addEventListener("loadedmetadata", sync, { once: true });
        return () => {
            live = false;
            element.pause();
            element.removeEventListener("loadedmetadata", sync);
        };
    }, [clip?.id, clip?.url, clip?.startMs, trim, speed, playing, seekSerial]);

    useEffect(() => {
        if (!playing || !clip?.url) return;
        let frame = 0;
        const tick = () => {
            const element = video.current;
            if (!element) return;
            if (element.readyState >= 2 && !element.seeking) {
                const time = clip.startMs + (element.currentTime * 1000 - trim) / speed;
                if (time >= clip.endMs - 10) {
                    element.pause();
                    callbacks.current.onTime(clip.endMs);
                    return;
                }
                callbacks.current.onTime(Math.max(clip.startMs, time));
            } else {
                audio.current?.pause();
                setReadyMediaKey("");
            }
            frame = requestAnimationFrame(tick);
        };
        frame = requestAnimationFrame(tick);
        return () => cancelAnimationFrame(frame);
    }, [clip?.id, clip?.url, clip?.startMs, clip?.endMs, trim, speed, playing, seekSerial]);

    useEffect(() => {
        const element = audio.current;
        return () => element?.pause();
    }, [audioSrc]);

    useEffect(() => {
        const element = audio.current;
        if (!element || !audioSrc) return;
        let live = true;
        function sync() {
            if (!element || !live) return;
            element.volume = settings.volume;
            const picture = video.current;
            const audible = playing && readyMediaKey === mediaKey && picture && picture.readyState >= 2 && !picture.seeking && !picture.paused;
            const time = (clock.current - settings.audioOffsetMs) / 1000;
            if (time < 0 || time >= element.duration) {
                element.pause();
                return;
            }
            if (Math.abs(element.currentTime - time) > 0.12 || !audible) element.currentTime = time;
            if (audible && element.paused)
                void element.play().catch((reason) => {
                    if (live && reason?.name !== "AbortError") callbacks.current.onError("配音预览播放失败，请检查音频。");
                });
            if (!audible) element.pause();
        }
        if (element.readyState >= 1) sync();
        else element.addEventListener("loadedmetadata", sync, { once: true });
        return () => {
            live = false;
            element.removeEventListener("loadedmetadata", sync);
        };
    }, [audioSrc, settings.audioOffsetMs, settings.volume, position, playing, seekSerial, readyMediaKey, mediaKey]);

    return (
        <div ref={stage} className="narration-cut-preview-stage">
            <div className="narration-cut-picture" style={{ width: width || "100%", height: width ? width / ratio : "100%" }}>
                {clip?.url ? (
                    <video
                        key={clip.id}
                        ref={video}
                        muted
                        playsInline
                        preload="metadata"
                        src={clip.url}
                        style={{ transform: `translate(${transform.x}%, ${transform.y}%) scale(${transform.scale})` }}
                        aria-label={`${clip.title}画面预览`}
                        onLoadStart={pauseAudio}
                        onWaiting={pauseAudio}
                        onSeeking={pauseAudio}
                        onPause={pauseAudio}
                        onEmptied={pauseAudio}
                        onPlaying={(event) => resumeAudioWhenReady(event.currentTarget)}
                        onCanPlay={(event) => resumeAudioWhenReady(event.currentTarget)}
                        onSeeked={(event) => resumeAudioWhenReady(event.currentTarget)}
                        onError={() => {
                            pauseAudio();
                            callbacks.current.onError(`无法读取「${clip.title}」的视频。`);
                        }}
                        onEnded={(event) => {
                            pauseAudio();
                            if (event.currentTarget.duration * 1000 + 50 < trim + (clip.endMs - clip.startMs) * speed) callbacks.current.onError(`「${clip.title}」素材时长不足，请调整取用起点或重新生成。`);
                            else callbacks.current.onTime(clip.endMs);
                        }}
                    />
                ) : (
                    <div className="narration-cut-preview-empty">
                        <Film size={36} />
                        <strong>{clip ? `${clip.title}暂无视频` : "暂无可预览画面"}</strong>
                        <span>在片场完成镜头后开始剪辑</span>
                    </div>
                )}
                {clip?.url && effectiveTransition && <div aria-hidden style={{ position: "absolute", inset: 0, pointerEvents: "none", background: effectiveTransition.color, opacity: effectiveTransition.opacity }} />}
                {clip?.url && caption ? (
                    <div className="narration-cut-preview-caption" style={{ fontSize: width ? width / 24 : undefined }}>
                        {caption}
                    </div>
                ) : null}
                {overlay && insetPosition && position >= overlay.startMs && position < overlay.startMs + overlay.durationMs && (
                    <video
                        ref={inset}
                        muted
                        playsInline
                        src={resourceFileUrl(overlay.videoResourceId)}
                        aria-label="画中画预览"
                        style={{ position: "absolute", left: `${insetPosition.x * 100}%`, top: `${insetPosition.y * 100}%`, width: `${overlay.scale * 100}%`, height: `${overlay.scale * 100}%` }}
                        onError={() => onError("无法读取画中画视频")}
                    />
                )}
            </div>
            {(settings.audioTracks ?? []).map((track) => (
                <NarrationTrackAudio key={track.id} track={track} position={position} playing={playing && readyMediaKey === mediaKey} durationMs={durationMs} onError={onError} />
            ))}
            {audioSrc && <audio ref={audio} src={audioSrc} preload="metadata" onLoadedMetadata={(event) => callbacks.current.onAudioDuration(event.currentTarget.duration * 1000)} onError={() => callbacks.current.onError("无法读取外部配音文件。")} />}
        </div>
    );
}

function NarrationTrackAudio({ track, position, playing, durationMs, onError }: { track: NarrationAudioTrack; position: number; playing: boolean; durationMs?: number; onError: (message: string) => void }) {
    const ref = useRef<HTMLAudioElement>(null);
    useEffect(() => {
        const audio = ref.current;
        if (!audio) return;
        let live = true;
        const sync = () => {
            if (!live) return;
            const offset = position - track.startMs,
                time = (offset + track.sourceInMs) / 1000;
            const length = Math.min(track.durationMs - track.sourceInMs, (durationMs ?? Infinity) - track.startMs);
            const fade = track.role === "music" ? musicFadeLength(track.fadeMs, length) : 0;
            audio.volume = Math.max(0, Math.min(1, track.volume * (fade ? Math.min(1, offset / fade, (length - offset) / fade) : 1)));
            if (offset < 0 || offset >= length) {
                audio.pause();
                return;
            }
            if (!playing || Math.abs(audio.currentTime - time) > 0.12) audio.currentTime = time;
            if (playing && audio.paused)
                void audio.play().catch(() => {
                    if (live) onError(`无法播放「${track.name}」`);
                });
            else if (!playing) audio.pause();
        };
        if (audio.readyState >= 1) sync();
        else audio.addEventListener("loadedmetadata", sync, { once: true });
        return () => {
            live = false;
            audio.removeEventListener("loadedmetadata", sync);
        };
    }, [track, position, playing, durationMs]);
    useEffect(() => {
        const audio = ref.current;
        return () => audio?.pause();
    }, []);
    return <audio ref={ref} preload="metadata" src={resourceFileUrl(track.audioResourceId)} onError={() => onError(`无法读取「${track.name}」`)} />;
}
