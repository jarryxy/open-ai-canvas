export type ReferencePickSource = "upload" | "asset" | "canvas";
export const CANVAS_REFERENCE_DRAG = "application/x-canvas-reference";

export function readReferenceDrag(value: string): { targetNodeId: string; referenceId: string } | undefined {
    try {
        const data = JSON.parse(value);
        if (typeof data.targetNodeId === "string" && typeof data.referenceId === "string") return data;
    } catch {
        // 外部拖放不属于引用协议。
    }
}
