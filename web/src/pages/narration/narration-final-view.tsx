import { useMemo, type ReactNode } from "react";
import { EpisodeCutEditor } from "@/components/production/episode-cut-editor";
import type { CutSegment } from "@/components/production/cut/use-episode-cut";
import type { NarrationDetail, NarrationFinalInput, NarrationProject } from "@/services/api/narration";
import { NarrationJianyingPanel } from "./narration-jianying-panel";

export default function NarrationFinalView({
    project,
    detail,
    episodeNumber,
    onOpenShot,
    onOpenStudio,
    onPublish,
    ...props
}: {
    project: NarrationProject;
    detail: NarrationDetail;
    episodeNumber: number;
    onOpenShot: (id: string) => void;
    onOpenStudio: () => void;
    onPublish: (input: NarrationFinalInput, signal: AbortSignal) => Promise<void>;
    railCollapsed?: boolean;
    onToggleRail?: () => void;
    sampleReview?: ReactNode;
}) {
    const { episode, renderHash, stateHash, final, needsReview } = detail;
    const segments = useMemo<CutSegment[]>(
        () =>
            detail.shots.map((shot, index) => {
                const still = detail.assets.find((asset) => asset.kind === "scene" && asset.resourceId && shot.assetIds?.includes(asset.id))?.resourceId;
                const take = detail.videoTakes?.[shot.id]?.find((item) => item.resourceId === shot.resourceId);
                const title = shot.action || `镜头 ${index + 1}`;
                return {
                    id: shot.id,
                    index,
                    title,
                    shotCount: shot.frames?.length || 1,
                    still,
                    stale: shot.assetsStale,
                    asset: shot.resourceId
                        ? {
                              id: shot.resourceId,
                              origin: "episode",
                              name: `第 ${index + 1} 段 · ${title}`,
                              segmentIndex: index,
                              segmentId: shot.id,
                              posterId: still,
                              extractFrames: true,
                              durationMs: take?.durationMs || 0,
                              sourceInMs: shot.sourceInMs,
                              contentDurationMs: take?.contentDurationMs,
                              defaultVolume: project.settings?.soundMode === "audible" ? 1 : 0,
                          }
                        : undefined,
                };
            }),
        [detail.shots, detail.assets, detail.videoTakes, project.settings?.soundMode],
    );
    const ready = !needsReview && segments.length > 0 && segments.every((segment) => segment.asset);
    return (
        <div className="drama-scroll thin-scrollbar drama-cut-host">
            <EpisodeCutEditor
                {...props}
                title={project.name}
                aspectRatio={project.aspectRatio}
                episode={{
                    id: episode.id,
                    number: episodeNumber,
                    title: episode.title,
                    revision: JSON.stringify([renderHash, stateHash]),
                    draftScope: ["narration", project.id],
                    finalResourceId: final?.resourceId,
                    finalDurationMs: final?.durationMs,
                    finalStale: detail.finalStale,
                    segments,
                    shotCount: segments.reduce((sum, segment) => sum + segment.shotCount, 0),
                }}
                onOpenStudio={onOpenStudio}
                onOpenSegment={(index) => (segments[index] ? onOpenShot(segments[index].id) : onOpenStudio())}
                onPublish={ready ? (resourceId, source, durationMs, signal) => onPublish({ resourceId, source, durationMs, renderHash, expectedStateHash: stateHash }, signal) : undefined}
                renderDraft={(onClose, clips) => <NarrationJianyingPanel title={episode.title} input={{ episodeId: episode.id, renderHash }} clips={clips} onClose={onClose} />}
            />
        </div>
    );
}
