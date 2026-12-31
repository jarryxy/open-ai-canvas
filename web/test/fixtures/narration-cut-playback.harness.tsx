import { afterAll, expect, mock, spyOn, test } from "bun:test";
import type { NarrationDetail, NarrationFinalInput, NarrationProject } from "../../src/services/api/narration";
import type { EpisodeCut } from "../../src/lib/drama/episode-cut";
import { Window } from "happy-dom";

const dom = new Window({ url: "http://localhost" });
Object.defineProperty(dom.Element.prototype, "animate", { configurable: true, value: undefined });
for (const key of [
    "window",
    "document",
    "navigator",
    "localStorage",
    "HTMLElement",
    "HTMLInputElement",
    "HTMLTextAreaElement",
    "ResizeObserver",
    "HTMLBodyElement",
    "HTMLHtmlElement",
    "Element",
    "Node",
    "SVGElement",
    "ShadowRoot",
    "Event",
    "MouseEvent",
    "CustomEvent",
] as const) {
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value: key === "window" ? dom : dom[key] });
}
Object.assign(globalThis, { getComputedStyle: dom.getComputedStyle.bind(dom), requestAnimationFrame: dom.requestAnimationFrame.bind(dom), cancelAnimationFrame: dom.cancelAnimationFrame.bind(dom), IS_REACT_ACT_ENVIRONMENT: true });
const { act } = await import("react");
const { createRoot } = await import("react-dom/client");
const host = dom.document.createElement("div");
dom.document.body.append(host);
const root = createRoot(host as unknown as HTMLElement);
const clips = [
    { id: "a", title: "镜头 1", url: "/one.mp4", startMs: 0, endMs: 1000 },
    { id: "b", title: "镜头 2", url: "", startMs: 1000, endMs: 2000 },
    { id: "c", title: "镜头 3", url: "/three.mp4", startMs: 2000, endMs: 3000 },
];
function button(label: string) {
    return dom.document.querySelector(`button[aria-label="${label}"]`) as unknown as HTMLButtonElement;
}
async function click(label: string) {
    await act(async () => button(label).click());
}
afterAll(async () => {
    await act(async () => root.unmount());
    dom.happyDOM.abort();
});

async function clickText(label: string) {
    const target = [...host.querySelectorAll("button")].find((element) => element.textContent?.replace(/\s/g, "") === label.replace(/\s/g, ""));
    expect(target, label).toBeDefined();
    await act(async () => (target as unknown as HTMLButtonElement).click());
}

