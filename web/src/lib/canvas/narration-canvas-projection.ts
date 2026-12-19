import { createCanvasNode } from "./canvas-project-domain";
import { generationSpecMetadata, validateGenerationSpec } from "./generation-contract";
import { GENERATION_OPTION_FIELDS } from "./generation-contract.generated";
import { recordReplacedMediaVersion } from "./canvas-media-versions";
import { resourceFileUrl } from "@/services/api/resources";
import type { NarrationDetail, NarrationProject } from "@/services/api/narration";
import type { NarrationCanvasPreparation } from "@/services/narration-canvas";
import { CanvasNodeType, type CanvasNodeData, type CanvasConnection, type CanvasNodeMetadata } from "@/types/canvas";

export type NarrationProjectionTarget = { kind: "asset" | "shot"; id: string };
export function narrationSourceSignature(project: NarrationProject, data: NarrationDetail, target: NarrationProjectionTarget) {
    const item = target.kind === "asset" ? data.assets.find((a) => a.id === target.id) : data.shots.find((s) => s.id === target.id);
    const index = target.kind === "shot" ? data.shots.findIndex((s) => s.id === target.id) : -1;
    const prev = data.shots[index - 1];
    const boundary = prev && [prev.resourceId, prev.sourceInMs, prev.startMs, prev.endMs, prev.frames?.at(-1), prev.sceneIds];
    return JSON.stringify([boundary, item && { ...item, resourceId: undefined, sourceInMs: undefined }, project.style, project.aspectRatio, project.settings]);
}

export function narrationPreparedMetadata(prepared: NarrationCanvasPreparation): CanvasNodeMetadata {
    const choice = prepared.choice;
    const options: Record<string, unknown> = {};
    for (const field of GENERATION_OPTION_FIELDS) {
        if (!(field.modes as readonly string[]).includes(prepared.mode)) continue;
        const value = prepared.config[field.task];
        if (value === undefined || value === "") continue;
        options[field.name] = field.kind === "number" ? Number(value) : field.kind === "boolean" ? value === true || value === "true" : String(value);
    }
    const modelSelection = choice.logicalModelId ? { kind: "logical", logicalModelId: choice.logicalModelId } : choice.config?.channelId && choice.model ? { kind: "channel", channelId: choice.config.channelId, modelKey: choice.model } : undefined;
    return {
        ...generationSpecMetadata(validateGenerationSpec({ version: 1, mode: prepared.mode, prompt: prepared.prompt, options, modelSelection, referenceBindings: [], textInputMode: "prompt-only" })),
        prompt: prepared.prompt,
        videoEditOperation: prepared.config.narrationOperation as CanvasNodeMetadata["videoEditOperation"],
    };
}

