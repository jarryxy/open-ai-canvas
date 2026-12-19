import { ProductionSettingsLayout, SettingsTitle } from "@/components/production/settings-layout";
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

function ModelFields({ settings, onChange, aspectRatio, group }: { group: "defaults" | "text" | "references" | "menu"; settings: NarrationSettings; onChange: (settings: NarrationSettings) => void; aspectRatio: string }) {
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
        <section className="drama-cfg-card">
            {group === "defaults" && (
                <>
                    <SettingsTitle title="制作模型" detail="只列出平台可无人值守执行的模型" icon={<Cpu className="size-4" />} />
                    <SettingsModelFields
                        models={stepModels}
                        aspectRatio={aspectRatio}
                        metadata={defaultModelMetadata}
                        onChange={(key, choice) => changeStepModels({ [key]: choice })}
                        resolutionHint="对之后提交的镜头视频生效"
                        resolution={<VideoResolutionField option={videoOption} value={settings.videoResolution} onChange={(videoResolution) => onChange({ ...settings, videoResolution })} />}
                    />
                    {settings.soundMode === "audible" && videoOption?.generateAudio === false ? (
                        <p role="alert" className="narration-settings-warning">
                            当前视频模型不支持有声生成，请更换支持音频生成的视频模型，或切换为静音模式。
                        </p>
                    ) : (
                        <p className="drama-cfg-note">{settings.soundMode === "audible" ? "镜头保留角色对白与现场声音。" : "镜头视频按静音生成。"}可在成片页导入配音、调整素材原声。</p>
                    )}
                </>
            )}
            {group === "text" && (
                <>
                    <SettingsTitle title="文字步骤" detail="每一步可以单独设置思考意图、文本模型和写作技能，思考等级按实际使用模型的能力归一化，对之后执行的步骤生效" icon={<ScrollText className="size-4" />} />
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
                </>
            )}
            {group === "references" && (
                <>
                    <SettingsTitle title="参考图" detail="参考图随镜头视频请求一起发送，角色、道具、场景可以用不同的图片模型与分辨率，修改只影响之后生成的参考图" icon={<UsersRound className="size-4" />} />
                    <DramaAssetImageModels models={stepModels} onModelsChange={changeStepModels} resolutions={assets} onResolutionChange={(field, value) => assets && onChange({ ...settings, assets: { ...assets, [field]: value } })} />
                    <AssetSchemePicker value={assets} imageModel={imageOption("characterImage")} layout="wide" onChange={(value) => onChange({ ...settings, assets: value })} />
                </>
            )}
        </section>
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
            if ((draft.settings.soundMode || "silent") !== (project.settings.soundMode || "silent")) {
                void message.success(`已切换为${draft.settings.soundMode === "audible" ? "有声" : "静音"}模式。已有分镜、提示词和视频已保留，可按需重写提示词。`);
            } else void message.success("设置已保存，新任务会使用新配置");
        } catch (error) {
            setError(error instanceof Error ? error.message : "保存失败");
            await onChanged();
        } finally {
            setSaving(false);
        }
    };
    return (
        <div className="drama-view">
            <section className="narration-settings-view drama-view-main" aria-label="制作设置">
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
                    <fieldset disabled={saving || busy}>
                        <ProductionSettingsLayout
                            idPrefix="narration-cfg"
                            storyboardLabel="分镜与文案"
                            summary={[
                                { label: "画幅", value: value.aspectRatio },
                                { label: "视觉风格", value: value.style },
                                { label: "文案来源", value: "分集 SRT" },
                                { label: "声音模式", value: value.settings.soundMode === "audible" ? "有声模式" : "静音模式" },
                            ]}
                            panels={{
                                workflow: <NarrationWorkflowSettings settings={value.settings} onChange={(settings) => set({ settings })} />,
                                storyboard: (
                                    <>
                                        <section className="drama-cfg-card">
                                            <SettingsTitle title="分镜规则" detail="用于之后生成的分镜和视频提示词" icon={<Clapperboard className="size-4" />} />
                                            <NarrationStoryboardRules settings={value.settings} onChange={(settings) => set({ settings })} />
                                        </section>
                                        <section className="drama-cfg-card">
                                            <SettingsTitle title="作品设定" />
                                            <div className="drama-cfg-pair">
                                                <label className="drama-field">
                                                    <span>作品名称</span>
                                                    <Input aria-label="作品名称" value={value.name} maxLength={160} onChange={(event) => set({ name: event.target.value })} />
                                                </label>
                                                <label className="drama-field">
                                                    <span>画幅</span>
                                                    <Select
                                                        aria-label="作品画幅"
                                                        disabled={saving || busy}
                                                        value={value.aspectRatio}
                                                        options={["16:9", "9:16", "1:1"].map((option) => ({ value: option, label: option }))}
                                                        onChange={(aspectRatio) => set({ aspectRatio })}
                                                    />
                                                </label>
                                            </div>
                                            <label className="drama-field">
                                                <span>视觉风格</span>
                                                <Input.TextArea aria-label="视觉风格" rows={3} value={value.style} onChange={(event) => set({ style: event.target.value })} />
                                            </label>
                                        </section>
                                        <section className="drama-cfg-card">
                                            <SettingsTitle title="文案、声音与世界观" />
                                            <p className="drama-cfg-note">
                                                分镜以每集 SRT 文案和时间码为准。{value.settings.soundMode === "audible" ? "对白按自然语速表演，生成素材可长于原字幕，后期可调整取用范围。" : "镜头视频按静音生成，人物可按剧情做说话动作。"}
                                                可在成片页导入配音、调整素材原声。
                                            </p>
                                            <label className="drama-field">
                                                <span>作品世界锚卡</span>
                                                <Input.TextArea
                                                    aria-label="作品世界锚卡"
                                                    maxLength={1500}
                                                    rows={3}
                                                    value={value.settings.worldNotes || ""}
                                                    placeholder="年代、地域、人物关系、服饰、建筑与禁用元素"
                                                    onChange={(event) => set({ settings: { ...value.settings, worldNotes: event.target.value } })}
                                                />
                                                <small>贯穿文字、参考图和视频生成。留空按 SRT 与作品风格制作，保留原字幕。</small>
                                            </label>
                                        </section>
                                    </>
                                ),
                                models: (
                                    <>
                                        <ModelFields group="defaults" settings={value.settings} aspectRatio={value.aspectRatio} onChange={(settings) => set({ settings })} />
                                        <ModelFields group="text" settings={value.settings} aspectRatio={value.aspectRatio} onChange={(settings) => set({ settings })} />
                                    </>
                                ),
                                assets: <ModelFields group="references" settings={value.settings} aspectRatio={value.aspectRatio} onChange={(settings) => set({ settings })} />,
                            }}
                        />
                    </fieldset>
                </div>
            </section>
        </div>
    );
}

export { NarrationBatchSettings } from "./narration-batch-settings";
