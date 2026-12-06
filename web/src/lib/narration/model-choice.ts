import { logicalModelIDForConfig, modelDisplayName, modelOptionName, resolveModelChannel, selectableModelsByCapability, type AiConfig, type ModelCapability } from "@/stores/use-config-store";
import type { ModelCatalogResponse } from "@/services/api/logical-models";
import type { NarrationModelChoice } from "@/services/api/narration";

export function narrationChoiceKey(choice?: NarrationModelChoice) {
    return choice?.logicalModelId ? `l:${choice.logicalModelId}` : choice?.config?.channelId && choice.model ? `c:${choice.config.channelId}:${choice.model}` : "";
}

// 平台模型可在服务端执行。个人渠道的浏览器密钥不写入项目设置。
export function modelToNarrationChoice(config: AiConfig, value: string): NarrationModelChoice | undefined {
    if (!value) return;
    const label = modelDisplayName(config, value);
    const logicalModelId = logicalModelIDForConfig({ ...config, model: value });
    if (logicalModelId) return { logicalModelId, label };
    const channel = resolveModelChannel(config, value);
    if (channel.scope !== "system" || !channel.id) return;
    const model = modelOptionName(value);
    return { provider: "system", model, label, config: { channelId: channel.id, model } };
}

export function narrationChoiceToModel(config: AiConfig, capability: ModelCapability, choice?: NarrationModelChoice) {
    const key = narrationChoiceKey(choice);
    return key ? selectableModelsByCapability(config, capability).find((value) => narrationChoiceKeys(config, value).includes(key)) || "" : "";
}

export function narrationChoiceKeys(config: AiConfig, value: string) {
    if (!value) return [];
    const keys: string[] = [];
    const logicalModelId = logicalModelIDForConfig({ ...config, model: value });
    if (logicalModelId) keys.push(`l:${logicalModelId}`);
    const channel = resolveModelChannel(config, value);
    if (channel.scope === "system" && channel.id) keys.push(`c:${channel.id}:${modelOptionName(value)}`);
    return keys;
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
