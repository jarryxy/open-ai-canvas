import { InputNumber } from "antd";
import { Film, SlidersHorizontal } from "lucide-react";
import { SettingsTitle } from "@/components/production/settings-layout";
import { SegmentedControl } from "@/components/ui/base/segmented-control";
import { SettingsRow } from "@/components/ui/product/settings-row";
import type { NarrationSettings } from "@/services/api/narration";
import { narrationSoundOptions, withNarrationSound } from "@/lib/narration/sound";

type WorkflowOption<T extends string> = { value: T; label: string; title: string };
export const NARRATION_CONTINUITY_OPTIONS: WorkflowOption<NonNullable<NarrationSettings["videoContinuity"]>>[] = [
    { value: "smart", label: "智能衔接", title: "推荐。同场沿用构图时续接，切镜时参考前镜站位，跳时或换场重新起幅" },
    { value: "parallel", label: "独立生成", title: "各镜头使用资产参考图，可并行生成" },
    { value: "scene_tail", label: "同场景续接", title: "同场景沿用前镜结束帧。新分镜换景别时重新起幅，可在片场逐镜调整" },
];

function WorkflowChoice<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: WorkflowOption<T>[]; onChange: (value: T) => void }) {
    return <SettingsRow className="drama-cfg-row" label={label} description={options.find((option) => option.value === value)?.title} control={<SegmentedControl size="sm" ariaLabel={label} value={value} options={options} onChange={onChange} />} />;
}

export function NarrationWorkflowSettings({ settings, onChange }: { settings: NarrationSettings; onChange: (settings: NarrationSettings) => void }) {
    return (
        <>
            <section className="drama-cfg-card">
                <SettingsTitle title="制作流程" detail="设置适用于作品的所有分集，切换声音模式会同步调整默认写作技能" icon={<Film className="size-4" />} />
                <div className="drama-cfg-rows">
                    <WorkflowChoice label="声音模式" value={settings.soundMode || "silent"} options={narrationSoundOptions} onChange={(mode) => onChange(withNarrationSound(settings, mode))} />
                    <WorkflowChoice label="镜头衔接" value={settings.videoContinuity || "parallel"} options={NARRATION_CONTINUITY_OPTIONS} onChange={(videoContinuity) => onChange({ ...settings, videoContinuity })} />
                </div>
            </section>
            <section className="drama-cfg-card">
                <SettingsTitle title="并发与配额" detail="控制并行任务与镜头参考图数量" icon={<SlidersHorizontal className="size-4" />} />
                <div className="drama-cfg-rows">
                    <SettingsRow
                        label="同时生成数"
                        description="同一作品的文字、参考图和视频任务合并计数，受账号及渠道并发上限约束"
                        className="drama-cfg-row"
                        control={
                            <div className="drama-tabs drama-cfg-seg" role="radiogroup" aria-label="同时生成数">
                                {[1, 2, 3, 4].map((concurrency) => (
                                    <button type="button" key={concurrency} role="radio" className="drama-tab" aria-checked={settings.concurrency === concurrency} onClick={() => onChange({ ...settings, concurrency })}>
                                        {concurrency}
                                    </button>
                                ))}
                            </div>
                        }
                    />
                    <SettingsRow
                        label="每镜头最多参考图"
                        description="0 按模型上限，人物优先。续接镜头优先使用前镜结束帧，其余设定通过文字描述。"
                        className="drama-cfg-row"
                        control={
                            <InputNumber
                                className="drama-cfg-compact-num"
                                aria-label="每镜头最多参考图"
                                min={0}
                                max={20}
                                precision={0}
                                value={settings.referenceLimit || 0}
                                onChange={(referenceLimit) => onChange({ ...settings, referenceLimit: referenceLimit || 0 })}
                            />
                        }
                    />
                </div>
            </section>
        </>
    );
}
