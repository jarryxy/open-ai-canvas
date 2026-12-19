import { afterAll, expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationDetail, NarrationSettings, NarrationShot } from "../../src/services/api/narration";

const dom = new Window({ url: "http://localhost/narration/p" });
for (const [key, value] of Object.entries({
    window: dom,
    document: dom.document,
    navigator: dom.navigator,
    localStorage: dom.localStorage,
    HTMLElement: dom.HTMLElement,
    HTMLInputElement: dom.HTMLInputElement,
    HTMLTextAreaElement: dom.HTMLTextAreaElement,
    ResizeObserver: dom.ResizeObserver,
    requestAnimationFrame: dom.requestAnimationFrame.bind(dom),
    cancelAnimationFrame: dom.cancelAnimationFrame.bind(dom),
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
dom.localStorage.setItem("narration-board-layout", "grid");
const { act, useState } = await import("react");
const { createRoot } = await import("react-dom/client");
const { MemoryRouter } = await import("react-router");
const { QueryClient, QueryClientProvider } = await import("@tanstack/react-query");
const { App, ConfigProvider } = await import("antd");
const { http } = await import("../../src/services/api/request");
const { useUserStore } = await import("../../src/stores/use-user-store");
const { default: Studio } = await import("../../src/pages/narration/narration-studio-view");
const { NarrationSegmentShots } = await import("../../src/pages/narration/narration-segment-shots");
const { applyNarrationShotEdit } = await import("../../src/lib/narration/cue-editing");
useUserStore.setState({ user: { id: "owner" } as NonNullable<ReturnType<typeof useUserStore.getState>["user"]> });
const requests: { path: string; input: unknown }[] = [];
const get = spyOn(http, "get").mockImplementation(async () => ({ models: [], channels: [], options: { text: [], image: [], video: [] } }));
const post = spyOn(http, "post").mockImplementation(async (path, input) => {
    requests.push({ path, input });
    return path.endsWith("video-prepare")
        ? {
              header: "完整静音请求与绑定",
              prompt: "完整静音请求与绑定\n\n推进",
              mode: "video",
              config: { videoSeconds: "5", videoResolution: "720p", narrationOperation: "reference_to_video" },
              references: [{ id: "room", name: "办公室", storageKey: "resource:room-image" }],
          }
        : { id: "task" };
});
const detail = {
    episode: { id: "e", revision: 1, title: "第一集", durationMs: 2700 },
    stateHash: "state-1",
    cues: [{ id: "c", startMs: 0, endMs: 2700, text: "他推门进来" }],
    assets: [{ id: "room", kind: "scene", name: "办公室", description: "", imagePrompt: "" }],
    shots: [{ id: "s", startMs: 0, endMs: 2700, cueIds: ["c"], assetIds: ["room"], action: "推门", imagePrompt: "门口", videoPrompt: "推进", resourceId: "new-video" }],
    tasks: [],
    needsReview: false,
    cut: {},
    videoTakes: { s: [{ id: "old", resourceId: "old-video", durationMs: 5000, source: "generated", createdAt: "2026-12-06T00:00:00Z" }] },
} as unknown as NarrationDetail;
const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
const host = dom.document.createElement("div");
dom.document.body.append(host);
const root = createRoot(host as unknown as HTMLElement);
let restored = "";

test("旧作品默认静音，切换声音只联动默认技能，保留自定义和已清空的步骤", async () => {
    const { NarrationWorkflowSettings } = await import("../../src/pages/narration/narration-workflow-settings");
    const builtIn = { skillId: "yingce-narration-workflow", skillName: "影策文案解说制作工作流", path: "references/studio-assets.md" };
    const original: NarrationSettings = {
        concurrency: 2,
        videoContinuity: "smart",
        models: { video: { logicalModelId: "movie" } },
        skills: { bible: builtIn, script: { ...builtIn, path: "references/other.md" }, prompt: { skillId: "my-own", skillName: "我的技能", path: "references/studio-video-prompt.md" } },
    };
    let current = original;
    function Workflow() {
        const [settings, set] = useState(original);
        current = settings;
        return <NarrationWorkflowSettings settings={settings} onChange={set} />;
    }
    await act(async () =>
        root.render(
            <App>
                <Workflow />
            </App>,
        ),
    );
    const options = () => [...host.querySelectorAll<HTMLButtonElement>('[aria-label="声音模式"] [role="radio"]')];
    expect(options().map((option) => option.textContent)).toEqual(["静音模式", "有声模式"]);
    expect(options()[0].getAttribute("aria-checked")).toBe("true");
    await act(async () => options()[1].click());
    expect(options()[1].getAttribute("aria-checked")).toBe("true");
    expect(host.textContent).toContain("解说配音在成片页单独导入");
    expect(current).toEqual({ ...original, soundMode: "audible", skills: { ...original.skills, bible: { ...builtIn, skillId: "yingce-narration-audio-dialogue", skillName: "影策文案解说制作工作流（带音效、对话）" } } });
    expect(original.skills?.bible?.skillId).toBe("yingce-narration-workflow");
    await act(async () => options()[0].click());
    expect(current).toEqual({ ...original, soundMode: "silent" });
    const { withNarrationSound } = await import("../../src/lib/narration/sound");
    expect(withNarrationSound({ ...original, skills: {} }, "audible").skills).toEqual({});
    await act(async () => root.render(null));
});

test("片场批量分析默认保留已有选择和视频，仅调整跟随作品的段落", async () => {
    const { NarrationContinuityBatch } = await import("../../src/pages/narration/narration-continuity");
    const shots: NarrationShot[] = [detail.shots[0], { ...detail.shots[0], id: "b", continuity: "restart" }, { ...detail.shots[0], id: "c" }];
    let saved: NarrationShot[] = [];
    await act(async () =>
        root.render(
            <App>
                <NarrationContinuityBatch
                    followsSmart={false}
                    detail={{ ...detail, shots, continuityPlan: { b: { mode: "scene_tail", reason: "同场" }, c: { mode: "reframe", reason: "换构图" } } }}
                    disabled={false}
                    save={async (updates) => {
                        saved = updates;
                    }}
                />
            </App>,
        ),
    );
    await act(async () => host.querySelector("button")!.click());
    const modal = dom.document.querySelector(".ant-modal")!;
    expect(modal.textContent).toContain("参考前镜起幅");
    expect([...modal.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].map((c) => c.checked)).toEqual([false, true]);
    await act(async () => modal.querySelector<HTMLButtonElement>(".ant-modal-footer .ant-btn-primary")!.click());
    expect(saved).toEqual([shots[0], shots[1], { ...shots[2], continuity: "smart" }]);
    await act(async () => root.render(null));
});

test("审片提示依据当前素材入点、相邻分镜与接戏状态", async () => {
    const { narrationReviewChecks } = await import("../../src/pages/narration/narration-studio-review");
    const shot = detail.shots[0];
    const testDetail: NarrationDetail = {
        ...detail,
        shots: [
            { ...shot, id: "before", resourceId: undefined },
            { ...shot, startMs: 2700, endMs: 5200, sourceInMs: 501, continuity: "scene_tail" },
        ],
        videoTakes: { s: [{ id: "current", resourceId: "new-video", source: "generated", createdAt: "", durationMs: 3000 }] },
    };
    expect(narrationReviewChecks(testDetail, 1)).toEqual(["时长不足", "衔接待核", "动作重复待核"]);
    testDetail.shots[1].sourceInMs = 500;
    testDetail.shots[1].continuity = "restart";
    testDetail.shots[1].action = "停下脚步";
    expect(narrationReviewChecks(testDetail, 1)).toEqual([]);
});

test("文案解说运镜档位只描述必要跟拍，默认固定机位", async () => {
    const { NarrationStoryboardRules } = await import("../../src/pages/narration/narration-storyboard-rules");
    const { narrationStoryboard } = await import("../../src/lib/narration/storyboard");
    for (const [cameraMotion, hint] of [
        [2, "换景别直接切镜"],
        [5, "对话和反应保持固定构图"],
        [10, "静止表演仍保持固定机位"],
    ] as const) {
        const storyboard = cameraMotion === 2 ? undefined : { ...narrationStoryboard(), cameraMotion };
        let strategy: string | undefined;
        await act(async () =>
            root.render(
                <QueryClientProvider client={client}>
                    <NarrationStoryboardRules
                        settings={{ models: {}, concurrency: 1, storyboard }}
                        onChange={(next) => {
                            strategy = next.storyboard?.generationStrategy;
                        }}
                    />
                </QueryClientProvider>,
            ),
        );
        expect(host.textContent).toContain(hint);
        const prefer = [...host.querySelectorAll("button")].find((button) => button.textContent?.includes("优先组合"))!;
        await act(async () => prefer.click());
        expect(strategy).toBe("prefer");
        expect(host.textContent).not.toMatch(/缓推|推近|快速推拉/);
    }
});

test("真实分镜编辑可选择字幕、联动切点并保存，非法范围保留草稿", async () => {
    const source = {
        ...detail,
        cues: [
            { id: "c1", startMs: 0, endMs: 1000, text: "开门" },
            { id: "c2", startMs: 1000, endMs: 2000, text: "坐下" },
            { id: "c3", startMs: 2000, endMs: 3000, text: "回头" },
        ],
        shots: [
            { ...detail.shots[0], endMs: 1000, cueIds: ["c1"] },
            { ...detail.shots[0], id: "next", startMs: 1000, endMs: 3000, cueIds: ["c2", "c3"] },
        ],
    };
    let saved: NarrationShot[] = [];
    function Editor() {
        const [draft, setDraft] = useState(source.shots[0]);
        return (
            <App>
                <NarrationSegmentShots
                    detail={source}
                    shot={draft}
                    disabled={false}
                    onChange={setDraft}
                    onSave={async () => {
                        saved = applyNarrationShotEdit(source.shots, draft, source.cues);
                    }}
                />
            </App>
        );
    }
    await act(async () => root.render(<Editor />));
    await click("编辑");
    const select = dom.document.querySelector('[aria-label="选择对应字幕"]');
    expect(select).not.toBeNull();
    await act(async () => select!.dispatchEvent(new dom.MouseEvent("mousedown", { bubbles: true })));
    await flush();
    const choose = async (text: string) => {
        const option = [...dom.document.querySelectorAll<HTMLElement>(".ant-select-item-option")].find((node) => node.textContent?.includes(text));
        expect(option, text).toBeDefined();
        await act(async () => option!.click());
        await flush();
    };
    await choose("坐下");
    await click("应用字幕选择");
    expect(dom.document.querySelector(".drama-sdx-shot-time")?.textContent).toBe("0s–2s");
    await choose("回头");
    await click("应用字幕选择");
    expect(dom.document.querySelector('[role="alert"]')?.textContent).toContain("时长");
    expect(dom.document.querySelector(".drama-sdx-shot-time")?.textContent).toBe("0s–2s");
    await choose("回头");
    await click("完成");
    expect(saved.map((shot) => [shot.startMs, shot.endMs, shot.cueIds])).toEqual([
        [0, 2000, ["c1", "c2"]],
        [2000, 3000, ["c3"]],
    ]);
    expect(source.cues.map((cue) => cue.text)).toEqual(["开门", "坐下", "回头"]);
    expect(dom.document.querySelector('[aria-label="选择对应字幕"]')).toBeNull();
    await act(async () => root.render(<></>));
});

test("其他镜头运行时可编辑当前段提示词，仍锁定结构操作与同段任务", async () => {
    const running = { ...detail, videoRequestSeconds: { s: 5 }, tasks: [{ kind: "video", targetId: "other", revision: 1, applied: false, task: { status: "running" } }] } as NarrationDetail;
    const render = async (value: NarrationDetail) => {
        await act(async () =>
            root.render(
                <MemoryRouter>
                    <QueryClientProvider client={client}>
                        <ConfigProvider>
                            <App>
                                <Studio
                                    key="conflict-check"
                                    detail={value}
                                    busy={false}
                                    aspectRatio="9:16"
                                    canGenerate
                                    defaultVideoModel={{ provider: "system", model: "video-test" }}
                                    promptModel={{ provider: "system", model: "text-test" }}
                                    onSave={async () => {}}
                                    onSaveSegments={async () => {}}
                                    onGenerate={async () => {}}
                                    onUpload={async () => {}}
                                    onRestore={async () => {}}
                                    onOpenCanvas={async () => {}}
                                />
                            </App>
                        </ConfigProvider>
                    </QueryClientProvider>
                </MemoryRouter>,
            ),
        );
        await flush();
    };
    await render(running);
    expect(host.textContent).toContain("请求时长 5s");
    expect(host.textContent).toContain("批量重写提示词");
    await click("办公室");
    const button = (label: string) => {
        const found = [...dom.document.querySelectorAll<HTMLButtonElement>("button")].find((node) => node.textContent?.includes(label));
        expect(found, label).toBeDefined();
        return found!;
    };
    expect(button("重新生成视频").disabled).toBe(false);
    expect(button("AI 重新撰写").disabled).toBe(false);
    expect(button("精修镜头").disabled).toBe(false);
    expect(button("上传镜头视频").disabled).toBe(true);
    const input = () => dom.document.querySelector('.drama-sdx-editor [role="textbox"]')!;
    expect(input().getAttribute("aria-readonly")).toBe("false");
    await render({ ...running, tasks: [{ ...running.tasks[0], targetId: "s" }] });
    expect(input().getAttribute("aria-readonly")).toBe("true");
    expect(button("视频生成中").disabled).toBe(true);
    expect(button("AI 重新撰写").disabled).toBe(true);
    await act(async () => root.render(<></>));
});
async function flush() {
    await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 25));
    });
}
async function click(text: string) {
    const buttons = [...dom.document.querySelectorAll("button")].filter((node) => node.textContent?.trim() === text && !node.closest(".ant-popover-hidden") && !node.disabled);
    const button = text === "OK" ? buttons.at(-1) : buttons[0];
    expect(button, text).toBeDefined();
    await act(async () => button!.click());
    await flush();
}
afterAll(async () => {
    await act(async () => root.unmount());
    client.clear();
    get.mockRestore();
    post.mockRestore();
    await dom.happyDOM.abort();
});
test("本段请求可预览，重写只发送目标段；预览旧视频不自动采用", async () => {
    await act(async () =>
        root.render(
            <MemoryRouter>
                <QueryClientProvider client={client}>
                    <ConfigProvider>
                        <App>
                            <Studio
                                detail={detail}
                                busy={false}
                                aspectRatio="9:16"
                                videoModelControl={null}
                                defaultVideoModel={{ provider: "system", model: "video-test", label: "测试模型" }}
                                promptModel={{ provider: "system", model: "text-test", label: "文本模型" }}
                                canGenerate
                                onSave={async () => {}}
                                onSaveSegments={async () => {}}
                                onGenerate={async () => {}}
                                onUpload={async () => {}}
                                onRestore={async (_shot, take) => {
                                    restored = take.id;
                                }}
                                onOpenCanvas={async () => {}}
                            />
                        </App>
                    </ConfigProvider>
                </QueryClientProvider>
            </MemoryRouter>,
        ),
    );
    await click("办公室");
    await flush();
    const sections = [...dom.document.querySelectorAll(".drama-sdx-main > section")];
    expect(sections[0]?.classList.contains("drama-sdx-toolbar")).toBe(true);
    expect(sections[1]?.getAttribute("aria-label")).toBe("本段参考资产");
    expect(sections[2]?.getAttribute("aria-label")).toBe("完整视频提示词");
    expect(sections[3]?.getAttribute("aria-label")).toBe("生成依据回执");
    expect(sections[4]?.getAttribute("aria-label")).toBe("本段镜头");
    const review = dom.document.querySelector('[aria-label="本机审片标记"]')!;
    const mark = [...review.querySelectorAll("button")].find((item) => item.textContent === "提前揭露")!;
    await act(async () => mark.click());
    expect(mark.getAttribute("aria-pressed")).toBe("true");
    const cue = [...review.closest("details")!.querySelectorAll("button")].find((item) => item.textContent?.includes("0.000–2.700 秒"))!;
    expect(cue.textContent).toContain("他推门进来");
    const mainVideo = dom.document.querySelector("video")!;
    mainVideo.currentTime = 1.5;
    await act(async () => cue.click());
    expect(mainVideo.currentTime).toBe(0);
    expect(dom.document.querySelector('[aria-label="按审片问题筛选"]')).toBeTruthy();
    expect(dom.document.querySelectorAll('[aria-label="本段镜头"] .drama-sdx-shot')).toHaveLength(1);
    expect(dom.document.querySelector('[aria-label="本段镜头"] .drama-sdx-shot-body')?.textContent).toContain("推门");
    expect(dom.document.querySelector('[aria-label="上一段"]')?.classList.contains("ant-btn-text")).toBe(false);
    expect(dom.document.querySelector('[aria-label="本段视频"] .drama-sg-video > video')).not.toBeNull();
    expect(dom.document.querySelector(".drama-reference-settings")?.hasAttribute("open")).toBe(false);
    await click("查看原文");
    expect(dom.document.body.textContent).toContain("完整静音请求与绑定");
    expect(dom.document.querySelector(".drama-sdx-toolbar-row")?.textContent).toContain("5s");
    expect(dom.document.querySelector(".drama-sd-pane-foot")?.textContent).toContain("提示词");
    expect(requests[0].input).toMatchObject({ targetId: "s", expectedStateHash: "state-1" });
    await click("AI 重新撰写（可选）");
    await click("OK");
    expect(requests.find((item) => item.path.endsWith("/tasks"))?.input).toMatchObject({ kind: "prompts", targetId: "s", revision: 1 });
    await click("重新生成视频");
    await click("OK");
    expect(requests.filter((item) => item.path.endsWith("/tasks")).at(-1)?.input).toMatchObject({ kind: "video", targetId: "s", revision: 1 });
    await act(async () => (dom.document.querySelector('[aria-label="预览 V1"]') as unknown as HTMLButtonElement).click());
    await flush();
    expect(dom.document.querySelector(".drama-sdx-preview-banner")?.textContent).toContain("当前版本未改");
    expect(dom.document.querySelector('[aria-label="本机审片标记"]')).toBeNull();
    expect(restored).toBe("");
    expect(dom.document.querySelector('video[aria-label="镜头视频预览"]')?.getAttribute("src")).toContain("old-video");
    await click("设为当前");
    const confirm = [...dom.document.querySelectorAll(".ant-popconfirm-buttons .ant-btn-primary")].findLast((button) => button.textContent?.trim() === "设为当前") as unknown as HTMLButtonElement;
    await act(async () => confirm.click());
    await flush();
    expect(restored).toBe("old");
    expect(requests.some((item) => item.path.endsWith("/settings"))).toBe(false);
});

