import { afterAll, afterEach, beforeEach, expect, mock, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { ImageAsset, EntityAsset } from "@/stores/use-asset-store";
import type { CutAsset } from "@/lib/drama/episode-cut";
import type { EditHistory } from "@/lib/edit-history";
import type { NarrationDetail, NarrationProject } from "@/services/api/narration";

const dom = new Window({ url: "http://localhost/narration" });
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    localStorage: dom.localStorage,
    HTMLElement: dom.HTMLElement,
    HTMLInputElement: dom.HTMLInputElement,
    HTMLTextAreaElement: dom.HTMLTextAreaElement,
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
const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const { MemoryRouter } = await import("react-router");
const images = await import("@/services/image-storage");
const media = await import("@/services/drama-cut-media");
const { referenceImageDisabledReason, referenceImageResourceId } = await import("@/services/reference-image");
const { useCutThumbnails } = await import("@/hooks/use-cut-thumbnails");
const { EpisodeRailActions, EpisodeRailHeader, EpisodeRailSelection } = await import("@/components/production/episode-rail");
const { PromptRewrite } = await import("@/components/production/prompt-rewrite");
const { JianyingExportPanel } = await import("@/components/production/jianying-export-panel");
const { setActiveUserScope } = await import("@/lib/user-scope");
const dramaDownload = await import("@/services/drama-export");
const narrationDownload = await import("@/services/narration-jianying-download");

let host: HTMLDivElement;
let root: ReturnType<typeof createRoot>;
beforeEach(() => {
    host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
});
afterEach(async () => {
    await act(async () => root.unmount());
    host.remove();
    mock.restore();
});
afterAll(() => dom.happyDOM.abort());

const settingsProject: NarrationProject = {
    id: "settings-project",
    name: "文案作品",
    style: "写实",
    aspectRatio: "16:9",
    revision: 9,
    status: "idle",
    settings: { concurrency: 2, referenceLimit: 3, worldNotes: "旧设定", models: { video: { logicalModelId: "saved-video" } } },
    createdAt: "",
    updatedAt: "",
};

async function editSettingsField(scope: ParentNode, label: string, value: string) {
    const input = scope.querySelector<HTMLInputElement | HTMLTextAreaElement>(`[aria-label="${label}"]`);
    expect(input, label).not.toBeNull();
    const prototype = input!.tagName === "TEXTAREA" ? dom.HTMLTextAreaElement.prototype : dom.HTMLInputElement.prototype;
    await act(async () => {
        Object.getOwnPropertyDescriptor(prototype, "value")!.set!.call(input, value);
        input!.dispatchEvent(new Event("input", { bubbles: true }));
    });
}

test("文案批产设置按行编辑，转到完整设置不提交，保存仅改动选择的参数", async () => {
    const { App, ConfigProvider } = await import("antd");
    const { NarrationBatchSettings } = await import("@/pages/narration/narration-settings");
    const { http } = await import("@/services/api/request");
    const patch = spyOn(http, "patch").mockResolvedValue({});
    const advanced = mock(() => {});
    const close = mock(() => {});
    const refresh = mock(async () => {});
    const open = async (key: number) => {
        await act(async () =>
            root.render(
                <ConfigProvider theme={{ token: { motion: false } }}>
                    <App>
                        <NarrationBatchSettings key={key} project={settingsProject} onChanged={refresh} onAdvanced={advanced} onClose={close} />
                    </App>
                </ConfigProvider>,
            ),
        );
        return document.querySelector<HTMLElement>('[role="dialog"]')!;
    };
    let dialog = await open(1);
    expect([...dialog.querySelectorAll(".drama-batch-section > h3")].map((item) => item.textContent)).toEqual(["参考图与视频"]);
    expect(dialog.textContent).not.toContain("审阅方式");
    expect(dialog.textContent).not.toContain("生成节奏");
    expect(dialog.querySelector('[aria-label="作品世界锚卡"]')).toBeNull();
    expect(button("保存设置").disabled).toBe(true);
    await editSettingsField(dialog, "每镜头最多参考图", "7");
    await act(async () => button("完整制作设置").click());
    expect(advanced).toHaveBeenCalledTimes(1);
    expect(patch).not.toHaveBeenCalled();

    dialog = await open(2);
    expect(dialog.querySelector<HTMLInputElement>('[aria-label="每镜头最多参考图"]')?.value).toBe("3");
    await editSettingsField(dialog, "每镜头最多参考图", "0");
    await act(async () => button("保存设置").click());
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch).toHaveBeenCalledWith("/narration/projects/settings-project/settings", { expectedRevision: 9, settings: { ...settingsProject.settings, referenceLimit: 0 } });
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(close).toHaveBeenCalledTimes(1);
});

