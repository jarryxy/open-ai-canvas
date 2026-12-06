import { useRef, useState } from "react";
import { App, Button, Input, Popover, Select } from "antd";
import { ChevronDown, ScrollText, UsersRound, Cpu, Clapperboard } from "lucide-react";
import { ModelIcon } from "@/components/model-picker";
import { useEffectiveConfig } from "@/stores/use-config-store";
import { narrationChoiceToModel } from "@/lib/narration/model-choice";
import { updateNarrationSettings, type NarrationModelKey, type NarrationProject, type NarrationSettings } from "@/services/api/narration";
import { DramaTextSteps, DramaAssetImageModels, VideoResolutionField } from "../projects/step-settings";
import { NarrationWorkflowSettings } from "./narration-workflow-settings";
import { NarrationStoryboardRules } from "./narration-storyboard-rules";
import type { DramaModels } from "@/services/api/drama";
import { AssetSchemePicker, defaultAssetSettings, useAssetSchemes } from "../projects/asset-scheme";
import "../projects/drama.css";
import "../projects/studio/studio-model-menu.css";
import { useDramaModelCatalog } from "../projects/drama-model-picker";
import { SettingsModelFields } from "../projects/studio/settings-model-fields";
import { StudioModelFields } from "../projects/studio/studio-model-menu";

const defaultModelMetadata = {
    text: { label: "默认文本", hint: "没有单独指定模型的文字步骤" },
    image: { label: "默认图片", hint: "没有单独指定模型的参考图" },
    video: { label: "镜头视频", hint: "按 SRT 分镜生成画面，可按镜头换模型" },
};
type Draft = { revision: number; name: string; style: string; aspectRatio: string; settings: NarrationSettings };
const fromProject = (project: NarrationProject): Draft => ({ revision: project.revision, name: project.name, style: project.style, aspectRatio: project.aspectRatio, settings: structuredClone(project.settings) });

