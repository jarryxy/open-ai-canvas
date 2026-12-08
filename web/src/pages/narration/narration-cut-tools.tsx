import { useRef, useState } from "react";
import { Button, Checkbox, Input, InputNumber } from "antd";
import { CutPictureTools, CutOverlayTools } from "../projects/studio/cut-picture-tools";
import { cutFramingAt, type CutFraming } from "@/lib/drama/episode-cut";
import { editNarrationClips, narrationMediaClip, narrationPicturePatch, type NarrationEdit } from "@/lib/narration/cut-editor";
import type { NarrationAudioTrack, NarrationClip, NarrationCutSettings, NarrationEditClip } from "@/lib/narration/cut";

export type NarrationCutPanel = "picture" | "clip" | "audio" | "captions" | "overlay" | "assets";
export type NarrationImportKind = "video" | "voice" | "ambience" | "music" | "overlay";

export function NarrationCutTools({
    panel,
    clips,
    sources,
    active,
    position,
    durationMs,
    settings,
    disabled,
    copied,
    onCopy,
    onChange,
    onImport,
    onTitleCard,
    onOpenShot,
    onFramingPreview,
    framingPreview,
    onMix,
}: {
    panel: NarrationCutPanel;
    clips: NarrationEditClip[];
    sources: NarrationClip[];
    active?: NarrationEditClip;
    position: number;
    durationMs: number;
    settings: NarrationCutSettings;
    disabled: boolean;
    copied?: NarrationEditClip;
    onCopy: (clip: NarrationEditClip) => void;
    onChange: (patch: Partial<NarrationCutSettings>) => void;
    onImport: (file: File, kind: NarrationImportKind) => void;
    onTitleCard: (text: string) => void;
    onOpenShot?: (id: string) => void;
    onFramingPreview: (value: CutFraming | null) => void;
    framingPreview?: CutFraming | null;
    onMix: () => void;
}) {
    const [error, setError] = useState("");
    const [parts, setParts] = useState(2);
    const [card, setCard] = useState("");
    const input = useRef<HTMLInputElement>(null);
    const kind = useRef<NarrationImportKind>("video");
    function edit(value: NarrationEdit) {
        try {
            onChange({ editClips: editNarrationClips(clips, value, durationMs) });
            setError("");
            onFramingPreview(null);
        } catch (reason) {
            setError(reason instanceof Error ? reason.message : String(reason));
        }
    }
    function pick(value: NarrationImportKind) {
        kind.current = value;
        if (input.current) {
            input.current.accept = value === "video" || value === "overlay" ? "video/*" : "audio/*";
            input.current.click();
        }
    }
    function trackChange(id: string, patch: Partial<NarrationAudioTrack>) {
        onChange({ audioTracks: settings.audioTracks?.map((track) => (track.id === id ? { ...track, ...patch } : track)) });
    }
    const index = clips.findIndex((clip) => clip.id === active?.id);
    return (
        <>
            <input
                hidden
                ref={input}
                type="file"
                aria-label="导入剪辑素材"
                onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    if (file) onImport(file, kind.current);
                }}
            />
            {error && (
                <p role="alert" className="cut-notice">
                    {error}
                </p>
            )}
            {panel === "picture" && active && (
                <>
                    <CutPictureTools
                        clip={narrationMediaClip(active)}
                        sourceMs={(active.sourceInMs ?? 0) + (position - active.startMs) * (active.speed ?? 1)}
                        framing={framingPreview ?? cutFramingAt(narrationMediaClip(active), (active.sourceInMs ?? 0) + (position - active.startMs) * (active.speed ?? 1))}
                        disabled={disabled}
                        onPreview={onFramingPreview}
                        onChange={(value) => edit({ type: "source", id: active.id, patch: narrationPicturePatch(active, value) })}
                    />
                    <p className="narration-cut-hint">此处的淡化只影响画面；视频素材原声始终关闭，解说与配乐在混音面板独立设置。</p>
                </>
            )}
            {panel === "clip" && active && (
                <>
                    <h3>{active.title}</h3>
                    <p className="narration-cut-hint">
                        固定区间 {(active.startMs / 1000).toFixed(3)}–{(active.endMs / 1000).toFixed(3)} 秒。拆分与替换不移动字幕和配音。
                    </p>
                    <label className="narration-cut-field">
                        素材取用起点（秒）
                        <InputNumber
                            aria-label="素材取用起点"
                            min={0}
                            step={0.1}
                            disabled={disabled}
                            value={(active.sourceInMs ?? 0) / 1000}
                            onChange={(value) => value !== null && edit({ type: "source", id: active.id, patch: { sourceInMs: Math.round(value * 1000) } })}
                        />
                    </label>
                    {index < clips.length - 1 && (
                        <label className="narration-cut-field">
                            与下一片段的边界（秒）
                            <InputNumber aria-label="片段结束边界" step={0.1} disabled={disabled} value={active.endMs / 1000} onChange={(value) => value !== null && edit({ type: "boundary", id: active.id, endMs: Math.round(value * 1000) })} />
                        </label>
                    )}
                    <div className="narration-cut-actions">
                        <Button disabled={disabled || position - active.startMs < 100 || active.endMs - position < 100} onClick={() => edit({ type: "split", id: active.id, atMs: Math.round(position), newId: crypto.randomUUID() })}>
                            播放头拆分
                        </Button>
                        <InputNumber aria-label="等分段数" min={2} max={Math.min(100, Math.floor((active.endMs - active.startMs) / 100))} precision={0} value={parts} onChange={(value) => value !== null && setParts(value)} />
                        <Button disabled={disabled} onClick={() => edit({ type: "equal", id: active.id, ids: Array.from({ length: parts - 1 }, () => crypto.randomUUID()) })}>
                            等分
                        </Button>
                    </div>
                    <div className="narration-cut-actions">
                        <Button disabled={disabled} onClick={() => onCopy(active)}>
                            复制画面
                        </Button>
                        <Button disabled={disabled || !copied} onClick={() => copied && edit({ type: "replace", id: active.id, source: copied })}>
                            粘贴替换
                        </Button>
                        <Button disabled={disabled} onClick={() => edit({ type: "clear", id: active.id })}>
                            移除画面
                        </Button>
                    </div>
                    <div className="narration-cut-actions">
                        <Button disabled={disabled || index <= 0} onClick={() => edit({ type: "swap", id: active.id, otherId: clips[index - 1].id })}>
                            与前段交换
                        </Button>
                        <Button disabled={disabled || index >= clips.length - 1} onClick={() => edit({ type: "swap", id: active.id, otherId: clips[index + 1].id })}>
                            与后段交换
                        </Button>
                        {active.shotId && onOpenShot && <Button onClick={() => onOpenShot(active.shotId!)}>查看对应镜头</Button>}
                    </div>
                    <p className="narration-cut-hint">移除后保留时间槽，补齐画面后才能导出。交换只交换画面来源；素材不足时拒绝操作。</p>
                    <Input aria-label="字卡文字" placeholder="输入黑底字卡文字" maxLength={40} value={card} onChange={(event) => setCard(event.target.value)} />
                    <Button disabled={disabled || !card.trim()} onClick={() => onTitleCard(card.trim())}>
                        用字卡替换当前片段
                    </Button>
                </>
            )}
            {panel === "audio" && (
                <>
                    <h3>配乐与补充音轨</h3>
                    <div className="narration-cut-actions">
                        <Button disabled={disabled} onClick={() => pick("music")}>
                            导入配乐
                        </Button>
                        <Button disabled={disabled} onClick={() => pick("ambience")}>
                            导入环境声
                        </Button>
                        <Button disabled={disabled} onClick={() => pick("voice")}>
                            导入补充配音
                        </Button>
                    </div>
                    {(settings.audioTracks ?? []).map((track) => (
                        <div className="cut-music-fields" key={track.id}>
                            <strong>
                                {{ music: "配乐", ambience: "环境声", voice: "补充配音" }[track.role]} · {track.name}
                            </strong>
                            <label>
                                时间线起点（秒）
                                <InputNumber
                                    aria-label={`${track.name}时间线起点`}
                                    min={0}
                                    max={durationMs / 1000}
                                    disabled={disabled}
                                    value={track.startMs / 1000}
                                    onChange={(v) => v !== null && trackChange(track.id, { startMs: Math.round(v * 1000) })}
                                />
                            </label>
                            <label>
                                素材入点（秒）
                                <InputNumber
                                    aria-label={`${track.name}素材入点`}
                                    min={0}
                                    max={Math.max(0, track.durationMs - 1) / 1000}
                                    disabled={disabled}
                                    value={track.sourceInMs / 1000}
                                    onChange={(v) => v !== null && trackChange(track.id, { sourceInMs: Math.round(v * 1000) })}
                                />
                            </label>
                            <label>
                                音量（%）
                                <InputNumber aria-label={`${track.name}音量`} min={0} max={100} disabled={disabled} value={Math.round(track.volume * 100)} onChange={(v) => v !== null && trackChange(track.id, { volume: v / 100 })} />
                            </label>
                            {track.role === "music" && (
                                <>
                                    <label>
                                        首尾淡化（秒）
                                        <InputNumber
                                            aria-label={`${track.name}淡化`}
                                            min={0}
                                            max={Math.max(0, Math.min(track.durationMs - track.sourceInMs, durationMs - track.startMs)) / 2000}
                                            step={0.1}
                                            disabled={disabled}
                                            value={(track.fadeMs ?? 0) / 1000}
                                            onChange={(v) => v !== null && trackChange(track.id, { fadeMs: v * 1000 })}
                                        />
                                    </label>
                                    <Checkbox disabled={disabled} checked={track.duckVoice} onChange={(event) => trackChange(track.id, { duckVoice: event.target.checked })}>
                                        解说发声时压低配乐
                                    </Checkbox>
                                </>
                            )}
                            <Button disabled={disabled} onClick={() => onChange({ audioTracks: settings.audioTracks?.filter((item) => item.id !== track.id) })}>
                                移除此音轨
                            </Button>
                        </div>
                    ))}
                    <Button disabled={disabled} onClick={onMix}>
                        试听成片混音
                    </Button>
                    <p className="narration-cut-hint">实时预览用于对齐声音。人声闪避请用成片混音回听。主解说不能被静默截断；配乐和环境声在本集末尾结束。</p>
                </>
            )}
            {panel === "overlay" && (
                <CutOverlayTools
                    duration={durationMs}
                    disabled={disabled}
                    onImport={() => pick("overlay")}
                    overlay={settings.overlay ? { ...settings.overlay, asset: { id: settings.overlay.videoResourceId, origin: "episode", name: settings.overlay.name, durationMs: settings.overlay.sourceDurationMs } } : null}
                    onChange={(edit) => {
                        if (edit.type === "overlay")
                            onChange({
                                overlay: edit.overlay
                                    ? {
                                          videoResourceId: edit.overlay.asset.id,
                                          name: edit.overlay.asset.name,
                                          sourceDurationMs: edit.overlay.asset.durationMs,
                                          startMs: edit.overlay.startMs,
                                          durationMs: edit.overlay.durationMs,
                                          scale: edit.overlay.scale,
                                          corner: edit.overlay.corner,
                                      }
                                    : null,
                            });
                    }}
                />
            )}
            {panel === "assets" && (
                <>
                    <Button disabled={disabled || !active} onClick={() => pick("video")}>
                        导入视频替换当前片段
                    </Button>
                    <p className="narration-cut-hint">导入与替换保持目标时间槽长度；原始镜头及生成版本保留。</p>
                    <Button disabled={disabled || !settings.editClips} onClick={() => onChange({ editClips: undefined, trims: {} })}>
                        按当前分镜重置画面
                    </Button>
                    {sources.map((source) => (
                        <div className="cut-music-fields" key={source.id}>
                            <strong>{source.title}</strong>
                            <span>{((source.endMs - source.startMs) / 1000).toFixed(2)} 秒</span>
                            <Button disabled={disabled || !active || !source.resourceId} onClick={() => active && edit({ type: "replace", id: active.id, source: { ...source, shotId: source.id, sourceInMs: source.sourceInMs ?? 0, speed: 1 } })}>
                                替换选中片段
                            </Button>
                            {onOpenShot && (
                                <Button type="link" onClick={() => onOpenShot(source.id)}>
                                    查看镜头
                                </Button>
                            )}
                        </div>
                    ))}
                </>
            )}
            {(panel === "clip" || panel === "picture") && !active && <p>在时间线选择一个片段。</p>}
        </>
    );
}
