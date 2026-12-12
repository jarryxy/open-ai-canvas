import type { NarrationDetail, NarrationProgressSummary, NarrationWorkbench } from "@/services/api/narration";
import type { ProductionTrace } from "@/lib/production-trace";

import { narrationSummaryFromDetail, narrationSummaryStage, type NarrationStage } from "./progress";

export type NarrationOverviewAction = { kind: "add" | "reload" | "settings" | "retry" | "open" | "inbox" | "wait"; label?: string; episodeId?: string; stage?: NarrationStage };

export function narrationOverview(workbench: NarrationWorkbench, details: (NarrationDetail | undefined)[], readError = false): { trace: ProductionTrace; action: NarrationOverviewAction } {
    return narrationOverviewFromSummaries(
        workbench,
        details.map((d) => (d ? narrationSummaryFromDetail(d) : undefined)),
        readError,
    );
}

export function narrationOverviewFromSummaries(workbench: NarrationWorkbench, details: (NarrationProgressSummary | undefined)[], readError = false): { trace: ProductionTrace; action: NarrationOverviewAction } {
    const { episodes, project, inbox, counts } = workbench;
    const total = episodes.length;
    const loaded = total === details.filter(Boolean).length && !readError;
    const rows = details.flatMap((detail, i) => (detail ? [{ detail, progress: detail, episode: episodes[i] }] : []));
    const completed = (key: NarrationStage, d: NarrationProgressSummary) => {
        if (d.needsReview) return false;
        if (key === "copy") return d.textReady && narrationSummaryStage(d, key).state === "done";
        if (key === "assets") return !!d.assetsPrepared && (!d.assets || narrationSummaryStage(d, key).state === "done");
        if (key === "studio") return narrationSummaryStage(d, key).state === "done";
        return !!d.final && narrationSummaryStage(d, "final").state === "done";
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
        const blocked = issues.some((item) => item.kind === "failed") || (key !== "final" && rows.some(({ detail }) => narrationSummaryStage(detail, key).state === "error"));
        const active = issues.some((item) => item.kind !== "failed") || rows.some(({ detail }) => narrationSummaryStage(detail, key).state === "active");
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
    const needsPromptReview = rows.find(({ progress }) => progress.reviewPrompts > 0);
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
            label: "查看待确认项",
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
    } else if (needsPromptReview) {
        phase = "review";
        phaseLabel = "提示词待核对";
        reason = "分镜或接戏信息有变化，可核对原稿或选择需要更新的段。";
        action = { kind: "open", label: "核对提示词", episodeId: needsPromptReview.episode.id, stage: "copy" };
    } else if (staleFootage) {
        phase = "review";
        phaseLabel = "视频待核对";
        reason = "请在片场查看受影响的段，审片后可继续采用现有视频，也可重新生成。";
        action = { kind: "open", label: "前往片场核对", episodeId: staleFootage.episode.id, stage: "studio" };
    } else if (unfinishedFinal) {
        phase = "final";
        phaseLabel = "待合成成片";
        reason = "镜头视频已就绪，进入成片页合成并保存本集成片。";
        action = { kind: "open", label: "打开成片", episodeId: unfinishedFinal.episode.id, stage: "final" };
    } else if (!Object.values(project.settings.models).some(Boolean)) {
        reason = "请先选择文字、图片和视频制作模型。";
        action = { kind: "settings", label: "配置制作模型" };
    } else {
        const row = rows.find(({ detail }) => !completed("copy", detail) || !completed("assets", detail) || !completed("studio", detail)) || rows[0];
        const d = row.detail;
        const stage = !d.textReady ? "copy" : !completed("assets", d) ? "assets" : "studio";
        const label = !d.assetsPrepared ? "提取资产" : !d.shots ? "拆分分镜" : !d.textReady ? "生成视频提示词" : stage === "assets" ? "生成参考图" : "生成视频";
        phaseLabel = "待" + label;
        reason = "进入分集后手动" + label + "，完成后可继续下一步。";
        action = { kind: "open", label: "去" + label, stage, episodeId: row.episode.id };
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
