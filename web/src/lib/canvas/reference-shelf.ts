import { nanoid } from "nanoid";
import { bindingForNode, readNodeGenerationSpec, type ReferenceBinding } from "./generation-contract";
import { bindingInputId, updateGenerationBindings } from "./generation-reference-bindings";
import { buildNodeMentionReferences, replaceCanvasReferenceMentions, type CanvasResourceReference } from "./canvas-resource-references";
import type { CanvasConnection, CanvasNodeData } from "@/types/canvas";
export type ReferenceShelfRequest = { targetId: string; old?: CanvasResourceReference };
export function applyReferenceShelfSelection(nodes: CanvasNodeData[], connections: CanvasConnection[], request: ReferenceShelfRequest, additions: ReferenceBinding[]) {
    const target = nodes.find((node) => node.id === request.targetId);
    if (!target || target.metadata?.locked) throw new Error("目标节点不可编辑");
    const spec = readNodeGenerationSpec(target);
    if (!spec) throw new Error("当前节点不支持参考图片");
    // 将仍由连线提供的输入纳入同一绑定顺序，避免新参考插到旧参考之前。
    const refs = buildNodeMentionReferences(target, nodes, connections);
    const bindings = [...spec.referenceBindings].sort((a, b) => a.order - b.order);
    for (const ref of refs) {
        if (ref.nodeId.startsWith("binding:")) continue;
        const source = nodes.find((node) => node.id === ref.nodeId);
        const binding = source && bindingForNode(source, bindings.length);
        if (binding && !bindings.some((item) => item.nodeId === source.id)) bindings.push(binding);
    }
    let prompt = spec.prompt;
    for (const ref of refs) {
        if (ref.nodeId.startsWith("binding:")) continue;
        const binding = bindings.find((item) => item.nodeId === ref.nodeId);
        if (binding) prompt = replaceCanvasReferenceMentions(prompt, ref, `@[binding:${binding.id}]`, ref.title);
    }
    const normalizedTarget = { ...target, metadata: { ...target.metadata, generationSpec: { ...spec, prompt } } };
    const index = request.old ? bindings.findIndex((binding) => bindingInputId(binding.id) === request.old?.nodeId || binding.nodeId === request.old?.nodeId) : -1;
    if (request.old && index < 0) throw new Error("原参考已变化，请重新选择");
    const previousSourceId = index >= 0 ? bindings[index].nodeId : undefined;
    if (!additions.length) return { nodes, connections };
    if (index >= 0) bindings[index] = { ...additions[0], id: bindings[index].id, role: bindings[index].role, order: index };
    else bindings.push(...additions.filter((item) => !item.nodeId || !bindings.some((existing) => existing.nodeId === item.nodeId)));
    const next = updateGenerationBindings(normalizedTarget, bindings);
    const configId = connections.find((edge) => edge.fromNodeId === target.id && nodes.some((node) => node.id === edge.toNodeId && node.type === "config"))?.toNodeId;
    if (previousSourceId) {
        connections = connections.filter((edge) => !(edge.fromNodeId === previousSourceId && (edge.toNodeId === target.id || edge.toNodeId === configId)));
    }
    for (const binding of index >= 0 ? [bindings[index]] : additions) {
        if (!binding.nodeId || !nodes.some((node) => node.id === binding.nodeId)) continue;
        if (connections.some((edge) => edge.fromNodeId === binding.nodeId && (edge.toNodeId === target.id || edge.toNodeId === configId))) continue;
        connections = [...connections, { id: nanoid(), fromNodeId: binding.nodeId, toNodeId: configId || target.id }];
    }
    nodes = nodes.map((node) => (node.id === target.id ? next : node));
    return { nodes, connections };
}
