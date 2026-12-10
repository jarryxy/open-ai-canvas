import type { useConfigStore } from "@/stores/use-config-store";
import { runBackendGenerationTask } from "@/services/api/generation-task";
import { resourceIdFromStorageKey } from "@/services/api/resources";
import { uploadMediaFile } from "@/services/file-storage";

export async function generateCharacterVoiceSample(name: string, instructions: string, config: ReturnType<typeof useConfigStore.getState>["config"], audioModel: string, source: string) {
    if (!instructions.trim()) throw new Error("请先填写角色声线描述");
    const selectedAudioModel = audioModel.trim();
    if (!selectedAudioModel) throw new Error("请先选择音频模型，再生成音色");
    const result = await runBackendGenerationTask({
        mode: "audio",
        prompt: `请用符合以下角色声线的方式说：你好，我是${name}。角色声线：${instructions}`,
        config: { ...config, model: selectedAudioModel, audioModel: selectedAudioModel, audioInstructions: instructions },
        metadata: { source },
    });
    const generated = result.audio || result.audios?.[0];
    if (!generated) throw new Error("音频模型未返回音频结果");
    let resourceId = generated.storageKey ? resourceIdFromStorageKey(generated.storageKey) : "";
    if (!resourceId && generated.dataUrl) {
        const response = await fetch(generated.dataUrl);
        if (!response.ok) throw new Error("读取生成的声音样本失败");
        const blob = await response.blob();
        resourceId = resourceIdFromStorageKey((await uploadMediaFile(blob, "audio")).storageKey);
    }
    if (!resourceId) throw new Error("生成音色后未找到音频资源");
    return resourceId;
}
