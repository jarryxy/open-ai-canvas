import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode, type PointerEvent } from "react";
import { MousePointer2, Plus, Replace, X } from "lucide-react";
import { referencePickStatuses, type ReferencePickStatus } from "@/lib/canvas/reference-pick";
import type { ReferenceShelfRequest } from "@/lib/canvas/reference-shelf";
import type { CanvasConnection, CanvasNodeData } from "@/types/canvas";
import "./canvas-reference-pick-mode.css";

const PickContext = createContext<{ active: boolean; statuses: Map<string, ReferencePickStatus>; select: (id: string) => void }>({ active: false, statuses: new Map(), select: () => {} });
export const useCanvasReferencePick = () => useContext(PickContext);

export function CanvasReferencePickMode({
    request,
    nodes,
    connections,
    onSelect,
    onFinish,
    children,
}: {
    request: ReferenceShelfRequest | null;
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
    onSelect: (id: string) => void;
    onFinish: () => void;
    children: ReactNode;
}) {
    const statuses = useMemo(() => (request ? referencePickStatuses(nodes, connections, request) : new Map<string, ReferencePickStatus>()), [request, nodes, connections]);
    const [hover, setHover] = useState<{ id: string; x: number; y: number } | null>(null);
    const [count, setCount] = useState(0);
    const pressed = useRef<{ id: string; x: number; y: number } | null>(null);
    const consumeClick = useRef(false);
    const select = (id: string) => {
        if (statuses.get(id)?.selectable) {
            onSelect(id);
            setCount((value) => value + 1);
        }
    };
    useEffect(() => {
        setCount(0);
        setHover(null);
        pressed.current = null;
    }, [request]);
    useEffect(() => {
        if (request && !nodes.some((node) => node.id === request.targetId && !node.metadata?.locked)) onFinish();
    }, [nodes, request, onFinish]);
    useEffect(() => {
        if (!request) return;
        const key = (event: KeyboardEvent) => {
            if (event.key === "Escape") {
                event.preventDefault();
                event.stopImmediatePropagation();
                onFinish();
            } else if (!(event.target instanceof Element && event.target.closest('input,textarea,[contenteditable="true"]')) && ["Delete", "Backspace"].includes(event.key)) {
                event.preventDefault();
                event.stopImmediatePropagation();
            }
        };
        window.addEventListener("keydown", key, true);
        return () => window.removeEventListener("keydown", key, true);
    }, [request, onFinish]);
    const nodeId = (event: { target: EventTarget }) =>
        event.target instanceof Element ? event.target.closest<HTMLElement>("[data-node-id], [data-reference-pick-id]")?.getAttribute(event.target.closest("[data-node-id]") ? "data-node-id" : "data-reference-pick-id") : undefined;
    const move = (event: PointerEvent) => {
        if (!request) return;
        const id = nodeId(event);
        setHover(id ? { id, x: Math.min(event.clientX + 18, window.innerWidth - 220), y: Math.min(event.clientY + 16, window.innerHeight - 48) } : null);
        if (pressed.current && Math.hypot(event.clientX - pressed.current.x, event.clientY - pressed.current.y) > 5) pressed.current = null;
    };
    const status = hover && statuses.get(hover.id);
    return (
        <PickContext.Provider value={{ active: Boolean(request), statuses, select }}>
            <div
                className="contents"
                data-reference-picking={request ? "true" : undefined}
                onPointerDownCapture={(event) => {
                    consumeClick.current = false;
                    if (!request || event.button !== 0) return;
                    const id = nodeId(event);
                    if (!id) return;
                    event.preventDefault();
                    event.stopPropagation();
                    pressed.current = { id, x: event.clientX, y: event.clientY };
                }}
                onPointerMoveCapture={move}
                onPointerUpCapture={(event) => {
                    if (!request) return;
                    const press = pressed.current;
                    pressed.current = null;
                    const id = nodeId(event);
                    if (id) {
                        consumeClick.current = true;
                        event.preventDefault();
                        event.stopPropagation();
                    }
                    if (press && id === press.id && Math.hypot(event.clientX - press.x, event.clientY - press.y) <= 5) select(id);
                }}
                onPointerCancelCapture={() => {
                    pressed.current = null;
                }}
                onClickCapture={(event) => {
                    if (consumeClick.current) {
                        consumeClick.current = false;
                        event.preventDefault();
                        event.stopPropagation();
                        return;
                    }
                    if (request && nodeId(event)) {
                        event.preventDefault();
                        event.stopPropagation();
                        if (event.detail === 0) select(nodeId(event)!);
                    }
                }}
                onDoubleClickCapture={(event) => {
                    if (request && nodeId(event)) {
                        event.preventDefault();
                        event.stopPropagation();
                    }
                }}
                onContextMenuCapture={(event) => {
                    if (request && nodeId(event)) {
                        event.preventDefault();
                        event.stopPropagation();
                    }
                }}
            >
                {children}
                {request && (
                    <>
                        <div className="canvas-reference-pick-border" aria-hidden />
                        <div className="canvas-reference-pick-toolbar" data-canvas-no-zoom data-canvas-history role="status">
                            <MousePointer2 className="size-4" />
                            <span>{request.old ? `从画布选择 · 替换${request.old.label}` : "从画布选择"}</span>
                            {!request.old && count > 0 && <span>已添加 {count}</span>}
                            {!request.old && (
                                <button type="button" onClick={onFinish}>
                                    完成
                                </button>
                            )}
                            <button type="button" aria-label="退出画布选择" title="退出画布选择（Esc）" onClick={onFinish}>
                                <X className="size-4" />
                            </button>
                        </div>
                        {hover && status && (
                            <div className="canvas-reference-pick-cursor" style={{ left: hover.x, top: hover.y }}>
                                {status.selectable && <span className="canvas-reference-pick-icon">{request.old ? <Replace className="size-3" /> : <Plus className="size-3" />}</span>}
                                <span className="canvas-reference-pick-tip">{status.reason}</span>
                            </div>
                        )}
                    </>
                )}
            </div>
        </PickContext.Provider>
    );
}
