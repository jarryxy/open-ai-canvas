import type { NarrationDetail, NarrationWorkbench } from "@/services/api/narration";
import type { ProductionTrace } from "@/lib/production-trace";
import { narrationEpisodeProgress, narrationStageProgress, type NarrationStage } from "./progress";

export type NarrationOverviewAction = { kind: "add" | "reload" | "settings" | "start" | "retry" | "open" | "inbox" | "wait"; label?: string; episodeId?: string; stage?: NarrationStage };

export function narrationOverview(workbench: NarrationWorkbench, details: (NarrationDetail | undefined)[], readError = false): { trace: ProductionTrace; action: NarrationOverviewAction } {
    const { episodes, project, inbox, counts } = workbench;
    const total = episodes.length;
    const loaded = total === details.filter(Boolean).length && !readError;
    const rows = details.flatMap((detail) => (detail ? [{ detail, progress: narrationEpisodeProgress(detail) }] : []));
    const completed = (key: NarrationStage, d: NarrationDetail) => {
        if (d.needsReview) return false;
        if (key === "copy") return d.shots.length > 0 && d.shots.every((shot) => shot.videoPrompt.trim()) && narrationStageProgress(d, key).state === "done";
        if (key === "assets") return !!d.assetsPrepared && (!d.assets.length || narrationStageProgress(d, key).state === "done");
        if (key === "studio") return narrationStageProgress(d, key).state === "done";
        return !!d.final && narrationStageProgress(d, "final").state === "done";
    };
    const steps = (
        [
            { key: "copy", label: "文案与提示词" },
            { key: "assets", label: "参考图" },
            { key: "studio", label: "视频" },
            { key: "final", label: "成片" },
        ] as const
    ).map(({ key, label }) => {
        const done = rows.filter(({ detail }) => completed(key, detail)).length;
        const issues = inbox.filter((item) => item.stage === key);
        const blocked = issues.some((item) => item.kind === "failed") || (key !== "final" && rows.some(({ detail }) => narrationStageProgress(detail, key).state === "error"));
        const active = issues.some((item) => item.kind !== "failed") || rows.some(({ detail }) => narrationStageProgress(detail, key).state === "active");
        return { key, label, done, total, state: blocked ? "blocked" : active ? "active" : total > 0 && done === total ? "done" : "todo", detail: loaded ? `${done}/${total} 集` : "读取中…" };
    });
    let action: NarrationOverviewAction = { kind: "wait" };
    let phase = "setup",
        phaseLabel = "待制作",
        reason = "";
    const failed = inbox.find((item) => item.kind === "failed");
    const review = inbox.find((item) => item.kind === "review");
    const unfinishedFinal = rows.find(({ detail }) => !completed("final", detail) && completed("studio", detail));
    const staleFootage = rows.find(({ progress }) => progress.staleVideos > 0);
    if (!total) {
        action = { kind: "add", label: "上传 SRT" };
        reason = "先上传一份 SRT 新增分集，再开始制作。";
    } else if (!loaded) {
        phase = readError ? "blocked" : "loading";
        phaseLabel = readError ? "进度读取失败" : "正在读取进度";
        action = readError ? { kind: "reload", label: "重新读取" } : { kind: "wait" };
        reason = readError ? "部分分集读取失败，请重试后查看完整进度。" : "正在读取各集的最新制作状态。";
    } else if (failed || steps.some((step) => step.state === "blocked")) {
        phase = "blocked";
        phaseLabel = "需要处理";
        action = { kind: "retry", label: "重试失败项" };
        reason = failed ? `${failed.episodeTitle} · ${failed.message || failed.title}` : "有生成任务未完成，请查看待处理事项后重试。";
    } else if (review) {
        phase = "review";
        phaseLabel = review.title;
        reason = `${review.episodeTitle} · ${review.message}`;
        action = {
            kind: "open",
            label: review.id.startsWith("media-review:") ? "生成本集视频" : review.id.startsWith("episode-review:") ? "核对分镜提示词" : review.id.startsWith("sample-review:") ? "观看样片" : "查看待确认项",
            episodeId: review.episodeId,
            stage: review.stage,
        };
    } else if (steps.every((step) => step.state === "done")) {
        phase = "final";
        phaseLabel = "制作完成";
        reason = "各集成片均已保存，可查看或下载。";
        action = { kind: "open", label: "查看成片", episodeId: episodes[0].id, stage: "final" };
    } else if (counts.running > 0 || rows.some(({ progress }) => progress.active.length || progress.applying.length) || inbox.some((item) => item.kind === "result")) {
        phase = "media";
        phaseLabel = "制作中";
        reason = "生成任务正在处理，合格结果会自动采用。";
    } else if (staleFootage) {
        phase = "review";
        phaseLabel = "镜头视频待更新";
        reason = "资产已变更，请在片场核对并重新生成受影响的镜头视频。";
        action = { kind: "open", label: "查看待更新镜头", episodeId: staleFootage.detail.episode.id, stage: "studio" };
    } else if (unfinishedFinal) {
        phase = "final";
        phaseLabel = "待合成成片";
        reason = "镜头视频已就绪，进入成片页合成并保存本集成片。";
        action = { kind: "open", label: "打开成片", episodeId: unfinishedFinal.detail.episode.id, stage: "final" };
    } else if (project.status === "paused") {
        phaseLabel = "已暂停";
        reason = "作品已暂停，继续后处理已放行各集的缺少内容。";
        action = { kind: "start", label: "继续制作" };
    } else if (!Object.values(project.settings.models).some(Boolean)) {
        reason = "请先选择文字、图片和视频制作模型。";
        action = { kind: "settings", label: "配置制作模型" };
    } else if (project.status === "running") {
        phaseLabel = "制作中";
        reason = "调度器正在按制作设置推进已放行的分集。";
    } else {
        reason = "按当前制作参数生成缺少的文案方案、参考图与视频。";
        action = { kind: "start", label: "开始制作" };
    }
    if (loaded && total && !steps.some((step) => ["active", "blocked"].includes(step.state))) {
        const next = steps.find((step) => step.state !== "done");
        if (next) next.state = "active";
    }
    return {
        action,
        trace: {
            phase,
            phaseLabel,
            progress: loaded ? (total ? Math.round((steps.reduce((sum, step) => sum + step.done, 0) / (total * steps.length)) * 100) : 0) : undefined,
            totalEpisodes: total,
            runningJobs: counts.running,
            queuedJobs: counts.queued,
            steps,
            primaryAction: { action: action.kind === "retry" ? "retry_failed" : phaseLabel === "制作完成" ? "complete" : action.kind === "wait" ? "wait" : action.kind, reason },
        },
    };
}
