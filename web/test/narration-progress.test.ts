import { expect, test } from "bun:test";
import { latestNarrationTasks, narrationEpisodeProgress, narrationNeedsPolling, narrationStageProgress } from "../src/lib/narration/progress";
import type { NarrationDetail, NarrationTask } from "../src/services/api/narration";

function detail(tasks: NarrationTask[] = [], overrides: Partial<NarrationDetail> = {}): NarrationDetail {
    return {
        episode: { revision: 2 },
        assets: [{ id: "character", resourceId: "image" }],
        shots: [{ id: "shot", videoPrompt: "画面", resourceId: "video" }],
        tasks,
        needsReview: false,
        ...overrides,
    } as NarrationDetail;
}

function task(status: string, options: Partial<NarrationTask> = {}) {
    return { kind: "video", targetId: "shot", revision: 2, applied: false, task: { status }, ...options } as NarrationTask;
}

test("all progress surfaces ignore historical failures after the latest result is adopted", () => {
    const data = detail([task("succeeded", { applied: true }), task("failed"), task("failed", { revision: 1, kind: "image" })]);
    expect(latestNarrationTasks(data)).toHaveLength(1);
    expect(narrationEpisodeProgress(data).status).toBe("ready");
    expect(narrationStageProgress(data, "studio")).toEqual({ state: "done", label: "1 / 1" });
    expect(narrationNeedsPolling(data)).toBe(false);
});

test("a successful result still polls until automatic write-back finishes", () => {
    const data = detail([task("succeeded")]);
    expect(narrationEpisodeProgress(data).status).toBe("running");
    expect(narrationStageProgress(data, "studio")).toEqual({ state: "active", label: "正在保存结果" });
    expect(narrationNeedsPolling(data)).toBe(true);
});

test("latest task status applies only to its production stage and target", () => {
    const data = detail([task("failed", { kind: "image", targetId: "character" }), task("running"), task("failed")]);
    expect(narrationEpisodeProgress(data).failed).toHaveLength(1);
    expect(narrationStageProgress(data, "assets").state).toBe("error");
    expect(narrationStageProgress(data, "studio").state).toBe("active");
    expect(narrationStageProgress(data, "copy").state).toBe("done");
});

test("资产提取回写失败后可重新提取，新任务提交后继续防止重复操作", () => {
    const extraction = { kind: "assets", targetId: "" };
    const failed = task("succeeded", { ...extraction, applyError: "资产结果格式无效" });
    const previous = narrationEpisodeProgress(detail([failed]));
    expect(previous.failed).toEqual([failed]);
    expect(previous.active).toHaveLength(0);
    expect(previous.applying).toHaveLength(0);

    const retry = task("queued", extraction);
    expect(narrationEpisodeProgress(detail([retry, failed])).active).toEqual([retry]);
    const saving = task("succeeded", extraction);
    expect(narrationEpisodeProgress(detail([saving, failed])).applying).toEqual([saving]);
    expect(narrationEpisodeProgress(detail([failed, task("running")])).active).toHaveLength(1);
});

test("cancelled current attempts remain actionable, without polling forever", () => {
    const data = detail([task("cancelled")]);
    expect(narrationEpisodeProgress(data).status).toBe("attention");
    expect(narrationStageProgress(data, "studio").state).toBe("error");
    expect(narrationNeedsPolling(data)).toBe(false);
});

test("SRT review takes precedence over completed footage", () => {
    const data = detail([], { needsReview: true });
    expect(narrationEpisodeProgress(data).status).toBe("attention");
    for (const stage of ["copy", "assets", "studio", "final"] as const) {
        expect(narrationStageProgress(data, stage)).toEqual({ state: "attention", label: "待核对文案" });
    }
});

test("empty episodes are pending; complete footage is ready to compose, not already exported", () => {
    const empty = detail([], { assets: [], shots: [] });
    expect(narrationEpisodeProgress(empty).status).toBe("pending");
    expect(narrationStageProgress(empty, "final").state).toBe("todo");
    expect(narrationStageProgress(detail(), "final")).toEqual({ state: "attention", label: "可合成" });
});

test("stale footage is retained but is not counted as ready in any production stage", () => {
    const data = detail();
    data.shots[0].assetsStale = true;
    expect(narrationEpisodeProgress(data)).toMatchObject({ videos: 0, staleVideos: 1, status: "attention" });
    for (const stage of ["studio", "final"] as const) {
        expect(narrationStageProgress(data, stage)).toEqual({ state: "attention", label: "1 段视频待核对" });
    }
    expect(narrationStageProgress(data, "assets").state).toBe("done");
    expect(data.shots[0].resourceId).toBe("video");
    data.final = { resourceId: "old-final" } as NarrationDetail["final"];
    expect(narrationStageProgress(data, "final").state).toBe("attention");
});

test("regenerating stale footage reports the current task before the stale warning", () => {
    const data = detail([task("running")]);
    data.shots[0].assetsStale = true;
    expect(narrationEpisodeProgress(data).status).toBe("running");
    expect(narrationStageProgress(data, "studio")).toEqual({ state: "active", label: "生成中" });
});
