import { nanoid } from "nanoid";
import { createPrevisSceneFromTemplate } from "@/lib/canvas/previs/previs-templates";
import { createCanvasNode } from "@/lib/canvas/canvas-project-domain";
import { resetGenerationTaskMetadata } from "@/lib/canvas/canvas-task-state";
import { narrationFrames } from "@/lib/narration/segments";
import type { NarrationDetail, NarrationShot } from "@/services/api/narration";
import { CanvasNodeType, type CanvasNodeData, type CanvasConnection } from "@/types/canvas";
import type { PrevisScene, PrevisAspectRatio, PrevisShotSize } from "@/types/previs";

const sizes: Record<string, PrevisShotSize> = { 远景: "wide", 全景: "full", 中景: "medium", 近景: "close_up", 特写: "close_up" };
export function buildNarrationPrevisDraft(detail: NarrationDetail, shot: NarrationShot, aspectRatio: string, source: CanvasNodeData, nodes: CanvasNodeData[], scenes: PrevisScene[], connections: CanvasConnection[] = []) {
    const ref = source.metadata?.narrationRef;
    if (ref?.kind !== "shot" || ref.targetId !== shot.id || ref.episodeId !== detail.episode.id || ref.projectId !== detail.episode.projectId) throw new Error("生成段来源已变化，请重新投送");
    if (!["2.39:1", "21:9", "16:9", "4:3", "1:1", "3:4", "9:16"].includes(aspectRatio)) throw new Error("当前画幅尚不支持 3D 预演");
    const existing = nodes.find(
        (node) =>
            node.metadata?.previsSceneId &&
            node.metadata.narrationRef?.projectId === ref.projectId &&
            node.metadata.narrationRef.episodeId === ref.episodeId &&
            node.metadata.narrationRef.targetId === ref.targetId &&
            scenes.some((scene) => scene.id === node.metadata?.previsSceneId),
    );
    if (existing) return { node: existing, scene: scenes.find((scene) => scene.id === existing.metadata!.previsSceneId)!, existing: true };
    const frames = narrationFrames(shot);
    if (!frames.length || frames.some((frame) => frame.endMs <= frame.startMs)) throw new Error("镜头时间无效，请回制作台检查");
    const title = `${detail.episode.title} · 第 ${detail.shots.findIndex((item) => item.id === shot.id) + 1} 段`;
    const scene = createPrevisSceneFromTemplate("empty", title);
    scene.cameras = frames.map((_, index) => ({ ...structuredClone(scene.cameras[0]), id: nanoid(), name: `镜头 ${index + 1} 摄影机` }));
    scene.shots = frames.map((frame, index) => ({
        ...scene.shots[0],
        id: nanoid(),
        name: `镜头 ${index + 1}`,
        cameraId: scene.cameras[index].id,
        duration: (frame.endMs - frame.startMs) / 1000,
        aspectRatio: aspectRatio as PrevisAspectRatio,
        shotSize: sizes[frame.shotSize || ""] || scene.shots[0].shotSize,
        prompt: [
            "【文案解说镜头脚本】",
            `SRT 区间：${frame.startMs}–${frame.endMs} ms`,
            `画外文案：${detail.cues
                .filter((cue) => frame.cueIds.includes(cue.id))
                .map((cue) => cue.text)
                .join("\n")}`,
            `动作：${frame.action}`,
            `画面：${frame.imagePrompt}`,
            `运镜：${frame.camera || ""} ${frame.movement || ""}`,
            `转场：${frame.transition || "切"}`,
            `【完整段视频提示词】\n${source.metadata?.prompt || shot.videoPrompt}`,
        ].join("\n"),
    }));
    scene.activeShotId = scene.shots[0].id;
    const node = createCanvasNode(
        CanvasNodeType.Video,
        { x: source.position.x + source.width + 64, y: source.position.y },
        {
            ...resetGenerationTaskMetadata(source.metadata),
            referenceAssetNodeIds: [
                ...new Set([
                    ...(source.metadata?.referenceAssetNodeIds || []),
                    ...connections.filter((edge) => edge.toNodeId === source.id && nodes.some((node) => node.id === edge.fromNodeId && node.type === CanvasNodeType.Image)).map((edge) => edge.fromNodeId),
                ]),
            ].filter((id) => id !== source.metadata?.videoStartFrameNodeId),
            content: undefined,
            storageKey: undefined,
            assetId: undefined,
            mediaVersions: undefined,
            previewContent: undefined,
            videoPreview: undefined,
            durationMs: undefined,
            producedModel: undefined,
            status: "idle",
            workflowKind: "shot",
            workflowTitle: title,
            workflowDescription: source.metadata?.prompt || shot.videoPrompt,
            previsSceneId: scene.id,
            previsShotId: scene.activeShotId,
            narrationRef: { ...ref },
        },
    );
    node.title = `${title} · 预演`;
    node.width = 520;
    node.height = 340;
    return { node, scene, existing: false };
}