test("完整设置的导航只显示选中分组，分镜栏草稿在切换后以原修订号保存", async () => {
    const { App, ConfigProvider } = await import("antd");
    const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
    const { NarrationSettingsPanel } = await import("@/pages/narration/narration-settings");
    const { http } = await import("@/services/api/request");
    const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity, retry: false } } });
    client.setQueryData(["drama-models"], { options: { text: [], image: [], video: [] } });
    client.setQueryData(["drama-asset-schemes"], { schemes: [] });
    const patch = spyOn(http, "patch").mockResolvedValue({});
    const refresh = mock(async () => {});
    await act(async () =>
        root.render(
            <QueryClientProvider client={client}>
                <ConfigProvider theme={{ token: { motion: false } }}>
                    <App>
                        <NarrationSettingsPanel project={settingsProject} busy={false} onChanged={refresh} />
                    </App>
                </ConfigProvider>
            </QueryClientProvider>,
        ),
    );
    const nav = host.querySelector('[role="tablist"]')!;
    const tabs = [...nav.querySelectorAll<HTMLButtonElement>('[role="tab"]')];
    expect(tabs.map((node) => node.textContent)).toEqual(["流程与配额", "分镜与文案", "模型与步骤", "参考图方案"]);
    const selectedPanel = () => {
        const active = host.querySelectorAll<HTMLElement>('[role="tabpanel"]:not([hidden])');
        expect(active).toHaveLength(1);
        expect(nav.querySelector('[aria-selected="true"]')?.getAttribute("aria-controls")).toBe(active[0].id);
        return active[0];
    };
    expect(selectedPanel().textContent).toContain("同时生成数");
    await act(async () => tabs[1].click());
    expect(selectedPanel().querySelector('[aria-label="视频生成时长"]')).not.toBeNull();
    await editSettingsField(selectedPanel(), "作品世界锚卡", "沿海小城");
    await act(async () => tabs[0].click());
    expect(selectedPanel().querySelector('[aria-label="作品世界锚卡"]')).toBeNull();
    await act(async () => tabs[1].click());
    expect(selectedPanel().querySelector<HTMLTextAreaElement>('[aria-label="作品世界锚卡"]')?.value).toBe("沿海小城");
    expect(patch).not.toHaveBeenCalled();
    await act(async () => button("保存设置").click());
    expect(patch).toHaveBeenCalledWith("/narration/projects/settings-project/settings", {
        expectedRevision: 9,
        name: settingsProject.name,
        style: settingsProject.style,
        aspectRatio: settingsProject.aspectRatio,
        settings: { ...settingsProject.settings, worldNotes: "沿海小城" },
    });
    expect(refresh).toHaveBeenCalledTimes(1);
});