const { App } = await import("antd");
const caption = await import("@/lib/drama/cut-caption");
mock.module("@/lib/drama/cut-caption", () => ({ ...caption, paintCutCaption: () => {} }));
const { default: NarrationFinalView } = await import("../../src/pages/narration/narration-final-view");
const cutMedia = await import("../../src/services/drama-cut-media");
const resources = await import("../../src/services/api/resources");
const renderTimeline = mock(async (cut: EpisodeCut) => ({ blob: new Blob(["timeline"]), durationMs: cut.clips.reduce((sum, c) => sum + c.outMs - c.inMs, 0) }));
mock.module("@/services/drama-cut-render", () => ({ renderEpisodeCut: renderTimeline }));
const project = { id: "p1", name: "项目", aspectRatio: "9:16", settings: {} } as NarrationProject;
const draftKey = JSON.stringify(["guest", "narration", "p1", "episode"]);
const detail = {
    episode: { id: "episode", title: "第一集", durationMs: 3000, revision: 5 },
    renderHash: "render-1",
    stateHash: "state-1",
    cut: { captions: true, volume: 0.5, audioOffsetMs: -50, trims: {} },
    assets: [],
    shots: clips.map((item, i) => ({ id: item.id, startMs: item.startMs, endMs: item.endMs, assetIds: [], resourceId: "video-" + i, action: item.title, sourceInMs: 500 })),
    videoTakes: Object.fromEntries(clips.map(({ id }, i) => [id, [{ resourceId: "video-" + i, durationMs: 4500, contentDurationMs: 1000 }]])),
    cues: [
        { id: "cue1", text: "原文一", startMs: 0, endMs: 1200 },
        { id: "cue2", text: "原文二", startMs: 1500, endMs: 2700 },
    ],
} as NarrationDetail;
const save = mock(async (_input: NarrationFinalInput, _signal: AbortSignal) => {});
const openShot = mock((_id: string) => {});
const read = spyOn(cutMedia, "readCutDraft").mockResolvedValue(null);
const write = spyOn(cutMedia, "writeCutDraft").mockResolvedValue(undefined);
const upload = spyOn(resources, "uploadResourceFile").mockResolvedValue({ id: "uploaded" } as never);
const download = spyOn(cutMedia, "downloadCutFile").mockImplementation(() => {});
spyOn(cutMedia, "cutAssetUrl").mockResolvedValue({ url: "/preview.mp4", release: () => {} });
spyOn(cutMedia, "cutLocalThumbnails").mockResolvedValue([]);
spyOn(resources, "getResourceAccess").mockResolvedValue({ url: "/saved.mp4" } as never);
async function showFinal(key: string, data: NarrationDetail = detail, soundMode?: "silent" | "audible") {
    await act(async () =>
        root.render(
            <App>
                <NarrationFinalView key={key} project={{ ...project, settings: { ...project.settings, soundMode } }} detail={data} episodeNumber={1} onOpenStudio={() => {}} onOpenShot={openShot} onPublish={save} />
            </App>,
        ),
    );
}
const duration = () => host.querySelector('[aria-label="时间线播放头"]')?.getAttribute("max");
const textButton = (label: string) => [...host.querySelectorAll("button")].find((b) => b.textContent?.trim() === label);

test("成片仅使用短剧时间线，保留原声和取用起点，本机草稿可恢复", async () => {
    await showFinal("shared", detail, "audible");
    expect(read).toHaveBeenCalledWith(draftKey);
    expect(duration()).toBe("3000");
    expect(host.querySelector('[aria-label="剪辑时间线"]')).not.toBeNull();
    await clickText("精剪");
    await clickText("看分镜");
    expect(openShot).toHaveBeenCalledWith("a");
    await clickText("混音");
    expect(host.textContent).toContain("此段响度匹配");
    expect(host.textContent).toContain("试听成片混音");
    await clickText("字幕");
    expect(textButton("导入 SRT")).toBeDefined();
    expect(textButton("按 SRT 剪辑")).toBeUndefined();
    expect(detail.cues).toHaveLength(2);
    await click("复制片段");
    expect(duration()).toBe("4000");
    const [key, draft] = write.mock.calls.at(-1)!;
    expect(key).toBe(draftKey);
    expect(draft.clips.map((c) => [c.inMs, c.outMs, c.volume])).toEqual(Array(4).fill([500, 1500, 1]));
    expect(draft.captions).toBeUndefined();
    await click("撤销");
    expect(duration()).toBe("3000");
    read.mockResolvedValueOnce(draft);
    await showFinal("reopened");
    expect(duration()).toBe("4000");
    expect(host.textContent).toContain("已恢复本机草稿");
    await clickText("本机导出 MP4");
    expect(renderTimeline.mock.calls.at(-1)?.[0].clips.map((c) => c.volume)).toEqual([1, 1, 1, 1]);
    expect(upload).not.toHaveBeenCalled();
    await clickText("上传并保存为本集成片");
    expect(save.mock.calls.at(-1)?.[0]).toEqual({ resourceId: "uploaded", renderHash: "render-1", expectedStateHash: "state-1", source: "timeline", durationMs: 4000 });
    expect(download.mock.calls.at(-1)?.[1]).toBe("项目-第1集-剪辑版.mp4");
});

