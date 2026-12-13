import { App, Button } from "antd";
import { Clapperboard, FileText, Film, Plus, UsersRound } from "lucide-react";
import { ProductionEpisodeMap, ProductionMetrics, ProductionProjectInfo } from "@/components/production/overview";

import { narrationSummaryStage } from "@/lib/narration/progress";
import { WorkspaceState } from "@/components/layout/workspace-state";
import type { NarrationWorkbench } from "@/services/api/narration";
import { ProductionRunTrace } from "@/components/tasks/production-run-trace";
import { ProductionParameters, ProductionAttention, ProductionAssistant } from "@/components/tasks/production-overview-panels";
import { narrationOverviewFromSummaries } from "@/lib/narration/overview";
import { narrationAgentShortcuts } from "@/lib/narration/agent-page";

export default function NarrationOverview({
    workbench,
    busy,
    onOpen,
    onAdd,
    onSettings,
    onInbox,
    onAuditAssets,
    onAskAgent,
    onRetry,
}: {
    workbench: NarrationWorkbench;
    busy: boolean;
    onOpen: (id: string, stage: string) => void;
    onAdd: () => void;
    onSettings: () => void;
    onInbox: () => void;
    onAuditAssets: () => void;
    onAskAgent: (text: string) => void;
    onRetry: () => Promise<void>;
}) {
    const { project, episodes, inbox } = workbench;
    const { settings } = project;
    const { modal } = App.useApp();
    const details = episodes.map((episode) => workbench.progress?.[episode.id]);
    const duration = episodes.reduce((total, episode) => total + episode.durationMs, 0);
    const ready = details.reduce((sum, query) => sum + (query?.videos || 0), 0);
    const shots = details.reduce((sum, query) => sum + (query?.shots || 0), 0);
    const allLoaded = details.every(Boolean);
    const { trace, action } = narrationOverviewFromSummaries(workbench, details);
    function continueProduction() {
        if (action.kind === "add") onAdd();
        else if (action.kind === "settings") onSettings();
        else if (action.kind === "inbox") onInbox();
        else if (action.kind === "open" && action.episodeId) onOpen(action.episodeId, action.stage || "copy");
        else if (action.kind === "retry") modal.confirm({ title: "重试当前失败项？", content: "只重试当前版本的失败目标，将按所用模型重新计费。", onOk: onRetry });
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
                        const target = episodes.find((_, i) => details[i] && narrationSummaryStage(details[i]!, key as "copy" | "assets" | "studio" | "final").state !== "done") || episodes[0];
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
                        { label: "就绪提示词", value: allLoaded ? `${details.reduce((sum, query) => sum + (query?.written || 0), 0)} / ${shots}` : "—" },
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
                                const data = details[index];
                                return {
                                    id: episode.id,
                                    number: index + 1,
                                    title: episode.title,
                                    description: `${(episode.durationMs / 1000).toFixed(1)} 秒 · ${data ? `${data.shots} 镜` : "—"}`,
                                    onOpen: () => onOpen(episode.id, "copy"),
                                    cells: (["copy", "assets", "studio", "final"] as const).map((stage) => {
                                        const issue = inbox.find((item) => item.episodeId === episode.id && item.stage === stage && item.kind === "review");
                                        const cell = !data ? { state: "active" as const, label: "读取中" } : issue ? { state: "attention" as const, label: issue.title } : narrationSummaryStage(data, stage);
                                        return {
                                            ...cell,
                                            ariaLabel: `第 ${index + 1} 集 ${cell.label}`,
                                            disabled: !data,
                                            onClick: () => {
                                                onOpen(episode.id, stage);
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
                                { label: "镜头衔接", value: settings.videoContinuity === "smart" ? "智能衔接" : settings.videoContinuity === "scene_tail" ? "同场景续接" : "独立生成" },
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
                        画幅 {project.aspectRatio} · {episodes.length} 集 SRT · {allLoaded ? details.reduce((sum, query) => sum + (query?.assets || 0), 0) : "—"} 项设定
                    </p>
                </ProductionProjectInfo>
            </div>
        </section>
    );
}
