import { useQuery } from "@tanstack/react-query";
import { getModelCatalog } from "@/services/api/logical-models";
import type { NarrationModelChoice } from "@/services/api/narration";
import { useUserStore } from "@/stores/use-user-store";
import { DramaModelPicker } from "../projects/drama-model-picker";
import { narrationChoiceFromDrama, narrationChoiceToDrama } from "@/lib/narration/model-choice";
import type { ModelRequirements } from "@/lib/model-selection";

export function useNarrationModels() {
    const userId = useUserStore((state) => state.user?.id);
    return useQuery({ queryKey: ["narration", userId, "models"], queryFn: getModelCatalog, enabled: !!userId, staleTime: 60000 });
}

export function NarrationModelPicker({
    capability,
    value,
    onChange,
    aspectRatio,
    requirements,
    size,
    className,
    disabled,
}: {
    capability: "text" | "image" | "video";
    value?: NarrationModelChoice;
    onChange: (choice: NarrationModelChoice) => void;
    aspectRatio?: string;
    requirements?: ModelRequirements;
    size?: "sm";
    className?: string;
    disabled?: boolean;
}) {
    const choice = narrationChoiceToDrama(value);
    return (
        <fieldset className={className ? `${className} narration-model-fieldset` : "narration-model-fieldset"} disabled={disabled}>
            <DramaModelPicker
                size={size}
                value={choice}
                capability={capability}
                aspectRatio={aspectRatio}
                adaptiveTrigger={!size}
                requirements={requirements}
                placeholder={value?.label || `选择${{ text: "文本", image: "图片", video: "视频" }[capability]}模型`}
                onChange={(selected) => {
                    if (disabled) return;
                    const next = narrationChoiceFromDrama(selected);
                    if (next) onChange(next);
                }}
            />
        </fieldset>
    );
}
