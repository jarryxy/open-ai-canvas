import { afterAll, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationAsset, NarrationDetail, NarrationAssetView, NarrationProject } from "../../src/services/api/narration";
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
        const generation = button(status === "busy" ? "生成中" : "正在保存结果");
        expect(generation.disabled).toBe(true);
        expect(generation.classList.contains("ant-btn-loading")).toBe(false);
        for (const text of ["上传形象图", "从素材库选择"]) expect(button(text).disabled).toBe(true);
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
    expect([...dom.document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "生成中")?.disabled).toBe(true);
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

test("直接打开按集核查并切集时不请求作品资产列表", async () => {
    const api = { ...(await import("../../src/services/api/narration")) };
    const readList = mock(async () => [base, prop]);
    const episodes = [detail.episode, { ...detail.episode, id: "second", title: "第二集" }];
    const readEpisode = mock(async (id: string) => ({ ...detail, episode: episodes.find((e) => e.id === id) }));
    mock.module("../../src/services/api/narration", () => ({
        ...api,
        getNarrationAssets: readList,
        getNarrationWorkbench: async () => ({ episodes }),
        getNarrationEpisode: readEpisode,
    }));
    const { MemoryRouter } = await import("react-router");
    const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
    const { default: ProjectAssets } = await import("../../src/pages/narration/narration-project-assets");
    const client = new QueryClient();
    await act(async () =>
        root.render(
            <App>
                <MemoryRouter initialEntries={["/narration/p?stage=assets&assets=episodes"]}>
                    <QueryClientProvider client={client}>
                        <ProjectAssets project={{ id: "p", settings: {} } as NarrationProject} detail={detail} busy={false} canGenerate imageModelControl={null} planningControls={null} />
                    </QueryClientProvider>
                </MemoryRouter>
            </App>,
        ),
    );
    await flush();
    const second = [...dom.document.querySelectorAll(".drama-asset-audit button")].find((b) => b.textContent?.includes("第二集"));
    expect(second).toBeDefined();
    await act(async () => second!.click());
    await flush();
    expect(readEpisode.mock.calls.map(([id]) => id)).toEqual([detail.episode.id, "second"]);
    expect(readList).not.toHaveBeenCalled();
    await act(async () => root.render(null));
    client.clear();
});
test("跨分类选择后先预览，手动确认才入队，暂停后可继续", async () => {
    const api = { ...(await import("../../src/services/api/narration")) };
    const plan = mock(async (_id: string, input: import("../../src/services/api/narration").ImageBatchInput) => ({ count: input.ids.length, hash: "confirmed", added: [], skipped: {}, known: false, amount: 0 }));
    const batch = { id: "batch", status: "running", items: [{ id: "j", name: "主角", targetId: "a", status: "waiting", canCancel: true }] };
    const submit = mock(async () => batch);
    const action = mock(async () => ({ ...batch, status: "paused" }));
    mock.module("../../src/services/api/narration", () => ({ ...api, getNarrationAssets: async () => [base, prop], previewImageBatch: plan, submitImageBatch: submit, controlImageBatch: action }));
    const { MemoryRouter } = await import("react-router");
    const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
    const { default: ProjectAssets } = await import("../../src/pages/narration/narration-project-assets");
    const client = new QueryClient();
    await act(async () =>
        root.render(
            <App>
                <MemoryRouter>
                    <QueryClientProvider client={client}>
                        <ProjectAssets project={{ id: "p", settings: { models: {}, concurrency: 2 } } as NarrationProject} detail={{ ...detail, tasks: [] }} busy={false} canGenerate imageModelControl={null} planningControls={null} />
                    </QueryClientProvider>
                </MemoryRouter>
            </App>,
        ),
    );
    await flush();
    await click("批量选择");
    await click("全选当前");
    await click("道具1");
    await click("全选当前");
    expect(plan).not.toHaveBeenCalled();
    await click("生成已选参考图");
    await flush();
    expect(plan.mock.calls.at(-1)?.[1]).toMatchObject({ mode: "missing", ids: ["a", "prop"] });
    expect(submit).not.toHaveBeenCalled();
    await click("确认生成 2 张");
    expect(submit).toHaveBeenCalledTimes(1);
    await click("暂停派发");
    expect(action).toHaveBeenCalledTimes(1);
    expect(host.textContent).toContain("继续派发");
    await act(async () => root.render(null));
    client.clear();
});

