import { expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationDetail, NarrationShot } from "@/services/api/narration";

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
const { App } = await import("antd");
const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
const { NarrationPromptBatchModal } = await import("@/pages/narration/narration-prompt-batch");
const { NarrationReviewActions } = await import("@/pages/narration/narration-review-actions");
const { http } = await import("@/services/api/request");
const empty = { id: "empty", startMs: 0, endMs: 1000, assetIds: [], cueIds: [], imagePrompt: "", action: "抬头", videoPrompt: "" } as NarrationShot;
const manual = { ...empty, id: "manual", videoPrompt: "人工精修", previousPrompt: "上版正文", promptStatus: "review", promptSource: "manual", resourceId: "v", videoStatus: "stale" } as NarrationShot;
const detail = { episode: { id: "ep", revision: 3 }, stateHash: "current", shots: [empty, manual], assets: [], tasks: [] } as NarrationDetail;
const findButton = (label: string) => [...document.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.replace(/\s/g, "") === label.replace(/\s/g, ""));
function setup() {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    return {
        render: async (n: React.ReactNode) =>
            act(async () =>
                root.render(
                    <QueryClientProvider client={client}>
                        <App>{n}</App>
                    </QueryClientProvider>,
                ),
            ),
        close: async () => {
            await act(async () => root.unmount());
            host.remove();
            client.clear();
        },
    };
}

test("批量写作默认不覆盖人工稿；重新打开后以明确目标提交文本任务", async () => {
    const post = spyOn(http, "post").mockResolvedValue({ id: "local-fixture" });
    const ui = setup();
    const render = (d: NarrationDetail, key: string) => ui.render(<NarrationPromptBatchModal key={key} detail={d} disabled={false} model={{ logicalModelId: "text" }} onClose={() => {}} />);
    try {
        await render(detail, "a");
        expect(document.body.textContent).toContain("本次更新 1 段");
        expect(post).not.toHaveBeenCalled();
        await render({ ...detail, stateHash: "changed" }, "a");
        expect(document.body.textContent).toContain("本集内容已变化");
        expect(findButton("生成1段")?.disabled).toBe(true);
        await render(detail, "b");
        const checkbox = document.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
        await act(async () => checkbox.click());
        expect(document.body.textContent).toContain("本次更新 2 段");
        await act(async () => findButton("生成2段")!.click());
        expect(post).toHaveBeenCalledTimes(1);
        expect(post.mock.calls[0][0]).toBe("/narration/episodes/ep/tasks");
        expect(post.mock.calls[0][1]).toMatchObject({ kind: "prompts", revision: 3, expectedStateHash: "current", targetIds: ["empty", "manual"], includeProtected: true, logicalModelId: "text" });
    } finally {
        await ui.close();
        post.mockRestore();
    }
});

test("片场批量重写仅提交勾选段，默认保护手改稿并传递修改要求", async () => {
    const post = spyOn(http, "post").mockResolvedValue({ id: "rewrite" });
    const ui = setup();
    const ai = { ...manual, id: "ai", promptSource: "ai" as const };
    try {
        const running = { ...detail, shots: [empty, manual, ai, { ...ai, id: "filming" }], tasks: [{ kind: "video", targetId: "filming", revision: 3, applied: false, task: { status: "running" } }] } as NarrationDetail;
        await ui.render(<NarrationPromptBatchModal studio detail={running} disabled={false} model={{ logicalModelId: "text" }} onClose={() => {}} />);
        expect(document.body.textContent).toContain("已跳过 1 段");
        expect(findButton("重写2段")?.disabled).toBe(false);
        const rows = document.querySelectorAll<HTMLInputElement>('[aria-label="重写段落"] input');
        expect(rows).toHaveLength(2);
        await act(async () => rows[0].click());
        const input = document.querySelector<HTMLTextAreaElement>('[aria-label="统一修改要求"]')!;
        await act(async () => {
            Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(input, "减少运镜");
            input.dispatchEvent(new Event("input", { bubbles: true }));
        });
        await act(async () => findButton("重写1段")!.click());
        expect(post.mock.calls[0][1]).toMatchObject({ kind: "prompts", targetIds: ["ai"], includeProtected: false, instruction: "减少运镜" });
    } finally {
        await ui.close();
        post.mockRestore();
    }
});

test("未配置文本模型可导出指定段，导出原文不追加内容，预览后才保存", async () => {
    const record = { id: "export1", kind: "prompts", episodeId: "ep", revision: 3, targetIds: ["empty"], prompt: "完整提示词\n  保留空格", createdAt: "2026-12-15T00:00:00Z" };
    const post = spyOn(http, "post")
        .mockResolvedValueOnce(record)
        .mockResolvedValueOnce({ previewHash: "preview", shots: [{ ...empty, videoPrompt: "开门" }], previous: { empty: "" } })
        .mockResolvedValueOnce({ previewHash: "preview" });
    const get = spyOn(http, "get").mockResolvedValue([record]);
    const ui = setup();
    let closed = false;
    try {
        await ui.render(
            <NarrationPromptBatchModal
                exporting
                detail={detail}
                disabled={false}
                onClose={() => {
                    closed = true;
                }}
            />,
        );
        await act(async () => findButton("导出提示词")!.click());
        expect(post.mock.calls[0]).toEqual(["/narration/episodes/ep/prompt-exports", { kind: "prompts", revision: 3, expectedStateHash: "current", targetIds: ["empty"], includeProtected: false }]);
        expect(document.querySelector<HTMLTextAreaElement>('[aria-label="完整提示词"]')?.value).toBe(record.prompt);
        await act(async () => findButton("导入结果")!.click());
        await act(async () => {
            await Bun.sleep(20);
        });
        const input = document.querySelector<HTMLTextAreaElement>('[aria-label="模型返回结果"]')!;
        const text = '{"shots":[{"id":"empty","videoPrompt":"开门"}]}';
        await act(async () => {
            Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(input, text);
            input.dispatchEvent(new Event("input", { bubbles: true }));
        });
        await act(async () => findButton("解析并预览")!.click());
        expect(post.mock.calls[1]).toEqual(["/narration/episodes/ep/prompt-exports/export1/preview", { text }]);
        expect(document.body.textContent).toContain("新稿 · 开门");
        expect(closed).toBe(false);
        await act(async () => findButton("确认导入")!.click());
        expect(post.mock.calls[2]).toEqual(["/narration/episodes/ep/prompt-exports/export1/apply", { text, previewHash: "preview" }]);
        expect(closed).toBe(true);
    } finally {
        await ui.close();
        post.mockRestore();
        get.mockRestore();
    }
});

test("保留视频只走视频确认接口，保留待核对正文和上一版对比", async () => {
    const post = spyOn(http, "post").mockResolvedValue(detail);
    const ui = setup();
    try {
        await ui.render(<NarrationReviewActions detail={detail} shot={manual} disabled={false} />);
        expect(document.body.textContent).toContain("上一版");
        expect(document.body.textContent).toContain("上版正文");
        expect(findButton("确认当前提示词仍适用")).toBeDefined();
        await act(async () => findButton("确认继续采用当前视频")!.click());
        const confirm = document.querySelector<HTMLButtonElement>(".ant-popconfirm-buttons button.ant-btn-primary")!;
        expect(confirm).toBeTruthy();
        await act(async () => confirm.click());
        expect(post).toHaveBeenCalledTimes(1);
        expect(post).toHaveBeenCalledWith("/narration/episodes/ep/review", { revision: 3, expectedStateHash: "current", targetId: "manual", action: "confirm-video" });
    } finally {
        await ui.close();
        post.mockRestore();
    }
});