test("精修菜单分发真实目标，空视频不显示入片时长，保存失败保持编辑", async () => {
    let target = "";
    const empty = { ...detail, shots: [{ ...detail.shots[0], resourceId: undefined }], videoTakes: {} };
    await act(async () =>
        root.render(
            <MemoryRouter>
                <QueryClientProvider client={client}>
                    <ConfigProvider>
                        <App>
                            <Studio
                                key="empty"
                                detail={empty}
                                busy={false}
                                aspectRatio="9:16"
                                videoModelControl={null}
                                canGenerate
                                onSave={async () => {
                                    throw new Error("保存失败测试");
                                }}
                                onSaveSegments={async () => {}}
                                onRestore={async () => {}}
                                onGenerate={async () => {}}
                                onUpload={async () => {}}
                                onOpenCanvas={async (_shot, editor) => {
                                    target = editor || "canvas";
                                }}
                            />
                        </App>
                    </ConfigProvider>
                </QueryClientProvider>
            </MemoryRouter>,
        ),
    );
    await click("办公室");
    expect(dom.document.querySelector(".drama-sdx-facts dd")?.textContent).toBe("—");
    await click("精修镜头");
    const menu = [...dom.document.querySelectorAll('[role="menuitem"]')].find((item) => item.textContent?.includes("动画时间轴"));
    expect(menu).toBeDefined();
    await act(async () => (menu as unknown as HTMLElement).click());
    await flush();
    expect(target).toBe("timeline");
    await click("镜");
    expect(dom.document.querySelectorAll(".drama-sdx-shot")).toHaveLength(2);
    await click("完成");
    expect(dom.document.body.textContent).toContain("保存失败测试");
    expect(dom.document.querySelectorAll(".drama-sdx-shot.is-editing")).toHaveLength(1);
    expect(dom.document.querySelector('[aria-label="镜头 2 动作"]')).not.toBeNull();
});

