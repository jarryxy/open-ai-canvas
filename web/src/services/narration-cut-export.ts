import localforage from "localforage";
import { unzipSync, zipSync, strFromU8, strToU8 } from "fflate";
import { narrationEditClips, narrationMediaClip, validateNarrationEdits } from "@/lib/narration/cut-editor";
import { narrationEditedTransitions } from "@/lib/narration/transitions";
import type { NarrationClip, NarrationCue, NarrationCutSettings } from "@/lib/narration/cut";
import type { NarrationStoryboard } from "@/lib/narration/storyboard";
import type { EpisodeCut } from "@/lib/drama/episode-cut";
import { resourceFileUrl } from "./api/resources";
import { importCutFile } from "./drama-cut-media";
import { createTimelineStudioProject } from "./drama-timeline-studio";
import { readNarrationMedia } from "./narration-media";

export async function exportNarrationCutProject(input: {
    clips: NarrationClip[];
    cues: NarrationCue[];
    settings: NarrationCutSettings;
    durationMs: number;
    aspectRatio: string;
    storyboard?: NarrationStoryboard;
    storageKey: string;
    signal: AbortSignal;
    progress: (message: string) => void;
}) {
    const { settings, signal, progress, storageKey } = input;
    const edits = narrationEditClips(input.clips, settings);
    validateNarrationEdits(edits, input.durationMs, true);
    const { renderNarrationCut } = await import("@/lib/narration/render");
    let audio: Blob | undefined;
    if (settings.audioResourceId) {
        const response = await readNarrationMedia(settings.audioResourceId, signal);
        if (!response.ok) throw new Error(`读取主配音失败（${response.status}）`);
        audio = await response.blob();
    }
    const transient: string[] = [];
    const media = localforage.createInstance({ name: "yingce", storeName: "episode_cut_files" });
    try {
        const transitions = narrationEditedTransitions(
            edits.map((clip) => ({ ...clip, url: resourceFileUrl(clip.resourceId!) })),
            input.storyboard,
        );
        const cut: EpisodeCut = { clips: edits.map(narrationMediaClip), captions: settings.captions ? input.cues : [], music: null };
        // The target format cannot express white fades. Bake only those picture slots;
        // keep the other clips editable and include narration settings in the archive.
        for (let i = 0; i < edits.length; i++) {
            signal.throwIfAborted();
            const transition = transitions[i],
                clip = edits[i];
            if (transition.in?.color === "white" || transition.out?.color === "white") {
                const picture = await renderNarrationCut({
                    clips: input.clips,
                    cues: [],
                    durationMs: input.durationMs,
                    aspectRatio: input.aspectRatio,
                    storyboard: input.storyboard,
                    draft: { ...settings, audio: undefined, audioTracks: [], overlay: null, captions: false },
                    signal,
                    progress,
                });
                const baked = await importCutFile(new File([picture], "白场转场画面.mp4", { type: "video/mp4" }), storageKey);
                transient.push(baked.id);
                for (let j = 0; j < edits.length; j++)
                    if (transitions[j].in?.color === "white" || transitions[j].out?.color === "white") cut.clips[j] = { id: edits[j].id, asset: baked, inMs: edits[j].startMs, outMs: edits[j].endMs, volume: 0, caption: "" };
                break;
            }
        }
        for (let i = 0; i < edits.length; i++)
            if (cut.clips[i].asset.origin !== "file") {
                cut.clips[i].fadeInMs = edits[i].fadeInMs ?? ((transitions[i].in?.frames ?? 0) * 1000) / 30;
                cut.clips[i].fadeOutMs = edits[i].fadeOutMs ?? ((transitions[i].out?.frames ?? 0) * 1000) / 30;
            }
        if (audio || settings.audioTracks?.length) {
            const mixed = await renderNarrationCut({ ...input, draft: { ...settings, audio }, audioOnly: true, signal, progress });
            const asset = await importCutFile(new File([mixed], "成片混音.m4a", { type: "audio/mp4" }), storageKey);
            transient.push(asset.id);
            cut.music = { asset, startMs: 0, volume: 1 };
        }
        if (settings.overlay) cut.overlay = { ...settings.overlay, asset: { id: settings.overlay.videoResourceId, name: settings.overlay.name, origin: "episode", durationMs: settings.overlay.sourceDurationMs } };
        const blob = await createTimelineStudioProject(cut, storageKey, input.aspectRatio, signal, (state) => progress(state.kind === "determinate" ? `${state.label} ${state.percent}%` : state.label));
        signal.throwIfAborted();
        const entries = unzipSync(new Uint8Array(await blob.arrayBuffer()));
        const archive = JSON.parse(strFromU8(entries["project.json"]));
        archive.project.visualSegments.forEach((segment: { start: number; duration: number }, i: number) => {
            segment.start = edits[i].startMs / 1000;
            segment.duration = (edits[i].endMs - edits[i].startMs) / 1000;
        });
        entries["project.json"] = strToU8(JSON.stringify(archive));
        entries["narration-cut.json"] = strToU8(JSON.stringify({ durationMs: input.durationMs, cues: input.cues, settings }, null, 2));
        entries["说明.txt"] = strToU8("SRT 时间轴固定。构图和变速保留为可编辑参数；白场转场画面已烘焙。配乐、环境声与解说已合成一条混音，原设置保存在 narration-cut.json，分轨修改请返回影策本集剪辑。该 JSON 中的资源 ID 仅在原部署有效。\n");
        return new Blob([zipSync(entries, { level: 0 })], { type: "application/zip" });
    } finally {
        await Promise.all(transient.map((id) => media.removeItem(`${storageKey}:${id}`)));
    }
}