function button(label: string) {
    const found = [...document.querySelectorAll<HTMLButtonElement>("button")].find((item) => item.textContent?.replace(/\s/g, "") === label.replace(/\s/g, "") || item.getAttribute("aria-label") === label);
    if (!found) throw new Error(`Missing button: ${label}`);
    return found;
}
function deferred<T>() {
    let resolve!: (value: T) => void;
    let reject!: (error: Error) => void;
    const promise = new Promise<T>((yes, no) => {
        resolve = yes;
        reject = no;
    });
    return { promise, resolve, reject };
}
const imageAsset = (storageKey: string): ImageAsset => ({
    id: "asset",
    kind: "image",
    title: "参考图",
    coverUrl: "",
    tags: [],
    createdAt: "",
    updatedAt: "",
    data: { storageKey, dataUrl: "", width: 10, height: 10, bytes: 1, mimeType: "image/png" },
});

test("reference adoption reuses server images and refuses local-only upload results", async () => {
    const uploaded = { url: "", storageKey: "resource:uploaded", width: 10, height: 10, bytes: 1, mimeType: "image/png" };
    const upload = spyOn(images, "uploadImage").mockResolvedValue(uploaded);
    const local = new Blob(["local"], { type: "image/png" });
    const read = spyOn(images, "getImageBlob").mockResolvedValue(local);
    expect(await referenceImageResourceId({ title: "远程", asset: imageAsset("resource:saved") })).toBe("saved");
    expect(upload).not.toHaveBeenCalled();
    expect(read).not.toHaveBeenCalled();
    expect(await referenceImageResourceId({ title: "本机", asset: imageAsset("local-image") })).toBe("uploaded");
    expect(upload).toHaveBeenCalledWith(local);
    upload.mockResolvedValueOnce({ ...uploaded, pendingRemoteUpload: true, remoteUploadError: "上传连接中断" });
    await expect(referenceImageResourceId({ title: "本机", asset: imageAsset("local-image") })).rejects.toThrow("上传连接中断");
    expect(await referenceImageResourceId({ title: "外部", external: { item: { kind: "image", fileUrl: "https://assets.example/image.png" } } })).toBe("uploaded");
    expect(upload).toHaveBeenLastCalledWith("https://assets.example/image.png");
    await expect(referenceImageResourceId({ title: "视频", external: { item: { kind: "video", fileUrl: "https://assets.example/video.mp4" } } })).rejects.toThrow("不是可读取的图片");
});

test("character cards require saved cover images and stay unavailable for non-character references", async () => {
    const asset: EntityAsset = { ...imageAsset(""), kind: "entity", data: { definition: {} } };
    expect(referenceImageDisabledReason(asset, true)).toContain("没有形象图");
    expect(referenceImageDisabledReason(asset, false)).toBe("只能使用图片");
    await expect(referenceImageResourceId({ title: asset.title, asset: { ...asset, data: { definition: {}, coverStorageKey: "local-cover" } } })).rejects.toThrow("没有已保存的形象图");
    expect(await referenceImageResourceId({ title: asset.title, asset: { ...asset, data: { definition: {}, coverStorageKey: "resource:character-cover" } } })).toBe("character-cover");
});

test("shared draft preferences remain isolated by business and user", () => {
    try {
        setActiveUserScope("editor-a");
        dramaDownload.saveJianyingDraftRoot("/Users/editor/Drama");
        narrationDownload.saveJianyingDraftRoot("/Users/editor/Narration");
        expect(dramaDownload.savedJianyingDraftRoot()).toBe("/Users/editor/Drama");
        expect(narrationDownload.savedJianyingDraftRoot()).toBe("/Users/editor/Narration");
        setActiveUserScope("editor-b");
        expect(dramaDownload.savedJianyingDraftRoot()).toBe("");
        expect(narrationDownload.savedJianyingDraftRoot()).toBe("");
        setActiveUserScope("editor-a");
        expect(narrationDownload.savedJianyingDraftRoot()).toBe("/Users/editor/Narration");
    } finally {
        setActiveUserScope(null);
    }
});