function ModelFields({ settings, onChange, aspectRatio, group }: { group?: "defaults" | "text" | "references" | "menu"; settings: NarrationSettings; onChange: (settings: NarrationSettings) => void; aspectRatio: string }) {
    const schemes = useAssetSchemes();
    const assets = settings.assets?.mode ? settings.assets : defaultAssetSettings(schemes.data);
    const modelCatalog = useDramaModelCatalog().data;
    const imageOption = (key: NarrationModelKey) => {
        const choice = settings.models[key] || settings.models.image;
        return modelCatalog?.options.image?.find(({ choice: item }) => (choice?.logicalModelId ? item.logicalModelId === choice.logicalModelId : item.channelId === choice?.config?.channelId && item.modelKey === choice?.model));
    };
    const stepModels = Object.fromEntries(
        Object.entries(settings.models).map(([key, choice]) => [key, choice?.logicalModelId ? { logicalModelId: choice.logicalModelId, label: choice.label } : { channelId: choice?.config?.channelId, modelKey: choice?.model, label: choice?.label }]),
    ) as Partial<DramaModels>;
    const changeStepModels = (patch: Partial<DramaModels>) => {
        const models = { ...settings.models };
        for (const key of ["text", "image", "video", "bibleText", "scriptText", "promptText", "characterImage", "sceneImage", "propImage"] as const) {
            if (!(key in patch)) continue;
            const choice = patch[key];
            models[key] = choice?.logicalModelId
                ? { logicalModelId: choice.logicalModelId, label: choice.label }
                : choice?.channelId && choice.modelKey
                  ? { provider: "system", model: choice.modelKey, label: choice.label, config: { channelId: choice.channelId, model: choice.modelKey } }
                  : undefined;
        }
        onChange({ ...settings, models });
    };
    const videoOption = modelCatalog?.options.video?.find(({ choice }) =>
        stepModels.video?.logicalModelId ? choice.logicalModelId === stepModels.video.logicalModelId : choice.channelId === stepModels.video?.channelId && choice.modelKey === stepModels.video?.modelKey,
    );
    if (group === "menu") return <StudioModelFields models={stepModels} aspectRatio={aspectRatio} disabled={false} onChange={(key, choice) => changeStepModels({ [key]: choice })} />;
    return (
        <div className="drama-root">
            {(!group || group === "defaults") && (
                <section className="grid gap-2">
                    <div className="drama-settings-title">
                        <h3>
                            <Cpu className="size-4" />
                            制作模型
                        </h3>
                        <span>只列出平台可无人值守执行的模型</span>
                    </div>
                    <SettingsModelFields
                        models={stepModels}
                        aspectRatio={aspectRatio}
                        metadata={defaultModelMetadata}
                        onChange={(key, choice) => changeStepModels({ [key]: choice })}
                        resolutionHint="对之后提交的镜头视频生效"
                        resolution={<VideoResolutionField option={videoOption} value={settings.videoResolution} onChange={(videoResolution) => onChange({ ...settings, videoResolution })} />}
                    />
                    <p className="drama-cfg-note">成片静音使用生成画面，配音在成片页单独导入。</p>
                </section>
            )}
            {(!group || group === "text") && (
                <section className="grid gap-2">
                    <div className="drama-settings-title">
                        <h3>
                            <ScrollText className="size-4" />
                            文字步骤
                        </h3>
                        <span>每一步可以单独设置思考意图、文本模型和写作技能；思考等级按实际使用模型的能力归一化，对之后执行的步骤生效</span>
                    </div>
                    <DramaTextSteps
                        includePlanning={false}
                        models={stepModels}
                        onModelsChange={changeStepModels}
                        skills={settings.skills || {}}
                        onSkillChange={(step, value) => step !== "plan" && onChange({ ...settings, skills: { ...settings.skills, [step]: value } })}
                        onDirectorPreset={({ bible, script, prompt }) => onChange({ ...settings, skills: { bible, script, prompt } })}
                        textThinking={settings.textThinking || {}}
                        onThinkingChange={(step, value) => step !== "plan" && onChange({ ...settings, textThinking: { ...settings.textThinking, [step]: value } })}
                    />
                </section>
            )}
            {(!group || group === "references") && (
                <section className="grid gap-2">
                    <div className="drama-settings-title">
                        <h3>
                            <UsersRound className="size-4" />
                            参考图
                        </h3>
                        <span>参考图随镜头视频请求一起发送，是人物与道具保持一致的锚点；角色、道具、场景可以用不同的图片模型与分辨率，修改只影响之后生成的参考图</span>
                    </div>
                    <DramaAssetImageModels models={stepModels} onModelsChange={changeStepModels} resolutions={assets} onResolutionChange={(field, value) => assets && onChange({ ...settings, assets: { ...assets, [field]: value } })} />
                    <AssetSchemePicker value={assets} imageModel={imageOption("characterImage")} layout={group ? "wide" : "compact"} onChange={(value) => onChange({ ...settings, assets: value })} />
                </section>
            )}
        </div>
    );
}

