import { PromptRewrite } from "@/components/production/prompt-rewrite";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { rewriteNarrationPrompt } from "@/services/narration-prompt-rewrite";
import type { NarrationDetail, NarrationShot, NarrationModelChoice, NarrationVideoPreparation } from "@/services/api/narration";

export function NarrationPromptRewrite({
    detail,
    shot,
    model,
    prepared,
    applyDisabled,
    onApply,
}: {
    detail: NarrationDetail;
    shot: NarrationShot;
    model?: NarrationModelChoice;
    prepared?: NarrationVideoPreparation;
    applyDisabled: boolean;
    onApply: (prompt: string) => Promise<void>;
}) {
    const config = useEffectiveConfig();
    return (
        <PromptRewrite
            prompt={shot.videoPrompt}
            sourceKey={JSON.stringify([shot, detail.stateHash, prepared])}
            generateDisabled={!prepared || !model}
            applyDisabled={applyDisabled}
            onApply={onApply}
            disabledReason={!model ? "请先在制作设置中选择提示词文本模型。" : undefined}
            description="写明需要调整的内容，也可粘贴生成失败原因并补充要求。先查看候选，不满意可继续修改，采用后保存。调用作品的提示词文本模型，按实际用量计费。"
            placeholder="例如，保持 SRT 时间和人物身份，用人物反应和镜头切换表现冲突。"
            onRewrite={(request) => {
                if (!model || !prepared) throw new Error("请先选择提示词文本模型并准备参考素材");
                return rewriteNarrationPrompt({ ...request, detail, shot, model, prepared, config });
            }}
        />
    );
}
