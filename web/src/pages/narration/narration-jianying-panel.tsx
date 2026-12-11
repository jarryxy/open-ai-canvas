import { useState } from "react";
import { Segmented } from "antd";
import { JianyingExportPanel } from "@/components/production/jianying-export-panel";
import { savedJianyingDraftRoot, saveJianyingDraftRoot, downloadNarrationJianying } from "@/services/narration-jianying-download";
import { previewNarrationJianying, type NarrationDraftMode, type NarrationJianyingPreview } from "@/services/api/narration-jianying";

export function NarrationJianyingPanel({ input, title, onClose }: { input: { episodeId: string; renderHash: string }; title: string; onClose: () => void }) {
    const [mode, setMode] = useState<NarrationDraftMode>("formal");
    const formal = mode === "formal";
    return (
        <>
            <Segmented<NarrationDraftMode>
                aria-label="剪映交付模式"
                options={[
                    { label: "正式交付", value: "formal" },
                    { label: "可用素材粗剪", value: "rough" },
                ]}
                value={mode}
                onChange={setMode}
                block
            />
            <JianyingExportPanel<NarrationJianyingPreview>
                sourceKey={JSON.stringify([input.episodeId, input.renderHash, mode])}
                title={title}
                description={formal ? "按原 SRT 时间轴裁取全部素材。缺段或时长不足时需先补齐。" : "按可用素材顺接，缺段可确认跳过。解说音轨需重新对齐。"}
                captionsLabel={formal ? "附带原文案字幕轨及原 SRT" : "附带文案字幕轨及 SRT（按导出片段重新计时）"}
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
                onInspect={async (options, signal) => {
                    const preview = await previewNarrationJianying(input.episodeId, { ...options, mode }, signal);
                    if (formal && preview.missingSegments) {
                        const missing = preview.segments.filter((segment) => !segment.included).map((segment) => `${segment.title}（${segment.reason || "素材不可用"}）`);
                        throw new Error(`正式交付还需补齐 ${preview.missingSegments} 段。可切换到可用素材粗剪。${missing.join("、")}`);
                    }
                    return preview;
                }}
                onDownload={(options, onError) => downloadNarrationJianying(input.episodeId, { ...options, mode }, onError)}
                onClose={onClose}
            />
        </>
    );
}
