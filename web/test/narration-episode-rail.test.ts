import { expect, test } from "bun:test";
import { matchesNarrationEpisodeSearch, narrationEpisodeRailState } from "../src/lib/narration/episode-rail";
import type { NarrationDetail } from "../src/services/api/narration";

const detail = (overrides: Partial<NarrationDetail> = {}) =>
    ({ episode: { revision: 1, durationMs: 3000 }, shots: [{ resourceId: "video", videoPrompt: "prompt" }], assets: [], tasks: [], needsReview: false, finalStale: false, ...overrides }) as NarrationDetail;

test("footage is pending composition; only a current saved final is complete", () => {
    expect(narrationEpisodeRailState(detail())).toMatchObject({ status: "attention", label: "待本机合成" });
    const final = { resourceId: "final", renderHash: "hash", savedAt: "now" };
    expect(narrationEpisodeRailState(detail({ final }))).toMatchObject({ status: "done", label: "已完成 · 3秒" });
    expect(narrationEpisodeRailState(detail({ final: { ...final, source: "timeline", durationMs: 64000 } })).label).toBe("已完成 · 1分04秒");
    expect(narrationEpisodeRailState(detail({ final, finalStale: true }))).toMatchObject({ status: "attention", label: "已修改 · 待重新合成" });
    expect(narrationEpisodeRailState(detail({ final, needsReview: true })).status).toBe("attention");
});

test("loading and errors stay unknown, rather than becoming pending or completed", () => {
    expect(narrationEpisodeRailState().status).toBe("unknown");
    expect(narrationEpisodeRailState(detail(), true)).toMatchObject({ status: "unknown", tone: "error" });
    expect(narrationEpisodeRailState(detail({ shots: [] }))).toMatchObject({ status: "attention", tone: "idle" });
});

test("current failures and active tasks have distinct presentation; old failures are ignored", () => {
    const task = { revision: 1, kind: "video", targetId: "shot", applied: false, task: { status: "failed" } };
    const withTasks = (tasks: unknown[]) => detail({ tasks: tasks as NarrationDetail["tasks"] });
    expect(narrationEpisodeRailState(withTasks([task]))).toMatchObject({ status: "attention", tone: "error" });
    expect(narrationEpisodeRailState(withTasks([{ ...task, task: { status: "running" } }]))).toMatchObject({ status: "running", tone: "active" });
    expect(narrationEpisodeRailState(withTasks([{ ...task, applied: true, task: { status: "succeeded" } }, task])).label).toBe("待本机合成");
});

test("episode number searches are exact and support Chinese labels", () => {
    for (const query of ["1", "01", "第1集", "第 1 集"]) {
        expect(matchesNarrationEpisodeSearch(1, "开场", query)).toBe(true);
        expect(matchesNarrationEpisodeSearch(10, "第10集", query)).toBe(false);
    }
    expect(matchesNarrationEpisodeSearch(10, "相遇", "相遇")).toBe(true);
    expect(matchesNarrationEpisodeSearch(10, "相遇", " ")).toBe(true);
});
