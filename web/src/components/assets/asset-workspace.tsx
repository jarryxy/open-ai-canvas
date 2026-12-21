import { SegmentedControl } from "@/components/ui/base/segmented-control";
import type { CSSProperties, ReactNode } from "react";
import { Select } from "antd";
import { Lock, Pencil, Shirt } from "lucide-react";

export function AssetWorkspaceHeader<K extends string, F extends string>({
    tabs,
    kind,
    onKind,
    categories,
    category,
    onCategory,
    filters,
    filter,
    onFilter,
    toolbar,
    filterTools,
}: {
    tabs: { id: K; label: string; count: number }[];
    kind: K;
    onKind: (kind: K) => void;
    categories: string[];
    category?: string;
    onCategory: (category?: string) => void;
    filters: { id: F; label: string; count: number }[];
    filter: F;
    onFilter: (filter: F) => void;
    toolbar?: ReactNode;
    filterTools?: ReactNode;
}) {
    return (
        <div className="drama-view-head drama-cast-head">
            <div className="drama-cast-head-row">
                <div className="drama-tabs" role="tablist" aria-label="设定类型">
                    {tabs.map((tab) => (
                        <button key={tab.id} type="button" role="tab" className="drama-tab" aria-selected={kind === tab.id} onClick={() => onKind(tab.id)}>
                            {tab.label}
                            <span className="drama-tab-count">{tab.count}</span>
                        </button>
                    ))}
                </div>
                <div className="drama-cast-toolbar">{toolbar}</div>
            </div>
            <div className="drama-cast-head-filters">
                <Select
                    aria-label="筛选创作分类"
                    showSearch
                    optionFilterProp="label"
                    className="drama-category-filter"
                    allowClear
                    placeholder="全部创作分类"
                    value={category}
                    onChange={onCategory}
                    options={[{ value: "", label: "未分类" }, ...categories.map((value) => ({ value, label: value }))]}
                />
                <div className="drama-filters" role="group" aria-label="参考图状态">
                    {filters.map((item) => (
                        <button key={item.id} type="button" className={`drama-filter${item.id === "failed" && item.count ? " is-alert" : ""}`} aria-pressed={filter === item.id} onClick={() => onFilter(item.id)}>
                            {item.label}
                            <b>{item.count}</b>
                        </button>
                    ))}
                </div>
                {filterTools}
            </div>
        </div>
    );
}

export function ProjectAssetWorkspace({ value, onChange, children }: { value: "library" | "episodes"; onChange: (value: "library" | "episodes") => void; children: ReactNode }) {
    return (
        <section className="drama-assets-workspace" aria-label="项目资产">
            <div className="drama-assets-workspace-head">
                <SegmentedControl<"library" | "episodes">
                    ariaLabel="项目资产视图"
                    value={value}
                    onChange={onChange}
                    options={[
                        { label: "资产库", value: "library" },
                        { label: "按集核查", value: "episodes" },
                    ]}
                />
                <span>人物、环境与道具统一管理，按分镜核对参考配置</span>
            </div>
            {children}
        </section>
    );
}

export function AssetLookSwitcher({ name, looks }: { name: string; looks: { id: string; name: string; selected: boolean; thumbnail?: ReactNode; onSelect: () => void }[] }) {
    return (
        <div className="drama-cast-look-switcher" role="group" aria-label={`${name}的造型`}>
            {looks.map((look) => (
                <button type="button" key={look.id} title={look.name} aria-label={`切换到${look.name}`} aria-pressed={look.selected} onClick={look.onSelect}>
                    {look.thumbnail || <Shirt className="size-4 opacity-40" />}
                </button>
            ))}
        </div>
    );
}

export function AssetCard({
    name,
    category,
    role,
    description,
    selected,
    locked,
    media,
    mediaStyle,
    onSelect,
    children,
    className = "",
    triggerClassName = "",
}: {
    name: string;
    category?: string;
    role?: string;
    description: ReactNode;
    selected: boolean;
    locked?: boolean;
    media: ReactNode;
    mediaStyle?: CSSProperties;
    onSelect: () => void;
    children?: ReactNode;
    className?: string;
    triggerClassName?: string;
}) {
    return (
        <article className={`drama-cast-card ${className}`} aria-current={selected}>
            <button type="button" className={`drama-cast-card-trigger ${triggerClassName}`} aria-label={`编辑${name}`} onClick={onSelect}>
                <div className="drama-cast-card-media" style={mediaStyle}>
                    {media}
                    {locked && (
                        <span className="drama-shot-flags">
                            <span className="drama-flag is-lock">
                                <Lock className="size-3" />
                            </span>
                        </span>
                    )}
                    <span className="drama-cast-card-edit-cue" aria-hidden>
                        <Pencil className="size-3" />
                        编辑
                    </span>
                </div>
                <div className="drama-cast-card-body">
                    <div className="drama-cast-card-title">
                        <strong>{name}</strong>
                        {category ? <span className="drama-category-badge">{category}</span> : role ? <span className="drama-cast-role-tag">{role}</span> : null}
                    </div>
                    <p className="drama-cast-card-desc">{description}</p>
                </div>
            </button>
            {children}
        </article>
    );
}

export function AssetLookList({ count, max, children }: { count: number; max?: number; children: ReactNode }) {
    return (
        <div className="drama-field">
            <div className="drama-field-label">
                <span>造型 · 妆造</span>
                <small>角色本体即基础造型；额外妆造{max === undefined ? `共 ${count} 套` : `最多 ${max} 套（${count}/${max}）`}</small>
            </div>
            <div className="drama-looks">{children}</div>
        </div>
    );
}

export function AssetLookRow({ name, media, detail, actions }: { name: string; media: ReactNode; detail: ReactNode; actions?: ReactNode }) {
    return (
        <div className="drama-look">
            {media}
            <span className="drama-look-body">
                <b className="truncate">{name}</b>
                {detail}
            </span>
            {actions && <span className="drama-look-actions">{actions}</span>}
        </div>
    );
}
