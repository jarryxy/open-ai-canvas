import { useEffect, useState, type ComponentProps, type ReactNode, type Ref } from "react";
import { Button, Input, Select } from "antd";
import { PanelRightClose, PanelRightOpen } from "lucide-react";

const SHOT_SIZES = ["特写", "近景", "中景", "全景", "远景"];
const CAMERAS = ["固定", "推", "拉", "摇", "横移", "跟", "环绕", "升降", "手持"];

export function ShotSelectFields<T extends string>({
    shotSize,
    camera,
    transition,
    transitions,
    disabled,
    transitionDisabled,
    labelPrefix = "",
    onShotSize,
    onCamera,
    onTransition,
}: {
    shotSize?: string;
    camera?: string;
    transition?: T;
    transitions: { value: T; label: string }[];
    disabled?: boolean;
    transitionDisabled?: boolean;
    labelPrefix?: string;
    onShotSize: (value: string) => void;
    onCamera: (value: string) => void;
    onTransition: (value: T) => void;
}) {
    return (
        <div className="drama-sd-row is-three">
            {[
                { label: "景别", value: shotSize, values: SHOT_SIZES, change: onShotSize },
                { label: "运镜", value: camera, values: CAMERAS, change: onCamera },
            ].map((field) => (
                <label className="drama-sd-field" key={field.label}>
                    <span className="drama-sd-label">{field.label}</span>
                    <Select className="w-full" aria-label={`${labelPrefix}${field.label}`} value={field.value || undefined} placeholder="自动" disabled={disabled} options={field.values.map((value) => ({ value, label: value }))} onChange={field.change} />
                </label>
            ))}
            <label className="drama-sd-field">
                <span className="drama-sd-label">转场</span>
                <Select className="w-full" aria-label={`${labelPrefix}转场`} value={transition || undefined} placeholder="自动" disabled={disabled || transitionDisabled} options={transitions} onChange={onTransition} />
            </label>
        </div>
    );
}

export function ShotTextField({
    label,
    ariaLabel = label,
    value,
    placeholder,
    rows = 1,
    maxRows = 5,
    disabled,
    onSave,
    onChange,
}: {
    label: string;
    ariaLabel?: string;
    value: string;
    placeholder?: string;
    rows?: number;
    maxRows?: number;
    disabled?: boolean;
    onSave?: (value: string) => void;
    onChange?: (value: string) => void;
}) {
    const [draft, setDraft] = useState(value);
    useEffect(() => setDraft(value), [value]);
    return (
        <label className="drama-sd-field">
            <span className="drama-sd-label">
                <span>{label}</span>
                {onSave && draft !== value && <small className="is-dirty">未保存</small>}
            </span>
            <Input.TextArea
                aria-label={ariaLabel}
                value={onChange ? value : draft}
                placeholder={placeholder}
                autoSize={{ minRows: rows, maxRows }}
                disabled={disabled}
                onChange={(event) => {
                    if (onChange) onChange(event.target.value);
                    else setDraft(event.target.value);
                }}
                onBlur={() => {
                    if (onSave && draft.trim() !== value.trim()) onSave(draft);
                }}
            />
        </label>
    );
}

export function ScreenplayScene({ classPrefix, number, title, detail, children }: { classPrefix: string; number: number; title: string; detail: ReactNode; children: ReactNode }) {
    return (
        <section className={`${classPrefix}-scene`}>
            <header>
                <span className={`${classPrefix}-scene-no`}>场 {number}</span>
                <strong>{title}</strong>
                <span className={`${classPrefix}-scene-meta`}>{detail}</span>
            </header>
            {children}
        </section>
    );
}

export function ScreenplaySelection({ selected, onSelect, children, ...props }: Omit<ComponentProps<"div">, "onSelect"> & { selected: boolean; onSelect: () => void }) {
    return (
        <div
            {...props}
            role="button"
            tabIndex={0}
            aria-current={selected}
            onClick={onSelect}
            onKeyDown={(event) => {
                if (event.target === event.currentTarget && (event.key === "Enter" || event.key === " ")) {
                    event.preventDefault();
                    onSelect();
                }
            }}
        >
            {children}
        </div>
    );
}

export function SourceComparisonToggle({ open, onToggle, className }: { open: boolean; onToggle: () => void; className?: string }) {
    const label = open ? "收起原文" : "对照原文";
    return <Button className={className} size="small" type="text" icon={open ? <PanelRightClose size={14} /> : <PanelRightOpen size={14} />} aria-pressed={open} aria-label={label} title={label} onClick={onToggle} />;
}

export function SourceComparisonPane({
    classPrefix,
    label,
    heading,
    navigation,
    children,
    footer,
    bodyRef,
}: {
    classPrefix: string;
    label: string;
    heading: ReactNode;
    navigation: ReactNode;
    children: ReactNode;
    footer?: ReactNode;
    bodyRef?: Ref<HTMLDivElement>;
}) {
    return (
        <aside className={classPrefix} aria-label={label}>
            <header className={`${classPrefix}-head`}>
                {heading}
                {navigation}
            </header>
            <div ref={bodyRef} className={`${classPrefix}-text thin-scrollbar`}>
                {children}
            </div>
            {footer}
        </aside>
    );
}
