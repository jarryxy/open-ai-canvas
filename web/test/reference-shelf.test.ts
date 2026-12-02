import { expect, test } from "bun:test";
import { applyReferenceShelfSelection } from "../src/lib/canvas/reference-shelf";
import { buildNodeMentionReferences } from "../src/lib/canvas/canvas-resource-references";
import { bindingForNode, readNodeGenerationSpec } from "../src/lib/canvas/generation-contract";
import { updateGenerationBindings } from "../src/lib/canvas/generation-reference-bindings";
import { CanvasNodeType, type CanvasNodeData } from "../src/types/canvas";

const image = (id: string): CanvasNodeData => ({ id, type: CanvasNodeType.Image, title: id, position: { x: 0, y: 0 }, width: 100, height: 100, metadata: { storageKey: `resource:${id}` } });
const video: CanvasNodeData = { ...image("video"), type: CanvasNodeType.Video, metadata: { prompt: "@图片1 看向 @图片2" } };
const nodes = [image("a"), image("b"), video];
const edges = [
    { id: "a-v", fromNodeId: "a", toNodeId: "video" },
    { id: "b-v", fromNodeId: "b", toNodeId: "video" },
];
const uploaded = { id: "upload", resourceId: "new-image", mediaType: "image" as const, role: "reference" as const, order: 0, resolution: "snapshot" as const };

test("append preserves existing references and their prompt identity through reordering", () => {
    const next = applyReferenceShelfSelection(nodes, edges, { targetId: video.id }, [uploaded]);
    const target = next.nodes.find((node) => node.id === video.id)!;
    const refs = buildNodeMentionReferences(target, next.nodes, next.connections);
    expect(refs.map((ref) => ref.sourceNodeId)).toEqual(["a", "b", undefined]);
    const spec = readNodeGenerationSpec(target)!;
    expect(spec.prompt).toBe("@[binding:node:a] 看向 @[binding:node:b]");
    const reordered = updateGenerationBindings(target, [...spec.referenceBindings].reverse());
    expect(readNodeGenerationSpec(reordered)!.prompt).toBe(spec.prompt);
});

test("replacement keeps the slot, removes its old edge, and never modifies source media", () => {
    const old = buildNodeMentionReferences(video, nodes, edges)[0];
    const next = applyReferenceShelfSelection(nodes, edges, { targetId: video.id, old }, [uploaded]);
    expect(next.nodes[0]).toBe(nodes[0]);
    expect(next.connections.map((edge) => edge.id)).toEqual(["b-v"]);
    const refs = buildNodeMentionReferences(next.nodes[2], next.nodes, next.connections);
    expect(refs).toHaveLength(2);
    expect(refs[0].storageKey).toBe("resource:new-image");
    expect(refs[0].sourceNodeId).toBeUndefined();
    expect(readNodeGenerationSpec(next.nodes[2])!.prompt).toBe("@[binding:node:a] 看向 @[binding:node:b]");
});

test("locked or removed targets reject changes", () => {
    expect(() => applyReferenceShelfSelection([], edges, { targetId: video.id }, [uploaded])).toThrow();
    expect(() => applyReferenceShelfSelection([{ ...video, metadata: { locked: true } }], [], { targetId: video.id }, [uploaded])).toThrow();
});

test("canvas selection adds a source edge and repeated selection does not duplicate it", () => {
    const next = applyReferenceShelfSelection(nodes, [], { targetId: video.id }, [bindingForNode(nodes[0], 0)!]);
    expect(next.connections).toHaveLength(1);
    expect(next.connections[0]).toMatchObject({ fromNodeId: "a", toNodeId: "video" });
    const repeated = applyReferenceShelfSelection(next.nodes, next.connections, { targetId: video.id }, [bindingForNode(nodes[0], 0)!]);
    expect(repeated.connections).toEqual(next.connections);
    expect(readNodeGenerationSpec(repeated.nodes[2])!.referenceBindings).toHaveLength(1);
});

test("canvas replacement rewires the source while preserving prompt identity and unrelated edges", () => {
    const allNodes = [...nodes, image("c")];
    const old = buildNodeMentionReferences(video, allNodes, edges)[0];
    const next = applyReferenceShelfSelection(allNodes, edges, { targetId: video.id, old }, [bindingForNode(allNodes[3], 0)!]);
    expect(next.connections.map(({ fromNodeId, toNodeId }) => [fromNodeId, toNodeId])).toEqual([
        ["b", "video"],
        ["c", "video"],
    ]);
    expect(readNodeGenerationSpec(next.nodes[2])!.prompt).toBe("@[binding:node:a] 看向 @[binding:node:b]");
    expect(buildNodeMentionReferences(next.nodes[2], next.nodes, next.connections)).toHaveLength(2);
});

test("canvas selection connects through the existing config receiver", () => {
    const allNodes = [...nodes, { ...image("config"), type: CanvasNodeType.Config }];
    const configEdge = { id: "v-config", fromNodeId: "video", toNodeId: "config" };
    const next = applyReferenceShelfSelection(allNodes, [configEdge], { targetId: video.id }, [bindingForNode(nodes[0], 0)!]);
    expect(next.connections[0]).toBe(configEdge);
    expect(next.connections[1]).toMatchObject({ fromNodeId: "a", toNodeId: "config" });
    const snapshot = applyReferenceShelfSelection(nodes, [], { targetId: video.id }, [uploaded]);
    expect(snapshot.connections).toEqual([]);
});
