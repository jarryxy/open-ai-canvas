import { expect, test } from "bun:test";
import { Window } from "happy-dom";
import type { CanvasHistorySnapshot } from "../../src/pages/canvas/use-canvas-history";
import type { Dispatch, SetStateAction } from "react";

const dom = new Window({ url: "http://localhost" });
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    HTMLInputElement: dom.HTMLInputElement,
    HTMLTextAreaElement: dom.HTMLTextAreaElement,
    HTMLSelectElement: dom.HTMLSelectElement,
    Element: dom.Element,
    Node: dom.Node,
    IS_REACT_ACT_ENVIRONMENT: true,
}))
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
const { act, useLayoutEffect, useState } = await import("react");
const { createRoot } = await import("react-dom/client");
const { useCanvasHistory } = await import("../../src/pages/canvas/use-canvas-history");
const { useCanvasKeyboard } = await import("../../src/pages/canvas/use-canvas-keyboard");
const { canvasAppearanceForTheme } = await import("../../src/lib/canvas/canvas-appearance");
const { applyReferenceShelfSelection } = await import("../../src/lib/canvas/reference-shelf");
const { bindingForNode, readNodeGenerationSpec } = await import("../../src/lib/canvas/generation-contract");
const { buildNodeMentionReferences } = await import("../../src/lib/canvas/canvas-resource-references");
const { CanvasNodeType } = await import("../../src/types/canvas");

