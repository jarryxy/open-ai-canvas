import { ProductionParameters, ProductionAttention, ProductionAssistant } from "@/components/tasks/production-overview-panels";
import { ProductionProgressCell } from "@/components/tasks/production-progress-cell";
import { ArrowRight, Check, CircleAlert, Clapperboard, FileText, Image, Loader2, Sparkles, Video } from "lucide-react";
import { useMemo, useState } from "react";

import type { DramaEpisodeRow, DramaInboxItem, DramaSummary } from "@/services/api/drama";
import { dramaAgentShortcuts } from "@/lib/agent-page-context";
import { episodeIssueStep, episodeStepDone } from "@/lib/drama/workflow";
import { ProductionRunTrace } from "@/components/tasks/production-run-trace";
import { formatCredits, MEDIA_MODE_LABEL, REVIEW_LABEL, VIDEO_CONTINUITY_LABEL } from "./drama-shared";

type OverviewTab = "script" | "board" | "final";
type OverviewStage = "overview" | "script" | "assets" | "studio" | "final";
type MatrixColumn = "script" | "prompts" | "media" | "final";
type MatrixCell = { state: "done" | "active" | "todo" | "error" | "attention"; label: string; progress?: number };

const MATRIX_COLUMNS: Array<{ key: MatrixColumn; label: string; icon: typeof FileText }> = [
    { key: "script", label: "剧本", icon: FileText },
    { key: "prompts", label: "提示词", icon: Sparkles },
    { key: "media", label: "视频", icon: Video },
    { key: "final", label: "成片", icon: Clapperboard },
];

function matrixState(episode: DramaEpisodeRow, column: MatrixColumn): MatrixCell {
    if (episodeStepDone(episode, column)) return { state: "done", label: "已完成" };
    if (column === "script") {
        if (episode.stage !== "queued") return { state: "active", label: "制作中" };
        return { state: "todo", label: "待开始" };
    }
    if (column === "prompts" || column === "media") {
        if (column === "media" && episode.awaitingMedia) return { state: "attention", label: "待放行" };
        const { segments, promptReady, videoReady, videoGenerated } = episode.stats;
        const started = column === "prompts" ? promptReady > 0 || ["prompts", "review", "video", "render", "done"].includes(episode.stage) : videoGenerated > 0 || ["video", "render", "done"].includes(episode.stage);
        if (!started) return { state: "todo", label: "待生成" };
        const ready = column === "prompts" ? promptReady : videoReady;
        return { state: "active", label: `${ready}/${segments}`, progress: segments > 0 ? (ready / segments) * 100 : undefined };
    }
    if (episode.finalStale) return { state: "attention", label: "待重新合成" };
    if (episode.stage === "render") return { state: "attention", label: "待本机合成" };
    return { state: "todo", label: "未合成" };
}

