import { Input, InputNumber } from "antd";
import { PACING, Segmented, StoryboardMotionLevels, StoryboardPacingField } from "../projects/storyboard-rules";
import { narrationStoryboard } from "@/lib/narration/storyboard";
import type { NarrationSettings } from "@/services/api/narration";
import { narrationGenerationSeconds } from "@/lib/narration/model-duration";
import { narrationChoiceKey, narrationModelOptions } from "@/lib/narration/model-choice";
import { useNarrationModels } from "./narration-model-picker";

const pacingOptions = PACING.map((item) => ({ ...item, detail: item.detail.replace("关键台词", "关键动作") }));
const performanceBands = [
    { label: "内敛", detail: "主要通过眼神、呼吸和细微表情表达情绪" },
    { label: "克制", detail: "动作克制，以停顿、视线和细节表现情绪" },
    { label: "自然", detail: "动作与表情自然，人物之间有可见反应" },
    { label: "饱满", detail: "表情和肢体动作饱满，强化情绪转折" },
    { label: "夸张", detail: "情绪大开大合，动作夸张外放" },
];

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
                    <span className="drama-sbrules-hint">生成时长用于请求模型。分镜按 SRT 规划，成片时长由剪辑决定。</span>
                </div>
            </div>
            <StoryboardPacingField value={rules.pacing} options={pacingOptions} onChange={(pacing) => set({ pacing })} />
            <StoryboardMotionLevels rules={rules} performanceBands={performanceBands} onChange={set} />
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">补充要求</span>
                <Input.TextArea aria-label="分镜补充要求" rows={3} maxLength={4000} value={settings.storyboardRules || ""} onChange={(e) => onChange({ ...settings, storyboardRules: e.target.value })} />
            </div>
            <div className="drama-sbrules-summary">一镜一任务 · 规则用于之后生成的分镜和提示词 · 淡入淡出可在成片页调整</div>
            {warning && (
                <p className="drama-sbrules-warn" role="alert">
                    {warning}
                </p>
            )}
        </div>
    );
}
