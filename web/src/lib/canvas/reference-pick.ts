import { buildNodeMentionReferences } from "./canvas-resource-references";
import type { ReferenceShelfRequest } from "./reference-shelf";
import type { CanvasConnection, CanvasNodeData } from "@/types/canvas";

export type ReferencePickStatus = { selectable: boolean; reason: string; target?: boolean };
export function referencePickStatuses(nodes: CanvasNodeData[], connections: CanvasConnection[], request: ReferenceShelfRequest) {
    const target = nodes.find((node) => node.id === request.targetId);
    const refs = target ? buildNodeMentionReferences(target, nodes, connections) : [];
    return new Map(
        nodes.map((node): [string, ReferencePickStatus] => {
            const existing = refs.find((ref) => ref.nodeId === node.id || ref.sourceNodeId === node.id || (node.metadata?.storageKey && ref.storageKey === node.metadata.storageKey));
            if (node.id === request.targetId) return [node.id, { selectable: false, reason: "正在为此节点选择参考", target: true }];
            if (existing) return [node.id, { selectable: false, reason: existing.id === request.old?.id ? "当前参考图片" : "此参考素材已添加" }];
            if (node.type !== "image") return [node.id, { selectable: false, reason: "仅支持选择图片节点" }];
            if (!node.metadata?.storageKey || node.metadata.status === "loading" || node.metadata.status === "error") return [node.id, { selectable: false, reason: "图片资源尚未就绪" }];
            return [node.id, { selectable: true, reason: request.old ? "替换参考图片" : "从画布选择" }];
        }),
    );
}
