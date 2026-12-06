import { afterAll, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";

const dom = new Window({ url: "http://localhost" });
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
let media: { playing: boolean; onTime: (ms: number) => void };
mock.module("../../src/pages/narration/narration-cut-preview", () => ({
    default: (props: typeof media) => {
        media = props;
        return null;
    },
}));
const { default: NarrationCut } = await import("../../src/pages/narration/narration-cut");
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
async function mount(items = clips, needsReview = false) {
    await act(async () => root.render(<NarrationCut key={JSON.stringify([items, needsReview])} episodeId="episode" revision={1} clips={items} subtitles={[]} durationMs={3000} renderHash="hash" needsReview={needsReview} onPublish={async () => {}} />));
}
afterAll(async () => {
    await act(async () => root.unmount());
    dom.happyDOM.abort();
});

test("已有镜头可播放，缺失镜头暂停提示，后续已有镜头可恢复，生成仍禁用", async () => {
    await mount();
    expect(button("播放预览").disabled).toBe(false);
    expect(button("生成成片预览").disabled).toBe(true);
    await click("播放预览");
    expect(media.playing).toBe(true);
    await act(async () => media.onTime(1000));
    expect(media.playing).toBe(false);
    expect(host.textContent).toContain("「镜头 2」暂无视频，预览已暂停");
    expect(button("播放预览").disabled).toBe(true);
    await click("下一个镜头");
    expect(button("播放预览").disabled).toBe(false);
    expect(host.textContent).not.toContain("预览已暂停");
    await click("播放预览");
    expect(media.playing).toBe(true);
    await act(async () => media.onTime(3000));
    expect(media.playing).toBe(false);
    await click("播放预览");
    expect(media.playing).toBe(true);
    expect(host.querySelector("output")?.textContent).toBe("00:00.000");
});

test("视频齐全时跨镜连续播放且允许生成，需复核时仍禁止播放", async () => {
    const complete = clips.map((clip) => ({ ...clip, url: clip.url || "/two.mp4" }));
    await mount(complete);
    expect(button("生成成片预览").disabled).toBe(false);
    await click("播放预览");
    await act(async () => media.onTime(1000));
    expect(media.playing).toBe(true);
    await click("暂停预览");
    expect(media.playing).toBe(false);
    await mount(complete, true);
    expect(button("播放预览").disabled).toBe(true);
    expect(button("生成成片预览").disabled).toBe(true);
});

test("结尾重播仍需第一镜有视频", async () => {
    await mount(clips.map((clip, index) => (index === 0 ? { ...clip, url: "" } : clip)));
    expect(button("播放预览").disabled).toBe(true);
    await click("下一个镜头");
    await click("下一个镜头");
    await click("播放预览");
    await act(async () => media.onTime(3000));
    expect(button("播放预览").disabled).toBe(true);
});
