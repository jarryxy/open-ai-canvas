import { useMemo } from "react";
import { Button } from "antd";
import { CheckCheck } from "lucide-react";
import { EpisodeCutEditor } from "@/components/production/episode-cut-editor";
import { saveDramaFinal, type DramaEpisodeDetail } from "@/services/api/drama";
import { JianyingDraftPanel } from "./asset-transfer";
import type { CutSegment } from "@/components/production/cut/use-episode-cut";

export function FinalView({
    projectId,
    detail,
    sampleReview,
    onFinalSaved,
    ...props
}: {
    projectId: string;
    title: string;
    detail: DramaEpisodeDetail;
    aspectRatio: string;
    onOpenStudio: () => void;
    sampleReview?: { approve: () => void; pending: boolean; blocked: boolean };
    onOpenSegment: (index: number) => void;
    onFinalSaved: () => void;
    railCollapsed?: boolean;
    onToggleRail?: () => void;
}) {
    const { episode } = detail;
    const segments = useMemo<CutSegment[]>(
        () =>
            detail.segments.map((segment) => ({
                id: segment.id,
                index: segment.index,
                title: segment.title,
                shotCount: segment.shotIds?.length ?? 0,
                still: segment.request?.firstFrameResourceId || segment.request?.references?.find((ref) => ref.kind === "scene" && ref.resourceId)?.resourceId,
                stale: segment.videoStatus === "stale",
                asset:
                    segment.videoResourceId && (segment.videoStatus === "ready" || segment.videoStatus === "stale")
                        ? {
                              id: segment.videoResourceId,
                              origin: "episode",
                              name: `第 ${segment.index + 1} 段 · ${segment.title}`,
                              segmentIndex: segment.index,
                              posterId: segment.tailFrameResourceId,
                              durationMs: segment.videoDurationMs || 0,
                              contentDurationMs: segment.videoContentDurationMs,
                          }
                        : undefined,
            })),
        [detail.segments],
    );
    return (
        <EpisodeCutEditor
            {...props}
            episode={{
                ...episode,
                segments,
                shotCount: detail.shots.length,
                draftScope: [projectId],
                finalDurationMs: detail.finalDurationMs || (episode.stage === "done" && !episode.finalStale ? episode.durationMs : 0),
            }}
            sampleReview={
                sampleReview && (
                    <Button icon={<CheckCheck />} disabled={sampleReview.blocked} loading={sampleReview.pending} onClick={sampleReview.approve}>
                        确认样片，继续全剧
                    </Button>
                )
            }
            onPublish={
                episode.stage === "render" || episode.stage === "done"
                    ? async (resourceId, _source, _durationMs, signal) => {
                          await saveDramaFinal(projectId, episode.id, resourceId, episode.revision, signal);
                          onFinalSaved();
                      }
                    : undefined
            }
            renderDraft={(onClose) => <JianyingDraftPanel projectId={projectId} episodeId={episode.id} episodeLabel={`第 ${episode.number} 集`} onClose={onClose} />}
        />
    );
}
