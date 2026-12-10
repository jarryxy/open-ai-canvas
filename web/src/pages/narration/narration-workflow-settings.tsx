import { InputNumber } from "antd";
import { Film, SlidersHorizontal } from "lucide-react";
import { SettingsTitle } from "@/components/production/settings-layout";
import { SegmentedControl } from "@/components/ui/base/segmented-control";
import { SettingsRow } from "@/components/ui/product/settings-row";
import type { NarrationSettings } from "@/services/api/narration";

type WorkflowOption<T extends string> = { value: T; label: string; title: string };
export const NARRATION_REVIEW_OPTIONS: WorkflowOption<"every" | "sample" | "auto">[] = [
    { value: "every", label: "每集确认", title: "每集自动生成视频前，先核对分镜与视频提示词" },
    { value: "sample", label: "先看首集", title: "首集自动生成镜头视频，确认样片后继续其他集" },
    { value: "auto", label: "全自动", title: "按生成节奏自动推进，字幕待复核时仍会暂停" },
];
export const NARRATION_MEDIA_OPTIONS: WorkflowOption<NonNullable<NarrationSettings["mediaMode"]>>[] = [
    { value: "manual", label: "先出文案手动生成", title: "先完成资产描述、分镜和视频提示词，再手动生成本集参考图与视频" },
    { value: "auto", label: "自动生成素材", title: "自动生成参考图，视频按审阅方式继续，成片在本机导出" },
];
export const NARRATION_CONTINUITY_OPTIONS: WorkflowOption<NonNullable<NarrationSettings["videoContinuity"]>>[] = [
    { value: "parallel", label: "独立生成", title: "各镜头使用资产参考图，可并行生成" },
    { value: "scene_tail", label: "同场景续接", title: "相邻镜头仅引用同一个场景时，以前镜采用片段的结束帧续接，换场重新起幅" },
];

function WorkflowChoice<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: WorkflowOption<T>[]; onChange: (value: T) => void }) {
    return <SettingsRow className="drama-cfg-row" label={label} description={options.find((option) => option.value === value)?.title} control={<SegmentedControl size="sm" ariaLabel={label} value={value} options={options} onChange={onChange} />} />;
}

export function NarrationWorkflowSettings({ settings, onChange }: { settings: NarrationSettings; onChange: (settings: NarrationSettings) => void }) {
    return (
        <>
            <section className="drama-cfg-card">
                <SettingsTitle title="制作流程" detail="审阅与镜头视频推进节奏" icon={<Film className="size-4" />} />
                <div className="drama-cfg-rows">
                    <WorkflowChoice label="审阅方式" value={!settings.reviewMode || settings.reviewMode === "step" ? "every" : settings.reviewMode} options={NARRATION_REVIEW_OPTIONS} onChange={(reviewMode) => onChange({ ...settings, reviewMode })} />
                    <WorkflowChoice label="生成节奏" value={settings.mediaMode || "auto"} options={NARRATION_MEDIA_OPTIONS} onChange={(mediaMode) => onChange({ ...settings, mediaMode })} />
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