export function NarrationModelMenu({ project, onChanged, disabled }: { project: NarrationProject; onChanged: () => Promise<unknown>; disabled: boolean }) {
    const config = useEffectiveConfig();
    const [draft, setDraft] = useState<Draft | null>(null);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState("");
    const trigger = useRef<HTMLButtonElement>(null);
    const catalog = useDramaModelCatalog(!!draft);
    const choice = project.settings.models.text;
    const current = narrationChoiceToModel(config, "text", choice);
    const stale = draft && draft.revision !== project.revision;
    const dirty = draft && JSON.stringify(draft.settings) !== JSON.stringify(project.settings);
    const close = () => {
        setDraft(null);
        trigger.current?.focus();
    };
    return (
        <Popover
            trigger="click"
            placement="bottomRight"
            align={{ overflow: { adjustY: true, shiftX: true } }}
            arrow={false}
            open={!!draft}
            destroyOnHidden
            classNames={{ root: "studio-model-popover", container: "studio-model-surface" }}
            onOpenChange={(open) => {
                if (!saving) {
                    setError("");
                    setDraft(open ? fromProject(project) : null);
                }
            }}
            content={
                draft ? (
                    <section
                        className="studio-model-panel"
                        aria-label="制作模型"
                        role="dialog"
                        onKeyDown={(event) => {
                            if (event.key === "Escape" && !saving && !event.defaultPrevented) {
                                event.stopPropagation();
                                close();
                            }
                        }}
                    >
                        <header>
                            <h2>制作模型</h2>
                            <span>用于之后提交的制作任务</span>
                        </header>
                        <div className="studio-model-scroll">
                            {catalog.isError ? (
                                <p role="alert" className="studio-model-message">
                                    {catalog.error.message}
                                    <button type="button" onClick={() => void catalog.refetch()}>
                                        重新加载
                                    </button>
                                </p>
                            ) : catalog.isPending ? (
                                <p role="status">正在读取制作模型…</p>
                            ) : (
                                <fieldset disabled={saving || disabled}>
                                    <ModelFields group="menu" settings={draft.settings} onChange={(settings) => setDraft({ ...draft, settings })} aspectRatio={project.aspectRatio} />
                                </fieldset>
                            )}
                            {stale && (
                                <p role="alert" className="studio-model-message">
                                    项目设置已更新，草稿已保留。
                                    <Button
                                        type="link"
                                        size="small"
                                        onClick={() => {
                                            setDraft(fromProject(project));
                                            setError("");
                                        }}
                                    >
                                        载入最新设置
                                    </Button>
                                </p>
                            )}
                            {error && (
                                <p role="alert" className="studio-model-message">
                                    {error}
                                </p>
                            )}
                        </div>
                        <footer>
                            <button type="button" disabled={saving} onClick={close}>
                                取消
                            </button>
                            <button
                                type="button"
                                className="studio-model-save"
                                disabled={!dirty || !!stale || disabled || saving || !catalog.isSuccess}
                                onClick={async () => {
                                    setSaving(true);
                                    setError("");
                                    try {
                                        await updateNarrationSettings(project.id, { expectedRevision: draft.revision, settings: draft.settings });
                                        await onChanged();
                                        close();
                                    } catch (error) {
                                        setError(error instanceof Error ? error.message : "保存失败");
                                        await onChanged();
                                    } finally {
                                        setSaving(false);
                                    }
                                }}
                            >
                                {saving ? "保存中…" : "保存"}
                            </button>
                        </footer>
                    </section>
                ) : (
                    <span aria-hidden="true" />
                )
            }
        >
            <button ref={trigger} type="button" className="studio-model-trigger" aria-label="制作模型" aria-haspopup="dialog" aria-expanded={!!draft} disabled={disabled}>
                <ModelIcon config={config} model={current} />
                <span className="studio-model-trigger-name">{choice?.label || choice?.model || "选择模型"}</span>
                <ChevronDown className="studio-model-trigger-chevron" aria-hidden="true" />
            </button>
        </Popover>
    );
}

