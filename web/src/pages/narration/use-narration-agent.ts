import { useEffect, useMemo } from "react";
import { useNavigate } from "react-router";
import { agentPageContextKey, type AgentPageContext } from "@/lib/agent-page-context";
import { narrationAgentViewLabels } from "@/lib/narration/agent-page";
import { useGlobalAgentStore } from "@/stores/use-global-agent-store";

export function useNarrationAgent({ project, episodeId, view, launcherHost }: { project?: { id: string; name: string }; episodeId?: string; view: keyof typeof narrationAgentViewLabels; launcherHost: HTMLElement | null }) {
    const navigate = useNavigate();
    const context = useMemo<AgentPageContext | null>(() => (project ? { kind: "narration", projectId: project.id, view, ...(episodeId ? { episodeId } : {}) } : null), [project?.id, episodeId, view]);
    useEffect(() => {
        if (!context || !project) return;
        useGlobalAgentStore.getState().setPage({ context, label: `${project.name} · ${narrationAgentViewLabels[view]}`, launcherHost, navigate });
        const key = agentPageContextKey(context);
        return () => {
            if (agentPageContextKey(useGlobalAgentStore.getState().page?.context) === key) useGlobalAgentStore.getState().setPage(null);
        };
    }, [context, project?.name, launcherHost, navigate, view]);
}