export function ProjectOverview({
    summary,
    actionLabel,
    actionBusy,
    onContinue,
    onOpenEpisode,
    onOpenStage,
    onAuditAssets,
    onSettings,
    onAskAgent,
    onOpenInbox,
    onRepairPrompt,
    repairingPromptId,
}: {
    summary: DramaSummary;
    actionLabel?: string;
    actionBusy: boolean;
    onContinue: () => void;
    onOpenEpisode: (episodeId: string, tab?: OverviewTab) => void;
    onOpenStage: (stage: OverviewStage) => void;
    onAuditAssets: () => void;
    onSettings: () => void;
    onAskAgent: (text: string) => void;
    onOpenInbox: (item?: DramaInboxItem) => void;
    onRepairPrompt: (item: DramaInboxItem) => void;
    repairingPromptId?: string;
}) {
    const { workflow, production } = summary;
    const { settings } = production;
    const totals = useMemo(
        () =>
            summary.episodes.reduce((sum, episode) => ({ shots: sum.shots + episode.shotCount, segments: sum.segments + episode.stats.segments, prompts: sum.prompts + episode.stats.promptReady, videos: sum.videos + episode.stats.videoReady }), {
                shots: 0,
                segments: 0,
                prompts: 0,
                videos: 0,
            }),
        [summary.episodes],
    );
    const [visible, setVisible] = useState(8);
    const attention = summary.inbox.slice(0, 5);
    const recentEpisodes = summary.episodes.slice(0, visible);
    const tabForStep = (key: string): OverviewTab => (key === "script" ? "script" : key === "final" ? "final" : "board");
    const issueFor = (episode: DramaEpisodeRow, key: MatrixColumn) => summary.inbox.find((item) => item.episodeId === episode.id && episodeIssueStep(item, episode) === key);

    return (
        <section className="drama-overview" aria-label="项目总览">
            <div className="drama-overview-inner">
                <ProductionRunTrace
                    workflow={workflow}
                    actionLabel={actionLabel}
                    actionBusy={actionBusy}
                    onContinue={onContinue}
                    onStep={(key) => {
                        const state = workflow.steps.find((step) => step.key === key)?.state;
                        if (state === "blocked") {
                            const issues = summary.inbox.filter((item) => {
                                const episode = summary.episodes.find((row) => row.id === item.episodeId);
                                return episode && episodeIssueStep(item, episode) === key;
                            });
                            onOpenInbox(issues.length === 1 ? issues[0] : undefined);
                            return;
                        }
                        if (state === "active" && workflow.primaryAction.action === "review") {
                            onContinue();
                            return;
                        }
                        const target = summary.episodes.find((episode) => !episodeStepDone(episode, key as MatrixColumn)) ?? summary.episodes[0];
                        if (target) onOpenEpisode(target.id, tabForStep(key));
                    }}
                />

                <dl className="drama-overview-metrics" aria-label="作品制作数据">
                    <div>
                        <dt>已拆分镜头</dt>
                        <dd>
                            {totals.shots}
                            <small> 镜</small>
                        </dd>
                        <span>共 {totals.segments} 个剧情段</span>
                    </div>
                    <div>
                        <dt>就绪提示词</dt>
                        <dd>
                            {totals.prompts}
                            <small> / {totals.segments} 段</small>
                        </dd>
                        <span>未就绪 {totals.segments - totals.prompts} 段</span>
                    </div>
                    <div>
                        <dt>就绪段视频</dt>
                        <dd>
                            {totals.videos}
                            <small> / {totals.segments} 段</small>
                        </dd>
                        <span>
                            已成片 {workflow.completedEpisodes} / {workflow.totalEpisodes} 集
                        </span>
                    </div>
                    <div>
                        <dt>已用积分</dt>
                        <dd>{formatCredits(production.spentMicrocredits)}</dd>
                        <span>
                            {production.budgetMicrocredits ? `预算 ${formatCredits(production.budgetMicrocredits)}` : "不限预算"}
                            {production.heldMicrocredits > 0 && ` · 冻结 ${formatCredits(production.heldMicrocredits)}`}
                        </span>
                    </div>
                </dl>

                <div className="drama-overview-grid">
                    <div className="drama-overview-main">
                        <section className="drama-overview-section drama-overview-matrix" aria-labelledby="drama-overview-matrix-title">
                            <div className="drama-overview-section-head">
                                <div>
                                    <h3 id="drama-overview-matrix-title">分集制作地图</h3>
                                </div>
                                <button type="button" className="drama-text-action" disabled={!recentEpisodes.length} onClick={() => onOpenStage("studio")}>
                                    打开片场 <ArrowRight className="size-3.5" />
                                </button>
                            </div>
                            <div className="drama-overview-table" role="table" aria-label="分集制作进度">
                                <div className="drama-overview-table-row is-head" role="row">
                                    <span role="columnheader">分集</span>
                                    {MATRIX_COLUMNS.map(({ key, label, icon: Icon }) => (
                                        <span key={key} role="columnheader">
                                            <Icon className="size-3.5" />
                                            {label}
                                        </span>
                                    ))}
                                </div>
                                {recentEpisodes.map((episode) => (
                                    <div className="drama-overview-table-row" role="row" key={episode.id}>
                                        <button type="button" className="drama-overview-episode" onClick={() => onOpenEpisode(episode.id)}>
                                            <span className="drama-overview-episode-number">{String(episode.number).padStart(2, "0")}</span>
                                            <span className="drama-overview-episode-copy">
                                                <strong>{episode.title}</strong>
                                                <small>{episode.shotCount ? `${episode.shotCount} 镜` : episode.synopsis || "还没有分镜"}</small>
                                            </span>
                                        </button>
                                        {MATRIX_COLUMNS.map(({ key, label }) => {
                                            const issue = issueFor(episode, key);
                                            const review = summary.inbox.find((item) => item.episodeId === episode.id && item.kind === "review" && key === (item.media !== "prompt" && episode.stage === "done" ? "final" : "prompts"));
                                            const cell: MatrixCell = issue ? { state: "error", label: "待处理" } : review ? { state: "attention", label: "待确认" } : matrixState(episode, key);
                                            return (
                                                <ProductionProgressCell
                                                    key={key}
                                                    {...cell}
                                                    onClick={() => (issue || review ? onOpenInbox(issue || review) : onOpenEpisode(episode.id, tabForStep(key)))}
                                                    ariaLabel={`第 ${episode.number} 集${label} ${cell.label}`}
                                                />
                                            );
                                        })}
                                    </div>
                                ))}
                            </div>
                            {!recentEpisodes.length && <p className="drama-overview-empty">分集规划完成后，这里会显示每集的剧本、提示词、视频和成片。</p>}
                            {summary.episodes.length > recentEpisodes.length ? (
                                <button type="button" className="drama-overview-more" onClick={() => setVisible(visible + 20)}>
                                    展开更多分集 · 已显示 {recentEpisodes.length}/{summary.episodes.length}
                                </button>
                            ) : null}
                        </section>

                        <ProductionParameters
                            onSettings={onSettings}
                            items={[
                                { label: "单集目标时长", value: `${settings.episodeSeconds} 秒` },
                                { label: "审阅方式", value: REVIEW_LABEL[settings.reviewMode].title },
                                { label: "素材生成", value: MEDIA_MODE_LABEL[settings.mediaMode].title },
                                { label: "段落衔接", value: settings.videoContinuity ? VIDEO_CONTINUITY_LABEL[settings.videoContinuity].title : "尾帧续接" },
                                { label: "同时生成数", value: settings.concurrency },
                                { label: "视频分辨率", value: settings.videoResolution || "模型默认" },
                            ]}
                        />
                    </div>

                    <aside className="drama-overview-side">
                        <ProductionAttention
                            total={summary.inboxCount}
                            hasFailures={summary.inboxFailureCount > 0}
                            onMore={() => onOpenInbox()}
                            items={attention.map((item) => ({
                                id: item.id,
                                title: item.title,
                                detail: item.detail,
                                error: item.severity === "error",
                                onClick: () => onOpenInbox(item),
                                icon: item.severity === "error" ? <CircleAlert className="size-4" /> : item.kind === "review" ? <Check className="size-4" /> : <Image className="size-4" />,
                                action:
                                    item.kind === "segment_failed" && item.media === "prompt" && workflow.primaryAction.action !== "blocked" ? (
                                        <button type="button" className="drama-inline-action" disabled={Boolean(repairingPromptId)} onClick={() => onRepairPrompt(item)}>
                                            {item.id === repairingPromptId ? <Loader2 className="size-3 animate-spin motion-reduce:animate-none" /> : <Sparkles className="size-3" />}
                                            {item.id === repairingPromptId ? "提交中…" : "重写此段"}
                                        </button>
                                    ) : undefined,
                            }))}
                        />
                        <ProductionAssistant actions={[...dramaAgentShortcuts.map((shortcut) => ({ label: shortcut.label, onClick: () => onAskAgent(shortcut.prompt) })), { label: "按集核对资产一致性", onClick: onAuditAssets }]} />
                    </aside>
                </div>

                <details className="drama-overview-info">
                    <summary>作品信息</summary>
                    <div className="drama-overview-info-content">
                        <strong>{summary.project.name}</strong>
                        {(production.logline || summary.project.description) && <p>{production.logline || summary.project.description}</p>}
                        {production.tone && <p>风格 · {production.tone}</p>}
                        <p>
                            画幅 {settings.aspectRatio} · {production.chapterCount} 章原文 · {summary.castCount} 项设定
                        </p>
                    </div>
                </details>
            </div>
        </section>
    );
}