test("片场将一镜改为三镜，只在确认后提交一次预览过的整段候选", async () => {
    const service = await import("../../src/services/narration-prompt-rewrite");
    const frames = ["推门", "停住", "抬眼"].map((action, i) => ({ id: "frame-" + i, startMs: i * 900, endMs: (i + 1) * 900, cueIds: ["c"], assetIds: ["room"], action, imagePrompt: "门口", camera: "固定", shotSize: "近景", movement: "停稳" }));
    const shot = { ...detail.shots[0], frames, action: "推门；停住；抬眼", videoPrompt: "开门后直接切到反应。", assetsStale: true };
    const patch = { revision: 1, expectedStateHash: detail.stateHash, rewrite: { mode: "smart" as const, targetId: "s", candidate: JSON.stringify({ frames, videoPrompt: shot.videoPrompt }), referenceIds: ["room"] } };
    const rewrite = spyOn(service, "rewriteNarrationPrompt").mockResolvedValue({ shot, patch });
    const saves: unknown[][] = [];
    function Scene() {
        const [episode, setEpisode] = useState(detail);
        return (
            <Studio
                detail={episode}
                busy={false}
                aspectRatio="9:16"
                canGenerate
                defaultVideoModel={{ provider: "system", model: "video-test" }}
                promptModel={{ provider: "system", model: "text-test" }}
                onSave={async (...args) => {
                    saves.push(args);
                    setEpisode({ ...detail, episode: { ...detail.episode, revision: 2 }, stateHash: "adopted", shots: [shot] });
                }}
                onSaveSegments={async () => {}}
                onGenerate={async () => {
                    throw new Error("不应调用视频生成");
                }}
                onUpload={async () => {}}
                onRestore={async () => {}}
                onOpenCanvas={async () => {}}
            />
        );
    }
    try {
        await act(async () =>
            root.render(
                <MemoryRouter>
                    <QueryClientProvider client={client}>
                        <App>
                            <Scene />
                        </App>
                    </QueryClientProvider>
                </MemoryRouter>,
            ),
        );
        await click("办公室");
        await flush();
        const textarea = dom.document.querySelector('[aria-label="提示词修改要求"]')!;
        await act(async () => {
            Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(textarea, "本段分三镜，直接切到反应");
            textarea.dispatchEvent(new dom.Event("input", { bubbles: true }));
        });
        await click("生成修改候选");
        expect(rewrite).toHaveBeenCalledTimes(1);
        expect(saves).toHaveLength(0);
        expect(dom.document.querySelectorAll(".drama-sdx-shot")).toHaveLength(1);
        expect(dom.document.querySelector('[aria-label="本段镜头修改对比"]')?.textContent).toContain("3 镜");
        await click("采用全部修改");
        expect(saves).toEqual([[shot, 1, patch]]);
        expect(dom.document.querySelectorAll(".drama-sdx-shot")).toHaveLength(3);
        expect(dom.document.querySelector('[aria-label="本段镜头"]')?.textContent).toContain("抬眼");
        expect(dom.document.querySelector('[aria-label="AI 修改候选"]')).toBeNull();
        expect(rewrite).toHaveBeenCalledTimes(1);
    } finally {
        await act(async () => root.render(<></>));
        rewrite.mockRestore();
    }
});

