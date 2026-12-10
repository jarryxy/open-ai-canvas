import { PromptRewrite } from "@/components/production/prompt-rewrite";
import type { CanvasResourceReference } from "@/lib/canvas/canvas-resource-references";
import type { DramaModelChoice, DramaSegment } from "@/services/api/drama";
import { rewriteDramaVideoPrompt } from "@/services/drama-prompt-rewrite";
import { useEffectiveConfig } from "@/stores/use-config-store";

export function SegmentPromptRewrite({
    projectId,
    episodeId,
    segment,
    prompt,
    model,
    disabled,
    onApply,
    inlineReferences,
    onRegenerate,
}: {
    projectId: string;
    episodeId: string;
    segment: DramaSegment;
    prompt: string;
    model: DramaModelChoice;
    disabled: boolean;
    onApply: (prompt: string) => Promise<unknown>;
    inlineReferences?: CanvasResourceReference[];
    onRegenerate?: () => void;
}) {
    const config = useEffectiveConfig();
    return (
        <PromptRewrite
            prompt={prompt}
            sourceKey={JSON.stringify([projectId, episodeId, prompt, segment.revision, segment.request])}
            generateDisabled={disabled}
            applyDisabled={disabled}
            onApply={onApply}
            inlineReferences={inlineReferences}
            onRegenerate={onRegenerate}
            canRegenerate={segment.videoStatus === "failed" && !segment.videoReprocessable}
            description="写明需要调整的暴力或敏感描写，也可粘贴生成失败原因并补充要求。先查看候选，不满意可继续修改，采用后保存。调用作品的提示词文本模型，按实际用量计费。"
            placeholder="例如，把打斗改为对峙，用人物反应和镜头切换表现冲突，保留原台词。"
            onRewrite={(request) => rewriteDramaVideoPrompt({ ...request, projectId, episodeId, segment, model, config, preserveMentions: Boolean(inlineReferences) })}
        />
    );
}
