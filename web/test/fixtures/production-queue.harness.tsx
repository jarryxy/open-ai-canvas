import { afterAll, expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationDetail, NarrationWorkbench } from "../../src/services/api/narration";
import type { DramaJob, DramaSummary } from "../../src/services/api/drama";

const dom = new Window({ url: "http://localhost/narration/p" });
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
const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
const { App, ConfigProvider } = await import("antd");
const { http } = await import("../../src/services/api/request");
const { NarrationQueue } = await import("../../src/pages/narration/narration-queue");
const { QueueBar } = await import("../../src/pages/projects/studio/queue-bar");
const episode = { id: "e", title: "第一集", revision: 1 };
const data = {
    episode,
    assets: [],
    shots: [],
    tasks: [
        { id: "ok", taskId: "ok", episodeId: "e", revision: 1, kind: "prompts", applied: true, task: { id: "ok", status: "succeeded", prompt: "成功任务提示词", model: "test-model", resultJson: "生成结果", createdAt: "2026-12-06T00:00:01Z" } },
        { id: "failed", taskId: "failed", episodeId: "e", revision: 1, kind: "image", applied: false, task: { id: "failed", status: "failed", prompt: "失败任务提示词", error: "模型返回错误", createdAt: "2026-12-06T00:00:00Z" } },
        { id: "history", taskId: "history", episodeId: "e", revision: 0, kind: "video", applied: false, task: { id: "history", status: "succeeded", prompt: "历史任务提示词", createdAt: "2026-12-05T00:00:00Z" } },
    ],
} as NarrationDetail;
const workbench = { project: { id: "p", status: "idle" }, episodes: [episode], jobs: [], counts: { running: 0, queued: 0, failed: 0, awaitingReview: 0 } } as NarrationWorkbench;
let applied = true;
const read = spyOn(http, "get").mockImplementation(async (path, config) => {
    if (path === "/narration/projects/p/queue") {
        const history = config?.params?.scope === "history";
        return { rows: data.tasks.filter((row) => (row.revision !== episode.revision) === history).map((row) => (row.id === "ok" ? { ...row, applied } : row)), next: "" };
    }
    if (path.startsWith("/tasks/")) return data.tasks.find((t) => path === "/tasks/" + t.taskId)?.task;
    throw new Error("Unexpected queue read " + path);
});
const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
const host = dom.document.createElement("div");
dom.document.body.append(host);
const root = createRoot(host as unknown as HTMLElement);
const located: string[] = [];
async function flush() {
    await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20));
    });
}
async function click(text: string, scope: ParentNode = dom.document as unknown as ParentNode) {
    const button = [...scope.querySelectorAll("button")].find((node) => node.textContent?.trim() === text);
    expect(button, text).toBeDefined();
    await act(async () => (button as HTMLButtonElement).click());
    await flush();
}
afterAll(async () => {
    await act(async () => root.unmount());
    client.clear();
    read.mockRestore();
    await dom.happyDOM.close();
});

test("collapsed queue preserves filter across toggles and data refresh and exposes real detail navigation", async () => {
    const render = () => (
        <ConfigProvider>
            <App>
                <QueryClientProvider client={client}>
                    <NarrationQueue
                        workbench={{ ...workbench, queue: { running: 0, queued: 0, succeeded: applied ? 1 : 0, spent: 0, held: 0, billingKnown: false } }}
                        userId="u"
                        busy={false}
                        run={async (operation) => {
                            await operation();
                        }}
                        onOpenInbox={() => {}}
                        onLocate={(id, stage) => located.push(`${id}:${stage}`)}
                    />
                </QueryClientProvider>
            </App>
        </ConfigProvider>
    );
    await act(async () => root.render(render()));
    await flush();
    expect(host.querySelector(".drama-queue-panel")).toBeNull();
    expect(host.textContent).not.toContain("查看失败项");
    expect(host.querySelector(".drama-queue-budget")?.textContent).toContain("—");
    await click("展开队列");
    expect(host.querySelector(".drama-queue-toggle")?.getAttribute("aria-expanded")).toBe("true");
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(2);
    await click("历史任务");
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(1);
    await act(async () => (host.querySelector(".drama-job") as unknown as HTMLButtonElement).click());
    await flush();
    expect(dom.document.querySelector(".drama-jobd")?.textContent).toContain("未采用");
    expect(dom.document.querySelector(".drama-jobd")?.textContent).not.toContain("重试保存结果");
    await click("定位到分集");
    located.length = 0;
    await click("失败");
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(1);
    expect(host.querySelector(".drama-job")?.textContent).toContain("模型返回错误");
    await click("收起队列");
    await act(async () => {
        await client.invalidateQueries({ queryKey: ["narration", "u", "queue", "p"] });
        root.render(render());
    });
    await click("展开队列");
    expect(host.querySelector('[role="tab"][aria-selected="true"]')?.textContent).toBe("失败");
    await click("当前任务");
    await act(async () => (host.querySelector(".drama-job") as unknown as HTMLButtonElement).click());
    await flush();
    expect(dom.document.querySelector(".drama-jobd")?.textContent).toContain("成功任务提示词");
    expect(dom.document.querySelector(".drama-jobd")?.textContent).toContain("test-model");
    await click("定位到分集");
    expect(located).toEqual(["e:copy"]);
    expect(host.querySelector(".drama-queue-toggle")?.getAttribute("aria-expanded")).toBe("true");
    await click("进行中");
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(0);
    expect(host.textContent).toContain("没有进行中的工作");
    await act(async () => {
        applied = false;
        root.render(render());
    });
    await flush();
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(1);
    expect(host.textContent).toContain("正在保存结果");
    expect(host.textContent).toContain("已完成 0");
    await act(async () => {
        applied = true;
        root.render(render());
    });
    await flush();
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(0);
    expect(host.textContent).toContain("已完成 1");
});

test("short-drama queue uses the same compact rows and retains lazy loading and selected filter", async () => {
    const jobs = [
        { id: "ok", kind: "cast_image", label: "角色参考图", status: "succeeded", costMicrocredits: 0, createdAt: "2026-12-06T00:00:01Z" },
        { id: "failed", kind: "segment_video", label: "第 1 集第 1 段", status: "failed", error: "模型返回错误", costMicrocredits: 0, createdAt: "2026-12-06T00:00:00Z" },
    ] as DramaJob[];
    let jobReads = 0;
    read.mockImplementation(async (path) => {
        if (String(path).includes("/jobs")) {
            jobReads++;
            return { jobs };
        }
        return data;
    });
    const summary = { jobCounts: { succeeded: 1, failed: 1, running: 0, queued: 0 }, inboxFailureCount: 1, production: { status: "paused", spentMicrocredits: 0 } } as DramaSummary;
    await act(async () =>
        root.render(
            <ConfigProvider>
                <App>
                    <QueryClientProvider client={client}>
                        <QueueBar projectId="drama" summary={summary} onOpenInbox={() => {}} onJump={() => {}} />
                    </QueryClientProvider>
                </App>
            </ConfigProvider>,
        ),
    );
    await flush();
    expect(host.querySelector(".drama-queue-panel")).toBeNull();
    expect(jobReads).toBe(0);
    await click("展开队列");
    expect(jobReads).toBe(1);
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(2);
    await click("失败");
    expect(host.querySelectorAll(".drama-job-row")).toHaveLength(1);
    await click("收起队列");
    await click("展开队列");
    expect(host.querySelector('[role="tab"][aria-selected="true"]')?.textContent).toBe("失败");
    expect(host.querySelector(".drama-job")?.textContent).toContain("模型返回错误");
});
