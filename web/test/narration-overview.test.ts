import { expect, test } from "bun:test";
import { narrationOverview } from "../src/lib/narration/overview";
import { narrationStageProgress } from "../src/lib/narration/progress";
import type { NarrationDetail, NarrationWorkbench } from "../src/services/api/narration";

const detail = (changes: Partial<NarrationDetail> = {}) =>
    ({ episode: { id: "e", revision: 1 }, assetsPrepared: true, assets: [], shots: [{ id: "s", videoPrompt: "推门", resourceId: "video" }], tasks: [], needsReview: false, finalStale: false, ...changes }) as NarrationDetail;
const workbench = (changes: Partial<NarrationWorkbench> = {}) =>
    ({
        project: { status: "idle", settings: { models: { text: { logicalModelId: "text" } }, concurrency: 2 } },
        episodes: [{ id: "e" }],
        inbox: [],
        counts: { running: 0, queued: 0, failed: 0, awaitingReview: 0 },
        jobs: [],
        ...changes,
    }) as NarrationWorkbench;

test("overview distinguishes footage ready from a persisted final and reaches 100 only after saving", () => {
    const data = detail();
    const prepared = narrationOverview(workbench(), [data]);
    expect(prepared.trace.progress).toBe(75);
    expect(prepared.action).toMatchObject({ kind: "open", stage: "final", episodeId: "e" });
    data.final = { resourceId: "final", renderHash: "hash", savedAt: "now" };
    const saved = narrationOverview(workbench(), [data]);
    expect(saved.trace.progress).toBe(100);
    expect(saved.trace.primaryAction.action).toBe("complete");
    expect(narrationStageProgress(data, "final")).toEqual({ state: "done", label: "已成片" });
    data.finalStale = true;
    expect(narrationOverview(workbench(), [data]).trace.progress).toBe(75);
    expect(narrationStageProgress(data, "final")).toEqual({ state: "attention", label: "待重新合成" });
});

test("overview exposes loading and errors without reporting false progress", () => {
    expect(narrationOverview(workbench(), [undefined]).trace.progress).toBeUndefined();
    expect(narrationOverview(workbench(), [undefined], true).action.kind).toBe("reload");
    expect(narrationOverview(workbench({ episodes: [] }), []).action.kind).toBe("add");
});

test("asset changes send the overview back to the affected studio even when a final already exists", () => {
    const data = detail({ final: { resourceId: "old-final", renderHash: "old", savedAt: "now" } });
    data.shots[0].assetsStale = true;
    const result = narrationOverview(workbench(), [data]);
    expect(result.trace.progress).toBe(50);
    expect(result.trace.phaseLabel).toBe("视频待核对");
    expect(result.action).toMatchObject({ kind: "open", stage: "studio", episodeId: "e" });
    expect(result.trace.steps.find((step) => step.key === "final")?.done).toBe(0);
});

test("overview routes review to the affected episode and failures to retry", () => {
    const item = { id: "review", kind: "review", stage: "copy", episodeId: "e", episodeTitle: "第一集", title: "待确认", message: "请核对字幕", revision: 1 } as const;
    expect(narrationOverview(workbench({ inbox: [item] }), [detail({ needsReview: true })]).action).toMatchObject({ kind: "open", episodeId: "e", stage: "copy" });
    const failed = narrationOverview(workbench({ inbox: [{ ...item, kind: "failed", stage: "studio" }] }), [detail()]);
    expect(failed.action.kind).toBe("retry");
    expect(failed.trace.steps.find((step) => step.key === "studio")?.state).toBe("blocked");
});

test("waiting write-back and historical failures do not offer duplicate generation", () => {
    const data = detail({
        tasks: [
            { id: "new", kind: "video", targetId: "s", revision: 1, applied: false, task: { status: "succeeded" } },
            { id: "old", kind: "video", targetId: "s", revision: 1, applied: false, task: { status: "failed" } },
        ] as NarrationDetail["tasks"],
    });
    const overview = narrationOverview(workbench(), [data]);
    expect(overview.action.kind).toBe("wait");
    expect(overview.trace.steps.some((step) => step.state === "blocked")).toBe(false);
});
test("manual production opens each unfinished step without releasing the project", () => {
    const d = detail({ assetsPrepared: false, shots: [] });
    const next = () => narrationOverview(workbench(), [d]).action;
    expect(next()).toMatchObject({ kind: "open", stage: "copy", label: "去提取资产" });
    d.assetsPrepared = true;
    expect(next()).toMatchObject({ kind: "open", label: "去拆分分镜" });
    d.shots = [{ id: "s", videoPrompt: "" } as NarrationDetail["shots"][number]];
    expect(next()).toMatchObject({ kind: "open", label: "去生成视频提示词" });
    d.shots[0].videoPrompt = "推门";
    expect(next()).toMatchObject({ kind: "open", stage: "studio", label: "去生成视频" });
});