test("原片与分镜入口独立，按分镜合成不带自由剪辑，变更后不能登记旧版", async () => {
    const film = { ...detail, final: { resourceId: "saved", durationMs: 5200, source: "timeline" as const, renderHash: "render-1", savedAt: "now" } };
    await showFinal("film", film);
    expect(host.querySelector('video[aria-label="本集成片"]')).not.toBeNull();
    expect(duration()).toBeUndefined();
    await clickText("继续剪辑");
    expect(duration()).toBe("5200");
    await showFinal("segments", film);
    await clickText("从分镜开始剪辑");
    expect(duration()).toBe("3000");
    await click("复制片段");
    await clickText("按分镜在本机合成 MP4");
    expect(renderTimeline.mock.calls.at(-1)?.[0].clips.map((c) => c.asset.segmentId)).toEqual(["a", "b", "c"]);
    expect(renderTimeline.mock.calls.at(-1)?.[0].clips.map((c) => c.volume)).toEqual([0, 0, 0]);
    await clickText("上传并保存为本集成片");
    expect(save.mock.calls.at(-1)?.[0]).toMatchObject({ source: "storyboard", durationMs: 3000 });
    await showFinal("version");
    await clickText("本机导出 MP4");
    await showFinal("version", { ...detail, stateHash: "updated" });
    expect(textButton("上传并保存为本集成片")?.disabled).toBe(true);
    expect(host.textContent).toContain("重新导出后保存");
});

test("按分镜跳过缺段，空集可以导入；待复核时仍使用共用工作区，不能登记正式成片", async () => {
    await showFinal("missing", { ...detail, shots: detail.shots.map((s, i) => (i === 1 ? { ...s, resourceId: undefined } : s)) });
    expect(duration()).toBe("2000");
    expect(host.textContent).toContain("跳过 1 段未就绪视频");
    await clickText("按分镜在本机合成 MP4");
    expect(renderTimeline.mock.calls.at(-1)?.[0].clips.map((c) => c.asset.segmentId)).toEqual(["a", "c"]);
    expect(textButton("上传并保存为本集成片")).toBeUndefined();
    await showFinal("empty", { ...detail, shots: [] });
    expect(textButton("导入视频")?.disabled).toBe(false);
    expect(host.querySelector("details")).toBeNull();
    await showFinal("review", { ...detail, needsReview: true });
    expect(button("复制片段").disabled).toBe(false);
    expect(textButton("按 SRT 剪辑")).toBeUndefined();
    await clickText("本机导出 MP4");
    expect(textButton("上传并保存为本集成片")).toBeUndefined();
});

test("没有正片标记时使用真实素材时长，不绑定 SRT，过长标记按素材末尾截断", async () => {
    const videoTakes = { ...detail.videoTakes };
    videoTakes.a = [{ ...videoTakes.a[0], contentDurationMs: undefined }];
    videoTakes.b = [{ ...videoTakes.b[0], contentDurationMs: 6000 }];
    await showFinal("media-duration", { ...detail, videoTakes });
    expect(duration()).toBe("9000");
    await clickText("按分镜在本机合成 MP4");
    await clickText("上传并保存为本集成片");
    expect(save.mock.calls.at(-1)?.[0]).toMatchObject({ source: "storyboard", durationMs: 9000 });
});

test("登记失败展示原因，重试沿用已上传的成片资源", async () => {
    await showFinal("retry");
    const before = upload.mock.calls.length;
    save.mockRejectedValueOnce(new Error("本集成片登记失败"));
    await clickText("本机导出 MP4");
    await clickText("上传并保存为本集成片");
    expect(host.textContent).toContain("本集成片登记失败");
    await clickText("上传并保存为本集成片");
    expect(upload.mock.calls.length).toBe(before + 1);
    expect(save.mock.calls.at(-1)?.[0]).toEqual(save.mock.calls.at(-2)?.[0]);
    expect(host.textContent).toContain("已保存为本集成片");
});
