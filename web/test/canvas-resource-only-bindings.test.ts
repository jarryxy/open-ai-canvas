import { describe, expect, test } from "bun:test";
import { buildNodeGenerationContext } from "@/components/canvas/canvas-node-generation";
import { splitMentionText } from "@/components/canvas/canvas-mention-editable";
import { applyCanvasConnectionPromptSync, buildCanvasNodeMentionReferenceMap } from "@/lib/canvas/canvas-resource-references";
import { writeCanvasNodePrompt } from "@/lib/canvas/canvas-node-prompt";
import { removeGenerationBinding, updateGenerationBindings } from "@/lib/canvas/generation-reference-bindings";
import { readNodeGenerationSpec } from "@/lib/canvas/generation-contract";
import { buildVideoGenerationMetadata } from "@/lib/canvas/canvas-project-generation";
import { canvasVideoReferenceMode } from "@/lib/canvas/canvas-video-reference-mode";
import { prepareBackendGenerationTask } from "@/services/api/generation-task";
import { createModelChannel, defaultConfig, encodeChannelModel } from "@/stores/use-config-store";
import { CanvasNodeType, type CanvasNodeData } from "@/types/canvas";

function draft(): CanvasNodeData {
    return {
        id: "shot",
        type: CanvasNodeType.Video,
        title: "九图草稿",
        position: { x: 0, y: 0 },
        width: 240,
        height: 135,
        metadata: {
            generationSpec: {
                version: 1,
                mode: "video",
                prompt: "图1走向图9",
                options: {},
                textInputMode: "prompt-only",
                referenceBindings: Array.from({ length: 9 }, (_, order) => ({ id: `ref-${order}`, resourceId: `resource-${order}`, mediaType: "image" as const, role: "reference" as const, order, resolution: "snapshot" as const })).reverse(),
            },
        },
    };
}
const channel = createModelChannel({ id: "video", name: "方舟", interfaceType: "volcengine-ark-video", models: ["seedance-2.0"] });
const config = { ...defaultConfig, channels: [channel], model: encodeChannelModel(channel.id, "seedance-2.0"), interfaceType: channel.interfaceType };
async function prepare(node: CanvasNodeData) {
    const context = buildNodeGenerationContext(node.id, [node], [], readNodeGenerationSpec(node)!.prompt, [], true);
    return prepareBackendGenerationTask({ mode: "video", config, prompt: context.prompt, referenceImages: context.referenceImages, metadata: buildVideoGenerationMetadata(node, context, config) });
}
describe("resource-only 视频草稿", () => {
    test("已有资源连线去重；新增连线同步合同供 CLI 读取", async () => {
        const node = draft();
        const duplicate = { ...node, id: "duplicate", type: CanvasNodeType.Image, metadata: { storageKey: "resource:resource-0" } };
        const added = { ...duplicate, id: "added", metadata: { storageKey: "resource:new-resource" } };
        const nodes = [node, duplicate, added];
        const connections = [
            { id: "edge1", fromNodeId: duplicate.id, toNodeId: node.id },
            { id: "edge2", fromNodeId: added.id, toNodeId: node.id },
        ];
        const next = applyCanvasConnectionPromptSync(nodes, [], nodes, connections);
        expect(readNodeGenerationSpec(next[0])!.referenceBindings).toHaveLength(10);
        expect(buildCanvasNodeMentionReferenceMap(next, connections).get(node.id)).toHaveLength(10);
        const context = buildNodeGenerationContext(node.id, next, connections, "镜头", [], true);
        expect(context.referenceImages).toHaveLength(10);
        expect(context.referenceImages[9].storageKey).toBe("resource:new-resource");
    });
    test("resource-only 首尾帧从合同角色投影并提交", async () => {
        const node = draft();
        const bindings = readNodeGenerationSpec(node)!
            .referenceBindings.filter((binding) => binding.order < 2)
            .sort((a, b) => a.order - b.order);
        bindings[0].role = "first-frame";
        bindings[1].role = "last-frame";
        const next = updateGenerationBindings(node, bindings);
        const task = await prepare(next);
        expect(task.operation).toBe("image_to_video");
        expect(task.input.referenceImages).toHaveLength(2);
    });
    test("删除编号引用不把剩余正文指向另一张图片", async () => {
        const node = removeGenerationBinding(writeCanvasNodePrompt(draft(), "@图片5 @图片9"), "binding:ref-4");
        const task = await prepare(node);
        expect(task.prompt.trim()).toBe("@图片8");
    });
    test("九图展示集合、模式和实际请求按 order 排列", async () => {
        const node = draft();
        const refs = buildCanvasNodeMentionReferenceMap([node], []).get(node.id)!;
        expect(refs.map((ref) => ref.label)).toEqual(Array.from({ length: 9 }, (_, i) => `图片${i + 1}`));
        expect(refs.map((ref) => ref.storageKey)).toEqual(Array.from({ length: 9 }, (_, i) => `resource:resource-${i}`));
        expect(canvasVideoReferenceMode(node, refs.length > 0)).toBe("all");
        const task = await prepare(node);
        expect(task.operation).toBe("reference_to_video");
        expect(task.input.referenceImages.map((image: any) => image.storageKey)).toEqual(refs.map((ref) => ref.storageKey));
    });
    test("提示词修改和 JSON 重载保留九图；单个 token 不筛掉其他绑定", async () => {
        const node = JSON.parse(JSON.stringify(writeCanvasNodePrompt(draft(), "参考 @[binding:ref-8]")));
        const refs = buildCanvasNodeMentionReferenceMap([node], []).get(node.id)!;
        expect(splitMentionText(readNodeGenerationSpec(node)!.prompt, refs).filter((part) => part.type === "mention")).toHaveLength(1);
        const task = await prepare(node);
        expect(task.input.referenceImages).toHaveLength(9);
        expect(task.prompt).toBe("参考 @图片9");
    });
    test("删除中间图片后保存、重载、显示和提交只剩八图", async () => {
        const node = JSON.parse(JSON.stringify(removeGenerationBinding(draft(), "binding:ref-4")));
        expect(readNodeGenerationSpec(node)!.referenceBindings).toHaveLength(8);
        expect(buildCanvasNodeMentionReferenceMap([node], []).get(node.id)).toHaveLength(8);
        const task = await prepare(node);
        expect(task.operation).toBe("reference_to_video");
        expect(task.input.referenceImages.map((image: any) => image.storageKey)).toEqual([0, 1, 2, 3, 5, 6, 7, 8].map((i) => `resource:resource-${i}`));
    });
    test("排序保留稳定 token 指向", async () => {
        const node = writeCanvasNodePrompt(draft(), "@[binding:ref-8]");
        const next = updateGenerationBindings(node, readNodeGenerationSpec(node)!.referenceBindings);
        const task = await prepare(next);
        expect(task.prompt).toBe("@图片1");
        expect(task.input.referenceImages[0].storageKey).toBe("resource:resource-8");
    });
});
