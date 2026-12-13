import { spatialDescription, linkLabels } from "./narration-continuity";
import { ShotSelectFields, ShotTextField } from "@/components/production/script-controls";
import { useState } from "react";
import { App, Button, Tooltip, Select } from "antd";
import { Pencil, Plus, Trash2, MessageCircle } from "lucide-react";
import { narrationSceneIds, summarizeNarrationFrames, narrationFrames, insertNarrationFrame, deleteNarrationFrame } from "@/lib/narration/segments";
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
    const position = detail.shots.findIndex((item) => item.id === shot.id);
    const frameOffset = detail.shots.slice(0, Math.max(0, position)).reduce((count, item) => count + narrationFrames(item).length, 0);
    function patchFrame(frame: NarrationFrame, change: Partial<NarrationFrame>) {
        const frames = narrationFrames(shot).map((item) => (item.id === frame.id ? { ...item, ...change } : item));
        onChange(summarizeNarrationFrames(shot, frames));
    }
    function patch(frame: NarrationFrame, key: "action" | "imagePrompt" | "movement" | "shotSize" | "camera" | "transition", value: string) {
        patchFrame(frame, { [key]: value });
    }
    return (
        <section className="drama-sdx-section" aria-label="本段镜头">
            <div className="drama-sdx-section-head">
                <strong>本段镜头</strong>
                <small>使用「让 AI 按要求修改」可联动更新镜头和正文。手动调整分镜后请核对正文，原 SRT 保持不变。</small>
            </div>
            <ol className="drama-sdx-shots">
                {narrationFrames(shot).map((frame, index) => {
                    const rows: [string, string][] = [
                        ["景别", [frame.shotSize, frame.camera ? `运镜 ${frame.camera}` : "", frame.transition ? `转场 ${frame.transition}` : ""].filter(Boolean).join(" · ")],
                        [
                            "场景归属",
                            narrationSceneIds(frame, detail.assets, narrationSceneIds(shot, detail.assets))
                                .map((id) => detail.assets.find((asset) => asset.id === id && asset.kind === "scene")?.name)
                                .filter(Boolean)
                                .join("、"),
                        ],
                        ["空间衔接", frame.link ? linkLabels[frame.link] : ""],
                        ["起始站位", spatialDescription(frame.startState)],
                        ["结束站位", spatialDescription(frame.endState)],
                        ["画面", frame.imagePrompt],
                        ["动作", frame.action],
                        ["运动", frame.movement || ""],
                        ["出镜资产", frame.assetIds.map((id) => detail.assets.find((a) => a.id === id)?.name ?? id).join("、")],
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
                                <span className="drama-sdx-chip">全集第 {frameOffset + index + 1} 镜</span>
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
                                    <label>
                                        场景归属
                                        <Select
                                            mode="multiple"
                                            disabled={disabled}
                                            aria-label={`镜头 ${index + 1} 场景归属`}
                                            value={narrationSceneIds(frame, detail.assets, narrationSceneIds(shot, detail.assets))}
                                            options={detail.assets.filter((a) => a.kind === "scene").map((a) => ({ value: a.id, label: a.name }))}
                                            onChange={(sceneIds) => patchFrame(frame, { sceneIds })}
                                        />
                                    </label>
                                    <label>
                                        出镜资产
                                        <Select
                                            mode="multiple"
                                            disabled={disabled}
                                            aria-label={`镜头 ${index + 1} 出镜资产`}
                                            value={frame.assetIds}
                                            options={detail.assets.map((a) => ({ value: a.id, label: [detail.assets.find((p) => p.id === a.parentId)?.name, a.name].filter(Boolean).join(" · ") }))}
                                            onChange={(assetIds) => patchFrame(frame, { assetIds })}
                                        />
                                    </label>
                                    <label>
                                        空间衔接
                                        <Select
                                            disabled={disabled}
                                            allowClear
                                            placeholder="根据构图判断"
                                            value={frame.link}
                                            options={Object.entries(linkLabels).map(([value, label]) => ({ value, label }))}
                                            onChange={(link: NarrationFrame["link"]) => patchFrame(frame, { link })}
                                        />
                                    </label>
                                    {(frame.startState || frame.endState) && (
                                        <Button size="small" disabled={disabled} onClick={() => patchFrame(frame, { startState: undefined, endState: undefined })}>
                                            清除本镜起止站位
                                        </Button>
                                    )}
                                    <ShotSelectFields
                                        shotSize={frame.shotSize}
                                        camera={frame.camera}
                                        transition={frame.transition}
                                        disabled={disabled}
                                        labelPrefix={`镜头 ${index + 1} `}
                                        transitions={["切", "淡入淡出", "叠化"].map((value) => ({ value, label: value }))}
                                        onShotSize={(value) => patch(frame, "shotSize", value)}
                                        onCamera={(value) => patch(frame, "camera", value)}
                                        onTransition={(value) => patch(frame, "transition", value)}
                                    />
                                    {(
                                        [
                                            ["action", "动作"],
                                            ["imagePrompt", "画面"],
                                            ["movement", "运动"],
                                        ] as const
                                    ).map(([key, label]) => (
                                        <ShotTextField key={key} label={label} ariaLabel={`镜头 ${index + 1} ${label}`} value={frame[key] || ""} rows={2} disabled={disabled} onChange={(value) => patch(frame, key, value)} />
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
