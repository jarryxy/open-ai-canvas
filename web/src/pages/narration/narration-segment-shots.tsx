import { useState } from "react";
import { App, Button, Input, Select, Tooltip } from "antd";
import { Pencil, Plus, Trash2, MessageCircle } from "lucide-react";
import { narrationFrames, insertNarrationFrame, deleteNarrationFrame } from "@/lib/narration/segments";
import type { NarrationDetail, NarrationShot, NarrationFrame } from "@/services/api/narration";
import { selectNarrationFrameCues } from "@/lib/narration/cue-editing";
import { NarrationCueEditor } from "./narration-cue-editor";

export function NarrationSegmentShots({
    detail,
    shot,
    disabled,
    onChange,
    onSave,
    onDiscuss,
}: {
    detail: NarrationDetail;
    shot: NarrationShot;
    disabled: boolean;
    onChange: (shot: NarrationShot) => void;
    onDiscuss?: (frame: NarrationFrame) => void;
    onSave: () => Promise<void>;
}) {
    const { modal } = App.useApp();
    const [error, setError] = useState("");
    const [editing, setEditing] = useState<string>();
    function patch(frame: NarrationFrame, key: "action" | "imagePrompt" | "videoPrompt" | "shotSize" | "camera" | "transition", value: string) {
        if (!shot.frames?.length) {
            onChange({ ...shot, [key]: value });
            return;
        }
        const frames = shot.frames.map((item) => (item.id === frame.id ? { ...item, [key]: value } : item));
        onChange({ ...shot, frames, action: frames.map((item) => item.action).join("；") });
    }
    return (
        <section className="drama-sdx-section" aria-label="本段镜头">
            <div className="drama-sdx-section-head">
                <strong>本段镜头</strong>
                <small>可调整对应字幕及镜头切点，原 SRT 保持不变</small>
            </div>
            <ol className="drama-sdx-shots">
                {narrationFrames(shot).map((frame, index) => {
                    const rows: [string, string][] = [
                        ["景别", [frame.shotSize, frame.camera ? `运镜 ${frame.camera}` : "", frame.transition ? `转场 ${frame.transition}` : ""].filter(Boolean).join(" · ")],
                        [
                            "场景",
                            frame.assetIds
                                .map((id) => detail.assets.find((asset) => asset.id === id && asset.kind === "scene")?.name)
                                .filter(Boolean)
                                .join("、"),
                        ],
                        ["画面", frame.imagePrompt],
                        ["动作", frame.action],
                        ["运动", frame.videoPrompt],
                        [
                            "文案",
                            frame.cueIds
                                .map((id) => detail.cues.find((cue) => cue.id === id)?.text)
                                .filter(Boolean)
                                .join("\n"),
                        ],
                    ];
                    return (
                        <li key={frame.id} className={`drama-sdx-shot ${editing === frame.id ? "is-editing" : ""}`}>
                            <div className="drama-sdx-shot-head">
                                <b className="drama-sdx-shot-index">{index + 1}</b>
                                <span className="drama-sdx-chip">解说镜头</span>
                                <span className="drama-sdx-shot-time">
                                    {(frame.startMs - shot.startMs) / 1000}s–{(frame.endMs - shot.startMs) / 1000}s
                                </span>
                                <span className="drama-sdx-shot-duration">{(frame.endMs - frame.startMs) / 1000}s</span>
                                <span className="drama-sdx-spacer" />
                                {onDiscuss && (
                                    <Button size="small" type="text" icon={<MessageCircle size={14} />} disabled={disabled} onClick={() => onDiscuss(frame)}>
                                        与小影讨论
                                    </Button>
                                )}
                                <Tooltip title="在本镜后半段插入镜头，保持 SRT 时间不变">
                                    <Button
                                        size="small"
                                        icon={<Plus size={14} />}
                                        disabled={disabled || frame.endMs - frame.startMs < 1000}
                                        onClick={() => {
                                            const next = insertNarrationFrame(shot, index, detail.cues);
                                            onChange(next);
                                            setEditing(next.frames![index + 1].id);
                                        }}
                                    >
                                        镜
                                    </Button>
                                </Tooltip>
                                <Tooltip title={narrationFrames(shot).length > 1 ? "删除镜头，时间并入相邻镜头" : "本段唯一的镜头不能删"}>
                                    <Button
                                        size="small"
                                        icon={<Trash2 size={14} />}
                                        aria-label="删除镜头"
                                        disabled={disabled || narrationFrames(shot).length < 2}
                                        onClick={() =>
                                            modal.confirm({
                                                title: `删除镜头 ${index + 1}？`,
                                                content: "该镜头的时间交给相邻镜头，SRT 文案及本段总时长不变。保存后需要重新生成视频。",
                                                okText: "删除",
                                                cancelText: "取消",
                                                okButtonProps: { danger: true },
                                                onOk: () => onChange(deleteNarrationFrame(shot, index, detail.cues)),
                                            })
                                        }
                                    />
                                </Tooltip>
                                <Button
                                    size="small"
                                    type={editing === frame.id ? "primary" : "default"}
                                    icon={<Pencil size={14} />}
                                    aria-pressed={editing === frame.id}
                                    disabled={disabled}
                                    onClick={async () => {
                                        if (editing === frame.id) {
                                            setError("");
                                            try {
                                                await onSave();
                                                setEditing(undefined);
                                            } catch (reason) {
                                                setError(reason instanceof Error ? reason.message : "保存失败，请重试");
                                            }
                                        } else setEditing(frame.id);
                                    }}
                                >
                                    {editing === frame.id ? "完成" : "编辑"}
                                </Button>
                            </div>
                            {editing === frame.id ? (
                                <div className="drama-sd-form">
                                    <NarrationCueEditor cueIds={frame.cueIds} cues={detail.cues} disabled={disabled} onApply={(ids) => onChange(selectNarrationFrameCues(detail.shots, shot, frame.id, ids, detail.cues))} />
                                    <div className="drama-sd-row is-three">
                                        {(
                                            [
                                                ["shotSize", "景别", ["特写", "近景", "中景", "全景", "远景"]],
                                                ["camera", "运镜", ["固定", "推", "拉", "摇", "横移", "跟", "环绕", "升降", "手持"]],
                                                ["transition", "转场", ["切", "淡入淡出", "叠化"]],
                                            ] as const
                                        ).map(([key, label, options]) => (
                                            <label className="drama-sd-field" key={key}>
                                                <span className="drama-sd-label">{label}</span>
                                                <Select
                                                    className="w-full"
                                                    aria-label={`镜头 ${index + 1} ${label}`}
                                                    value={frame[key] || undefined}
                                                    placeholder="自动"
                                                    disabled={disabled}
                                                    options={options.map((value) => ({ value, label: value }))}
                                                    onChange={(value) => patch(frame, key, value)}
                                                />
                                            </label>
                                        ))}
                                    </div>
                                    {(
                                        [
                                            ["action", "动作"],
                                            ["imagePrompt", "画面"],
                                            ["videoPrompt", "运动"],
                                        ] as const
                                    ).map(([key, label]) => (
                                        <label key={key} className="drama-sd-field">
                                            <span className="drama-sd-label">{label}</span>
                                            <Input.TextArea aria-label={`镜头 ${index + 1} ${label}`} value={frame[key]} autoSize={{ minRows: 2, maxRows: 5 }} disabled={disabled} onChange={(event) => patch(frame, key, event.target.value)} />
                                        </label>
                                    ))}
                                </div>
                            ) : (
                                <dl className="drama-sdx-shot-body">
                                    {rows
                                        .filter(([, value]) => value)
                                        .map(([label, value]) => (
                                            <div key={label}>
                                                <dt>{label}</dt>
                                                <dd>
                                                    <Highlighted text={value} names={detail.assets.map((asset) => asset.name)} />
                                                </dd>
                                            </div>
                                        ))}
                                </dl>
                            )}
                        </li>
                    );
                })}
            </ol>
            {error && (
                <p role="alert" className="drama-sg-note is-error">
                    {error}
                </p>
            )}
        </section>
    );
}

function Highlighted({ text, names }: { text: string; names: string[] }) {
    const unique = [...new Set(names.filter((name) => name.length >= 2))].sort((a, b) => b.length - a.length);
    if (!unique.length) return <>{text}</>;
    const pattern = new RegExp(`(${unique.map((name) => name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|")})`, "g");
    return (
        <>
            {text.split(pattern).map((part, index) =>
                unique.includes(part) ? (
                    <mark className="drama-sdx-mention" key={index}>
                        {part}
                    </mark>
                ) : (
                    part
                ),
            )}
        </>
    );
}
