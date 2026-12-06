import { expect, test } from "bun:test";
import { matchesNarrationQueueFilter, narrationQueueItems, narrationQueueTotals } from "../src/lib/narration/queue";
import { matchesProductionQueueFilter } from "../src/lib/production-queue";
import type { NarrationDetail, NarrationTask, NarrationWorkbench } from "../src/services/api/narration";

const episode = { id: "ep", revision: 2, title: "第一集" };

test("failed writeback exposes the reason without reporting active generation", () => {
    const rows = narrationQueueItems(workbench(), [detail([task("1", "succeeded", { applyError: "镜头 s2 引用字幕 missing 不存在" })])]);
    expect(rows[0]).toMatchObject({ status: "failed", activity: "回写失败", error: "镜头 s2 引用字幕 missing 不存在" });
    expect(narrationQueueTotals(rows).running).toBe(0);
});
const workbench = (jobs: NarrationWorkbench["jobs"] = []) => ({ project: { status: "paused" }, episodes: [episode], jobs }) as NarrationWorkbench;
const detail = (tasks: NarrationTask[]) => ({ episode, assets: [{ id: "actor", name: "陈少" }], shots: [{ id: "shot" }], tasks }) as NarrationDetail;
const task = (id: string, status: string, changes: Partial<NarrationTask> = {}) =>
    ({ id, taskId: id, episodeId: "ep", revision: 2, kind: "image", targetId: "actor", applied: false, task: { id, status, createdAt: `2026-12-06T00:00:0${id}Z` }, ...changes }) as NarrationTask;

test("queue merges unsubmitted jobs and provider tasks once in newest-first order", () => {
    const jobs = [
        { id: "job", episodeId: "ep", revision: 2, kind: "video", status: "queued", createdAt: "2026-12-06T00:00:09Z" },
        { id: "bound", episodeId: "ep", revision: 2, kind: "image", status: "queued", taskId: "1" },
        { id: "old", episodeId: "ep", revision: 1, kind: "video", status: "queued" },
    ];
    const rows = narrationQueueItems(workbench(jobs), [detail([task("2", "succeeded", { applied: true }), task("2", "succeeded"), task("1", "failed")])]);
    expect(rows.map((row) => row.id)).toEqual(["job", "2", "1"]);
    expect(rows[0].wait).toBe("作品已暂停");
    expect(rows[1].label).toBe("第一集 · 陈少");
    expect(rows[1].wait).toBeUndefined();
    expect(narrationQueueTotals(rows)).toMatchObject({ succeeded: 1, queued: 1, running: 0 });
});

test("queue only completes adopted results and separates superseded attempts from current work", () => {
    const data = detail([task("3", "failed", { targetId: "other" }), task("2", "succeeded"), task("1", "succeeded", { revision: 1 }), task("0", "failed")]);
    const rows = narrationQueueItems(workbench(), [data]);
    expect(rows.find((row) => row.id === "1")).toMatchObject({ current: false, status: "unadopted", wait: undefined });
    expect(rows.find((row) => row.id === "2")).toMatchObject({ status: "running", activity: "正在保存结果", finishedAt: undefined });
    expect(rows.filter((row) => matchesNarrationQueueFilter(row, "history")).map((row) => row.id)).toEqual(["1", "0"]);
    expect(rows.filter((row) => matchesNarrationQueueFilter(row, "active")).map((row) => row.id)).toEqual(["2"]);
    expect(rows.filter((row) => matchesNarrationQueueFilter(row, "failed")).map((row) => row.id)).toEqual(["3"]);
    expect(narrationQueueTotals(rows)).toMatchObject({ succeeded: 0, running: 1 });
    data.tasks[1].applied = true;
    expect(narrationQueueTotals(narrationQueueItems(workbench(), [data]))).toMatchObject({ succeeded: 1, running: 0 });
    expect(matchesProductionQueueFilter("queued", "failed", "提交失败，等待重试")).toBe(true);
    expect(matchesProductionQueueFilter("dispatching", "active")).toBe(true);
});

test("queue separates settled charges, holds and refunds and follows pre-submission cancellation", () => {
    const bindings = [task("1", "succeeded"), task("2", "queued"), task("3", "failed"), task("4", "running")];
    expect(narrationQueueTotals(narrationQueueItems(workbench(), [detail(bindings)])).billingKnown).toBe(false);
    const billings = [
        { status: "settled", reservedMicrocredits: 100, chargedMicrocredits: 60 },
        { status: "reserved", reservedMicrocredits: 100 },
        { status: "refunded", reservedMicrocredits: 100, refundedMicrocredits: 100 },
        { status: "uncertain", reservedMicrocredits: 100 },
    ];
    bindings.forEach((binding, index) => Object.assign(binding, { billing: billings[index] }));
    Object.assign(bindings[3].task!, { providerRequestId: "submitted" });
    const rows = narrationQueueItems(workbench(), [detail(bindings)]);
    expect(narrationQueueTotals(rows)).toMatchObject({ spent: 60, held: 200, billingKnown: true });
    expect(rows.find((row) => row.id === "2")?.cancelable).toBe(true);
    expect(rows.find((row) => row.id === "4")?.cancelable).toBe(false);
    const free = task("5", "succeeded", { billing: null });
    expect(narrationQueueTotals(narrationQueueItems(workbench(), [detail([free])]))).toMatchObject({ spent: 0, held: 0, billingKnown: true });
});
