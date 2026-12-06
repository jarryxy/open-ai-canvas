import { FFmpeg } from "@ffmpeg/ffmpeg";
import workerURL from "@ffmpeg/ffmpeg/worker?worker&url";
import coreURL from "@ffmpeg/core?url";
import wasmURL from "@ffmpeg/core/wasm?url";
import type { NarrationStoryboard } from "./storyboard";
import { narrationTransitions, narrationFadeFilters } from "./transitions";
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
}) {
    const { clips, cues, durationMs, draft, signal, progress } = input;
    validateNarrationTimeline(clips, durationMs);
    const transitions = narrationTransitions(clips, input.storyboard);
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
            const clip = clips[index];
            progress(`正在处理画面 ${index + 1} / ${clips.length}…`);
            const response = await fetch(clip.url, { credentials: "same-origin", signal });
            if (!response.ok) throw new Error(`读取「${clip.title}」失败（${response.status}）`);
            const blob = await response.blob();
            const sourceDuration = await mediaDuration(blob, "video", signal);
            const trim = draft.trims[clip.id] ?? 0;
            const duration = clip.endMs - clip.startMs;
            if (!Number.isFinite(trim) || trim < 0 || trim + duration > sourceDuration + 50) throw new Error(`「${clip.title}」的素材不足以覆盖计划时长，请调整取用起点或重新生成`);
            const source = `input-${index}.video`;
            await write(source, blob);
            const spans = draft.captions ? narrationCaptionSpans(cues, clip.startMs, clip.endMs) : [];
            const args = ["-i", source];
            const fades = narrationFadeFilters(transitions[index], narrationClipFrames(clip.startMs, clip.endMs));
            const filters = [
                `[0:v]trim=start=${trim / 1000}:duration=${duration / 1000},setpts=PTS-STARTPTS,scale=${width}:${height}:force_original_aspect_ratio=decrease,pad=${width}:${height}:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=30${fades.length ? "," + fades.join(",") : ""}[v0]`,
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
        const args = ["-f", "concat", "-safe", "0", "-i", "parts.txt"];
        if (draft.audio) {
            const audioDuration = await mediaDuration(draft.audio, "audio", signal);
            if (draft.audioOffsetMs >= durationMs || draft.audioOffsetMs + audioDuration <= 0) throw new Error("配音完全位于本集时间范围之外，请调整入点");
            if (draft.audioOffsetMs + audioDuration > durationMs + 100) throw new Error("配音结束时间超过本集画面，请修正字幕时间或配音文件，避免导出截断声音");
            await write("voice.audio", draft.audio);
            args.push(
                "-i",
                "voice.audio",
                "-filter_complex",
                `[1:a]atrim=start=${Math.max(0, -draft.audioOffsetMs) / 1000},asetpts=PTS-STARTPTS,adelay=${Math.max(0, draft.audioOffsetMs)}:all=1,volume=${draft.volume},apad[a]`,
                "-map",
                "0:v:0",
                "-map",
                "[a]",
                "-c:a",
                "aac",
            );
        } else args.push("-map", "0:v:0", "-an");
        args.push("-t", String(durationMs / 1000), "-c:v", "copy", "-movflags", "+faststart", "final.mp4");
        await exec(args);
        const bytes = await encoder.readFile("final.mp4");
        if (typeof bytes === "string") throw new Error("导出文件无效");
        return new Blob([new Uint8Array(bytes)], { type: "video/mp4" });
    } finally {
        signal.removeEventListener("abort", abort);
        encoder.terminate();
    }
}