test("AI 候选生成不自动保存，采用失败保留候选，源内容变化阻止采用", async () => {
    const service = await import("../../src/services/narration-prompt-rewrite");
    const frame = { id: "f", cueIds: ["c"], assetIds: ["room"], action: "推门", imagePrompt: "门口", camera: "固定", shotSize: "中景", movement: "手扶门框", startMs: 0, endMs: 900 };
    const linked = { ...detail.shots[0], frames: [frame, { ...frame, id: "g", startMs: 900, endMs: 2700, action: "抬眼", shotSize: "特写" }], videoPrompt: "新的候选提示词" };
    const patch = { revision: 1, expectedStateHash: "state-1", rewrite: { mode: "smart" as const, targetId: "s", candidate: "分镜及正文", referenceIds: [] } };
    const rewrite = spyOn(service, "rewriteNarrationPrompt").mockResolvedValue({ shot: linked, patch });
    const { NarrationPromptRewrite } = await import("../../src/pages/narration/narration-prompt-rewrite");
    let applied = 0;
    const prepared = { header: "设定", prompt: "设定\n\n推进", mode: "video", config: {}, choice: {}, references: [] };
    async function render(shot = detail.shots[0]) {
        await act(async () =>
            root.render(
                <NarrationPromptRewrite
                    detail={detail}
                    shot={shot}
                    prepared={prepared}
                    model={{ model: "text" }}
                    applyDisabled={false}
                    onApply={async (candidate) => {
                        expect(candidate).toEqual({ shot: linked, patch });
                        applied++;
                        throw new Error("候选保存失败");
                    }}
                />,
            ),
        );
    }
    try {
        await render();
        const textarea = dom.document.querySelector('[aria-label="提示词修改要求"]') as unknown as HTMLTextAreaElement;
        await act(async () => {
            Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(textarea, "强化动作");
            textarea.dispatchEvent(new dom.Event("input", { bubbles: true }) as unknown as Event);
        });
        await flush();
        await click("生成修改候选");
        expect(rewrite).toHaveBeenCalledTimes(1);
        expect(rewrite.mock.calls[0][0].mode).toBe("smart");
        const diff = dom.document.querySelector('[aria-label="本段镜头修改对比"]')?.textContent;
        for (const value of ["1 镜", "2 镜", "0.9 秒", "2.7 秒", "固定", "办公室", "抬眼", "新增"]) expect(diff).toContain(value);
        await click("按新要求继续修改");
        expect(rewrite.mock.calls[1][0].shot).toEqual(linked);
        expect(applied).toBe(0);
        expect((dom.document.querySelector('[aria-label="AI 修改候选"]') as unknown as HTMLTextAreaElement).value).toBe("新的候选提示词");
        await click("采用全部修改");
        expect(applied).toBe(1);
        expect(dom.document.body.textContent).toContain("候选保存失败");
        expect(dom.document.querySelector('[aria-label="AI 修改候选"]')).not.toBeNull();
        await render({ ...detail.shots[0], videoPrompt: "已改变正文" });
        const apply = [...dom.document.querySelectorAll("button")].find((button) => button.textContent?.includes("采用全部修改"));
        expect(apply?.disabled).toBe(true);
        await click("放弃候选");
        expect(dom.document.querySelector('[aria-label="AI 修改候选"]')).toBeNull();
        await click("重新设计本段镜头");
        await click("生成修改候选");
        expect(rewrite.mock.calls[2][0].mode).toBe("redesign");
        expect(rewrite.mock.calls[2][0].shot.videoPrompt).toBe("已改变正文");
        await click("仅修改提示词");
        expect(dom.document.querySelector('[aria-label="AI 修改候选"]')).toBeNull();
    } finally {
        rewrite.mockRestore();
    }
});

