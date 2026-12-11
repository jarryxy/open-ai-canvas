import { afterAll, expect, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationAsset, NarrationDetail, NarrationAssetView } from "../../src/services/api/narration";
import { narrationAssetEditingBlocked } from "../../src/lib/narration/asset-status";
import { narrationImageGenerationBlocked } from "../../src/lib/narration/task-conflicts";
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
const generated: string[] = [];
const render = (key = "default") => (
    <ConfigProvider>
        <App>
            <NarrationAssets
                key={key}
                detail={{ ...detail, assets }}
                assets={assets}
                busy={narrationAssetEditingBlocked(detail)}
                generationBlocked={(asset) => narrationImageGenerationBlocked(detail, asset.id)}
                canGenerate
                imageModelControl={(a) => <span>{a.kind}模型</span>}
                characterRatio="3:4"
                onSave={async (a) => {
                    saved.push(a);
                }}
                onUpload={async () => {}}
                onGenerate={async (a) => {
                    generated.push(a.id);
                }}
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
    const button = [...dom.document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text || b.getAttribute("aria-label") === text);
    expect(button, text).toBeDefined();
    await act(async () => button!.click());
    await flush();
}
afterAll(async () => {
    await act(async () => root.unmount());
    await dom.happyDOM.close();
});
test("generating and applying one asset allows switching, editing and generating another", async () => {
    const button = (text: string) => [...dom.document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!;
    for (const status of ["busy", "pending"] as const) {
        assets = [{ ...base, status }, look, { ...prop }];
        detail.tasks = [{ kind: "image", targetId: base.id, revision: 1, applied: false, task: { status: status === "busy" ? "running" : "succeeded" } }] as NarrationDetail["tasks"];
        await act(async () => root.render(render("concurrency")));
        await flush();
        if (dom.document.querySelector(".drama-cast-modal-shell")) await click("关闭设定弹窗");
        await click("角色1");
        await click("编辑主角");
        expect((dom.document.querySelector('[aria-label="资产名称"]') as unknown as HTMLInputElement).disabled).toBe(true);
        for (const text of ["重新生成", "上传形象图", "从素材库选择"]) expect(button(text).disabled).toBe(true);
        await click("关闭设定弹窗");
        await click("道具1");
        await click("编辑剑");
        expect((dom.document.querySelector('[aria-label="资产名称"]') as unknown as HTMLInputElement).disabled).toBe(false);
        for (const text of ["重新生成", "上传形象图", "从素材库选择"]) expect(button(text).disabled).toBe(false);
        await click("重新编排提示词");
        expect(button("保存设定").disabled).toBe(false);
        await click("角色1");
        expect((dom.document.querySelector('[aria-label="资产名称"]') as unknown as HTMLInputElement).value).toBe("剑");
        await click("保存设定");
        expect(saved.at(-1)?.id).toBe(prop.id);
        await click("重新生成");
        const confirm = [...dom.document.querySelectorAll(".ant-popconfirm button")].find((b) => /OK|确/.test(b.textContent || ""));
        expect(confirm).toBeDefined();
        await act(async () => (confirm as unknown as HTMLButtonElement).click());
        await flush();
        expect(generated.at(-1)).toBe(prop.id);
    }
    assets = [base, look, prop];
    detail.tasks = [];
    saved.length = 0;
});
test("无关视频任务不锁参考图生成，引用该资产的视频仍保护生成和保存", async () => {
    assets = [base, look, prop];
    detail.shots = [{ id: "other", assetIds: ["unrelated"] }] as NarrationDetail["shots"];
    detail.tasks = [{ kind: "video", targetId: "other", revision: 1, applied: false, task: { status: "running" } }] as NarrationDetail["tasks"];
    await act(async () => root.render(render("video-conflicts")));
    await flush();
    await click("编辑主角");
    const button = (text: string) => [...dom.document.querySelectorAll("button")].find((node) => node.textContent?.trim() === text)!;
    expect(button("重新生成").disabled).toBe(false);
    expect(button("上传形象图").disabled).toBe(true);
    detail.shots = [{ id: "other", assetIds: [base.id] }] as NarrationDetail["shots"];
    await act(async () => root.render(render("video-conflicts")));
    await flush();
    expect(button("重新生成").disabled).toBe(true);
    detail.tasks = [];
    detail.shots = [];
});

test("分镜拆分时可以提交角色出图，同一角色有任务后禁用出图", async () => {
    assets = [base, look, prop];
    detail.tasks = [{ kind: "plan", revision: 1, applied: false, task: { status: "running" } }] as NarrationDetail["tasks"];
    await act(async () => root.render(render("plan-image")));
    await flush();
    await click("编辑主角");
    await click("重新生成");
    const confirm = [...dom.document.querySelectorAll(".ant-popconfirm button")].find((b) => /OK|确/.test(b.textContent || ""));
    expect(confirm).toBeDefined();
    await act(async () => (confirm as unknown as HTMLButtonElement).click());
    await flush();
    expect(generated.at(-1)).toBe(base.id);
    assets = [{ ...base, status: "busy" }, look, prop];
    await act(async () => root.render(render("plan-image")));
    await flush();
    expect([...dom.document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "重新生成")?.disabled).toBe(true);
    assets = [base, look, prop];
    detail.tasks = [];
});

test("real asset component uses category tabs, look hierarchy, ratios, locking and mutation controls", async () => {
    await act(async () => root.render(render()));
    await flush();
    expect(host.querySelectorAll(".narration-assets-card")).toHaveLength(1);
    expect(host.querySelector(".drama-cast-card-media")?.getAttribute("style")).toContain("3 / 4");
    expect([...host.querySelectorAll('[role="tab"]')].map((node) => node.textContent?.replace(/\d/g, ""))).toEqual(["角色", "造型", "道具", "场景"]);
    expect(host.querySelector(".drama-view.drama-cast-layout")).not.toBeNull();
    expect(dom.document.querySelector(".drama-cast-modal-shell")).toBeNull();
    await click("编辑主角");
    expect(dom.document.querySelector(".drama-cast-modal-media")).not.toBeNull();
    await click("添加造型");
    expect(created).toEqual(["look:a"]);
    await click("关闭设定弹窗");
    await click("切换到礼服造型");
    expect((dom.document.querySelector('[aria-label="资产名称"]') as unknown as HTMLInputElement).value).toBe("礼服造型");
    expect(host.querySelector('.narration-assets-card[aria-current="true"]')).not.toBeNull();
    await click("关闭设定弹窗");
    await click("角色1");
    await click("切换到基础造型");
    const toggle = dom.document.querySelector('[role="switch"]')!;
    await act(async () => (toggle as unknown as HTMLButtonElement).click());
    await flush();
    expect(locked).toEqual([true]);
    assets = [{ ...base, locked: true, version: 2 }, look, prop];
    await act(async () => root.render(render()));
    await flush();
    const generate = [...dom.document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "重新生成");
    expect(generate?.disabled).toBe(true);
    await click("从素材库选择");
    expect(library).toEqual(["a"]);
    expect([...dom.document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "上传形象图")?.disabled).toBe(false);
    await click("关闭设定弹窗");
    const tab = [...host.querySelectorAll('[role="tab"]')].find((b) => b.textContent?.startsWith("道具"));
    await act(async () => (tab as unknown as HTMLButtonElement).click());
    await flush();
    expect(host.querySelectorAll(".narration-assets-card")).toHaveLength(1);
    expect(host.querySelector(".drama-cast-card-body")?.textContent).toContain("剑");
    expect(host.querySelector(".drama-cast-card-media")?.getAttribute("style")).toContain("16 / 9");
    await click("新增设定");
    expect(created.at(-1)).toBe("prop:");
    await click("编辑剑");
    await click("重新编排提示词");
    expect((dom.document.querySelector('[aria-label="参考图提示词"]') as unknown as HTMLTextAreaElement).value).toBe("编排后的参考图提示词");
    expect(saved).toHaveLength(0);
    await click("保存设定");
    expect(saved.at(-1)?.imagePrompt).toBe("编排后的参考图提示词");
});
