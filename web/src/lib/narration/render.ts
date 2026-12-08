import { cutMotionPoints, overlayPosition, type EpisodeCut, type CutAsset } from "@/lib/drama/episode-cut";
import { cutAudioMix } from "@/lib/drama/cut-audio";
import { resourceFileUrl } from "@/services/api/resources";
import { readNarrationMedia } from "@/services/narration-media";
import { narrationEditClips, narrationMediaClip, validateNarrationEdits } from "./cut-editor";
import { FFmpeg } from "@ffmpeg/ffmpeg";
import workerURL from "@ffmpeg/ffmpeg/worker?worker&url";
import coreURL from "@ffmpeg/core?url";
import wasmURL from "@ffmpeg/core/wasm?url";
import type { NarrationStoryboard } from "./storyboard";
import { narrationEditedTransitions, narrationFadeFilters } from "./transitions";
import { narrationCaptionSpans, narrationClipFrames, narrationFrame, validateNarrationTimeline, type NarrationClip, type NarrationCue, type NarrationCutDraft } from "./cut";

async function mediaDuration(blob: Blob, kind: "video" | "audio", signal: AbortSignal): Promise<number> {
    signal.throwIfAborted();
    const media = document.createElement(kind);
    const url = URL.createObjectURL(blob);
    try {
        return await new Promise<number>((resolve, reject) => {
            const finish = (error?: Error) => {
                clearTimeout(timer);
                signal.removeEventListener("abort", abort);
                if (error) reject(error);
                else resolve(media.duration * 1000);
            };
            const abort = () => finish(new DOMException("已取消", "AbortError"));
            const timer = setTimeout(() => finish(new Error("读取媒体时长超时")), 15000);
            signal.addEventListener("abort", abort, { once: true });
            media.onloadedmetadata = () => (Number.isFinite(media.duration) ? finish() : finish(new Error("媒体时长无效")));
            media.onerror = () => finish(new Error("无法读取媒体，请检查文件格式"));
            media.preload = "metadata";
            media.src = url;
        });
    } finally {
        media.removeAttribute("src");
        media.load();
        URL.revokeObjectURL(url);
    }
}

async function captionPng(text: string, width: number, height: number) {
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("无法绘制字幕");
    const size = Math.round(width / 24);
    context.font = `600 ${size}px sans-serif`;
    context.textAlign = "center";
    context.lineJoin = "round";
    const lines: string[] = [];
    for (const paragraph of text.split("\n")) {
        let line = "";
        for (const char of paragraph) {
            if (line && context.measureText(line + char).width > width * 0.86) {
                lines.push(line);
                line = "";
            }
            line += char;
        }
        lines.push(line);
    }
    const lineHeight = size * 1.45;
    if (lines.length * lineHeight > height * 0.45) throw new Error("某条字幕过长，请在 SRT 中合理分条后再烧录字幕");
    lines.forEach((line, index) => {
        const y = height * 0.91 - (lines.length - index - 1) * lineHeight;
        context.strokeStyle = "rgba(0,0,0,.9)";
        context.lineWidth = Math.max(3, size / 8);
        context.strokeText(line, width / 2, y);
        context.fillStyle = "white";
        context.fillText(line, width / 2, y);
    });
    return new Promise<Blob>((resolve, reject) => canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("字幕图片生成失败"))), "image/png"));
}

