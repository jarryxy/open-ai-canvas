import type { ReactNode } from "react";
import { Button } from "antd";
import { ArrowDown, ArrowUp, Check, Plus, ZoomIn } from "lucide-react";
export function ReferenceAssetCard({
    name,
    kind,
    assetKind,
    resourceId,
    badge,
    checked,
    disabled,
    note,
    onToggle,
    onOpen,
    onPreview,
    onRaise,
    onLower,
    children,
    media,
    openDisabled = false,
    moveLabels = ["提前", "后移"],
}: {
    name: string;
    kind: string;
    assetKind: string;
    resourceId?: string;
    badge?: string;
    checked: boolean;
    disabled: boolean;
    note: string;
    onToggle: () => void;
    onOpen?: () => void;
    onPreview: (image: { resourceId: string; name: string }) => void;
    onRaise?: () => void;
    onLower?: () => void;
    children?: ReactNode;
    media: ReactNode;
    openDisabled?: boolean;
    moveLabels?: [string, string];
}) {
    return (
        <article className={`drama-sdx-asset ${checked ? "is-checked" : ""}`} data-asset-kind={assetKind} aria-label={`${name}资产`}>
            <button
                type="button"
                className="drama-sdx-asset-thumb"
                disabled={!resourceId}
                aria-label={`放大预览${name}`}
                onClick={() => {
                    if (resourceId) onPreview({ resourceId, name });
                }}
            >
                {media}
                {badge ? <em>{badge}</em> : null}
                {resourceId ? <ZoomIn className="drama-sdx-asset-zoom size-4" /> : null}
            </button>
            {onOpen ? (
                <button type="button" className="drama-sdx-asset-text" disabled={openDisabled} onClick={onOpen} aria-label={`查看${name}设定`}>
                    <b>{name}</b>
                </button>
            ) : (
                <strong className="drama-sdx-asset-text">{name}</strong>
            )}
            <span className="drama-asset-kind">{kind}</span>
            <small className="drama-sdx-asset-note">{note}</small>
            <div className="drama-sdx-asset-actions">
                <Button
                    size="small"
                    type="text"
                    icon={checked ? <Check className="size-3.5" /> : <Plus className="size-3.5" />}
                    disabled={disabled}
                    aria-pressed={checked}
                    aria-label={checked ? `移除参考图${name}` : `添加参考图${name}`}
                    onClick={onToggle}
                >
                    {checked ? "已引用" : "引用到本段"}
                </Button>
                {checked ? (
                    <>
                        <Button size="small" type="text" disabled={disabled || !onRaise} icon={<ArrowUp className="size-3.5" />} aria-label={`${moveLabels[0]}${name}`} onClick={onRaise} />
                        <Button size="small" type="text" disabled={disabled || !onLower} icon={<ArrowDown className="size-3.5" />} aria-label={`${moveLabels[1]}${name}`} onClick={onLower} />
                    </>
                ) : null}
            </div>
            {children}
        </article>
    );
}

export function ReferencePreviewTile({
    name,
    kind,
    kindLabel,
    media,
    label,
    note,
    ariaLabel,
    title,
    onPreview,
}: {
    name: string;
    kind: string;
    kindLabel: string;
    media: ReactNode;
    label?: string;
    note?: string;
    ariaLabel: string;
    title?: string;
    onPreview?: () => void;
}) {
    return (
        <button type="button" className="drama-reference-tile" data-asset-kind={kind} disabled={!onPreview} aria-label={ariaLabel} title={title} onClick={onPreview}>
            <span className="drama-reference-tile-image">{media}</span>
            <strong>{name}</strong>
            <span>
                <span className="drama-asset-kind">{kindLabel}</span>
                {label && <span>{label}</span>}
            </span>
            {note && <small>{note}</small>}
        </button>
    );
}
export function ReferenceGroupHeader({ kind, label, count, disabled, onRaise, onLower }: { kind: string; label: string; count: number; disabled: boolean; onRaise?: () => void; onLower?: () => void }) {
    return (
        <div className="drama-sdx-group-head">
            <strong className="drama-asset-kind" data-asset-kind={kind}>
                {label}
            </strong>
            <small>{count} 个参考</small>
            <Button size="small" type="text" disabled={disabled || !onRaise} aria-label={`提前${label}分组`} icon={<ArrowUp className="size-3.5" />} onClick={onRaise} />
            <Button size="small" type="text" disabled={disabled || !onLower} aria-label={`后移${label}分组`} icon={<ArrowDown className="size-3.5" />} onClick={onLower} />
        </div>
    );
}
