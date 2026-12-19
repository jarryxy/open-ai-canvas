import type { NarrationSettings } from "@/services/api/narration";

export type NarrationSoundMode = NonNullable<NarrationSettings["soundMode"]>;

const workflows = {
    silent: { skillId: "yingce-narration-workflow", skillName: "影策文案解说制作工作流" },
    audible: { skillId: "yingce-narration-audio-dialogue", skillName: "影策文案解说制作工作流（带音效、对话）" },
};
const steps = { bible: "references/studio-assets.md", script: "references/studio-storyboard.md", prompt: "references/studio-video-prompt.md" };

export function withNarrationSound(settings: NarrationSettings, soundMode: NarrationSoundMode): NarrationSettings {
    const current = settings.soundMode ?? "silent";
    if (current === soundMode) return settings;
    if (!settings.skills) return { ...settings, soundMode };
    const skills = { ...settings.skills };
    for (const step of Object.keys(steps) as (keyof typeof steps)[]) {
        const ref = skills[step];
        if (ref?.skillId === workflows[current].skillId && ref.path === steps[step]) skills[step] = { ...workflows[soundMode], path: ref.path };
    }
    return { ...settings, soundMode, skills };
}

export const narrationSoundOptions = [
    { value: "silent" as const, label: "静音模式", title: "生成静音画面，人物可按剧情做说话动作。解说配音在成片页单独导入。" },
    { value: "audible" as const, label: "有声模式", title: "生成明确的角色对白、环境音、动作音效和自然人声，不加旁白、配乐或字幕。解说配音在成片页单独导入。" },
];