test("a reviewed export cannot be downloaded under a different user session", async () => {
    const download = mock(() => ({ stopObserving: () => {} }));
    try {
        setActiveUserScope("export-a");
        await act(async () =>
            root.render(
                <JianyingExportPanel
                    sourceKey="episode"
                    title="分集"
                    description=""
                    captionsLabel="字幕"
                    segmentLabel="镜头"
                    subtitleFile="文案字幕.srt"
                    downloadLabel="下载"
                    readRoot={() => "/Users/editor/Drafts"}
                    saveRoot={() => {}}
                    renderSegment={() => null}
                    onClose={() => {}}
                    onDownload={download}
                    onInspect={async () => ({ draftRoot: "/Users/editor/Drafts", revision: "v1", totalSegments: 1, availableSegments: 1, missingSegments: 0, staleSegments: 0, durationMs: 1000, mediaBytes: 1, segments: [], warnings: [] })}
                />,
            ),
        );
        await act(async () => button("检查导出内容").click());
        expect(button("下载").disabled).toBe(false);
        setActiveUserScope("export-b");
        await act(async () => button("下载").click());
        expect(download).not.toHaveBeenCalled();
        expect(host.querySelector('[role="alert"]')).not.toBeNull();
        expect(button("检查导出内容")).toBeDefined();
    } finally {
        setActiveUserScope(null);
    }
});

