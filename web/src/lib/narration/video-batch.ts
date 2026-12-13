import type { NarrationDetail, NarrationShot } from "@/services/api/narration";
import { latestNarrationTask } from "./progress";
import { narrationShotGenerationBlocked } from "./task-conflicts";
import { narrationPromptStatus } from "./review";

// Wait for the exact submitted take to be adopted. A previous take may still
// be visible while a replacement is running or after its writeback failed.
export async function submitNarrationVideos(initial: NarrationDetail, shots: NarrationShot[], signal: AbortSignal, submit: (shot: NarrationShot) => Promise<string>, refresh: () => Promise<NarrationDetail>, progress: (remaining: number) => void) {
    const pending = new Set(shots.map((s) => s.id));
    const submitted = new Map<string, string>();
    const failures = new Map<string, string>();
    let detail = initial;
    while (pending.size && !signal.aborted) {
        if (detail.episode.id !== initial.episode.id || detail.episode.revision !== initial.episode.revision || detail.needsReview) throw new Error("分集已更新，停止提交剩余镜头");
        const sentNow = new Set<string>();
        for (const shot of shots) {
            if (signal.aborted) break;
            if (!pending.has(shot.id)) continue;
            const prev = initial.videoPredecessors?.[shot.id];
            if (prev && pending.has(prev)) continue;
            const current = detail.shots.find((s) => s.id === shot.id);
            try {
                if (
                    !current ||
                    prev !== detail.videoPredecessors?.[shot.id] ||
                    current.resourceId !== shot.resourceId ||
                    narrationPromptStatus(current) !== "ready" ||
                    narrationShotGenerationBlocked(detail, current) ||
                    latestNarrationTask(detail, "video", shot.id)?.taskId !== latestNarrationTask(initial, "video", shot.id)?.taskId
                )
                    throw new Error("镜头或任务已变化，已跳过");
                if (prev) {
                    if (failures.has(prev)) throw new Error("前镜未提交");
                    const task = latestNarrationTask(detail, "video", prev);
                    const receipt = submitted.get(prev);
                    if (receipt && task?.taskId !== receipt) {
                        if (sentNow.has(prev)) continue;
                        throw new Error("前镜任务已变化或不可用");
                    }
                    if (task && !task.applied && !task.applyError && ["queued", "running", "pending", "succeeded"].includes(task.task?.status || "")) continue;
                    if ((receipt || latestNarrationTask(initial, "video", prev)?.task?.status === "running" || latestNarrationTask(initial, "video", prev)?.task?.status === "queued") && !task?.applied) throw new Error("前镜生成或回写失败");
                    if (!detail.shots.find((s) => s.id === prev)?.resourceId) throw new Error("前镜尚未采用视频");
                }
                const id = await submit(current);
                if (!id) throw new Error("未收到任务编号");
                submitted.set(shot.id, id);
                sentNow.add(shot.id);
            } catch (error) {
                failures.set(shot.id, error instanceof Error ? error.message : "提交失败");
            }
            pending.delete(shot.id);
            progress(pending.size);
        }
        if (pending.size && !signal.aborted) detail = await refresh();
    }
    return { submitted: submitted.size, failures: [...failures].map(([id, reason]) => `第 ${initial.shots.findIndex((s) => s.id === id) + 1} 段 · ${reason}`) };
}
