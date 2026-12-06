export const narrationAgentViewLabels = { overview: "作品总览", copy: "文案", assets: "资产", studio: "片场", final: "成片", inbox: "待处理", settings: "制作设置" } as const;
export type NarrationAgentPageContext = { kind: "narration"; projectId: string; view?: keyof typeof narrationAgentViewLabels; episodeId?: string; shotId?: string };
export function isNarrationAgentPage(value: Record<string, unknown>): value is NarrationAgentPageContext {
    const id = (candidate: unknown) => typeof candidate === "string" && candidate.length > 0 && candidate.length <= 80 && candidate.trim() === candidate && !/[\s\u0000-\u001f\u007f]/u.test(candidate);
    return (
        value.kind === "narration" &&
        value.pageId === undefined &&
        id(value.projectId) &&
        (value.view === undefined || (typeof value.view === "string" && Object.hasOwn(narrationAgentViewLabels, value.view))) &&
        (value.episodeId === undefined || id(value.episodeId)) &&
        (value.shotId === undefined || (id(value.shotId) && id(value.episodeId)))
    );
}
export function narrationAgentDestination(current: { kind: string; projectId?: string }, destination: unknown) {
    if (current.kind !== "narration" || !destination || typeof destination !== "object" || Array.isArray(destination) || !isNarrationAgentPage(destination as Record<string, unknown>)) return;
    const target = destination as NarrationAgentPageContext;
    if (target.projectId !== current.projectId || !target.view || target.shotId || [target.projectId, target.episodeId].some((id) => id === "." || id === "..")) return;
    const base = `/narration/${encodeURIComponent(target.projectId)}`;
    return `${base}${target.episodeId ? `/episodes/${encodeURIComponent(target.episodeId)}` : ""}?${target.view === "inbox" || target.view === "settings" ? "view" : "stage"}=${target.view}`;
}
export const narrationAgentShortcuts = [
    { label: "查看进度与待处理", hint: "读取当前作品和本集的最新状态", prompt: "读取这部文案解说作品和当前集的最新进度与待处理事项，告诉我下一步可以做什么。" },
    { label: "优化画面与动作", hint: "保留 SRT 文案和时间码", prompt: "读取当前集的 SRT 和分镜，检查画面、动作与文案是否对应。保留字幕和时间码，提出具体修改建议。" },
    { label: "比较制作模型", hint: "查看当前可用模型与能力", prompt: "查看我可用的制作模型，结合当前文案解说作品的画幅与镜头时长，比较合适的图片和视频模型。" },
    { label: "调整制作设置", hint: "模型与同时生成数", prompt: "读取文案解说作品的当前制作设置，我想调整模型或同时生成数。请先给我看当前值和可修改的选项。" },
];
