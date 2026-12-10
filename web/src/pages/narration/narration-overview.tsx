import { App, Button } from "antd";
import { Clapperboard, FileText, Film, Plus, UsersRound } from "lucide-react";
import { ProductionEpisodeMap, ProductionMetrics, ProductionProjectInfo } from "@/components/production/overview";
import { useNarrationEpisodes } from "./use-narration-episodes";
import { narrationStageProgress, narrationVideoReady } from "@/lib/narration/progress";
import { WorkspaceState } from "@/components/layout/workspace-state";
import type { NarrationWorkbench } from "@/services/api/narration";
import { ProductionRunTrace } from "@/components/tasks/production-run-trace";
import { ProductionParameters, ProductionAttention, ProductionAssistant } from "@/components/tasks/production-overview-panels";
import { narrationOverview } from "@/lib/narration/overview";
import { narrationAgentShortcuts } from "@/lib/narration/agent-page";
import { NARRATION_START_NOTICE } from "./narration-topbar";

export default function NarrationOverview({
    workbench,
    userId,
    busy,
    onOpen,
    onAdd,
    onSettings,
    onInbox,
    onAuditAssets,
    onAskAgent,
    onStart,
    onRetry,
}: {
    workbench: NarrationWorkbench;
    userId?: string;
    busy: boolean;
    onOpen: (id: string, stage: string) => void;
    onAdd: () => void;
    onSettings: () => void;
    onInbox: () => void;
    onAuditAssets: () => void;
    onAskAgent: (text: string) => void;
    onStart: () => Promise<void>;
    onRetry: () => Promise<void>;
}) {
    const { project, episodes, inbox } = workbench;
    const { settings } = project;
    const { modal } = App.useApp();
    const details = useNarrationEpisodes(episodes, userId);
    const duration = episodes.reduce((total, episode) => total + episode.durationMs, 0);
    const ready = details.reduce((sum, query) => sum + (query.data?.shots.filter(narrationVideoReady).length || 0), 0);
    const shots = details.reduce((sum, query) => sum + (query.data?.shots.length || 0), 0);
    const allLoaded = details.every((query) => !!query.data && !query.isError);
    const { trace, action } = narrationOverview(
        workbench,
        details.map((query) => query.data),
        details.some((query) => query.isError),
    );
    function continueProduction() {
        if (action.kind === "add") onAdd();
        else if (action.kind === "settings") onSettings();
        else if (action.kind === "reload") void Promise.all(details.map((query) => query.refetch()));
        else if (action.kind === "inbox") onInbox();
        else if (action.kind === "open" && action.episodeId) onOpen(action.episodeId, action.stage || "copy");
        else if (action.kind === "retry") modal.confirm({ title: "重试当前失败项？", content: project.status === "paused" ? "失败目标重新排队，项目保持暂停；继续后按所用模型计费。" : "只重试当前版本的失败目标，将按所用模型重新计费。", onOk: onRetry });
        else if (action.kind === "start") modal.confirm({ title: project.status === "paused" ? "继续制作？" : "开始制作？", content: NARRATION_START_NOTICE, onOk: onStart });
    }
    return (
        <section className="drama-overview" aria-label="项目总览">
            <div className="drama-overview-inner">
                <ProductionRunTrace
                    workflow={trace}
                    actionLabel={action.label}
                    actionBusy={busy}
                    onContinue={continueProduction}
                    onStep={(key) => {
                        const issue = inbox.find((item) => item.stage === key);
                        if (issue) {
                            onOpen(issue.episodeId, issue.stage);
                            return;
                        }
                        const target = details.find((query) => query.data && narrationStageProgress(query.data, key as "copy" | "assets" | "studio" | "final").state !== "done")?.data?.episode || episodes[0];
                        if (target) onOpen(target.id, key);
                    }}
                />
                <ProductionMetrics
                    label="作品概况"
                    items={[
                        {
                            label: "分集",
                            value: (
                                <>
                                    {episodes.length}
                                    <small>集</small>
                                </>
                            ),
                        },
                        {
                            label: "文案时长",
                            value: (
                                <>
                                    {Math.floor(duration / 60000)}
                                    <small>分</small>
                                    {Math.floor((duration % 60000) / 1000)}
                                    <small>秒</small>
                                </>
                            ),
                        },
                        { label: "已就绪镜头视频", value: allLoaded ? `${ready} / ${shots}` : "—" },
                        { label: "就绪提示词", value: allLoaded ? `${details.reduce((sum, query) => sum + (query.data?.shots.filter((shot) => shot.videoPrompt?.trim()).length || 0), 0)} / ${shots}` : "—" },
                    ]}
                />
                <div className="drama-overview-grid">
                    <div className="drama-overview-main">
                        <ProductionEpisodeMap
                            columns={[
                                { key: "copy", label: "文案", icon: <FileText className="size-3.5" /> },
                                { key: "assets", label: "资产", icon: <UsersRound className="size-3.5" /> },
                                { key: "studio", label: "片场", icon: <Clapperboard className="size-3.5" /> },
                                { key: "final", label: "成片", icon: <Film className="size-3.5" /> },
                            ]}
                            action={
                                <Button icon={<Plus size={14} />} disabled={busy} onClick={onAdd}>
                                    上传 SRT 新增一集
                                </Button>
                            }
                            empty={
                                <WorkspaceState
                                    icon="projects"
                                    title="还没有分集"
                                    description="每集上传一份 SRT，按文案时间制作画面。"
                                    action={
                                        <Button type="primary" disabled={busy} onClick={onAdd}>
                                            上传 SRT
                                        </Button>
                                    }
                                />
                            }
                            rows={episodes.map((episode, index) => {
                                const query = details[index];
                                const data = query.data;
                                return {
                                    id: episode.id,
                                    number: index + 1,
                                    title: episode.title,
                                    description: `${(episode.durationMs / 1000).toFixed(1)} 秒 · ${data ? `${data.shots.length} 镜` : "—"}`,
                                    onOpen: () => onOpen(episode.id, "copy"),
                                    cells: (["copy", "assets", "studio", "final"] as const).map((stage) => {
                                        const issue = inbox.find((item) => item.episodeId === episode.id && item.stage === stage && item.kind === "review");
                                        const cell = query.isError
                                            ? { state: "error" as const, label: "读取失败，重试" }
                                            : !data
                                              ? { state: "active" as const, label: "读取中" }
                                              : issue
                                                ? { state: "attention" as const, label: issue.title }
                                                : narrationStageProgress(data, stage);
                                        return {
                                            ...cell,
                                            ariaLabel: `第 ${index + 1} 集 ${cell.label}`,
                                            disabled: !data && !query.isError,
                                            onClick: () => {
                                                if (query.isError) void query.refetch();
                                                else onOpen(episode.id, stage);
                                            },
                                        };
                                    }),
                                };
                            })}
                        />
                        <ProductionParameters
                            onSettings={onSettings}
                            items={[
                                { label: "单集时长", value: "跟随每集 SRT" },
                                { label: "审阅方式", value: settings.reviewMode === "sample" ? "先看首集" : settings.reviewMode === "auto" ? "自动推进" : "每集确认" },
                                { label: "素材生成", value: settings.mediaMode === "manual" ? "先出文案与提示词，手动生成" : "自动生成素材" },
                                { label: "镜头衔接", value: settings.videoContinuity === "scene_tail" ? "同场景续接" : "独立生成" },
                                { label: "同时生成数", value: settings.concurrency },
                                { label: "视频分辨率", value: settings.videoResolution || "模型默认" },
                            ]}
                        />
                    </div>
                    <aside className="drama-overview-side">
                        <ProductionAttention
                            total={inbox.length}
                            hasFailures={workbench.counts.failed > 0}
                            onMore={onInbox}
                            items={inbox.slice(0, 5).map((item) => ({ id: item.id, title: `${item.episodeTitle} · ${item.title}`, detail: item.message, error: item.kind === "failed", onClick: () => onOpen(item.episodeId, item.stage) }))}
                        />
                        <ProductionAssistant actions={[...narrationAgentShortcuts.map((shortcut) => ({ label: shortcut.label, onClick: () => onAskAgent(shortcut.prompt) })), { label: "按集核对资产一致性", onClick: onAuditAssets }]} />
                    </aside>
                </div>
                <ProductionProjectInfo name={project.name}>
                    {project.style && <p>风格 · {project.style}</p>}
                    {settings.worldNotes && <p>{settings.worldNotes}</p>}
                    <p>
                        画幅 {project.aspectRatio} · {episodes.length} 集 SRT · {allLoaded ? details.reduce((sum, query) => sum + (query.data?.assets.length || 0), 0) : "—"} 项设定
                    </p>
                </ProductionProjectInfo>
            </div>
        </section>
    );
}