function Filmstrip({ asset, lazy = false }: { asset: CutAsset; lazy?: boolean }) {
    const { root, images, error } = useCutThumbnails(asset, "test", lazy);
    return <span ref={root}>{error ? <small>{error}</small> : images.map((image) => <img key={image.url} src={image.url} />)}</span>;
}
test("filmstrip discards obsolete decodes, recovers on source change and releases owned URLs", async () => {
    const pending = deferred<{ timeMs: number; blob: Blob }[]>();
    const decode = spyOn(media, "cutLocalThumbnails")
        .mockImplementationOnce(() => pending.promise)
        .mockResolvedValue([{ timeMs: 0, blob: new Blob(["frame"]) }]);
    const create = spyOn(URL, "createObjectURL").mockReturnValue("blob:current");
    const revoke = spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
    const asset: CutAsset = { id: "old", origin: "file", name: "素材", durationMs: 1000 };
    await act(async () => root.render(<Filmstrip asset={asset} />));
    await act(async () => root.render(<Filmstrip asset={{ ...asset, id: "new" }} />));
    expect(host.querySelector("img")?.getAttribute("src")).toBe("blob:current");
    await act(async () => pending.resolve([{ timeMs: 0, blob: new Blob(["old frame"]) }]));
    expect(create).toHaveBeenCalledTimes(1);
    decode.mockRejectedValueOnce(new Error("资源读取失败"));
    await act(async () => root.render(<Filmstrip asset={{ ...asset, id: "failed" }} />));
    expect(revoke).toHaveBeenCalledWith("blob:current");
    expect(host.querySelector("img")).toBeNull();
    expect(host.textContent).toContain("资源读取失败");
    create.mockReturnValue("blob:recovered");
    await act(async () => root.render(<Filmstrip asset={{ ...asset, id: "retry" }} />));
    expect(host.textContent).not.toContain("资源读取失败");
    expect(host.querySelector("img")?.getAttribute("src")).toBe("blob:recovered");
    await act(async () => root.render(null));
    expect(revoke).toHaveBeenCalledWith("blob:recovered");
});
test("lazy filmstrip waits for visibility before reading media", async () => {
    let notify!: IntersectionObserverCallback;
    const disconnect = mock(() => {});
    const prior = globalThis.IntersectionObserver;
    Object.defineProperty(globalThis, "IntersectionObserver", {
        configurable: true,
        writable: true,
        value: class {
            constructor(callback: IntersectionObserverCallback) {
                notify = callback;
            }
            observe() {}
            disconnect = disconnect;
        },
    });
    try {
        const decode = spyOn(media, "cutLocalThumbnails").mockResolvedValue([]);
        await act(async () => root.render(<Filmstrip lazy asset={{ id: "lazy", origin: "episode", name: "镜头", durationMs: 2000 }} />));
        expect(decode).not.toHaveBeenCalled();
        await act(async () => notify([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver));
        expect(decode).toHaveBeenCalledTimes(1);
        expect(disconnect).toHaveBeenCalled();
    } finally {
        Object.defineProperty(globalThis, "IntersectionObserver", { configurable: true, writable: true, value: prior });
    }
});

test("episode controls preserve search, unknown counts, navigation and action-specific locks", async () => {
    const changes = mock((_query: string) => {});
    const search = mock(() => {});
    const filter = mock((_filter: string) => {});
    const add = mock(() => {});
    const rename = mock(() => {});
    const prompts = mock(() => {});
    const insert = mock(() => {});
    await act(async () =>
        root.render(
            <MemoryRouter>
                <EpisodeRailHeader
                    query="第二集"
                    onQuery={changes}
                    onSearchSubmit={search}
                    searchLabel="搜索集号或标题"
                    filters={[
                        { key: "all", label: "全部", count: 2 },
                        { key: "attention", label: "待处理", count: "—", alert: true },
                    ]}
                    filter="all"
                    onFilter={filter}
                    filtersLabel="分集制作状态"
                    addLabel="上传 SRT 新增一集"
                    addTitle="添加"
                    addDisabled
                    onAdd={add}
                />
                <EpisodeRailSelection number={2} total={102} title="第二集" tone="active" current to="/narration/p/episodes/e?stage=copy" status="制作中" progress={<span>文案进度</span>} />
                <EpisodeRailActions number={2} rename={{ run: rename, disabled: true }} prompts={{ run: prompts, disabled: true }} insertAfter={{ run: insert }} />
            </MemoryRouter>,
        ),
    );
    const input = host.querySelector("input")!;
    await act(async () => input.dispatchEvent(new dom.KeyboardEvent("keydown", { key: "Enter", bubbles: true })));
    expect(search).toHaveBeenCalledTimes(1);
    await act(async () => button("清空搜索").click());
    expect(changes).toHaveBeenCalledWith("");
    const alertFilter = host.querySelector<HTMLButtonElement>(".drama-filter.is-alert")!;
    expect(alertFilter.textContent).toContain("—");
    await act(async () => alertFilter.click());
    expect(filter).toHaveBeenCalledWith("attention");
    expect(button("上传 SRT 新增一集").disabled).toBe(true);
    expect(button("修改第 2 集名称").disabled).toBe(true);
    expect(host.querySelector(".drama-ep-num")?.textContent).toBe("002");
    expect(host.querySelector("a")?.getAttribute("href")).toBe("/narration/p/episodes/e?stage=copy");
    expect(host.querySelector("a")?.getAttribute("aria-current")).toBe("true");
    await act(async () => button("第 2 集更多操作").click());
    const entries = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')];
    const rewrite = entries.find((entry) => entry.textContent?.includes("仅重写"))!;
    expect(rewrite.getAttribute("aria-disabled")).toBe("true");
    await act(async () => rewrite.click());
    expect(prompts).not.toHaveBeenCalled();
    await act(async () => entries.find((entry) => entry.textContent?.includes("在后面插入"))!.click());
    expect(insert).toHaveBeenCalledTimes(1);
    expect(rename).not.toHaveBeenCalled();
});

test("quick prompt rewrite ignores stale auto-apply and blocks duplicate submissions", async () => {
    const pending = deferred<string>();
    const rewrite = mock(() => pending.promise);
    const apply = mock(async () => {});
    const render = (sourceKey: string, applyDisabled = false) =>
        root.render(<PromptRewrite prompt="原始提示词" sourceKey={sourceKey} description="" placeholder="" inlineReferences={[]} applyDisabled={applyDisabled} onRewrite={rewrite} onApply={apply} />);
    await act(async () => render("v1"));
    await act(async () => {
        button("润色").click();
        button("润色").click();
    });
    expect(rewrite).toHaveBeenCalledTimes(1);
    await act(async () => render("v2"));
    await act(async () => pending.resolve("旧版本候选"));
    expect(apply).not.toHaveBeenCalled();
    expect(host.textContent).toContain("原稿已更新");
    const next = deferred<string>();
    rewrite.mockImplementation(() => next.promise);
    await act(async () => button("润色").click());
    await act(async () => render("v2", true));
    await act(async () => next.resolve("锁定时的候选"));
    expect(apply).not.toHaveBeenCalled();
});

test("制作地图展开后仍执行业务提供的读取重试和阶段跳转", async () => {
    const { ProductionEpisodeMap } = await import("@/components/production/overview");
    const retry = mock(() => {}),
        open = mock(() => {});
    await act(async () =>
        root.render(
            <ProductionEpisodeMap
                columns={[{ key: "studio", label: "片场", icon: null }]}
                empty="暂无分集"
                rows={Array.from({ length: 30 }, (_, index) => ({
                    id: String(index),
                    number: index + 1,
                    title: `第 ${index + 1} 集`,
                    description: "SRT",
                    onOpen: () => open(index),
                    cells: [{ state: index === 0 ? "error" : "todo", label: index === 0 ? "读取失败，重试" : "待生成", ariaLabel: `分集 ${index}`, onClick: index === 0 ? retry : () => open(index) }],
                }))}
            />,
        ),
    );
    expect(host.querySelectorAll('[role="row"]')).toHaveLength(9);
    await act(async () => button("分集 0").click());
    expect(retry).toHaveBeenCalledTimes(1);
    expect(open).not.toHaveBeenCalled();
    await act(async () => button("展开更多分集 · 已显示 8/30").click());
    expect(host.querySelectorAll('[role="row"]')).toHaveLength(29);
    await act(async () => button("分集 27").click());
    expect(open).toHaveBeenCalledWith(27);
});

test("共用参考图提示词编辑器拒绝迟到结果并保留当前设定", async () => {
    const { AssetImageFields } = await import("@/components/assets/asset-image-fields");
    const { App } = await import("antd");
    const pending = deferred<string>(),
        apply = mock(() => {}),
        rebuild = mock(() => pending.promise);
    const render = (snapshot: string) =>
        root.render(
            <App>
                <AssetImageFields ownStyle={false} onOwnStyle={() => {}} stylePicker={() => null} prompt="原提示词" onPrompt={apply} snapshot={snapshot} onRebuild={rebuild} />
            </App>,
        );
    await act(async () => render("asset-a-v1"));
    await act(async () => {
        button("重新编排提示词").click();
        button("重新编排提示词").click();
    });
    expect(rebuild).toHaveBeenCalledTimes(1);
    await act(async () => render("asset-b-v2"));
    await act(async () => pending.resolve("旧资产提示词"));
    expect(apply).not.toHaveBeenCalled();
    expect(host.querySelector("textarea")?.value).toBe("原提示词");
});

test("共享撤销重做保留完整快照，新编辑清除重做且最多保留 50 步", async () => {
    const { appendEditHistory, travelEditHistory } = await import("@/lib/edit-history");
    let history: EditHistory<{ slot: number; srt: string }> = { past: [], present: { slot: 0, srt: "00:00 原字幕" }, future: [] };
    for (let slot = 1; slot <= 60; slot++) history = appendEditHistory(history, { ...history.present, slot });
    expect(history.past).toHaveLength(50);
    history = travelEditHistory(travelEditHistory(history, "undo"), "undo");
    expect(history.present.slot).toBe(58);
    history = travelEditHistory(history, "redo");
    expect(history.present.slot).toBe(59);
    expect(history.present.srt).toBe("00:00 原字幕");
    history = appendEditHistory(history, { ...history.present, slot: 100 });
    expect(travelEditHistory(history, "redo")).toBe(history);
    expect(travelEditHistory(history, "undo").present.slot).toBe(59);
});

test("文案真实组件共用场景与原文面板，选择镜头不会改写 SRT", async () => {
    const { default: CopyView } = await import("@/pages/narration/narration-copy-view");
    const source = {
        episode: { id: "copy", fileName: "source.srt", durationMs: 1000 },
        cues: [{ id: "cue", startMs: 0, endMs: 1000, text: "原始字幕\n保留换行" }],
        shots: [{ id: "shot", startMs: 0, endMs: 1000, assetIds: ["scene"], cueIds: ["cue"], action: "开门", imagePrompt: "门口", videoPrompt: "开门" }],
        assets: [{ id: "scene", kind: "scene", name: "客厅" }],
        needsReview: false,
        warnings: [],
    };
    const before = JSON.stringify(source),
        goToStudio = mock(() => {}),
        select = mock(() => {});
    await act(async () => root.render(<CopyView detail={source as unknown as NarrationDetail} busy={false} onOpenStudio={goToStudio} onEditShot={select} onReplace={() => {}} onDownload={() => {}} planningControls={null} />));
    expect(host.querySelector(".narration-screenplay-scene")?.textContent).toContain("场 1客厅");
    await act(async () => host.querySelector<HTMLElement>('[aria-label="选择第 1 段，有原文出处"]')!.click());
    expect(select).toHaveBeenCalledWith(source.shots[0]);
    expect(host.textContent).toContain("1 场 · 1 段 · 1 镜");
    expect(host.querySelector(".narration-copy-frame-list")?.textContent).toContain("开门");
    await act(async () => button("前往片场").click());
    expect(goToStudio).toHaveBeenCalledWith(source.shots[0]);
    expect(host.querySelector('[aria-label="SRT 原文对照"] [aria-pressed="true"]')?.textContent).toContain("原始字幕\n保留换行");
    await act(async () => button("收起原文").click());
    expect(host.querySelector(".narration-copy-view")?.classList.contains("is-source-hidden")).toBe(true);
    expect(JSON.stringify(source)).toBe(before);
    expect(host.textContent).not.toContain("一键核对");
    const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
    const client = new QueryClient();
    const detail = {
        ...source,
        shots: [
            { ...source.shots[0], promptStatus: "review" },
            { ...source.shots[0], id: "video", videoStatus: "review" },
        ],
    };
    await act(async () =>
        root.render(
            <QueryClientProvider client={client}>
                <CopyView detail={detail as unknown as NarrationDetail} busy={false} onEditShot={select} onReplace={() => {}} onDownload={() => {}} planningControls={null} />
            </QueryClientProvider>,
        ),
    );
    expect(host.textContent).toContain("一键核对（1）");
});

test("角色音色使用音频模型并返回独立试听资源", async () => {
    const task = await import("@/services/api/generation-task");
    const { generateCharacterVoiceSample } = await import("@/services/character-voice");
    const { useConfigStore } = await import("@/stores/use-config-store");
    const config = useConfigStore.getState().config;
    const submit = spyOn(task, "runBackendGenerationTask").mockResolvedValue({ audio: { storageKey: "resource:sample-a" } } as Awaited<ReturnType<typeof task.runBackendGenerationTask>>);
    try {
        for (const source of ["drama-cast-voice", "narration-character-voice"]) {
            expect(await generateCharacterVoiceSample("林舟", "低声", config, "audio-model", source)).toBe("sample-a");
            expect(submit.mock.lastCall?.[0]).toMatchObject({ mode: "audio", metadata: { source }, config: { model: "audio-model", audioInstructions: "低声" } });
        }
        await expect(generateCharacterVoiceSample("林舟", "", config, "audio-model", "narration-character-voice")).rejects.toThrow("请先填写");
        await expect(generateCharacterVoiceSample("林舟", "低声", config, "", "narration-character-voice")).rejects.toThrow("音频模型");
        expect(submit).toHaveBeenCalledTimes(2);
    } finally {
        submit.mockRestore();
    }
});
