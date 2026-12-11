import { expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { NarrationDetail, NarrationShot, NarrationVideoPreparation } from "@/services/api/narration";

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
const { NarrationPromptRewrite } = await import("@/pages/narration/narration-prompt-rewrite");
const service = await import("@/services/narration-prompt-rewrite");

test("仅修改提示词读取导演规则，只调用一次文本模型并保留候选底稿", async () => {
    const { http } = await import("@/services/api/request");
    const generation = await import("@/services/api/generation-task");
    const choices = await import("@/lib/narration/model-choice");
    const { defaultConfig } = await import("@/stores/use-config-store");
    const choice = spyOn(choices, "narrationChoiceToModel").mockReturnValue("platform::text");
    const context = { prompt: "接戏参考：先收伞，后段背向窗台。我突然有些不安。", thinkingLevel: "high" };
    const prepare = spyOn(http, "post").mockResolvedValue(context);
    const run = spyOn(generation, "runBackendGenerationTask").mockResolvedValue({ text: "参考图1 左手持伞，沉默抬头。" });
    const shot = { id: "s", startMs: 0, endMs: 1200, action: "收伞", videoPrompt: "保存的旧稿", cueIds: ["c"], assetIds: ["a"], resourceId: "private-media" } as NarrationShot;
    const detail = { episode: { id: "ep", projectId: "p", revision: 3 }, stateHash: "snapshot", shots: [shot], cues: [{ id: "c", text: "我突然有些不安。" }] } as NarrationDetail;
    const prepared = { header: "限制", config: { narrationPromptMaxChars: 120 }, references: [{ id: "a", name: "林晚", storageKey: "resource:private-image" }] } as NarrationVideoPreparation;
    const controller = new AbortController();
    const input = { mode: "prompt" as const, detail, shot: { ...shot, videoPrompt: "上一版候选" }, prepared, model: { logicalModelId: "text" }, config: defaultConfig, instruction: "改为沉默抬头", signal: controller.signal };
    try {
        prepare.mockResolvedValueOnce(context).mockResolvedValueOnce({ ...shot, videoPrompt: "参考图1 左手持伞，沉默抬头。" });
        expect((await service.rewriteNarrationPrompt(input)).shot.videoPrompt).toBe("参考图1 左手持伞，沉默抬头。");
        expect(prepare).toHaveBeenCalledWith("/narration/episodes/ep/prompt-rewrite-prepare", { revision: 3, expectedStateHash: "snapshot", targetId: "s", rewriteMode: "prompt" }, { signal: controller.signal });
        expect(run).toHaveBeenCalledTimes(1);
        const sent = run.mock.calls[0][0];
        expect(sent.thinkingLevel).toBe("high");
        expect(sent.signal).toBe(controller.signal);
        for (const value of ["先收伞", "我突然有些不安", "上一版候选", "改为沉默抬头", "参考图1", "林晚", '"maxChars":116']) expect(sent.prompt).toContain(value);
        expect(sent.prompt).not.toContain("currentFrames");
        for (const value of ["保存的旧稿", "private-media", "private-image"]) expect(sent.prompt).not.toContain(value);
        prepare.mockRejectedValueOnce(new Error("本集已更新"));
        await expect(service.rewriteNarrationPrompt(input)).rejects.toThrow("本集已更新");
        expect(run).toHaveBeenCalledTimes(1);
        run.mockResolvedValueOnce({ text: "参考图2 走近" });
        await expect(service.rewriteNarrationPrompt(input)).rejects.toThrow(/不存在的\s*参考图2/);
        run.mockResolvedValueOnce({ text: "长".repeat(117) });
        await expect(service.rewriteNarrationPrompt(input)).rejects.toThrow("116 字上限");
        controller.abort();
        await expect(service.rewriteNarrationPrompt(input)).rejects.toThrow();
        expect(run).toHaveBeenCalledTimes(3);
    } finally {
        choice.mockRestore();
        run.mockRestore();
        prepare.mockRestore();
    }
});

test("智能联动将底稿换为相对毫秒，一次生成后用同一份候选校验并采用，校验失败不降级", async () => {
    const { http } = await import("@/services/api/request");
    const generation = await import("@/services/api/generation-task");
    const choices = await import("@/lib/narration/model-choice");
    const { defaultConfig } = await import("@/stores/use-config-store");
    const choice = spyOn(choices, "narrationChoiceToModel").mockReturnValue("platform::text");
    const frame = { id: "f", startMs: 3000, endMs: 3525, action: "左手持伞", imagePrompt: "从身后拍", movement: "抬手", sceneIds: ["umbrella-shop"], assetIds: ["a"], cueIds: ["c"] };
    const shot = {
        id: "s",
        startMs: 3000,
        endMs: 4700,
        action: "持伞",
        videoPrompt: "上一版候选",
        cueIds: ["c"],
        assetIds: ["a"],
        resourceId: "private-media",
        frames: [frame, { ...frame, id: "g", startMs: 3525, endMs: 4700, action: "收伞" }],
    } as NarrationShot;
    const detail = { episode: { id: "ep", projectId: "p", revision: 3 }, stateHash: "snapshot", shots: [shot] } as NarrationDetail;
    const prepared = { header: "限制", config: { narrationPromptMaxChars: 120 }, choice: { logicalModelId: "video" }, references: [{ id: "a", name: "林晚", storageKey: "private-image" }] } as NarrationVideoPreparation;
    const candidate = JSON.stringify({ frames: [{ startMs: 0, endMs: 1700, assetIds: ["a"], shotSize: "近景", camera: "固定", transition: "cut", imagePrompt: "伞柄入画", action: "收伞", movement: "停住" }], videoPrompt: "固定近景收伞。" });
    const preview = { ...shot, videoPrompt: "固定近景收伞。" };
    const context = { prompt: "智能联动修改", thinkingLevel: "high" };
    const post = spyOn(http, "post").mockResolvedValueOnce(context).mockResolvedValueOnce(preview).mockResolvedValueOnce(context).mockRejectedValueOnce(new Error("人物身份发生变化"));
    const run = spyOn(generation, "runBackendGenerationTask").mockResolvedValue({ text: "```json\n" + candidate + "\n```" });
    const signal = new AbortController().signal;
    const input = { mode: "smart" as const, detail, shot, prepared, model: { logicalModelId: "text" }, config: defaultConfig, instruction: "固定机位", signal };
    try {
        const result = await service.rewriteNarrationPrompt(input);
        expect(run).toHaveBeenCalledTimes(1);
        const prompt = run.mock.calls[0][0].prompt;
        const draft = JSON.parse(prompt.split("本次编辑输入：")[1]);
        expect(draft.currentFrames[0]).toMatchObject({ startMs: 0, endMs: 525, action: "左手持伞", movement: "抬手", sceneIds: ["umbrella-shop"] });
        expect(draft.currentFrames[1]).toMatchObject({ startMs: 525, endMs: 1700, action: "收伞" });
        expect(draft.currentPrompt).toBe("上一版候选");
        for (const secret of ["private-media", "private-image", "cueIds", "resourceId"]) expect(prompt).not.toContain(secret);
        expect(post).toHaveBeenCalledTimes(2);
        expect(result.shot).toEqual(preview);
        expect(result.patch).toEqual({ revision: 3, expectedStateHash: "snapshot", rewrite: { targetId: "s", mode: "smart", candidate, video: prepared.choice, referenceIds: ["a"] } });
        expect(post.mock.calls[1]).toEqual(["/narration/episodes/ep/prompt-rewrite-preview", result.patch, { signal }]);
        await expect(service.rewriteNarrationPrompt({ ...input, mode: "redesign" })).rejects.toThrow("人物身份发生变化");
        expect(run).toHaveBeenCalledTimes(2);
    } finally {
        post.mockRestore();
        run.mockRestore();
        choice.mockRestore();
    }
});

test("运行任务锁住保存时仍可生成和继续修改；过期、保存中及失败保护保留", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const shot = { id: "shot", videoPrompt: "原始提示词", action: "抬头", startMs: 0, endMs: 2000, cueIds: ["c"], assetIds: [] } as NarrationShot;
    let detail = { episode: { id: "ep", revision: 1 }, stateHash: "initial", shots: [shot], assets: [] } as NarrationDetail;
    const upstream = spyOn(service, "rewriteNarrationPrompt").mockResolvedValue({
        shot: { ...shot, videoPrompt: "候选提示词" },
        patch: { revision: 1, expectedStateHash: "initial", rewrite: { mode: "prompt", targetId: "shot", candidate: "候选提示词", referenceIds: [] } },
    });
    const prepared = { references: [], config: {} } as NarrationVideoPreparation;
    let applyDisabled = true;
    let saves = 0;
    let rejectSave: (error: Error) => void = () => {};
    const render = () =>
        root.render(
            <NarrationPromptRewrite
                detail={detail}
                shot={shot}
                prepared={prepared}
                model={{ logicalModelId: "text" }}
                applyDisabled={applyDisabled}
                onApply={() => {
                    saves++;
                    return new Promise<void>((_, reject) => {
                        rejectSave = reject;
                    });
                }}
            />,
        );
    const button = (label: string) => {
        const value = [...host.querySelectorAll<HTMLButtonElement>("button")].find((item) => item.textContent?.includes(label));
        expect(value).toBeDefined();
        return value!;
    };
    const click = async (label: string) => {
        await act(async () => button(label).click());
    };
    try {
        await act(async () => render());
        expect(button("智能联动修改").getAttribute("aria-pressed")).toBe("true");
        await click("仅修改提示词");
        expect(button("生成修改候选").disabled).toBe(true);
        await act(async () => {
            const field = host.querySelector<HTMLTextAreaElement>('[aria-label="提示词修改要求"]')!;
            Object.getOwnPropertyDescriptor(dom.HTMLTextAreaElement.prototype, "value")!.set!.call(field, "调整镜头");
            field.dispatchEvent(new dom.Event("input", { bubbles: true }));
        });
        expect(button("生成修改候选").disabled).toBe(false);
        await click("生成修改候选");
        expect(upstream).toHaveBeenCalledTimes(1);
        expect(button("采用这版提示词").disabled).toBe(true);
        await click("采用这版提示词");
        expect(saves).toBe(0);
        await click("按新要求继续修改");
        expect(upstream).toHaveBeenCalledTimes(2);
        expect(upstream.mock.calls[1][0].shot.videoPrompt).toBe("候选提示词");
        applyDisabled = false;
        await act(async () => render());
        expect(button("采用这版提示词").disabled).toBe(false);
        detail = { ...detail, stateHash: "changed" };
        await act(async () => render());
        expect(button("采用这版提示词").disabled).toBe(true);
        await click("生成修改候选");
        expect(upstream.mock.calls[2][0].shot.videoPrompt).toBe("原始提示词");
        await click("采用这版提示词");
        expect(saves).toBe(1);
        expect(button("按新要求继续修改").disabled).toBe(true);
        expect(button("采用这版提示词").disabled).toBe(true);
        await act(async () => rejectSave(new Error("状态已变化，请刷新")));
        expect(host.querySelector('[role="alert"]')?.textContent).toContain("状态已变化");
        expect(host.querySelector<HTMLTextAreaElement>('[aria-label="AI 修改候选"]')?.value).toBe("候选提示词");
        expect(button("按新要求继续修改").disabled).toBe(false);
    } finally {
        await act(async () => root.unmount());
        host.remove();
        upstream.mockRestore();
    }
});
