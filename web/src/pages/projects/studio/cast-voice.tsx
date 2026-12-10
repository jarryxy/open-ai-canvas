import { CharacterBatchVoiceDialog, CharacterVoiceField, type CharacterVoiceActions } from "@/components/assets/character-voice";
import { clearDramaCastVoice, setDramaCastVoice, type DramaCast } from "@/services/api/drama";

export { CastVoicePreview } from "@/components/assets/character-voice";

function voiceActions(projectId: string, restyleSegments: boolean): CharacterVoiceActions<DramaCast> {
    return {
        source: "drama-cast-voice",
        emptyLabel: "未指定声音样本，按声线描述生成",
        clearedLabel: "已清除角色声音，按声线描述生成",
        bind: (cast, input) => setDramaCastVoice(projectId, cast.id, { ...input, restyleSegments }),
        clear: (cast) => clearDramaCastVoice(projectId, cast.id, restyleSegments),
    };
}

export function CastVoiceField({ projectId, restyle, ...props }: { projectId: string; cast: DramaCast; restyle: boolean; voiceInstructions?: string; onChanged: () => void }) {
    return <CharacterVoiceField {...props} actions={voiceActions(projectId, restyle)} />;
}

export function CastBatchVoiceDialog({ projectId, restyle, ...props }: { projectId: string; casts: DramaCast[]; restyle: boolean; onClose: () => void; onChanged: () => void }) {
    return <CharacterBatchVoiceDialog {...props} actions={voiceActions(projectId, restyle)} />;
}