// Each group owns its references; resource records remain shared. Reprojection
// adds missing nodes and edges without replacing local edits or moving existing nodes.
export function projectNarrationTarget(input: {
    project: NarrationProject;
    data: NarrationDetail;
    target: NarrationProjectionTarget;
    prepared: NarrationCanvasPreparation;
    assets: Map<string, string>;
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
    refreshReferences?: boolean;
}) {
    const { project, data, target, prepared, assets } = input;
    const nodes = [...input.nodes],
        connections = [...input.connections];
    const find = (kind: string, id: string) =>
        nodes.find((n) => n.metadata?.narrationRef?.projectId === project.id && n.metadata.narrationRef.episodeId === data.episode.id && n.metadata.narrationRef.kind === kind && n.metadata.narrationRef.targetId === id);
    const ref = (kind: NonNullable<CanvasNodeMetadata["narrationRef"]>["kind"], id: string, resourceId?: string) => ({
        projectId: project.id,
        episodeId: data.episode.id,
        kind,
        targetId: id,
        revision: data.episode.revision,
        resourceId,
        sourceSignature: narrationSourceSignature(project, data, target),
    });
    const right = Math.max(0, ...nodes.map((n) => n.position.x + n.width)) + 100;
    const add = (type: CanvasNodeType, title: string, x: number, y: number, width: number, height: number, metadata: CanvasNodeMetadata, parentId?: string) => {
        const node = { ...createCanvasNode(type, { x: 0, y: 0 }, metadata), title, position: { x, y }, width, height, parentId };
        nodes.push(node);
        return node;
    };
    const media = (id?: string): CanvasNodeMetadata => (id ? { storageKey: `resource:${id}`, assetId: assets.get(id), content: resourceFileUrl(id), status: "success" } : { status: "idle" });
    const dimensions = (ratio: string, max: number) => {
        const [w, h] = ratio.split(":").map(Number);
        return w > 0 && h > 0 ? (w >= h ? [max, (max * h) / w] : [(max * w) / h, max]) : [max, max];
    };
    if (target.kind === "asset") {
        const asset = data.assets.find((a) => a.id === target.id)!;
        const [w, h] = dimensions(String(prepared.config.aspectRatio || prepared.config.size || "1:1"), 300);
        const placedAssets = nodes.filter((n) => n.metadata?.narrationRef?.projectId === project.id && n.metadata.narrationRef.episodeId === data.episode.id && n.metadata.narrationRef.kind === "asset");
        let ax = (placedAssets[0]?.position.x ?? right) + (placedAssets.length % 3) * 400;
        const ay = (placedAssets[0]?.position.y ?? 120) + Math.floor(placedAssets.length / 3) * 400;
        if (nodes.some((n) => n.position.x < ax + w && n.position.x + n.width > ax && n.position.y < ay + h && n.position.y + n.height > ay)) ax = right;
        const node =
            find("asset", asset.id) || add(CanvasNodeType.Image, `${data.episode.title} · ${asset.name}`, ax, ay, w, h, { ...narrationPreparedMetadata(prepared), ...media(asset.resourceId), narrationRef: ref("asset", asset.id, asset.resourceId) });
        return { nodes, connections, focusIds: [node.id] };
    }
    const shot = data.shots.find((s) => s.id === target.id)!;
    const index = data.shots.indexOf(shot) + 1;
    const previous = nodes.filter((n) => n.metadata?.narrationRef?.kind === "group" && n.metadata.narrationRef.episodeId === data.episode.id);
    const x = previous[0]?.position.x ?? right;
    const y = previous.length ? Math.max(...previous.map((n) => n.position.y + n.height)) + 100 : 120;
    const existingFrame = find("group", shot.id);
    const frame =
        existingFrame ||
        add(CanvasNodeType.Frame, `镜头 ${index} · ${(shot.startMs / 1000).toFixed(3)}–${(shot.endMs / 1000).toFixed(3)} 秒`, x, y, 1280, 640, { narrationRef: ref("group", shot.id), frame: { collapsed: false, expandedWidth: 1280, expandedHeight: 640 } });
    if (!find("copy", shot.id))
        add(
            CanvasNodeType.Text,
            `镜头 ${index} · 文案与动作（参考）`,
            frame.position.x + 24,
            frame.position.y + 64,
            340,
            380,
            {
                content: `${data.cues
                    .filter((c) => shot.cueIds.includes(c.id))
                    .map((c) => c.text)
                    .join("\n")}\n\n动作：${shot.action}\n\n起幅：${shot.imagePrompt}\n\n镜头占用 ${(shot.endMs - shot.startMs) / 1000} 秒，生成 ${prepared.config.videoSeconds} 秒。`,
                narrationRef: ref("copy", shot.id),
            },
            frame.id,
        );
    const [vw, vh] = dimensions(project.aspectRatio, 400);
    const video =
        find("shot", shot.id) ||
        add(CanvasNodeType.Video, `镜头 ${index} · 视频`, frame.position.x + 840, frame.position.y + 64, vw, vh, { ...narrationPreparedMetadata(prepared), ...media(shot.resourceId), narrationRef: ref("shot", shot.id, shot.resourceId) }, frame.id);
    // An earlier projection may have loose nodes. Group those once while retaining
    // their edited content; subsequent projections keep the user's layout intact.
    if (!existingFrame) {
        for (const [kind, offset] of [
            ["copy", 24],
            ["shot", 840],
        ] as const) {
            const node = find(kind, shot.id);
            if (node && !node.parentId) nodes[nodes.findIndex((n) => n.id === node.id)] = { ...node, parentId: frame.id, position: { x: frame.position.x + offset, y: frame.position.y + 64 } };
        }
    }
    if (input.refreshReferences) {
        const referenceIds = new Set(nodes.filter((n) => n.parentId === frame.id && n.metadata?.narrationRef?.kind === "reference").map((n) => n.id));
        for (let i = connections.length - 1; i >= 0; i--) if (connections[i].toNodeId === video.id && referenceIds.has(connections[i].fromNodeId)) connections.splice(i, 1);
        const at = nodes.findIndex((n) => n.id === video.id);
        nodes[at] = { ...nodes[at], metadata: { ...nodes[at].metadata, videoStartFrameNodeId: undefined } };
    }
    const references = [...prepared.references, ...(prepared.referenceAudios ?? []).map((audio) => ({ ...audio, role: "reference_audio", id: `audio:${audio.id}` }))];
    references.forEach((reference, i) => {
        const id = `${shot.id}:${reference.id}`;
        const resource = reference.storageKey.replace(/^resource:/, "");
        const audio = "durationMs" in reference;
        const ratio = !audio && reference.width && reference.height ? `${reference.width}:${reference.height}` : "1:1";
        const [w, h] = audio ? [180, 96] : dimensions(ratio, 180);
        const title = audio ? reference.name : `${reference.role === "first_frame" ? "续接首帧" : `参考图 ${i + 1}`} · ${reference.name || "上一镜头"}`;
        const metadata = { ...media(resource), ...(audio ? { durationMs: reference.durationMs, mimeType: reference.mimeType } : {}), narrationRef: ref("reference", id, resource) };
        const node = find("reference", id) || add(audio ? CanvasNodeType.Audio : CanvasNodeType.Image, title, frame.position.x + 400 + (i % 2) * 210, frame.position.y + 64 + Math.floor(i / 2) * 220, w, h, { ...metadata, manualSize: true }, frame.id);
        if (input.refreshReferences) {
            const at = nodes.findIndex((n) => n.id === node.id);
            nodes[at] = recordReplacedMediaVersion(
                node,
                {
                    ...node,
                    ...(reference.id === "continuation" && (node.title?.startsWith("续接首帧 · ") || node.title?.startsWith("参考图 1 · ")) ? { title } : {}),
                    metadata: { ...node.metadata, ...metadata },
                },
                "upload",
            );
        }
        if (!connections.some((c) => c.fromNodeId === node.id && c.toNodeId === video.id)) connections.push({ id: crypto.randomUUID(), fromNodeId: node.id, toNodeId: video.id });
        if (reference.role === "first_frame" && (input.refreshReferences || !video.metadata?.videoStartFrameNodeId)) {
            const at = nodes.findIndex((n) => n.id === video.id);
            nodes[at] = { ...nodes[at], metadata: { ...nodes[at].metadata, videoStartFrameNodeId: node.id } };
        }
    });
    const ranks = new Map(references.map((reference, i) => [find("reference", `${shot.id}:${reference.id}`)?.id, i]));
    const indexes = connections.flatMap((edge, i) => (edge.toNodeId === video.id && ranks.has(edge.fromNodeId) ? [i] : []));
    const ordered = indexes.map((i) => connections[i]).sort((a, b) => ranks.get(a.fromNodeId)! - ranks.get(b.fromNodeId)!);
    indexes.forEach((index, i) => {
        connections[index] = ordered[i];
    });
    const height = Math.max(frame.height, 100 + Math.ceil(references.length / 2) * 220);
    if (height > frame.height && !frame.metadata?.frame?.collapsed)
        nodes[nodes.findIndex((n) => n.id === frame.id)] = { ...frame, height, metadata: { ...frame.metadata, frame: { ...frame.metadata?.frame, collapsed: false, expandedWidth: frame.width, expandedHeight: height } } };
    return { nodes, connections, focusIds: [frame.id] };
}

export function syncNarrationNode(node: CanvasNodeData, prepared: NarrationCanvasPreparation, resourceId: string | undefined, assetId: string | undefined, mode: "media" | "settings", signature: string) {
    const metadata =
        mode === "settings" ? narrationPreparedMetadata(prepared) : resourceId ? { storageKey: `resource:${resourceId}`, content: resourceFileUrl(resourceId), assetId, status: "success" as const, previewContent: undefined, videoPreview: undefined } : {};
    const next = {
        ...node,
        metadata: {
            ...node.metadata,
            ...metadata,
            narrationRef: { ...node.metadata!.narrationRef!, resourceId: mode === "media" ? resourceId : node.metadata?.narrationRef?.resourceId, sourceSignature: mode === "settings" ? signature : node.metadata?.narrationRef?.sourceSignature },
        },
    };
    return mode === "media" ? recordReplacedMediaVersion(node, next, "upload") : next;
}
