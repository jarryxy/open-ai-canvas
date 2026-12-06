import { Input, InputNumber } from "antd";
import { Settings2 } from "lucide-react";
import type { NarrationSettings } from "@/services/api/narration";

function Choices<T extends string>({ title, value, options, onChange }: { title: string; value: T; options: readonly { value: T; title: string; detail: string }[]; onChange: (value: T) => void }) {
    return (
        <section className="drama-cfg-card">
            <div className="drama-settings-title">
                <h3>{title}</h3>
            </div>
            <div className="drama-cfg-radios" role="radiogroup" aria-label={title}>
                {options.map((option) => (
                    <button type="button" key={option.value} className="drama-cfg-radio" role="radio" aria-checked={value === option.value} onClick={() => onChange(option.value)}>
                        <span className="drama-radio" aria-hidden />
                        <span className="min-w-0">
                            <strong>{option.title}</strong>
                            <small>{option.detail}</small>
                        </span>
                    </button>
                ))}
            </div>
        </section>
    );
}
export function NarrationWorkflowSettings({ settings, onChange }: { settings: NarrationSettings; onChange: (settings: NarrationSettings) => void }) {
    return (
        <>
            <section className="drama-cfg-card">
                <label className="drama-field">
                    <span>作品世界锚卡</span>
                    <Input.TextArea aria-label="作品世界锚卡" maxLength={1500} rows={4} value={settings.worldNotes || ""} placeholder="年代、地域、人物关系、服饰、建筑与禁用元素" onChange={(e) => onChange({ ...settings, worldNotes: e.target.value })} />
                    <small>贯穿文字、参考图和视频生成；留空按 SRT 与作品风格制作，不改写字幕。</small>
                </label>
            </section>
            <Choices
                title="审阅方式"
                value={!settings.reviewMode || settings.reviewMode === "step" ? "every" : settings.reviewMode}
                onChange={(reviewMode) => onChange({ ...settings, reviewMode })}
                options={
                    [
                        { value: "every", title: "每集确认", detail: "每集自动生成视频前，先核对分镜与视频提示词" },
                        { value: "sample", title: "先看首集", detail: "首集自动生成镜头视频，确认样片后继续其他集" },
                        { value: "auto", title: "全自动", detail: "不逐集审阅，按生成节奏推进；字幕待复核时仍暂停" },
                    ] as const
                }
            />
            <Choices
                title="生成节奏"
                value={settings.mediaMode || "auto"}
                onChange={(mediaMode) => onChange({ ...settings, mediaMode })}
                options={
                    [
                        { value: "manual", title: "先出文案与提示词，手动生成", detail: "先完成资产描述、分镜和视频提示词，再手动生成本集参考图与视频" },
                        { value: "auto", title: "自动生成素材", detail: "自动生成参考图，视频按审阅方式继续，不自动导出成片" },
                    ] as const
                }
            />
            <section className="drama-cfg-card">
                <div className="drama-settings-title">
                    <h3>文案与声音</h3>
                </div>
                <div className="narration-settings-source">
                    <Settings2 size={16} />
                    <p>每集以 SRT 文案和时间码为准。人物可按剧情做说话动作，成片静音使用生成画面，配音在成片页单独导入。</p>
                </div>
            </section>
            <Choices
                title="镜头衔接"
                value={settings.videoContinuity || "parallel"}
                onChange={(videoContinuity) => onChange({ ...settings, videoContinuity })}
                options={
                    [
                        { value: "parallel", title: "独立生成", detail: "各镜头使用资产参考图，可并行生成" },
                        { value: "scene_tail", title: "同场景续接", detail: "相邻镜头引用同一唯一场景时，以前镜采用片段的结束帧续接；换场重新起幅" },
                    ] as const
                }
            />
            <section className="drama-cfg-card">
                <div className="drama-settings-title">
                    <h3>同时生成数</h3>
                    <span>同一作品的文字、参考图和视频任务合并计数，受账号及渠道并发上限约束</span>
                </div>
                <div className="drama-tabs drama-cfg-seg" role="radiogroup" aria-label="同时生成数">
                    {[1, 2, 3, 4].map((concurrency) => (
                        <button type="button" key={concurrency} role="radio" className="drama-tab" aria-checked={settings.concurrency === concurrency} onClick={() => onChange({ ...settings, concurrency })}>
                            {concurrency}
                        </button>
                    ))}
                </div>
            </section>
            <section className="drama-cfg-card">
                <div className="drama-settings-title">
                    <h3>每镜头最多参考图</h3>
                </div>
                <InputNumber aria-label="每镜头最多参考图" min={0} max={20} precision={0} value={settings.referenceLimit || 0} onChange={(value) => onChange({ ...settings, referenceLimit: value || 0 })} />
                <p className="drama-cfg-note">0 按模型上限，人物优先。续接镜头优先使用前镜结束帧，其余设定通过文字描述。</p>
            </section>
        </>
    );
}
