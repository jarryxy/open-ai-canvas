import { expect, test } from "bun:test";
import { buildNarrationPrevisDraft } from "../src/lib/canvas/narration-previs";
import { narrationPromptUsage, narrationPromptState, narrationSentPrompt } from "../src/lib/narration/prompt";
import { CanvasNodeType, type CanvasNodeData } from "../src/types/canvas";
import type { NarrationDetail, NarrationVideoPreparation } from "../src/services/api/narration";

const shot = { id: "s", startMs: 0, endMs: 2700, cueIds: ["c"], assetIds: [], action: "推门", imagePrompt: "门口", videoPrompt: "推进", shotSize: "近景", camera: "推" };
const detail = { episode: { id: "e", projectId: "p", title: "第一集", revision: 1 }, shots: [shot], cues: [{ id: "c", startMs: 0, endMs: 2700, text: "他推门进来" }], tasks: [] } as unknown as NarrationDetail;
const source = {
    id: "video",
    type: CanvasNodeType.Video,
    title: "视频",
    position: { x: 0, y: 0 },
    width: 200,
    height: 300,
    metadata: { prompt: "完整静音请求", storageKey: "resource:old", narrationRef: { projectId: "p", episodeId: "e", kind: "shot", targetId: "s", revision: 1 }, referenceAssetNodeIds: ["image"] },
} as CanvasNodeData;
test("预演携带 SRT 时长、脚本、引用，复用已有草稿且不冒用旧视频", () => {
    const draft = buildNarrationPrevisDraft(detail, shot, "9:16", source, [source], []);
    expect(draft.scene.shots[0].duration).toBe(2.7);
    expect(draft.scene.shots[0].prompt).toContain("他推门进来");
    expect(draft.scene.shots[0].shotSize).toBe("close_up");
    expect(draft.node.metadata?.referenceAssetNodeIds).toEqual(["image"]);
    expect(draft.node.metadata?.storageKey).toBeUndefined();
    expect(source.metadata?.storageKey).toBe("resource:old");
    expect(buildNarrationPrevisDraft(detail, shot, "9:16", source, [source, draft.node], [draft.scene]).node.id).toBe(draft.node.id);
    expect(() => buildNarrationPrevisDraft(detail, { ...shot, id: "foreign" }, "9:16", source, [source], [])).toThrow("来源");
    const connected = { ...source, metadata: { ...source.metadata, referenceAssetNodeIds: undefined, videoStartFrameNodeId: "first", taskId: "old-task" } };
    const image = { ...source, id: "reference", type: CanvasNodeType.Image };
    const frame = { ...image, id: "first" };
    const projected = buildNarrationPrevisDraft(
        detail,
        shot,
        "9:16",
        connected,
        [connected, image, frame],
        [],
        [
            { id: "a", fromNodeId: "first", toNodeId: source.id },
            { id: "b", fromNodeId: "reference", toNodeId: source.id },
        ],
    );
    expect(projected.node.metadata?.referenceAssetNodeIds).toEqual(["reference"]);
    expect(projected.node.metadata?.videoStartFrameNodeId).toBe("first");
    expect(projected.node.metadata?.taskId).toBeUndefined();
});
test("回执不将失败提示词报为就绪，编辑中的引用和完整字符数可核对", () => {
    expect(narrationPromptUsage("参考图1 推进到图 3", 2).unknown).toEqual(["参考图3"]);
    expect(narrationSentPrompt({ header: "设定", prompt: "旧值" } as NarrationVideoPreparation, "新稿")).toBe("设定\n\n新稿");
    const failed = { ...detail, tasks: [{ kind: "prompts", targetId: "s", revision: 1, applied: false, task: { status: "failed", error: "上游失败" } }] } as NarrationDetail;
    expect(narrationPromptState(failed, shot)).toMatchObject({ label: "提示词撰写失败", error: "上游失败" });
});
