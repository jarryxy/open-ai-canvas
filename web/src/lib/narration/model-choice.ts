import { dramaChoiceKey, dramaChoiceToModel, modelToDramaChoice } from "@/lib/drama/model-choice";
import type { AiConfig, ModelCapability } from "@/stores/use-config-store";
import type { DramaModelChoice } from "@/services/api/drama";
import type { ModelCatalogResponse } from "@/services/api/logical-models";
import type { NarrationModelChoice } from "@/services/api/narration";
export { dramaChoiceKeys as narrationChoiceKeys } from "@/lib/drama/model-choice";

// 两种业务保存格式不同；模型身份、渠道权限及目录匹配沿用短剧实现。
export function narrationChoiceToDrama(choice?: NarrationModelChoice): DramaModelChoice | undefined {
    if (!choice) return undefined;
    return choice.logicalModelId ? { logicalModelId: choice.logicalModelId, label: choice.label } : { channelId: typeof choice.config?.channelId === "string" ? choice.config.channelId : undefined, modelKey: choice.model, label: choice.label };
}

export function narrationChoiceFromDrama(choice?: DramaModelChoice): NarrationModelChoice | undefined {
    if (choice?.logicalModelId) return { logicalModelId: choice.logicalModelId, label: choice.label };
    if (choice?.channelId && choice.modelKey) return { provider: "system", model: choice.modelKey, label: choice.label, config: { channelId: choice.channelId, model: choice.modelKey } };
    return undefined;
}

export function narrationChoiceKey(choice?: NarrationModelChoice) {
    return dramaChoiceKey(narrationChoiceToDrama(choice));
}

export function modelToNarrationChoice(config: AiConfig, value: string) {
    return narrationChoiceFromDrama(modelToDramaChoice(config, value));
}

export function narrationChoiceToModel(config: AiConfig, capability: ModelCapability, choice?: NarrationModelChoice) {
    return dramaChoiceToModel(config, capability, narrationChoiceToDrama(choice));
}

export function narrationModelOptions(catalog?: ModelCatalogResponse) {
    return [
        ...(catalog?.models || []).map((model) => ({
            choice: { logicalModelId: model.id, label: model.name } as NarrationModelChoice,
            capability: model.capability as string,
            available: model.available,
            duration: model.capabilitySpec.options?.videoSeconds,
            ratios: model.capabilitySpec.options?.size?.values || model.capabilitySpec.options?.aspectRatio?.values,
        })),
        ...(catalog?.channels || []).flatMap((channel) =>
            channel.models.map((model) => ({
                choice: { provider: "system", model: model.modelKey, label: model.displayName || model.modelKey, config: { channelId: channel.id, model: model.modelKey } } as NarrationModelChoice,
                capability: model.capability,
                available: model.available,
                duration: model.capabilityConfig?.video?.duration as { values?: unknown[]; min?: number; max?: number; step?: number } | undefined,
                ratios: (model.capability === "image" ? model.capabilityConfig?.image?.size?.values : model.capabilityConfig?.video?.ratios) as unknown[] | undefined,
            })),
        ),
    ];
}
