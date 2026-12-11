import type { NarrationDetail, NarrationShot, NarrationVideoPreparation } from "@/services/api/narration";
import { narrationPromptStatus } from "./review";

export function narrationPromptUsage(prompt: string, count: number) {
    const used = new Set<number>();
    for (const match of prompt.matchAll(/(?:参考图|图)\s*([0-9]+)/g)) used.add(Number(match[1]));
    return { used, unknown: [...used].filter((number) => number < 1 || number > count).map((number) => `参考图${number}`) };
}

export function narrationPromptState(detail: NarrationDetail, shot: NarrationShot) {
    const task = detail.tasks.find((t) => t.kind === "prompts" && t.revision === detail.episode.revision && (t.targetId ? t.targetId === shot.id : !t.targetIds || t.targetIds.includes(shot.id)));
    if (task && !task.applied) {
        if (task.applyError) return { busy: false, label: "提示词回写失败", error: task.applyError };
        if (["pending", "queued", "running", "succeeded"].includes(task.task?.status || "")) return { busy: true, label: task.task?.status === "running" ? "正在撰写本段视频提示词…" : task.task?.status === "succeeded" ? "正在保存提示词…" : "排队撰写中…" };
        if (task.task?.status === "failed") return { busy: false, label: "提示词撰写失败", error: task.task.error };
    }
    return { busy: false, label: detail.needsReview ? "需核对字幕" : { missing: "未撰写", ready: "已同步", review: "提示词待核对" }[narrationPromptStatus(shot)] };
}

export function narrationSentPrompt(prepared: NarrationVideoPreparation | undefined, body: string) {
    return prepared ? [prepared.header, body.trim()].filter(Boolean).join("\n\n") : body.trim();
}
