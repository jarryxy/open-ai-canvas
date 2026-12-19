import { describe, expect, it } from "bun:test";
import { narrationPreparedMetadata, projectNarrationTarget, syncNarrationNode } from "../src/lib/canvas/narration-canvas-projection";
import type { NarrationDetail, NarrationProject } from "../src/services/api/narration";
import type { NarrationCanvasPreparation } from "../src/services/narration-canvas";

const project = { id: "p", aspectRatio: "9:16", settings: { models: {}, concurrency: 1 } } as NarrationProject;
const data = {
    episode: { id: "e", revision: 1 },
    assets: [],
    cues: [{ id: "c", text: "字幕" }],
    shots: [{ id: "s", cueIds: ["c"], assetIds: [], startMs: 0, endMs: 5200, action: "推门", imagePrompt: "门前", videoPrompt: "推进" }],
} as unknown as NarrationDetail;
const prepared: NarrationCanvasPreparation = {
    mode: "video",
    prompt: "生成静音画面",
    config: { videoSeconds: "10", videoGenerateAudio: "false", narrationOperation: "reference_to_video", size: "9:16" },
    choice: { model: "m", config: { channelId: "ch" } },
    references: [{ id: "a", name: "主角", storageKey: "resource:r", width: 600, height: 900 }],
};

