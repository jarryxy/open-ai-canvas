import { Input, InputNumber } from "antd";
import { LevelSlider, PACING, Segmented, StoryboardPacingField } from "../projects/storyboard-rules";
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
const cameraBands = [
    { label: "固定", detail: "固定机位和焦距，换景别直接切镜。主体即将出画时才轻微跟随" },
    { label: "轻微", detail: "连续动作超出画面时，轻摇或短距离平移，动作结束即停" },
    { label: "平稳", detail: "需要看清连续走位时平稳跟拍，对话和反应保持固定构图" },
    { label: "灵活", detail: "主体快速换位时可加大跟随幅度，揭示道具直接切特写" },
    { label: "强烈", detail: "快速追逐等连续动作可大幅跟拍，静止表演仍保持固定机位" },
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
                <span className="drama-sbrules-label">生成策略</span>
                <div className="drama-sbrules-segment">
                    <Segmented
                        label="视频生成策略"
                        value={rules.generationStrategy ?? "smart"}
                        options={[
                            { value: "independent", label: "独立镜头" },
                            { value: "smart", label: "智能组合" },
                            { value: "prefer", label: "优先组合" },
                        ]}
                        onChange={(generationStrategy) => set({ generationStrategy })}
                    />
                    <span className="drama-sbrules-hint">
                        {rules.generationStrategy === "independent" ? "每个画面镜头单独生成。" : `同场景连续表演每段最多 ${rules.generationStrategy === "prefer" ? 3 : 2} 镜。受模型时长和参考图容量限制，关键揭露独立生成。`}
                    </span>
                </div>
            </div>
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
            <div className="drama-sbrules-levels">
                <div className="drama-sbrules-level-card">
                    <span className="drama-sbrules-label">表演强度</span>
                    <LevelSlider label="表演强度" value={rules.performance} bands={performanceBands} onChange={(performance) => set({ performance })} />
                </div>
                <div className="drama-sbrules-level-card">
                    <span className="drama-sbrules-label">运镜动感</span>
                    <LevelSlider label="运镜动感" value={rules.cameraMotion} bands={cameraBands} onChange={(cameraMotion) => set({ cameraMotion })} />
                </div>
            </div>
            <div className="drama-sbrules-row">
                <span className="drama-sbrules-label">补充要求</span>
                <Input.TextArea aria-label="分镜补充要求" rows={3} maxLength={4000} value={settings.storyboardRules || ""} onChange={(e) => onChange({ ...settings, storyboardRules: e.target.value })} />
            </div>
            <div className="drama-sbrules-summary">每个生成段提交一次视频任务 · 组合策略只用于新生成的分镜 · 保留原字幕时间</div>
            {warning && (
                <p className="drama-sbrules-warn" role="alert">
                    {warning}
                </p>
            )}
        </div>
    );
}
