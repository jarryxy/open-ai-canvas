import { expect, test } from "bun:test";
import { narrationVideoJobs } from "../src/lib/narration/video-batch";
import { narrationQueueItems } from "../src/lib/narration/queue";
import type { NarrationEpisode, NarrationWorkbench } from "../src/services/api/narration";

test("从服务端恢复当前分集批量视频，区分可撤出、提交中和已提交", () => {
    const episode = { id: "ep", revision: 2, title: "第一集" } as NarrationEpisode;
    const job = { episodeId: "ep", revision: 2, kind: "video", batchId: "batch", status: "queued", targetLabel: "第 3 段", wait: "等待第 2 段视频保存" };
    const jobs = [
        { ...job, id: "waiting" },
        { ...job, id: "dispatch", status: "dispatching" },
        { ...job, id: "old", revision: 1 },
        { ...job, id: "other", episodeId: "other" },
        { ...job, id: "submitted", status: "submitted", taskId: "task" },
        { ...job, id: "cancelled", status: "cancelled" },
    ];
    expect(narrationVideoJobs(jobs, episode).map((j) => j.id)).toEqual(["waiting", "dispatch"]);
    const items = narrationQueueItems({ episodes: [episode], jobs } as unknown as NarrationWorkbench, []);
    expect(items).toHaveLength(2);
    expect(items.find((i) => i.id === "waiting")).toMatchObject({ cancelable: true, wait: job.wait, label: "第一集 · 第 3 段" });
    expect(items.find((i) => i.id === "dispatch")?.cancelable).toBe(false);
});
