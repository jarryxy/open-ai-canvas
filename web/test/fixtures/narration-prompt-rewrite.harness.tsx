import { expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationDetail, NarrationShot, NarrationVideoPreparation } from "@/services/api/narration";

const dom = new Window({ url: "http://localhost/narration" });
Object.assign(globalThis, {
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    HTMLElement: dom.HTMLElement,
    HTMLBodyElement: dom.HTMLBodyElement,
    HTMLHtmlElement: dom.HTMLHtmlElement,
    Element: dom.Element,
    Node: dom.Node,
    SVGElement: dom.SVGElement,
    ShadowRoot: dom.ShadowRoot,
    Event: dom.Event,
    MouseEvent: dom.MouseEvent,
    ResizeObserver: dom.ResizeObserver,
    getComputedStyle: dom.getComputedStyle.bind(dom),
    IS_REACT_ACT_ENVIRONMENT: true,
});
const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { NarrationPromptRewrite } = await import("@/pages/narration/narration-prompt-rewrite");
const service = await import("@/services/narration-prompt-rewrite");

test("运行任务锁住保存时仍可生成和继续修改；过期、保存中及失败保护保留", async () => {
    const upstream = spyOn(service, "rewriteNarrationPrompt").mockResolvedValue("候选提示词");
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const shot = { id: "shot", videoPrompt: "原始提示词" } as NarrationShot;
    let detail = { stateHash: "initial" } as NarrationDetail;
    const prepared = { references: [], config: {} } as NarrationVideoPreparation;
    let applyDisabled = true;
    let saves = 0;
    let rejectSave: (error: Error) => void = () => {};
    const render = () =>
        root.render(
            <NarrationPromptRewrite
                detail={detail}
                shot={shot}
                prepared={prepared}
                model={{ logicalModelId: "text" }}
                applyDisabled={applyDisabled}
                onApply={() => {
                    saves++;
                    return new Promise<void>((_, reject) => {
                        rejectSave = reject;
                    });
                }}
            />,
        );
    const button = (label: string) => {
        const value = [...host.querySelectorAll<HTMLButtonElement>("button")].find((item) => item.textContent?.includes(label));
        expect(value).toBeDefined();
        return value!;
    };
    const click = async (label: string) => {
        await act(async () => button(label).click());
    };
    try {
        await act(async () => render());
        expect(button("生成修改候选").disabled).toBe(true);
        await act(async () => {
            const field = host.querySelector<HTMLTextAreaElement>('[aria-label="提示词修改要求"]')!;
            Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(field, "调整镜头");
            field.dispatchEvent(new dom.Event("input", { bubbles: true }));
        });
        expect(button("生成修改候选").disabled).toBe(false);
        await click("生成修改候选");
        expect(upstream).toHaveBeenCalledTimes(1);
        expect(button("采用这版提示词").disabled).toBe(true);
        await click("采用这版提示词");
        expect(saves).toBe(0);
        await click("按新要求继续修改");
        expect(upstream).toHaveBeenCalledTimes(2);
        expect(upstream.mock.calls[1][0].prompt).toBe("候选提示词");
        applyDisabled = false;
        await act(async () => render());
        expect(button("采用这版提示词").disabled).toBe(false);
        detail = { ...detail, stateHash: "changed" };
        await act(async () => render());
        expect(button("采用这版提示词").disabled).toBe(true);
        await click("生成修改候选");
        expect(upstream.mock.calls[2][0].prompt).toBe("原始提示词");
        await click("采用这版提示词");
        expect(saves).toBe(1);
        expect(button("按新要求继续修改").disabled).toBe(true);
        expect(button("采用这版提示词").disabled).toBe(true);
        await act(async () => rejectSave(new Error("状态已变化，请刷新")));
        expect(host.querySelector('[role="alert"]')?.textContent).toContain("状态已变化");
        expect(host.querySelector<HTMLTextAreaElement>('[aria-label="AI 修改候选"]')?.value).toBe("候选提示词");
        expect(button("按新要求继续修改").disabled).toBe(false);
    } finally {
        await act(async () => root.unmount());
        host.remove();
        upstream.mockRestore();
    }
});
