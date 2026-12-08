import { afterAll, expect, mock, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationCutSettings } from "../../src/lib/narration/cut";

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

async function clickText(label: string) {
    const target = [...host.querySelectorAll("button")].find((element) => element.textContent?.replace(/\s/g, "") === label.replace(/\s/g, ""));
    expect(target, label).toBeDefined();
    await act(async () => (target as unknown as HTMLButtonElement).click());
}

test("真实精剪控件支持等分、移除、撤销、重置和保存，SRT 与配音时码不动", async () => {
    const items = clips.map((clip, index) => ({ ...clip, url: `/video-${index}.mp4`, resourceId: `video-${index}`, sourceDurationMs: 5000 }));
    const subtitles = [{ id: "cue", startMs: 123, endMs: 2345, text: "SRT 固定时码" }];
    let saved: NarrationCutSettings | undefined;
    await act(async () =>
        root.render(
            <NarrationCut
                key="editor"
                episodeId="editor"
                revision={1}
                clips={items}
                subtitles={subtitles}
                durationMs={3000}
                renderHash="hash"
                initialCut={{ trims: {}, audioOffsetMs: -500, volume: 0.8, captions: true }}
                onSave={async (value) => {
                    saved = value;
                }}
                onPublish={async () => {}}
            />,
        ),
    );
    await clickText("精剪");
    await clickText("等分");
    expect(host.textContent).toContain("4 段");
    await clickText("移除画面");
    expect(button("生成成片预览").disabled).toBe(true);
    await click("撤销剪辑修改");
    expect(button("生成成片预览").disabled).toBe(false);
    await clickText("素材");
    await clickText("按当前分镜重置画面");
    expect(host.textContent).toContain("3 段");
    await click("撤销剪辑修改");
    expect(host.textContent).toContain("4 段");
    await click("保存剪辑");
    expect(saved?.editClips?.map((clip) => [clip.startMs, clip.endMs])).toEqual([
        [0, 500],
        [500, 1000],
        [1000, 2000],
        [2000, 3000],
    ]);
    expect(saved?.audioOffsetMs).toBe(-500);
    expect(saved?.volume).toBe(0.8);
    expect(subtitles).toEqual([{ id: "cue", startMs: 123, endMs: 2345, text: "SRT 固定时码" }]);
    expect(button("保存剪辑").disabled).toBe(true);
});

test("远端版本变化保留未保存精剪，并禁止覆盖保存和生成", async () => {
    const items = clips.map((clip, index) => ({ ...clip, resourceId: `video-${index}`, sourceDurationMs: 5000 }));
    const render = (revision: number) => <NarrationCut key="conflict" episodeId="conflict" revision={revision} clips={items} subtitles={[]} durationMs={3000} renderHash={`hash-${revision}`} onSave={async () => {}} onPublish={async () => {}} />;
    await act(async () => root.render(render(1)));
    await clickText("精剪");
    await clickText("等分");
    await act(async () => root.render(render(2)));
    expect(host.textContent).toContain("4 段");
    expect(host.textContent).toContain("本集内容已更新，本地剪辑修改已保留");
    expect(button("保存剪辑").disabled).toBe(true);
    expect(button("生成成片预览").disabled).toBe(true);
});