test("资产抽屉按卡片选择与恢复自动参考，不改写镜头场景关联", async () => {
    const { NarrationSegmentAssets } = await import("../../src/pages/narration/narration-segment-assets");
    const shot = { ...detail.shots[0], referenceAssetIds: ["room"] };
    let saved: string[] | undefined = ["initial"];
    await act(async () =>
        root.render(
            <QueryClientProvider client={client}>
                <App>
                    <NarrationSegmentAssets
                        detail={detail}
                        shot={shot}
                        disabled={false}
                        dirty={false}
                        onSave={async (ids) => {
                            saved = ids;
                        }}
                    />
                </App>
            </QueryClientProvider>,
        ),
    );
    await click("项目资产窗口");
    const remove = dom.document.querySelector('[aria-label="移除参考图办公室"]') as unknown as HTMLButtonElement;
    expect(remove).not.toBeNull();
    await act(async () => remove.click());
    await flush();
    expect(saved).toEqual([]);
    expect(shot.assetIds).toEqual(["room"]);
    expect(dom.document.querySelector('[aria-label="搜索资产"]')).not.toBeNull();
    expect(dom.document.body.textContent).toContain("从分集图片导入");
    await click("恢复自动参考");
    expect(saved).toBeUndefined();
});

test("流水线用当前视频的采用入点显示封面，点击仍可查看版本", async () => {
    dom.localStorage.setItem("narration-board-layout", "pipeline");
    try {
        const source = {
            ...detail,
            shots: [
                { ...detail.shots[0], sourceInMs: 750 },
                { ...detail.shots[0], id: "pending", resourceId: undefined },
            ],
        };
        await act(async () =>
            root.render(
                <MemoryRouter>
                    <QueryClientProvider client={client}>
                        <App>
                            <Studio
                                key="pipeline-cover"
                                detail={source}
                                busy={false}
                                aspectRatio="16:9"
                                videoModelControl={null}
                                canGenerate
                                onSaveSegments={async () => {}}
                                onSave={async () => {}}
                                onRestore={async () => {}}
                                onOpenCanvas={async () => {}}
                                onGenerate={async () => {}}
                                onUpload={async () => {}}
                            />
                        </App>
                    </QueryClientProvider>
                </MemoryRouter>,
            ),
        );
        const cards = host.querySelectorAll<HTMLButtonElement>(".drama-sheet-take-card");
        expect(cards).toHaveLength(2);
        expect(cards[0].textContent).not.toContain("视频与版本");
        expect(cards[0].querySelector("img")).toBeNull();
        expect(cards[1].textContent).toContain("待生成视频");
        const cover = cards[0].querySelector("video")!;
        expect(cover.getAttribute("src")).toContain("/resources/new-video/file?variant=playback");
        expect(cover.hasAttribute("controls")).toBe(false);
        Object.defineProperty(cover, "duration", { value: 5 });
        await act(async () => cover.dispatchEvent(new dom.Event("loadedmetadata")));
        expect(cover.currentTime).toBe(0.75);
        await act(async () => cards[0].click());
        await flush();
        expect(dom.document.querySelector('[aria-label="镜头视频预览"]')?.getAttribute("src")).toContain("new-video");
    } finally {
        dom.localStorage.setItem("narration-board-layout", "grid");
        await act(async () => root.render(null));
    }
});

