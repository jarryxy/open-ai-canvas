import { expect, test } from "bun:test";
import { Window } from "happy-dom";
const dom = new Window({ url: "http://localhost" });
for (const [key, value] of Object.entries({ window: dom, document: dom.document, navigator: dom.navigator, localStorage: dom.localStorage, HTMLElement: dom.HTMLElement, Element: dom.Element, Node: dom.Node, IS_REACT_ACT_ENVIRONMENT: true }))
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
const { act, useState } = await import("react");
const { createRoot } = await import("react-dom/client");
const { CanvasReferencePickMode } = await import("@/components/canvas/canvas-reference-pick-mode");
const { CanvasNodeType } = await import("@/types/canvas");

test("replacement consumes its trailing click after leaving pick mode", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    let selected = 0;
    let normalClicks = 0;
    const base = { title: "test", position: { x: 0, y: 0 }, width: 100, height: 100 };
    const nodes = [
        { ...base, id: "target", type: CanvasNodeType.Video },
        { ...base, id: "source", type: CanvasNodeType.Image, metadata: { storageKey: "resource:ready" } },
    ];
    function Harness() {
        const [active, setActive] = useState(true);
        return (
            <CanvasReferencePickMode
                request={active ? { targetId: "target" } : null}
                nodes={nodes}
                connections={[]}
                onFinish={() => setActive(false)}
                onSelect={() => {
                    selected++;
                    setActive(false);
                }}
            >
                <button data-node-id="source" onClick={() => normalClicks++}>
                    source
                </button>
            </CanvasReferencePickMode>
        );
    }
    await act(async () => root.render(<Harness />));
    const button = host.querySelector('[data-node-id="source"]')!;
    await act(async () => {
        button.dispatchEvent(new dom.PointerEvent("pointerdown", { bubbles: true, button: 0, clientX: 10, clientY: 10 }));
    });
    await act(async () => {
        button.dispatchEvent(new dom.PointerEvent("pointerup", { bubbles: true, button: 0, clientX: 10, clientY: 10 }));
    });
    await act(async () => {
        button.dispatchEvent(new dom.MouseEvent("click", { bubbles: true, detail: 1 }));
    });
    expect(selected).toBe(1);
    expect(normalClicks).toBe(0);
    expect(host.textContent).not.toContain("从画布选择");
    await act(async () => root.unmount());
    dom.happyDOM.abort();
});