test("收起队列只显示摘要，展开只读作品队列，再收起后停止刷新", async () => {
    const api = { ...(await import("../../src/services/api/narration")) };
    const read = mock(async (_id: string) => ({ rows: [], next: "" }));
    mock.module("../../src/services/api/narration", () => ({ ...api, getNarrationQueuePage: read }));
    const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
    const { NarrationQueue } = await import("../../src/pages/narration/narration-queue");
    const client = new QueryClient();
    const workbench = {
        project: { id: "p", status: "idle" },
        episodes: [detail.episode, { ...detail.episode, id: "second" }],
        jobs: [],
        counts: { failed: 0 },
        queue: { running: 0, queued: 0, succeeded: 3, spent: 0, held: 0, billingKnown: true },
    } as import("../../src/services/api/narration").NarrationWorkbench;
    await act(async () =>
        root.render(
            <App>
                <QueryClientProvider client={client}>
                    <NarrationQueue
                        workbench={workbench}
                        userId="owner"
                        busy={false}
                        run={async (op) => {
                            await op();
                        }}
                        onOpenInbox={() => {}}
                        onLocate={() => {}}
                    />
                </QueryClientProvider>
            </App>,
        ),
    );
    await flush();
    expect(read).not.toHaveBeenCalled();
    await click("展开队列");
    expect(read.mock.calls.map(([id]) => id)).toEqual(["p"]);
    await click("收起队列");
    await act(async () => {
        await client.invalidateQueries({ queryKey: ["narration", "owner", "queue"] });
    });
    expect(read).toHaveBeenCalledTimes(1);
    await act(async () => root.render(null));
    client.clear();
});

test("单张入队后后台刷新未完成时即可关闭弹窗，其他资产保持可操作", async () => {
    const refresh = Promise.withResolvers<NarrationAssetView[]>();
    let reads = 0;
    const submit = mock(async () => ({ queued: 1, skipped: 0, failed: [] }));
    const api = { ...(await import("../../src/services/api/narration")) };
    mock.module("../../src/services/api/narration", () => ({
        ...api,
        generateNarrationAssets: submit,
        getNarrationAssetStates: () => refresh.promise,
        getNarrationAssets: () => (++reads === 1 ? Promise.resolve([base, prop]) : refresh.promise),
    }));
    const { MemoryRouter } = await import("react-router");
    const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
    const { default: ProjectAssets } = await import("../../src/pages/narration/narration-project-assets");
    const client = new QueryClient();
    await act(async () =>
        root.render(
            <App>
                <MemoryRouter>
                    <QueryClientProvider client={client}>
                        <ProjectAssets project={{ id: "p", settings: {} } as NarrationProject} detail={{ ...detail, tasks: [] }} busy={false} canGenerate imageModelControl={null} planningControls={null} />
                    </QueryClientProvider>
                </MemoryRouter>
            </App>,
        ),
    );
    await flush();
    await click("编辑主角");
    await click("重新生成");
    const confirm = [...dom.document.querySelectorAll(".ant-popconfirm button")].find((b) => /OK|确/.test(b.textContent || ""));
    expect(confirm).toBeDefined();
    await act(async () => confirm!.click());
    await flush();
    expect(submit).toHaveBeenCalledTimes(1);
    expect(reads).toBe(1);
    const busy = dom.document.querySelector(".drama-editor-actions .ant-btn-primary");
    expect(busy?.textContent?.trim()).toBe("生成中");
    expect(busy?.classList.contains("ant-btn-loading")).toBe(false);
    await click("关闭设定弹窗");
    await click("道具1");
    await click("编辑剑");
    expect([...dom.document.querySelectorAll("button")].find((b) => b.textContent?.trim() === "重新生成")?.disabled).toBe(false);
    refresh.resolve([base, prop]);
    await flush();
    await act(async () => root.render(null));
    client.clear();
});
