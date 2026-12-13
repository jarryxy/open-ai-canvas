import { expect, test } from "bun:test";
import { submitNarrationVideos } from "../src/lib/narration/video-batch";
import type { NarrationDetail } from "../src/services/api/narration";

function episode() {
    return {
        episode: { id: "e", revision: 1 },
        tasks: [],
        shots: ["a", "b", "c", "d"].map((id) => ({ id, assetIds: [], videoPrompt: "拍摄正文", resourceId: id === "a" ? "old" : undefined })),
        videoPredecessors: { b: "a", c: "b" },
    } as unknown as NarrationDetail;
}
test("前镜重拍等待新任务回写，跨场并行，连续三段按采用顺序提交", async () => {
    const data = episode(),
        sent: string[] = [];
    let polls = 0;
    const result = await submitNarrationVideos(
        data,
        data.shots,
        new AbortController().signal,
        async (s) => {
            sent.push(s.id);
            return "task-" + s.id;
        },
        async () => {
            if (++polls > 3) throw Error("unexpected poll");
            const next = structuredClone(data);
            for (const id of sent) {
                const applied = polls > 1;
                next.tasks.push({ taskId: "task-" + id, kind: "video", targetId: id, revision: 1, applied, task: { status: applied ? "succeeded" : "running" } } as NarrationDetail["tasks"][number]);
                if (applied) next.shots.find((s) => s.id === id)!.resourceId = "new-" + id;
            }
            return next;
        },
        () => {},
    );
    expect(polls).toBe(3);
    expect(sent).toEqual(["a", "d", "b", "c"]);
    expect(result.failures).toEqual([]);
});
test("前镜回写失败不使用旧版，独立段继续提交", async () => {
    const data = episode(),
        sent: string[] = [];
    const result = await submitNarrationVideos(
        data,
        data.shots,
        new AbortController().signal,
        async (s) => {
            sent.push(s.id);
            return s.id;
        },
        async () => ({ ...data, tasks: [{ taskId: "a", kind: "video", targetId: "a", revision: 1, applied: false, applyError: "失败" } as NarrationDetail["tasks"][number]] }),
        () => {},
    );
    expect(sent).toEqual(["a", "d"]);
    expect(result.failures).toHaveLength(2);
});
test("停止批量不再提交后续镜头", async () => {
    const data = episode(),
        control = new AbortController();
    const result = await submitNarrationVideos(
        data,
        data.shots,
        control.signal,
        async (s) => {
            control.abort();
            return s.id;
        },
        async () => data,
        () => {},
    );
    expect(result.submitted).toBe(1);
});