export function NarrationSettingsPanel({ project, busy, onChanged }: { project: NarrationProject; busy: boolean; onChanged: () => Promise<unknown> }) {
    const { message } = App.useApp();
    const [draft, setDraft] = useState<Draft | null>(null);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState("");
    const value = draft || fromProject(project);
    const dirty = !!draft && JSON.stringify(draft) !== JSON.stringify(fromProject(project));
    const stale = draft && draft.revision !== project.revision;
    const set = (patch: Partial<Draft>) => {
        setError("");
        setDraft({ ...value, ...patch });
    };
    const save = async () => {
        if (!draft || stale) return;
        setSaving(true);
        setError("");
        try {
            await updateNarrationSettings(project.id, { expectedRevision: draft.revision, settings: draft.settings, name: draft.name, style: draft.style, aspectRatio: draft.aspectRatio });
            await onChanged();
            setDraft(null);
            void message.success("设置已保存，新任务会使用新配置");
        } catch (error) {
            setError(error instanceof Error ? error.message : "保存失败");
            await onChanged();
        } finally {
            setSaving(false);
        }
    };
    return (
        <section className="narration-settings-view drama-root" aria-label="制作设置">
            <header className="drama-view-head">
                <h2 className="drama-view-title">制作设置</h2>
                <span className="drama-view-sub" role="status">
                    {stale ? "作品设置已有更新，已保留你的输入" : dirty ? "有未保存的修改" : "修改只影响之后新开始的任务"}
                </span>
                <div className="ml-auto flex gap-2">
                    <Button
                        disabled={!dirty || saving}
                        onClick={() => {
                            setDraft(null);
                            setError("");
                        }}
                    >
                        {stale ? "载入最新设置" : "还原"}
                    </Button>
                    <Button type="primary" disabled={!dirty || !!stale || busy || !value.name.trim()} loading={saving} onClick={() => void save()}>
                        保存设置
                    </Button>
                </div>
            </header>
            <div className="drama-view-scroll thin-scrollbar">
                {stale && (
                    <p role="alert" className="narration-settings-warning">
                        项目设置已更新，未保存的输入已保留。
                        <Button
                            type="link"
                            onClick={() => {
                                setDraft(null);
                                setError("");
                            }}
                        >
                            载入最新设置
                        </Button>
                    </p>
                )}
                {error && (
                    <p role="alert" className="narration-settings-warning">
                        {error}
                    </p>
                )}
                <fieldset disabled={saving || busy} className="narration-settings-sections drama-root drama-cfg">
                    <div className="drama-cfg-main">
                        <section className="drama-cfg-card">
                            <div className="drama-settings-title">
                                <h3>
                                    <Clapperboard className="size-4" />
                                    分镜规则
                                </h3>
                            </div>
                            <NarrationStoryboardRules settings={value.settings} onChange={(settings) => set({ settings })} />
                        </section>
                        <section className="drama-cfg-card">
                            <ModelFields group="text" settings={value.settings} aspectRatio={value.aspectRatio} onChange={(settings) => set({ settings })} />
                        </section>
                        <section className="drama-cfg-card">
                            <ModelFields group="references" settings={value.settings} aspectRatio={value.aspectRatio} onChange={(settings) => set({ settings })} />
                        </section>
                        <section className="drama-cfg-card">
                            <ModelFields group="defaults" settings={value.settings} aspectRatio={value.aspectRatio} onChange={(settings) => set({ settings })} />
                        </section>
                    </div>
                    <div className="drama-cfg-side">
                        <section className="drama-cfg-card">
                            <div className="drama-settings-title">
                                <h3>作品设定</h3>
                            </div>
                            <div className="drama-cfg-models narration-settings-fields">
                                <label>
                                    作品名称
                                    <Input aria-label="作品名称" value={value.name} maxLength={160} onChange={(event) => set({ name: event.target.value })} />
                                </label>
                                <label>
                                    视觉风格
                                    <Input.TextArea aria-label="视觉风格" rows={4} value={value.style} onChange={(event) => set({ style: event.target.value })} />
                                </label>
                                <label>
                                    画幅
                                    <Select aria-label="作品画幅" value={value.aspectRatio} options={["16:9", "9:16", "1:1"].map((option) => ({ value: option, label: option }))} onChange={(aspectRatio) => set({ aspectRatio })} />
                                </label>
                            </div>
                        </section>
                        <NarrationWorkflowSettings settings={value.settings} onChange={(settings) => set({ settings })} />
                    </div>
                </fieldset>
            </div>
        </section>
    );
}
