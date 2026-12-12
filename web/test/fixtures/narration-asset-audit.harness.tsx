import { afterAll, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
const dom = new Window({ url: "http://localhost/narration/p/episodes/e1" });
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
const reads: string[] = [];
let secondFails = true;
mock.module("../../src/services/api/narration", () => ({
    getNarrationWorkbench: async () => ({
        episodes: [
            { id: "e1", title: "第一集" },
            { id: "e2", title: "第二集" },
        ],
    }),
    getNarrationEpisode: async (id: string) => {
        reads.push(id);
        if (id === "e2" && secondFails) throw new Error("测试读取失败");
        return {
            episode: { id },
            assets: [
                { id: "a", name: "主角", kind: "character", resourceId: "image" },
                { id: "s", name: "大厅", kind: "scene" },
            ],
            shots: id === "e1" ? [{ id: "shot", startMs: 0, endMs: 2000, action: "走进大厅", cueIds: [], assetIds: ["a", "s"], referenceAssetIds: ["a"], frames: [{ id: "f", assetIds: ["a", "s"], action: "走入" }] }] : [],
        };
    },
}));
const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
const { App, ConfigProvider } = await import("antd");
const { default: Audit } = await import("../../src/pages/narration/narration-asset-audit");
const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
const host = dom.document.createElement("div");
dom.document.body.append(host);
const root = createRoot(host as unknown as HTMLElement);
const opened: string[] = [];
async function flush() {
    await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 30));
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
    client.clear();
    await dom.happyDOM.close();
});
test("reads one episode, filters issues, opens targets, expands frames and retries failed episode", async () => {
    await act(async () =>
        root.render(
            <ConfigProvider>
                <App>
                    <QueryClientProvider client={client}>
                        <Audit projectId="p" episodeId="e1" onOpenAsset={(id) => opened.push(`asset:${id}`)} onOpenShot={(episode, id) => opened.push(`${episode}:${id}`)} />
                    </QueryClientProvider>
                </App>
            </ConfigProvider>,
        ),
    );
    await flush();
    await flush();
    expect(reads).toEqual(["e1"]);
    expect(host.querySelectorAll(".drama-audit-asset")).toHaveLength(2);
    expect(host.textContent).toContain("缺少参考图");
    await click("打开主角的资产设定");
    await click("进入剧情段");
    expect(opened).toEqual(["asset:a", "e1:shot"]);
    const summary = host.querySelector("summary")!;
    await act(async () => (summary as unknown as HTMLElement).click());
    expect(host.querySelector("details")?.hasAttribute("open")).toBe(true);
    expect(host.querySelector(".drama-audit-shot")?.textContent).toContain("主角、大厅");
    await click("只看待核查");
    expect(host.querySelectorAll(".drama-audit-asset")).toHaveLength(1);
    expect(host.querySelector(".drama-audit-asset")?.textContent).toContain("大厅");
    const episode = [...host.querySelectorAll(".drama-audit-episode")].find((b) => b.textContent?.includes("第二集"))!;
    await act(async () => (episode as unknown as HTMLButtonElement).click());
    await flush();
    expect(reads).toEqual(["e1", "e2"]);
    expect(host.textContent).toContain("本集资产配置读取失败");
    secondFails = false;
    const retry = host.querySelector('.workspace-state[data-kind="error"] button');
    expect(retry).not.toBeNull();
    await act(async () => (retry as unknown as HTMLButtonElement).click());
    await flush();
    expect(reads).toEqual(["e1", "e2", "e2"]);
    expect(host.textContent).toContain("本集还没有分镜资产配置");
});
