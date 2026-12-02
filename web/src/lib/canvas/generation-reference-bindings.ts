import type { CanvasNodeData } from "@/types/canvas";
import { readNodeGenerationSpec, generationSpecMetadata, type ReferenceBinding } from "./generation-contract";

// This is an input identity, not a canvas node. Keep it stable across reordering.
export const bindingInputId = (id: string) => `binding:${id}`;

export function resolvedGenerationBindings(node: CanvasNodeData | undefined, nodes: CanvasNodeData[]) {
    if (!node) return [];
    return [...(readNodeGenerationSpec(node)?.referenceBindings || [])]
        .sort((a, b) => a.order - b.order)
        .map((binding) => {
            const source = nodes.find((item) => item.id === binding.nodeId);
            const resourceId = binding.nodeId && binding.resolution === "latest" ? source?.metadata?.storageKey?.replace(/^resource:/, "") : binding.resourceId;
            return { binding, resourceId, source, inputId: bindingInputId(binding.id) };
        });
}

export function updateGenerationBindings(node: CanvasNodeData, bindings: ReferenceBinding[]): CanvasNodeData {
    const spec = readNodeGenerationSpec(node);
    if (!spec) return node;
    const images = [...spec.referenceBindings].sort((a, b) => a.order - b.order).filter((binding) => binding.mediaType === "image" && binding.role !== "mask");
    const prompt = spec.prompt.replace(/@图片(\d+)(?!\d)/g, (token, index) => (images[Number(index) - 1] ? `@[binding:${images[Number(index) - 1].id}]` : token));
    return { ...node, metadata: { ...node.metadata, ...generationSpecMetadata({ ...spec, prompt, referenceBindings: bindings.map((binding, order) => ({ ...binding, order })) }) } };
}

export function removeGenerationBinding(node: CanvasNodeData, id: string): CanvasNodeData {
    const spec = readNodeGenerationSpec(node);
    if (!spec) return node;
    const binding = spec.referenceBindings.find((item) => bindingInputId(item.id) === id);
    if (!binding) return node;
    const next = updateGenerationBindings(
        node,
        spec.referenceBindings.filter((item) => item !== binding).sort((a, b) => a.order - b.order),
    );
    const prompt = readNodeGenerationSpec(next)!.prompt.split(`@[binding:${binding.id}]`).join("");
    return {
        ...next,
        metadata: {
            ...next.metadata,
            ...(node.metadata?.videoStartFrameNodeId === id ? { videoStartFrameNodeId: undefined } : {}),
            ...(node.metadata?.videoEndFrameNodeId === id ? { videoEndFrameNodeId: undefined } : {}),
            ...generationSpecMetadata({ ...readNodeGenerationSpec(next)!, prompt }),
        },
    };
}
