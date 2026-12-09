import { useEffect, useState } from "react";
import { Button, Select } from "antd";
import type { NarrationCue } from "@/services/api/narration";

export function NarrationCueEditor({ cueIds, cues, disabled, onApply }: { cueIds: string[]; cues: NarrationCue[]; disabled: boolean; onApply: (ids: string[]) => void }) {
    const [selected, setSelected] = useState(cueIds);
    const [error, setError] = useState("");
    const selectionKey = JSON.stringify(cueIds);
    useEffect(() => {
        setSelected(JSON.parse(selectionKey) as string[]);
        setError("");
    }, [selectionKey]);
    const changed = JSON.stringify(cues.filter((cue) => selected.includes(cue.id)).map((cue) => cue.id)) !== selectionKey;
    return (
        <div className="drama-sd-field">
            <span className="drama-sd-label">对应文案（SRT）</span>
            <Select
                aria-label="选择对应字幕"
                className="w-full"
                mode="multiple"
                disabled={disabled}
                value={selected}
                optionFilterProp="label"
                placeholder="选择连续字幕"
                options={cues.map((cue, index) => ({ value: cue.id, label: `${index + 1} · ${cue.startMs / 1000}–${cue.endMs / 1000}s · ${cue.text}` }))}
                onChange={(ids) => {
                    setSelected(ids);
                    setError("");
                }}
            />
            <small className="narration-muted">选择连续字幕后应用，镜头与相邻镜头切点会同步调整。原 SRT 内容和时间码不变，保存后受影响的视频需重新生成。</small>
            <Button
                size="small"
                disabled={disabled || !changed}
                onClick={() => {
                    try {
                        onApply(selected);
                        setError("");
                    } catch (reason) {
                        setError(reason instanceof Error ? reason.message : "字幕调整失败");
                    }
                }}
            >
                应用字幕选择
            </Button>
            {changed && !error && <small className="narration-muted">字幕选择尚未应用。</small>}
            {error && (
                <p role="alert" className="drama-sg-note is-error">
                    {error}
                </p>
            )}
        </div>
    );
}
