import { useId, type ReactNode } from "react";
import { Button } from "antd";
import { Magnet, Pause, Play, Redo2, SkipBack, SkipForward, StepBack, StepForward, Undo2, ZoomIn, ZoomOut } from "lucide-react";
import { progressFillStyle } from "@/lib/progress-fill";

type Command = { label: string; disabled: boolean; onClick: () => void };
export function CutTransport({
    className,
    time,
    timeFirst = false,
    previous,
    next,
    back,
    forward,
    play,
    playing,
    plainPlay = false,
    children,
}: {
    className: string;
    time: ReactNode;
    timeFirst?: boolean;
    previous: Command;
    next: Command;
    back: Command;
    forward: Command;
    play: Command;
    playing: boolean;
    plainPlay?: boolean;
    children?: ReactNode;
}) {
    return (
        <div className={className}>
            {timeFirst && time}
            <div>
                <Button type="text" size="small" icon={<SkipBack size={16} />} aria-label={previous.label} disabled={previous.disabled} onClick={previous.onClick} />
                <Button type="text" size="small" icon={<StepBack size={16} />} aria-label={back.label} title={`${back.label}（←）`} disabled={back.disabled} onClick={back.onClick} />
                <Button type={plainPlay ? "text" : "default"} size="small" icon={playing ? <Pause size={18} /> : <Play size={18} />} aria-label={play.label} disabled={play.disabled} onClick={play.onClick} />
                <Button type="text" size="small" icon={<StepForward size={16} />} aria-label={forward.label} title={`${forward.label}（→）`} disabled={forward.disabled} onClick={forward.onClick} />
                <Button type="text" size="small" icon={<SkipForward size={16} />} aria-label={next.label} disabled={next.disabled} onClick={next.onClick} />
            </div>
            {!timeFirst && time}
            {children}
        </div>
    );
}

export function CutPanelTabs<T extends string>({ className, label, items, value, onChange }: { className: string; label: string; items: { id: T; label: string; icon?: ReactNode }[]; value: T; onChange: (value: T) => void }) {
    return (
        <div className={className} role="group" aria-label={label}>
            {items.map((item) => (
                <button key={item.id} type="button" aria-pressed={value === item.id} onClick={() => onChange(item.id)}>
                    {item.icon}
                    {item.label}
                </button>
            ))}
        </div>
    );
}

export function CutHistoryControls({ disabled, canUndo, canRedo, onUndo, onRedo, labels = ["撤销", "重做"] }: { disabled: boolean; canUndo: boolean; canRedo: boolean; onUndo: () => void; onRedo: () => void; labels?: [string, string] }) {
    return (
        <>
            <Button size="small" type="text" icon={<Undo2 size={15} />} aria-label={labels[0]} title="撤销（Ctrl / ⌘ + Z）" aria-keyshortcuts="Control+z Meta+z" disabled={disabled || !canUndo} onClick={onUndo} />
            <Button size="small" type="text" icon={<Redo2 size={15} />} aria-label={labels[1]} title="重做（Ctrl / ⌘ + Shift + Z）" aria-keyshortcuts="Control+Shift+z Meta+Shift+z Control+y" disabled={disabled || !canRedo} onClick={onRedo} />
        </>
    );
}

export function CutSnapControl({ value, onChange }: { value: boolean; onChange: (value: boolean) => void }) {
    return (
        <button className="cut-snap" type="button" aria-pressed={value} title="裁切和副轨拖动时吸附到镜头边界或播放头，按住 Alt 暂停吸附" onClick={() => onChange(!value)}>
            <Magnet />
            吸附
        </button>
    );
}

export function CutZoomControls({ zoom, onChange }: { zoom: number; onChange: (zoom: number) => void }) {
    return (
        <div className="cut-zoom">
            <Button size="small" type="text" icon={<ZoomOut size={15} />} aria-label="缩小时间线" disabled={zoom <= 1} onClick={() => onChange(Math.max(1, zoom / 2))} />
            <output>{zoom}×</output>
            <Button size="small" type="text" icon={<ZoomIn size={15} />} aria-label="放大时间线" disabled={zoom >= 8} onClick={() => onChange(Math.min(8, zoom * 2))} />
        </div>
    );
}

export function CutRuler({
    classPrefix,
    duration,
    position,
    zoom,
    disabled,
    formatTime,
    onSeek,
}: {
    classPrefix: string;
    duration: number;
    position: number;
    zoom: number;
    disabled: boolean;
    formatTime: (ms: number) => string;
    onSeek: (ms: number) => void;
}) {
    return (
        <div className={`${classPrefix}-ruler`}>
            <div className={`${classPrefix}-ticks`} aria-hidden>
                {Array.from({ length: zoom * 4 + 1 }, (_, step) => (
                    <span key={step}>{formatTime((step * duration) / (zoom * 4))}</span>
                ))}
            </div>
            <input data-cut-playhead type="range" aria-label="时间线播放头" min={0} max={duration || 1} step={1} value={position} disabled={!duration || disabled} onChange={(event) => onSeek(Number(event.target.value))} />
        </div>
    );
}

export function ProductionTaskProgress({ label, percent, onCancel, cancelLabel = "取消操作" }: { label: string; percent?: number; onCancel?: () => void; cancelLabel?: string }) {
    const id = useId();
    return (
        <div className="cut-task-progress">
            <div className="cut-task-progress-heading">
                <strong id={id} role="status">
                    {label}
                </strong>
                {percent !== undefined && <span aria-hidden="true">{percent}%</span>}
                {onCancel && (
                    <Button size="small" onClick={onCancel}>
                        {cancelLabel}
                    </Button>
                )}
            </div>
            <div className="cut-task-progress-track" role="progressbar" aria-labelledby={id} aria-valuenow={percent}>
                <div className="cut-task-progress-fill" style={percent !== undefined ? progressFillStyle(percent) : undefined} />
            </div>
        </div>
    );
}
