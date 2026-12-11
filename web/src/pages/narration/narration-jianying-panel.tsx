import { JianyingExportPanel } from "@/components/production/jianying-export-panel";
import { savedJianyingDraftRoot, saveJianyingDraftRoot, downloadNarrationJianying } from "@/services/narration-jianying-download";
import { previewNarrationJianying, type NarrationJianyingPreview } from "@/services/api/narration-jianying";

export function NarrationJianyingPanel({ input, title, onClose }: { input: { episodeId: string; renderHash: string }; title: string; onClose: () => void }) {
    return (
        <JianyingExportPanel<NarrationJianyingPreview>
            sourceKey={JSON.stringify([input.episodeId, input.renderHash])}
            title={title}
            description="先检查可用视频、缺段和旧版本，再按分镜顺序交给剪映继续剪辑。"
            captionsLabel="附带文案字幕轨及 SRT（按导出片段对齐，导入后需核对）"
            segmentLabel="镜头"
            subtitleFile="文案字幕.srt"
            downloadLabel="确认并请求下载"
            renderSegment={(segment) => (
                <>
                    {segment.title}：{segment.reason || `${(segment.durationMs / 1000).toFixed(1)} 秒${segment.stale ? " · 旧版本" : ""}${segment.durationEstimated ? ` · 素材时长估算 ${(segment.sourceDurationMs / 1000).toFixed(1)} 秒` : ""}`}
                </>
            )}
            readRoot={savedJianyingDraftRoot}
            saveRoot={saveJianyingDraftRoot}
            onInspect={(options, signal) => previewNarrationJianying(input.episodeId, options, signal)}
            onDownload={(options, onError) => downloadNarrationJianying(input.episodeId, options, onError)}
            onClose={onClose}
        />
    );
}
