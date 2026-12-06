import type { ReactNode } from "react";
import type { DramaCapability, DramaModelChoice, DramaModels } from "@/services/api/drama";
import { DramaModelPicker } from "../drama-model-picker";

export function SettingsModelFields({
    models,
    aspectRatio,
    metadata,
    onChange,
    resolutionHint,
    resolution,
}: {
    models: Partial<DramaModels>;
    aspectRatio: string;
    metadata: Record<DramaCapability, { label: string; hint: string }>;
    onChange: (capability: DramaCapability, choice: DramaModelChoice) => void;
    resolutionHint: string;
    resolution: ReactNode;
}) {
    return (
        <div className="drama-cfg-models">
            {(["text", "image", "video"] as const).map((capability) => (
                <div key={capability} className="drama-cfg-model">
                    <div className="drama-cfg-model-label">
                        <strong>{metadata[capability].label}</strong>
                        <small>{metadata[capability].hint}</small>
                    </div>
                    <DramaModelPicker capability={capability} value={models[capability]} aspectRatio={aspectRatio} placeholder={`选择${metadata[capability].label}模型`} onChange={(choice) => onChange(capability, choice)} />
                </div>
            ))}
            <div className="drama-cfg-model">
                <div className="drama-cfg-model-label">
                    <strong>视频分辨率</strong>
                    <small>{resolutionHint}</small>
                </div>
                {resolution}
            </div>
        </div>
    );
}
