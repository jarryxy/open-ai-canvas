import { Input, InputNumber } from "antd";
import { CAMERA_BANDS, PERFORMANCE_BANDS, PACING, TRANSITIONS, ChoiceSlider, LevelSlider, Segmented } from "../projects/storyboard-rules";
import { narrationStoryboard } from "@/lib/narration/storyboard";
import type { NarrationSettings } from "@/services/api/narration";
import { narrationGenerationSeconds } from "@/lib/narration/model-duration";
import { narrationChoiceKey, narrationModelOptions } from "@/lib/narration/model-choice";
import { useNarrationModels } from "./narration-model-picker";

export function NarrationStoryboardRules({ settings, onChange }: { settings: NarrationSettings; onChange: (settings: NarrationSettings) => void }) {
    const rules = narrationStoryboard(settings.storyboard);
    const set = (patch: Partial<typeof rules>) => onChange({ ...settings, storyboard: { ...rules, ...patch } });
    const catalog = useNarrationModels();
    const model = narrationModelOptions(catalog.data).find((item) => item.capability === "video" && narrationChoiceKey(item.choice) === narrationChoiceKey(settings.models.video));
    let warning = "";
    if (model && rules.segmentMode !== "auto") {
        try {
            narrationGenerationSeconds(1, model.duration, rules);
        } catch (error) {
            warning = error instanceof Error ? error.message : "时长设置无效";
        }
    }
    const number = (key: "segmentSeconds" | "segmentMinSeconds" | "segmentMaxSeconds", label: string) => (
        <InputNumber size="small" className="drama-sbrules-number" aria-label={label} min={1} max={60} precision={0} suffix="秒" value={rules[key]} onChange={(value) => value !== null && set({ [key]: value })} />
    );
    return (
        <div className="drama-sbrules is-bare">
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">生成时长</span>
                <div className="drama-sbrules-segment">
                    <Segmented
                        label="视频生成时长"
                        value={rules.segmentMode}
                        options={[
                            { value: "auto", label: "智能" },
                            { value: "fixed", label: "固定" },
                            { value: "range", label: "范围" },
                        ]}
                        onChange={(segmentMode) => set({ segmentMode })}
                    />
                    {rules.segmentMode === "fixed" && number("segmentSeconds", "固定生成时长")}
                    {rules.segmentMode === "range" && (
                        <>
                            {number("segmentMinSeconds", "生成时长最短")}
                            <span className="drama-sbrules-dash">至</span>
                            {number("segmentMaxSeconds", "生成时长最长")}
                        </>
                    )}
                    <span className="drama-sbrules-hint">生成时长是模型请求长度，镜头按 SRT 时间轴取用；多余画面不延长字幕或成片。</span>
                </div>
            </div>
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">镜头节奏</span>
                <ChoiceSlider label="镜头节奏" value={rules.pacing} options={PACING.map((item) => ({ ...item, detail: item.detail.replace("关键台词", "关键动作") }))} onChange={(pacing) => set({ pacing })} />
            </div>
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">表演强度</span>
                <LevelSlider
                    label="表演强度"
                    value={rules.performance}
                    bands={PERFORMANCE_BANDS.map((item, index) => ({
                        ...item,
                        detail: ["主要通过眼神、呼吸和细微表情表达情绪", "动作克制，以停顿、视线和细节表现情绪", "动作与表情自然，人物之间有可见反应", "表情和肢体动作饱满，强化情绪转折", "情绪大开大合，动作夸张外放"][index],
                    }))}
                    onChange={(performance) => set({ performance })}
                />
            </div>
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">运镜动感</span>
                <LevelSlider label="运镜动感" value={rules.cameraMotion} bands={CAMERA_BANDS} onChange={(cameraMotion) => set({ cameraMotion })} />
            </div>
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">转场</span>
                <Segmented label="镜头转场" value={rules.transition} options={TRANSITIONS.map((item) => (item.value === "auto" ? { ...item, detail: "同场硬切，明确换场淡黑" } : item))} onChange={(transition) => set({ transition })} />
            </div>
            {rules.transition !== "cut" && (
                <div className="drama-sbrules-row">
                    <span className="drama-sbrules-label">转场时长</span>
                    <InputNumber className="drama-sbrules-number" aria-label="转场时长" min={150} max={1500} step={50} value={rules.transitionMs} suffix="毫秒" onChange={(value) => value !== null && set({ transitionMs: value })} />
                    <span className="drama-sbrules-hint">效果分配在原切点两侧，短镜头自动缩短；不改变字幕和配音时间。</span>
                </div>
            )}
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">补充要求</span>
                <Input.TextArea aria-label="分镜补充要求" rows={3} maxLength={4000} value={settings.storyboardRules || ""} onChange={(e) => onChange({ ...settings, storyboardRules: e.target.value })} />
            </div>
            <div className="drama-sbrules-summary">一镜一任务 · SRT 总时长固定 · 文字规则用于之后生成的分镜和提示词，转场用于成片预览与导出</div>
            {warning && (
                <p className="drama-sbrules-warn" role="alert">
                    {warning}
                </p>
            )}
        </div>
    );
}
