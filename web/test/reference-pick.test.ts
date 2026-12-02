import { expect, test } from "bun:test";
import { referencePickStatuses } from "../src/lib/canvas/reference-pick";
import { applyReferenceShelfSelection } from "../src/lib/canvas/reference-shelf";
import { CanvasNodeType, type CanvasNodeData } from "../src/types/canvas";

const picture = (id: string, resource = id): CanvasNodeData => ({ id, type: CanvasNodeType.Image, title: id, position: { x: 0, y: 0 }, width: 100, height: 100, metadata: { storageKey: `resource:${resource}` } });
const target: CanvasNodeData = { ...picture("target"), type: CanvasNodeType.Video };

test("rejects target, non-images and unfinished images while preserving ready candidates", () => {
    const nodes = [target, picture("ready"), { ...picture("loading"), metadata: { status: "loading" as const } }, { ...picture("empty"), metadata: {} }];
    const states = referencePickStatuses(nodes, [], { targetId: target.id });
    expect(states.get("target")).toMatchObject({ selectable: false, target: true });
    expect(states.get("ready")?.selectable).toBe(true);
    expect(states.get("loading")?.selectable).toBe(false);
    expect(states.get("empty")?.selectable).toBe(false);
});

test("a resource snapshot also disables a canvas node with the same image", () => {
    const initial = [target, picture("source", "same"), picture("available")];
    const next = applyReferenceShelfSelection(initial, [], { targetId: target.id }, [{ id: "slot", resourceId: "same", resolution: "snapshot", mediaType: "image", role: "reference", order: 0 }]);
    const states = referencePickStatuses(next.nodes, [], { targetId: target.id });
    expect(states.get("source")).toEqual({ selectable: false, reason: "此参考素材已添加" });
    expect(states.get("available")?.selectable).toBe(true);
    const old = { id: "binding:slot", nodeId: "binding:slot", kind: "image" as const, label: "图片1", title: "same", active: true };
    expect(referencePickStatuses(next.nodes, [], { targetId: target.id, old }).get("source")?.reason).toBe("当前参考图片");
});
