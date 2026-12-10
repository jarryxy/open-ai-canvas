import { AssetImageFields } from "@/components/assets/asset-image-fields";

import { DEFAULT_DRAMA_STYLE_ID, findDramaStyle } from "@/lib/drama/drama-styles";
import { rebuildDramaCastImagePrompt, type DramaCastImageStyle } from "@/services/api/drama";
import { StyleCompositionPicker } from "../style-picker";

export type CastImageFieldsValue = DramaCastImageStyle & { imagePrompt?: string };

export function CastImageFields({
    projectId,
    castId,
    appearance,
    value,
    onChange,
    disabled = false,
}: {
    projectId: string;
    castId?: string;
    appearance: string;
    value: CastImageFieldsValue;
    onChange: (patch: CastImageFieldsValue) => void;
    disabled?: boolean;
}) {
    const ownStyle = Boolean(value.imageStyleId || value.imageStyleName || value.imageStylePrompt);
    const chooseStyle = (id: string) => {
        const style = findDramaStyle(id);
        if (style) onChange({ imageStyleId: style.id, imageStyleName: style.name, imageStylePrompt: style.prompt });
    };
    return (
        <AssetImageFields
            ownStyle={ownStyle}
            onOwnStyle={(checked) => (checked ? chooseStyle(value.imageStyleId || DEFAULT_DRAMA_STYLE_ID) : onChange({ imageStyleId: "", imageStyleName: "", imageStylePrompt: "" }))}
            stylePicker={(locked) => <StyleCompositionPicker value={value.imageStyleId || DEFAULT_DRAMA_STYLE_ID} onChange={chooseStyle} disabled={locked} />}
            prompt={value.imagePrompt || ""}
            onPrompt={(imagePrompt) => onChange({ imagePrompt })}
            disabled={disabled}
            snapshot={JSON.stringify({ projectId, castId, appearance, ...value })}
            rebuildDisabled={!appearance.trim()}
            onRebuild={
                castId
                    ? async () => (await rebuildDramaCastImagePrompt(projectId, castId, { appearance, imageStyleId: value.imageStyleId || "", imageStyleName: value.imageStyleName || "", imageStylePrompt: value.imageStylePrompt || "" })).imagePrompt
                    : undefined
            }
        />
    );
}