describe("narration canvas projection", () => {
    it("有声精修把角色样本连接为音频，切回静音只撤下对应连线", () => {
        const input = { project, data, target: { kind: "shot" as const, id: "s" }, assets: new Map<string, string>(), nodes: [], connections: [] };
        const audible = { ...prepared, prompt: "角色对白", config: { ...prepared.config, videoGenerateAudio: "true" }, referenceAudios: [{ id: "参考音频1", name: "参考音频1", storageKey: "resource:voice", mimeType: "audio/wav", durationMs: 3000 }] };
        const first = projectNarrationTarget({ ...input, prepared: audible });
        const audio = first.nodes.find((n) => n.type === "audio")!;
        expect(audio.metadata?.storageKey).toBe("resource:voice");
        expect(first.nodes.find((n) => n.type === "video")?.metadata?.generationSpec?.options.generateAudio).toBe(true);
        expect(first.connections.map((c) => c.fromNodeId)).toContain(audio.id);
        const next = projectNarrationTarget({ ...input, ...first, prepared, refreshReferences: true });
        expect(next.connections).toHaveLength(1);
        expect(next.connections[0].fromNodeId).not.toBe(audio.id);
    });
    it("syncs an existing tail-only shot to asset references and readable prompt", () => {
        const input = { project, data, target: { kind: "shot" as const, id: "s" }, assets: new Map<string, string>(), nodes: [], connections: [] };
        const first = projectNarrationTarget({ ...input, prepared: { ...prepared, prompt: "old JSON", references: [{ id: "continuation", storageKey: "resource:tail", role: "first_frame" }] } });
        const old = first.nodes.find((n) => n.type === "video")!;
        const refreshed = projectNarrationTarget({ ...input, ...first, prepared, refreshReferences: true });
        const video = syncNarrationNode(
            refreshed.nodes.find((n) => n.id === old.id)!,
            prepared,
            undefined,
            undefined,
            "settings",
            "new",
        );
        expect(video.metadata?.composerContent).toBe(prepared.prompt);
        expect(video.metadata?.videoStartFrameNodeId).toBeUndefined();
        expect(refreshed.connections).toHaveLength(1);
        expect(refreshed.nodes.find((n) => n.id === refreshed.connections[0].fromNodeId)?.metadata?.storageKey).toBe("resource:r");
        expect(video.id).toBe(old.id);
    });
    it("将续接首帧同步为空间参考时清除首帧绑定，保留资产次序", () => {
        const input = { project, data, target: { kind: "shot" as const, id: "s" }, assets: new Map<string, string>(), nodes: [], connections: [] };
        const ref = { id: "continuation", storageKey: "resource:tail", role: "first_frame" };
        const first = projectNarrationTarget({ ...input, prepared: { ...prepared, references: [ref] } });
        const next = projectNarrationTarget({ ...input, ...first, refreshReferences: true, prepared: { ...prepared, references: [{ ...ref, name: "前镜空间参考", role: "reference_image" }, ...prepared.references] } });
        expect(next.nodes.find((n) => n.type === "video")?.metadata?.videoStartFrameNodeId).toBeUndefined();
        expect(next.connections.map((c) => next.nodes.find((n) => n.id === c.fromNodeId)?.metadata?.storageKey)).toEqual(["resource:tail", "resource:r"]);
        expect(next.nodes.find((n) => n.metadata?.storageKey === "resource:tail")?.title).toContain("空间参考");
    });
    it("inherits canonical model and legal duration with silent audio", () => {
        const spec = narrationPreparedMetadata(prepared).generationSpec!;
        expect(spec.modelSelection).toEqual({ kind: "channel", channelId: "ch", modelKey: "m" });
        expect(spec.options.durationSeconds).toBe(10);
        expect(spec.options.generateAudio).toBe(false);
    });
    it("groups shots, preserves local edits and repairs missing references without duplicates", () => {
        const input = { project, data, target: { kind: "shot" as const, id: "s" }, prepared, assets: new Map([["r", "asset-r"]]), nodes: [], connections: [] };
        const first = projectNarrationTarget(input);
        expect(first.nodes).toHaveLength(4);
        const video = first.nodes.find((n) => n.type === "video")!;
        video.metadata!.composerContent = "本地修改";
        const again = projectNarrationTarget({ ...input, ...first });
        expect(again.nodes).toHaveLength(4);
        expect(again.connections).toHaveLength(1);
        expect(again.nodes.find((n) => n.id === video.id)?.metadata?.composerContent).toBe("本地修改");
        const missing = projectNarrationTarget({ ...input, nodes: first.nodes.filter((n) => n.metadata?.narrationRef?.kind !== "reference"), connections: [] });
        expect(missing.nodes).toHaveLength(4);
        expect(missing.connections[0].toNodeId).toBe(video.id);
        expect(data.shots[0].endMs).toBe(5200);
    });
    it("keeps previous media available when syncing", () => {
        const result = projectNarrationTarget({ project, data, target: { kind: "shot", id: "s" }, prepared, assets: new Map(), nodes: [], connections: [] });
        const node = result.nodes.find((n) => n.type === "video")!;
        node.metadata = { ...node.metadata, storageKey: "resource:old", content: "/old", assetId: "old" };
        const next = syncNarrationNode(node, prepared, "new", "new-asset", "media", "sig");
        expect(next.metadata?.storageKey).toBe("resource:new");
        expect(next.metadata?.mediaVersions?.some((v) => v.media.storageKey === "resource:old")).toBe(true);
    });
    it("syncs reference resources and first-frame roles only when requested", () => {
        const input = {
            project,
            data,
            target: { kind: "shot" as const, id: "s" },
            prepared,
            assets: new Map([
                ["r", "asset-r"],
                ["new", "asset-new"],
            ]),
            nodes: [],
            connections: [],
        };
        const first = projectNarrationTarget(input);
        const updated = { ...prepared, references: [{ ...prepared.references[0], storageKey: "resource:new", role: "first_frame" }] };
        const unchanged = projectNarrationTarget({ ...input, ...first, prepared: updated });
        expect(unchanged.nodes.find((n) => n.metadata?.narrationRef?.kind === "reference")?.metadata?.storageKey).toBe("resource:r");
        const synced = projectNarrationTarget({ ...input, ...first, prepared: updated, refreshReferences: true });
        const reference = synced.nodes.find((n) => n.metadata?.narrationRef?.kind === "reference")!;
        expect(reference.metadata?.storageKey).toBe("resource:new");
        expect(synced.nodes.find((n) => n.type === "video")?.metadata?.videoStartFrameNodeId).toBe(reference.id);
        expect(synced.connections).toHaveLength(1);
    });
});
