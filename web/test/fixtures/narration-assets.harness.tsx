import { afterAll, expect, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationAsset, NarrationDetail, NarrationAssetView } from "../../src/services/api/narration";
const dom = new Window({ url: "http://localhost/narration/p/episodes/e" });
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    localStorage: dom.localStorage,
    HTMLElement: dom.HTMLElement,
    HTMLBodyElement: dom.HTMLBodyElement,
    HTMLHtmlElement: dom.HTMLHtmlElement,
    Element: dom.Element,
    Node: dom.Node,
    SVGElement: dom.SVGElement,
    ResizeObserver: dom.ResizeObserver,
    ShadowRoot: dom.ShadowRoot,
    Event: dom.Event,
    MouseEvent: dom.MouseEvent,
    CustomEvent: dom.CustomEvent,
    getComputedStyle: dom.getComputedStyle.bind(dom),
    IS_REACT_ACT_ENVIRONMENT: true,
}))
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { App, ConfigProvider } = await import("antd");
const { default: NarrationAssets } = await import("../../src/pages/narration/narration-assets");
const base: NarrationAssetView = { id: "a", kind: "character", name: "主角", description: "青年", imagePrompt: "正面", version: 1, resourceId: "image", status: "ready", episodeId: "e", usage: [], category: "人物" };
const look: NarrationAssetView = { ...base, id: "look", name: "礼服造型", parentId: "a", resourceId: undefined, status: "draft" };
const prop: NarrationAssetView = { ...base, id: "prop", kind: "prop", name: "剑", category: "兵器" };
let assets = [base, look, prop];
const detail = { episode: { id: "e", projectId: "p", revision: 1 }, assets, tasks: [], shots: [], cut: {}, cues: [], warnings: [], needsReview: false, stateHash: "hash" } as unknown as NarrationDetail;
const host = dom.document.createElement("div");
dom.document.body.append(host);
const root = createRoot(host as unknown as HTMLElement);
const saved: NarrationAsset[] = [];
const created: string[] = [];
const locked: boolean[] = [];
const library: string[] = [];
const render = () => (
    <ConfigProvider>
        <App>
            <NarrationAssets
                detail={{ ...detail, assets }}
                assets={assets}
                busy={false}
                canGenerate
                imageModelControl={(a) => <span>{a.kind}模型</span>}
                characterRatio="3:4"
                onSave={async (a) => {
                    saved.push(a);
                }}
                onUpload={async () => {}}
                onGenerate={async () => {}}
                onCreate={(kind, parent) => created.push(`${kind}:${parent || ""}`)}
                onLock={async (_, value) => {
                    locked.push(value);
                }}
                onLibrary={(a) => library.push(a.id)}
                onRebuildPrompt={async () => "编排后的参考图提示词"}
            />
        </App>
    </ConfigProvider>
);
async function flush() {
    await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20));
    });
}
async function click(text: string) {
    const button = [...host.querySelectorAll("button")].find((b) => b.textContent?.trim() === text || b.getAttribute("aria-label") === text);
    expect(button, text).toBeDefined();
    await act(async () => button!.click());
    await flush();
}
afterAll(async () => {
    await act(async () => root.unmount());
    await dom.happyDOM.close();
});
test("real asset component uses category tabs, look hierarchy, ratios, locking and mutation controls", async () => {
    await act(async () => root.render(render()));
    await flush();
    expect(host.querySelectorAll(".narration-assets-card")).toHaveLength(1);
    expect(host.querySelector(".drama-cast-card-media")?.getAttribute("style")).toContain("3 / 4");
    expect([...host.querySelectorAll('[role="tab"]')].map((node) => node.textContent?.replace(/\d/g, ""))).toEqual(["角色", "造型", "道具", "场景"]);
    expect(host.querySelector(".drama-view.drama-cast-layout")).not.toBeNull();
    await click("添加造型");
    expect(created).toEqual(["look:a"]);
    await click("切换到礼服造型");
    expect((host.querySelector('[aria-label="资产名称"]') as unknown as HTMLInputElement).value).toBe("礼服造型");
    expect(host.querySelector('.narration-assets-card[aria-current="true"]')).not.toBeNull();
    await click("切换到基础造型");
    const toggle = host.querySelector('[role="switch"]')!;
    await act(async () => (toggle as unknown as HTMLButtonElement).click());
    await flush();
    expect(locked).toEqual([true]);
    assets = [{ ...base, locked: true, version: 2 }, look, prop];
    await act(async () => root.render(render()));
    await flush();
    const generate = [...host.querySelectorAll("button")].find((b) => b.textContent?.trim() === "重新生成");
    expect(generate?.disabled).toBe(true);
    await click("从素材库选择");
    expect(library).toEqual(["a"]);
    expect([...host.querySelectorAll("button")].find((b) => b.textContent?.trim() === "上传形象图")?.disabled).toBe(false);
    const tab = [...host.querySelectorAll('[role="tab"]')].find((b) => b.textContent?.startsWith("道具"));
    await act(async () => (tab as unknown as HTMLButtonElement).click());
    await flush();
    expect(host.querySelectorAll(".narration-assets-card")).toHaveLength(1);
    expect(host.querySelector(".drama-cast-card-body")?.textContent).toContain("剑");
    expect(host.querySelector(".drama-cast-card-media")?.getAttribute("style")).toContain("16 / 9");
    await click("新增设定");
    expect(created.at(-1)).toBe("prop:");
    await click("重新编排提示词");
    expect((host.querySelector('[aria-label="参考图提示词"]') as unknown as HTMLTextAreaElement).value).toBe("编排后的参考图提示词");
    expect(saved).toHaveLength(0);
    await click("保存设定");
    expect(saved.at(-1)?.imagePrompt).toBe("编排后的参考图提示词");
});
