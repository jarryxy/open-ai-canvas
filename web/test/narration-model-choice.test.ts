import { expect, test } from "bun:test";
import { narrationChoiceKeys, narrationChoiceToModel, narrationModelOptions, modelToNarrationChoice } from "../src/lib/narration/model-choice";
import { defaultConfig, type AiConfig } from "../src/stores/use-config-store";

const fixture = (): AiConfig => ({
    ...defaultConfig,
    channels: [
        {
            id: "platform",
            name: "平台",
            scope: "system",
            enabled: true,
            baseUrl: "",
            apiKey: "",
            apiFormat: "openai",
            models: ["text-model"],
            modelCosts: [
                {
                    model: "text-model",
                    capability: "text",
                    logicalModelId: "logical",
                    protocol: "openai-response",
                    billingMode: "token",
                    unitPriceMicrocredits: 0,
                    inputTokenPriceMicrocredits: 0,
                    outputTokenPriceMicrocredits: 0,
                    cachedTokenPriceMicrocredits: 0,
                    available: true,
                },
            ],
        },
    ],
});

test("narration model menu resolves both persisted channel and logical identities", () => {
    const config = fixture();
    expect(narrationChoiceKeys(config, "platform::text-model")).toEqual(["l:logical", "c:platform:text-model"]);
    expect(narrationChoiceToModel(config, "text", { provider: "system", model: "text-model", config: { channelId: "platform", model: "text-model" } })).toBe("platform::text-model");
    expect(narrationChoiceToModel(config, "text", { logicalModelId: "logical" })).toBe("platform::text-model");
});

test("narration never persists personal channel credentials or accepts personal model choices", () => {
    const config = fixture();
    config.channels[0] = { ...config.channels[0], scope: "user", apiKey: "test-only-private", modelCosts: [{ model: "text-model", capability: "text", billingMode: "token", unitPriceMicrocredits: 0 }] };
    expect(modelToNarrationChoice(config, "platform::text-model")).toBeUndefined();
    expect(narrationChoiceKeys(config, "platform::text-model")).toEqual([]);
});

test("narration catalog retains declared video ratios and duration for execution checks", () => {
    const items = narrationModelOptions({
        source: "system",
        channels: [
            {
                id: "c",
                name: "测试",
                displayName: "测试",
                models: [
                    {
                        id: "m",
                        modelKey: "video",
                        displayName: "视频",
                        capability: "video",
                        icon: "",
                        available: true,
                        pricingMode: "provider",
                        priceLabel: "",
                        priceTiers: [],
                        capabilityConfig: { video: { ratios: ["16:9"], duration: { values: [4, 6] } } },
                    },
                ],
            },
        ],
    });
    expect(items[0].ratios).toEqual(["16:9"]);
    expect(items[0].duration?.values).toEqual([4, 6]);
});
