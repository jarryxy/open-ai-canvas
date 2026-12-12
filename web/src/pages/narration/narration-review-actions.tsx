import { App, Button, Popconfirm } from "antd";
import { useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { reviewNarrationShot, type NarrationReviewAction, type NarrationDetail, type NarrationShot } from "@/services/api/narration";
import { narrationPromptStatus } from "@/lib/narration/review";
import { useUserStore } from "@/stores/use-user-store";

export function NarrationReviewActions({ detail, shot, disabled }: { detail: NarrationDetail; shot: NarrationShot; disabled: boolean }) {
    const [pending, setPending] = useState<NarrationReviewAction>();
    const [error, setError] = useState("");
    const lock = useRef(false);
    const { message } = App.useApp();
    const client = useQueryClient();
    const user = useUserStore((s) => s.user?.id);
    const promptStatus = narrationPromptStatus(shot);
    const videoStatus = shot.videoStatus ?? (shot.resourceId ? (shot.assetsStale ? "stale" : "ready") : "missing");
    const source = { ai: "自动撰写", manual: "人工编辑", rewrite: "已采用 AI 候选", imported: "已有或导入的正文" }[shot.promptSource || "imported"];
    const labels = { "confirm-prompt": "确认当前提示词仍适用", "confirm-video": "确认继续采用当前视频", "restore-prompt": "恢复上一版正文" };
    async function apply(action: NarrationReviewAction) {
        if (disabled || lock.current) return;
        lock.current = true;
        setPending(action);
        setError("");
        try {
            const updated = await reviewNarrationShot(detail.episode.id, { revision: detail.episode.revision, expectedStateHash: detail.stateHash, targetId: shot.id, action });
            client.setQueryData(["narration", user, "episode", detail.episode.id], updated);
            void Promise.all([
                client.invalidateQueries({ queryKey: ["narration", user, "episode", detail.episode.id] }),
                client.invalidateQueries({ queryKey: ["narration", user, "project", detail.episode.projectId] }),
                client.invalidateQueries({ queryKey: ["narration", user, "queue", detail.episode.projectId] }),
            ]);
            void message.success(action === "restore-prompt" ? "已恢复上一版正文" : "已确认");
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : "保存失败，请重试");
        } finally {
            lock.current = false;
            setPending(undefined);
        }
    }
    function button(action: NarrationReviewAction) {
        return (
            <Popconfirm title={labels[action] + "？"} description={action === "restore-prompt" ? "只恢复本段提示词，不修改镜头或生成视频。" : "仅确认当前版本，不提交生成任务。"} onConfirm={() => apply(action)}>
                <Button size="small" disabled={disabled || !!pending} loading={pending === action}>
                    {labels[action]}
                </Button>
            </Popconfirm>
        );
    }
    return (
        <div className="grid gap-1 text-sm">
            <p className="text-muted-foreground">
                提示词 · {{ missing: "未撰写", ready: "已同步", review: "待核对" }[promptStatus]}
                {shot.videoPrompt.trim() && source ? " · " + source : ""}　视频 · {{ missing: "未生成", ready: "已采用", review: "待核对", stale: "旧版" }[videoStatus]}
            </p>
            {promptStatus === "review" && <div>本段分镜或参考信息已改变，已保留原正文。 {button("confirm-prompt")}</div>}
            {shot.resourceId && (videoStatus === "review" || videoStatus === "stale") && <div>审片后可继续采用这版素材。 {button("confirm-video")}</div>}
            {shot.previousPrompt && (
                <details>
                    <summary className="cursor-pointer">对比上一版提示词</summary>
                    <strong>上一版</strong>
                    <p className="whitespace-pre-wrap">{shot.previousPrompt}</p>
                    <strong>当前正文</strong>
                    <p className="whitespace-pre-wrap">{shot.videoPrompt}</p>
                    {button("restore-prompt")}
                </details>
            )}
            {error && (
                <p role="alert" className="text-destructive">
                    {error}
                </p>
            )}
        </div>
    );
}
