import { afterAll, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
const dom = new Window({ url: "http://localhost/narration" });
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
    ResizeObserver: dom.ResizeObserver,
    getComputedStyle: dom.getComputedStyle.bind(dom),
    IS_REACT_ACT_ENVIRONMENT: true,
}))
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
const preview = {
    draftRoot: "/Users/editor/Drafts",
    revision: "checked-v1",
    missingSegments: 0,
    staleSegments: 1,
    totalSegments: 1,
    availableSegments: 1,
    durationMs: 2000,
    mediaBytes: 1024,
    captionCount: 0,
    warnings: ["部分视频缺少实测时长，已按对应生成记录估算"],
    segments: [{ index: 0, title: "镜头 1", durationMs: 2000, sourceDurationMs: 6000, durationEstimated: true, included: true, stale: true, volume: 0.45, reason: "" }],
};
const inspect = mock(async (_episodeId: string, _options: unknown, _signal?: AbortSignal) => preview);
const stopObserving = mock(() => {});
const download = mock((_id: string, _options: unknown, _onError: (message: string) => void) => ({ stopObserving }));
mock.module("../../src/services/api/narration-jianying", () => ({ previewNarrationJianying: inspect }));
mock.module("../../src/services/narration-jianying-download", () => ({
    downloadNarrationJianying: download,
    savedJianyingDraftRoot: () => "/Users/editor/Drafts",
    defaultJianyingDraftRoot: () => "/Users/example/Drafts",
    jianyingDraftRootProblem: () => "",
    saveJianyingDraftRoot: () => {},
}));
mock.module("../../src/lib/user-scope", () => ({ captureUserSession: () => ({ signal: new AbortController().signal }), assertCurrentUserSession: () => {} }));
const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { NarrationJianyingPanel } = await import("../../src/pages/narration/narration-jianying-panel");
afterAll(() => {
    mock.restore();
    return dom.happyDOM.abort();
});

test("真实面板要求旧版确认，下载复检，并在源版本变化时失效", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const input = { episodeId: "episode", renderHash: "v1", clips: [{ id: "shot", title: "镜头 1", resourceId: "video", url: "video", startMs: 0, endMs: 2000, stale: true }], cues: [], durationMs: 2000, aspectRatio: "9:16", storageKey: "test" };
    const mount = async (renderHash: string) => {
        await act(async () =>
            root.render(
                <NarrationJianyingPanel
                    input={{ ...input, renderHash }}
                    clips={[{ id: "clip", asset: { origin: "episode", id: "video", name: "镜头", segmentId: "shot", durationMs: 2000 }, volume: 0.45, inMs: 0, outMs: 2000, caption: "" }]}
                    title="第一集"
                    onClose={() => {}}
                />,
            ),
        );
    };
    const button = (text: string) => [...host.querySelectorAll("button")].find((item) => item.textContent?.includes(text))!;
    try {
        await mount("v1");
        await act(async () => button("检查导出内容").click());
        expect(inspect).toHaveBeenCalledTimes(1);
        expect(host.textContent).toContain("素材时长估算 6.0 秒");
        expect(host.textContent).toContain("原声 45%");
        expect(host.textContent).toContain("部分视频缺少实测时长");
        expect(button("确认并请求下载").disabled).toBe(true);
        await act(async () => (host.querySelectorAll('input[type="checkbox"]')[1] as HTMLInputElement).click());
        expect(button("确认并请求下载").disabled).toBe(false);
        await act(async () => button("确认并请求下载").click());
        expect(inspect).toHaveBeenCalledTimes(1);
        const sourceVolumes = { shot: { resourceId: "video", volume: 0.45 } };
        expect(inspect.mock.calls[0][1]).toMatchObject({ sourceVolumes });
        expect(download.mock.calls[0][1]).toEqual({ draftRoot: "/Users/editor/Drafts", mode: "formal", captions: true, revision: "checked-v1", allowIncomplete: false, allowStale: true, sourceVolumes });
        expect(download).toHaveBeenCalledTimes(1);
        expect(host.textContent).toContain("关闭此面板不会中断下载");
        expect(button("确认并请求下载").disabled).toBe(true);
        await mount("v2");
        expect(button("确认并请求下载")).toBeUndefined();
        expect(button("检查导出内容")).toBeDefined();
        expect(stopObserving).toHaveBeenCalled();
    } finally {
        await act(async () => root.unmount());
        host.remove();
    }
});

test("正式交付禁止跳过，切换粗剪后需重新预检并确认缺段，连续点击不重复下载", async () => {
    inspect.mockClear();
    download.mockClear();
    inspect.mockResolvedValueOnce({ ...preview, totalSegments: 2, missingSegments: 1, staleSegments: 0 });
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const button = (text: string) => [...host.querySelectorAll("button")].find((item) => item.textContent?.includes(text))!;
    try {
        await act(async () => root.render(<NarrationJianyingPanel input={{ episodeId: "strict", renderHash: "v1" }} title="SRT 分集" onClose={() => {}} />));
        await act(async () => button("检查导出内容").click());
        expect(host.textContent).toContain("正式交付还需补齐 1 段");
        expect(host.textContent).not.toContain("确认跳过");
        inspect.mockResolvedValueOnce({ ...preview, totalSegments: 2, missingSegments: 1, staleSegments: 0 });
        await act(async () => host.querySelectorAll<HTMLInputElement>('input[type="radio"]')[1].click());
        await act(async () => button("检查导出内容").click());
        expect(inspect.mock.calls[1][1]).toMatchObject({ mode: "rough" });
        expect(host.textContent).toContain("确认跳过");
        expect(button("确认并请求下载").disabled).toBe(true);
        await act(async () => button("确认并请求下载").click());
        expect(download).not.toHaveBeenCalled();
        await act(async () => (host.querySelectorAll('input[type="checkbox"]')[1] as HTMLInputElement).click());
        expect(button("确认并请求下载").disabled).toBe(false);
        await act(async () => {
            button("确认并请求下载").click();
            button("确认并请求下载").click();
        });
        expect(download).toHaveBeenCalledTimes(1);
        expect(download.mock.calls[0][1]).toMatchObject({ mode: "rough", allowIncomplete: true, allowStale: false });
    } finally {
        await act(async () => root.unmount());
        host.remove();
    }
});

test("切换分集取消旧预检，迟到结果不能成为新分集的下载清单", async () => {
    inspect.mockClear();
    let resolve!: (value: typeof preview) => void;
    inspect.mockImplementationOnce(
        () =>
            new Promise((yes) => {
                resolve = yes;
            }),
    );
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const mount = async (episodeId: string) => act(async () => root.render(<NarrationJianyingPanel input={{ episodeId, renderHash: "v1" }} title={episodeId} onClose={() => {}} />));
    const button = (text: string) => [...host.querySelectorAll("button")].find((item) => item.textContent?.includes(text));
    try {
        await mount("first");
        await act(async () => {
            button("检查导出内容")!.click();
            button("检查导出内容")!.click();
        });
        expect(inspect).toHaveBeenCalledTimes(1);
        const signal = inspect.mock.calls[0][2]!;
        await mount("second");
        expect(signal.aborted).toBe(true);
        await act(async () => resolve(preview));
        expect(button("确认并请求下载")).toBeUndefined();
        await act(async () => button("检查导出内容")!.click());
        expect(inspect.mock.calls[1][0]).toBe("second");
        expect(button("确认并请求下载")).toBeDefined();
    } finally {
        await act(async () => root.unmount());
        host.remove();
    }
});