test("references, prompt and edges undo atomically, including pending edits and focused controls", async () => {
    const image = (id: string) => ({ id, type: CanvasNodeType.Image, title: id, position: { x: 0, y: 0 }, width: 100, height: 100, metadata: { storageKey: `resource:${id}` } });
    const initial: CanvasHistorySnapshot = {
        nodes: [image("a"), image("b"), { ...image("v"), type: CanvasNodeType.Video, metadata: { prompt: "看向远方" } }],
        connections: [],
        chatSessions: [],
        activeChatId: null,
        canvasAppearance: canvasAppearanceForTheme("dark"),
        backgroundMode: "dots",
        showImageInfo: false,
    };
    let state = initial;
    let setState: Dispatch<SetStateAction<CanvasHistorySnapshot>>;
    let history: ReturnType<typeof useCanvasHistory>;
    const noop = () => {};
    function Harness() {
        [state, setState] = useState(initial);
        const setter =
            <K extends keyof CanvasHistorySnapshot>(key: K): Dispatch<SetStateAction<CanvasHistorySnapshot[K]>> =>
            (value) =>
                setState((current) => ({ ...current, [key]: typeof value === "function" ? (value as (old: CanvasHistorySnapshot[K]) => CanvasHistorySnapshot[K])(current[key]) : value }));
        history = useCanvasHistory({
            ...state,
            projectLoaded: true,
            setNodes: setter("nodes"),
            setConnections: setter("connections"),
            setChatSessions: setter("chatSessions"),
            setActiveChatId: setter("activeChatId"),
            applyCanvasAppearance: setter("canvasAppearance"),
            setBackgroundMode: setter("backgroundMode"),
            setShowImageInfo: setter("showImageInfo"),
            setSelectedNodeIds: noop,
            setSelectedConnectionId: noop,
            setContextMenu: noop,
        });
        useLayoutEffect(() => history.resetHistory(initial), []);
        useCanvasKeyboard({
            nodesRef: { current: state.nodes },
            selectedNodeIdsRef: { current: new Set() },
            selectedConnectionId: null,
            setSelectedNodeIds: noop,
            setSelectedConnectionId: noop,
            setContextMenu: noop,
            setShortcutRequestNonce: noop,
            setInfoNodeId: noop,
            setCropNodeId: noop,
            setRegionEditNodeId: noop,
            setAnnotationNodeId: noop,
            saveCanvasProject: noop,
            zoomToActualSize: noop,
            fitCanvasContent: noop,
            fitCanvasSelection: noop,
            undoCanvas: history.undoCanvas,
            redoCanvas: history.redoCanvas,
            cancelSelectionBox: noop,
            copySelectedNodes: noop,
            pasteCopiedNodes: () => false,
            restoreCopiedNodesFromText: () => false,
            shouldPreferCopiedNodes: () => false,
            pasteSystemClipboard: () => false,
            deleteNodes: noop,
            deleteConnection: noop,
            deselectCanvas: noop,
            zoomCanvasIn: noop,
            zoomCanvasOut: noop,
            focusMode: false,
            exitFocusMode: noop,
            toggleFocusMode: noop,
            onOpenSearch: noop,
            beginBatchConnection: noop,
        });
        return (
            <>
                <div data-canvas-history data-canvas-no-zoom>
                    <div contentEditable suppressContentEditableWarning data-editor />
                    <button>完成</button>
                </div>
                <textarea data-unrelated />
            </>
        );
    }
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () => root.render(<Harness />));
    const change = async (next: CanvasHistorySnapshot) => act(async () => setState(next));
    const undo = async () => act(async () => history.undoCanvas());
    const redo = async () => act(async () => history.redoCanvas());
    const pick = async (id: string, replace = false) => {
        const old = replace ? buildNodeMentionReferences(state.nodes[2], state.nodes, state.connections)[0] : undefined;
        await change({
            ...state,
            ...applyReferenceShelfSelection(state.nodes, state.connections, { targetId: "v", old }, [
                bindingForNode(
                    state.nodes.find((node) => node.id === id)!,
                    0,
                )!,
            ]),
        });
    };
    const key = async (selector: string, key: string, options = {}) => {
        const event = new dom.KeyboardEvent("keydown", { bubbles: true, cancelable: true, metaKey: true, key, ...options });
        await act(async () => host.querySelector(selector)!.dispatchEvent(event));
        return event.defaultPrevented;
    };
    try {
        await pick("a");
        const first = state;
        expect(history.historyState.canUndo).toBe(true);
        await pick("b");
        const second = state;
        expect(state.connections).toHaveLength(2);
        await undo();
        expect(state).toEqual(first);
        await undo();
        expect(state).toEqual(initial);
        await redo();
        await redo();
        expect(state).toEqual(second);
        await undo();

        // 普通输入尚未经过 180ms，插入引用仍必须单独成一步。
        await change({ ...state, nodes: state.nodes.map((node) => (node.id === "v" ? { ...node, metadata: { ...node.metadata, generationSpec: { ...readNodeGenerationSpec(node)!, prompt: "新的描述" } } } : node)) });
        const typed = state;
        await change({ ...state, nodes: state.nodes.map((node) => (node.id === "v" ? { ...node, metadata: { ...node.metadata, generationSpec: { ...readNodeGenerationSpec(node)!, prompt: "新的描述 @[binding:node:a]" } } } : node)) });
        const mentioned = state;
        expect(await key("[data-editor]", "z")).toBe(true);
        expect(state).toEqual(typed);
        expect(await key("[data-editor]", "z", { shiftKey: true })).toBe(true);
        expect(state).toEqual(mentioned);
        await pick("b", true);
        const replaced = state;
        expect(state.connections.map((edge) => edge.fromNodeId)).toEqual(["b"]);
        await key("button", "z");
        expect(state).toEqual(mentioned);
        await key("button", "y", { metaKey: false, ctrlKey: true });
        expect(state).toEqual(replaced);
        expect(await key("[data-unrelated]", "z")).toBe(false);
        expect(state).toEqual(replaced);
        expect(await key("[data-editor]", "z", { isComposing: true })).toBe(false);
        await undo();
        await change({ ...state, showImageInfo: true });
        const newEdit = state;
        await redo();
        expect(state).toEqual(newEdit);
        expect(history.historyState.canRedo).toBe(false);
        await undo();
        expect(state).toEqual(mentioned);
        await redo();
        expect(state).toEqual(newEdit);
        // 超过旧防抖窗口后不能冒出重复历史或丢失重做。
        await act(async () => new Promise((resolve) => setTimeout(resolve, 220)));
        await undo();
        expect(state).toEqual(mentioned);
    } finally {
        await act(async () => root.unmount());
        host.remove();
        dom.happyDOM.abort();
    }
});