export async function renderNarrationCut(input: {
    clips: NarrationClip[];
    cues: NarrationCue[];
    durationMs: number;
    aspectRatio: string;
    storyboard?: NarrationStoryboard;
    draft: NarrationCutDraft;
    signal: AbortSignal;
    progress: (label: string) => void;
    audioOnly?: boolean;
    onRenderedPart?: (index: number, blob: Blob) => Promise<void>;
}) {
    const { cues, durationMs, draft, signal, progress } = input;
    const edits = narrationEditClips(input.clips, draft);
    validateNarrationEdits(edits, durationMs);
    const clips = edits.map((clip) => ({ ...clip, url: clip.resourceId ? resourceFileUrl(clip.resourceId) : input.clips.find((source) => source.id === clip.id)?.url || "" }));
    validateNarrationTimeline(clips, durationMs);
    const transitions = narrationEditedTransitions(clips, input.storyboard);
    if (!Number.isFinite(draft.audioOffsetMs) || !Number.isFinite(draft.volume) || draft.volume < 0 || draft.volume > 1) throw new Error("配音参数无效");
    const encoder = new FFmpeg();
    const abort = () => encoder.terminate();
    signal.addEventListener("abort", abort, { once: true });
    const { width, height } = narrationFrame(input.aspectRatio);
    const write = async (name: string, blob: Blob) => {
        signal.throwIfAborted();
        await encoder.writeFile(name, new Uint8Array(await blob.arrayBuffer()));
    };
    const exec = async (args: string[]) => {
        signal.throwIfAborted();
        if ((await encoder.exec(["-y", ...args])) !== 0) throw new Error("媒体处理失败，请检查素材是否可播放或缩短本集时长后重试");
        signal.throwIfAborted();
    };
    try {
        signal.throwIfAborted();
        progress("正在加载本机视频处理组件…");
        await encoder.load({ classWorkerURL: workerURL, coreURL, wasmURL });
        const parts: string[] = [];
        for (let index = 0; index < clips.length; index++) {
            if (input.audioOnly) break;
            const clip = clips[index];
            progress(`正在处理画面 ${index + 1} / ${clips.length}…`);
            const response = clip.resourceId ? await readNarrationMedia(clip.resourceId, signal) : await fetch(clip.url, { credentials: "same-origin", signal });
            if (!response.ok) throw new Error(`读取「${clip.title}」失败（${response.status}）`);
            const blob = await response.blob();
            const sourceDuration = await mediaDuration(blob, "video", signal);
            const trim = clip.sourceInMs ?? 0;
            const speed = clip.speed ?? 1;
            const duration = clip.endMs - clip.startMs;
            if (!Number.isFinite(trim) || trim < 0 || trim + duration * speed > sourceDuration + 50) throw new Error(`「${clip.title}」的素材不足以覆盖计划时长，请调整取用起点或重新生成`);
            const source = `input-${index}.video`;
            await write(source, blob);
            const spans = draft.captions ? narrationCaptionSpans(cues, clip.startMs, clip.endMs) : [];
            const args = ["-i", source];
            const fades = narrationFadeFilters(transitions[index], narrationClipFrames(clip.startMs, clip.endMs));
            const motion: string[] = [];
            if (clip.framingKeys?.length) {
                const points = cutMotionPoints(narrationMediaClip(clip));
                const expression = (field: "scale" | "x" | "y") => {
                    let tail = String(points.at(-1)![field]);
                    for (let i = points.length - 2; i >= 0; i--) {
                        const left = points[i],
                            right = points[i + 1];
                        if (right.offsetMs <= left.offsetMs) continue;
                        const start = (left.offsetMs * 30) / 1000,
                            end = (right.offsetMs * 30) / 1000;
                        tail = `if(lt(on,${end}),${left[field]}+(${right[field] - left[field]})*max(0,on-${start})/${end - start},${tail})`;
                    }
                    return tail;
                };
                motion.push(`zoompan=z='${expression("scale")}':x='iw*((zoom-1)/2-(${expression("x")})/100)/zoom':y='ih*((zoom-1)/2-(${expression("y")})/100)/zoom':d=1:s=${width}x${height}:fps=30`);
            } else if (clip.framing && clip.framing.scale > 1) {
                const f = clip.framing;
                motion.push(`crop=trunc(iw/${f.scale}/2)*2:trunc(ih/${f.scale}/2)*2:(iw-ow)*${(f.panX + 1) / 2}:(ih-oh)*${(f.panY + 1) / 2}`, `scale=${width}:${height}`);
            }
            const filters = [
                `[0:v]trim=start=${trim / 1000}:duration=${(duration * speed) / 1000},setpts=(PTS-STARTPTS)/${speed},scale=${width}:${height}:force_original_aspect_ratio=decrease,pad=${width}:${height}:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=30${motion.length ? "," + motion.join(",") : ""}${fades.length ? "," + fades.join(",") : ""}[v0]`,
            ];
            for (let caption = 0; caption < spans.length; caption++) {
                const span = spans[caption];
                const name = `caption-${index}-${caption}.png`;
                await write(name, await captionPng(span.text, width, height));
                args.push("-loop", "1", "-i", name);
                filters.push(`[v${caption}][${caption + 1}:v]overlay=enable='gte(t,${span.startMs / 1000})*lt(t,${span.endMs / 1000})'[v${caption + 1}]`);
            }
            const part = `part-${index}.mp4`;
            args.push("-filter_complex", filters.join(";"), "-map", `[v${spans.length}]`, "-an", "-frames:v", String(narrationClipFrames(clip.startMs, clip.endMs)), "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-threads", "1", part);
            await exec(args);
            parts.push(`file '${part}'`);
            await encoder.deleteFile(source);
            for (let caption = 0; caption < spans.length; caption++) await encoder.deleteFile(`caption-${index}-${caption}.png`);
        }
        progress("正在合成画面与外部配音…");
        await encoder.writeFile("parts.txt", parts.join("\n"));
        const args = [...(input.audioOnly ? ["-f", "lavfi", "-i", "color=c=black:s=16x16:r=30"] : ["-f", "concat", "-safe", "0", "-i", "parts.txt"]), "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo"];
        const mix: EpisodeCut = { clips: [], music: null, audioLayers: [] };
        const asset = (id: string, name: string, duration: number): CutAsset => ({ id, name, origin: "episode", durationMs: duration });
        let fileIndex = 0;
        const prepared = new Map<string, string>();
        async function addAudio(blob: Blob, sourceInMs: number, track: { id: string; name: string; startMs: number; volume: number; role: string; fadeMs?: number; duckVoice?: boolean }) {
            const sourceDuration = await mediaDuration(blob, "audio", signal);
            if (![sourceInMs, track.startMs, track.volume].every(Number.isFinite) || sourceInMs < 0 || sourceInMs >= sourceDuration || track.startMs < 0 || track.startMs >= durationMs || track.volume < 0 || track.volume > 1)
                throw new Error(`「${track.name}」的音轨参数无效`);
            if (track.role === "voice" && sourceDuration - sourceInMs + track.startMs > durationMs + 100) throw new Error(`「${track.name}」配音结束时间超过本集画面，请调整素材入点或文件`);
            const raw = `audio-${fileIndex++}.input`,
                file = raw + ".wav";
            await write(raw, blob);
            await exec(["-ss", String(sourceInMs / 1000), "-i", raw, "-vn", "-t", String((durationMs - track.startMs) / 1000), "-c:a", "pcm_s16le", file]);
            await encoder.deleteFile(raw);
            const item = { ...track, asset: asset(track.id, track.name, Math.min(sourceDuration - sourceInMs, durationMs - track.startMs)) };
            prepared.set(track.id, file);
            if (track.role === "music") mix.music = item;
            else mix.audioLayers!.push({ ...item, role: track.role === "voice" ? "voice" : "ambience" });
        }
        if (draft.audio) await addAudio(draft.audio, Math.max(0, -draft.audioOffsetMs), { id: "main-voice", name: draft.audioName || "主解说", startMs: Math.max(0, draft.audioOffsetMs), volume: draft.volume, role: "voice" });
        for (const track of draft.audioTracks ?? []) {
            const response = await readNarrationMedia(track.audioResourceId, signal);
            if (!response.ok) throw new Error(`读取「${track.name}」失败（${response.status}）`);
            await addAudio(await response.blob(), track.sourceInMs, track);
        }
        const mixing = cutAudioMix(mix, durationMs);
        // The shared mixer expects silent base audio at input 0; video occupies input 0 here.
        const filters = mixing.filters.map((filter) => filter.replace(/\[(\d+):a(?::0)?\]/g, (_, index: string) => `[${Number(index) + 1}:a]`));
        for (const source of mixing.sources) args.push("-i", prepared.get(source.id)!);
        let picture = "0:v:0";
        if (draft.overlay && !input.audioOnly) {
            const overlay = draft.overlay;
            if (![overlay.startMs, overlay.durationMs, overlay.scale].every(Number.isFinite) || overlay.startMs < 0 || overlay.durationMs <= 0 || overlay.startMs + overlay.durationMs > durationMs + 1 || overlay.scale < 0.15 || overlay.scale > 0.6)
                throw new Error("画中画参数无效");
            const response = await readNarrationMedia(overlay.videoResourceId, signal);
            if (!response.ok) throw new Error(`读取画中画失败（${response.status}）`);
            const blob = await response.blob();
            if ((await mediaDuration(blob, "video", signal)) + 50 < overlay.durationMs) throw new Error("画中画素材时长不足");
            await write("overlay.video", blob);
            const index = 2 + mixing.sources.length,
                boxWidth = 2 * Math.round((width * overlay.scale) / 2),
                boxHeight = 2 * Math.round((height * overlay.scale) / 2);
            const location = overlayPosition({ ...overlay, asset: asset(overlay.videoResourceId, overlay.name, overlay.sourceDurationMs) });
            args.push("-i", "overlay.video");
            filters.push(
                `[${index}:v]trim=duration=${overlay.durationMs / 1000},setpts=PTS-STARTPTS+${overlay.startMs / 1000}/TB,scale=${boxWidth}:${boxHeight}:force_original_aspect_ratio=decrease[pip];[0:v][pip]overlay=x=${width * location.x + boxWidth / 2}-overlay_w/2:y=${height * location.y + boxHeight / 2}-overlay_h/2:enable='gte(t,${overlay.startMs / 1000})*lt(t,${(overlay.startMs + overlay.durationMs) / 1000})':eof_action=pass:repeatlast=0[picture]`,
            );
            picture = "[picture]";
        }
        if (filters.length) args.push("-filter_complex", filters.join(";"));
        if (!input.audioOnly) args.push("-map", picture, "-c:v", draft.overlay ? "libx264" : "copy");
        else args.push("-vn");
        args.push("-map", mixing.audio === "0:a:0" ? "1:a:0" : mixing.audio, "-c:a", "aac");
        const output = input.audioOnly ? "final.m4a" : "final.mp4";
        args.push("-t", String(durationMs / 1000), "-movflags", "+faststart", output);
        await exec(args);
        if (input.onRenderedPart && !input.audioOnly) {
            for (let index = 0; index < clips.length; index++) {
                progress(`正在打包剪映片段 ${index + 1} / ${clips.length}…`);
                const clip = clips[index];
                const firstFrame = Math.round((clip.startMs * 30) / 1000);
                const frameCount = narrationClipFrames(clip.startMs, clip.endMs);
                // A frame limit stops audio encoding early. A frame-aligned duration keeps both streams complete.
                await exec(["-ss", String(firstFrame / 30), "-i", output, "-t", String(frameCount / 30), "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-movflags", "+faststart", "jianying-part.mp4"]);
                const part = await encoder.readFile("jianying-part.mp4");
                if (typeof part === "string") throw new Error("剪映片段无效");
                await input.onRenderedPart(index, new Blob([new Uint8Array(part)], { type: "video/mp4" }));
                await encoder.deleteFile("jianying-part.mp4");
            }
        }
        const bytes = await encoder.readFile(output);
        if (typeof bytes === "string") throw new Error("导出文件无效");
        return new Blob([new Uint8Array(bytes)], { type: input.audioOnly ? "audio/mp4" : "video/mp4" });
    } finally {
        signal.removeEventListener("abort", abort);
        encoder.terminate();
    }
}