test("长集按 24 段分页，键盘跨页及筛选后保留正确镜号", async () => {
    const long = {
        ...detail,
        episode: { ...detail.episode, id: "long-episode" },
        shots: Array.from({ length: 25 }, (_, index) => ({ ...detail.shots[0], id: `shot-${index}`, action: `长集动作 ${index}`, startMs: index * 2700, endMs: (index + 1) * 2700, assetsStale: index === 24 })),
    };
    await act(async () =>
        root.render(
            <MemoryRouter>
                <QueryClientProvider client={client}>
                    <App>
                        <Studio
                            detail={long}
                            busy={false}
                            aspectRatio="9:16"
                            videoModelControl={null}
                            canGenerate
                            onSaveSegments={async () => {}}
                            onSave={async () => {}}
                            onRestore={async () => {}}
                            onOpenCanvas={async () => {}}
                            onGenerate={async () => {}}
                            onUpload={async () => {}}
                        />
                    </App>
                </QueryClientProvider>
            </MemoryRouter>,
        ),
    );
    expect(host.querySelectorAll(".narration-studio-card")).toHaveLength(24);
    const last = host.querySelector('[data-shot-id="shot-23"]')!;
    await act(async () => {
        last.dispatchEvent(new dom.KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
        await new Promise((resolve) => setTimeout(resolve, 25));
    });
    expect(host.querySelectorAll(".narration-studio-card")).toHaveLength(1);
    expect(host.querySelector(".narration-studio-number")?.textContent).toBe("25");
    expect(host.querySelector(".narration-studio-card")?.textContent).toContain("旧版视频");
    await act(async () => host.querySelector<HTMLButtonElement>('[aria-label="上一页分镜"]')!.click());
    expect(host.querySelectorAll(".narration-studio-card")).toHaveLength(24);
    const review = [...host.querySelectorAll<HTMLButtonElement>(".narration-studio-filters button")].find((button) => button.textContent?.startsWith("旧版视频"))!;
    await act(async () => review.click());
    expect(host.querySelectorAll(".narration-studio-card")).toHaveLength(1);
    expect(host.querySelector(".narration-studio-number")?.textContent).toBe("25");
    expect(host.querySelector('[aria-label="分镜分页"]')).toBeNull();
});

test("重开片场从后端作业显示排队，允许编辑正文和停止后续提交", async () => {
    let stopped = false;
    await act(async () =>
        root.render(
            <MemoryRouter>
                <QueryClientProvider client={client}>
                    <App>
                        <Studio
                            key="queued"
                            detail={detail}
                            busy={false}
                            aspectRatio="9:16"
                            canGenerate
                            batchWaiting={1}
                            videoJobs={[{ id: "j", batchId: "batch", episodeId: "e", targetId: "s", revision: 1, kind: "video", status: "queued" }]}
                            onStopBatch={() => {
                                stopped = true;
                            }}
                            onSaveSegments={async () => {}}
                            onSave={async () => {}}
                            onRestore={async () => {}}
                            onOpenCanvas={async () => {}}
                            onGenerate={async () => {}}
                            onUpload={async () => {}}
                        />
                    </App>
                </QueryClientProvider>
            </MemoryRouter>,
        ),
    );
    const card = host.querySelector('[data-shot-id="s"]')!;
    expect(card.textContent).toContain("排队中");
    expect([...card.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes("排队中"))?.disabled).toBe(true);
    await click("停止后续提交 · 排队中 1 段");
    expect(stopped).toBe(true);
    await click("办公室");
    await flush();
    expect(dom.document.querySelector('.drama-sdx-editor [role="textbox"]')?.getAttribute("aria-readonly")).toBe("false");
    await act(async () => root.render(null));
});

test("批量默认只填缺视频，明确勾选后可重拍，待核对的旧稿始终需要单段确认", async () => {
    const base = detail.shots[0];
    const shots: NarrationShot[] = [
        { ...base, id: "no-video", resourceId: undefined, promptStatus: "ready" },
        { ...base, id: "obsolete-video", videoStatus: "stale", promptStatus: "ready" },
        { ...base, id: "obsolete-draft", resourceId: undefined, promptStatus: "review" },
        { ...base, id: "current-video", videoStatus: "ready", promptStatus: "ready" },
    ];
    let received: string[] = [];
    await act(async () =>
        root.render(
            <MemoryRouter>
                <QueryClientProvider client={client}>
                    <App>
                        <Studio
                            key="bulk"
                            soundMode="audible"
                            detail={{ ...detail, shots, videoRequestSeconds: { "no-video": 5, "obsolete-video": 10 }, videoDialogueWarnings: { "no-video": "对白可能超时" } }}
                            busy={false}
                            aspectRatio="9:16"
                            videoModelControl={null}
                            canGenerate
                            onSaveSegments={async () => {}}
                            onSave={async () => {}}
                            onRestore={async () => {}}
                            onOpenCanvas={async () => {}}
                            onGenerate={async () => {
                                throw new Error("不可自动使用旧稿");
                            }}
                            onUpload={async () => {}}
                            onBatchGenerate={async (targets) => {
                                received = targets.map((s) => s.id);
                            }}
                        />
                    </App>
                </QueryClientProvider>
            </MemoryRouter>,
        ),
    );
    const batch = () => [...host.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.includes("批量生成视频"))!;
    expect(batch().textContent).toContain("1");
    const checkbox = [...host.querySelectorAll("label")].find((l) => l.textContent?.includes("重拍需核对"))!.querySelector<HTMLInputElement>("input")!;
    await act(async () => checkbox.click());
    expect(batch().textContent).toContain("2");
    await act(async () => batch().click());
    expect(dom.document.body.textContent).toContain("有声模式，预计请求 15 秒");
    expect(dom.document.body.textContent).toContain("其中 1 段对白可能超出时长");
    const confirm = dom.document.querySelector<HTMLButtonElement>(".ant-popover:not(.ant-popover-hidden) .ant-popconfirm-buttons .ant-btn-primary")!;
    await act(async () => confirm.click());
    expect(received).toEqual(["no-video", "obsolete-video"]);
    const card = host.querySelector('[data-shot-id="obsolete-draft"]')!;
    expect(card.textContent).toContain("提示词待核对");
    await act(async () => [...card.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent === "核对提示词")!.click());
    expect(dom.document.querySelector(".drama-sd-title")?.textContent).toContain("办公室");
});
