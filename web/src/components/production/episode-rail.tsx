import type { ReactNode } from "react";
import { Dropdown } from "antd";
import { Link } from "react-router";
import { ArrowDownToLine, ArrowUpToLine, Clapperboard, FilePenLine, MoreHorizontal, Pencil, Plus, Search, Trash2, X } from "lucide-react";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";

type EpisodeAction = { label?: string; run: () => void; disabled?: boolean };

export function EpisodeRailHeader<K extends string>({
    query,
    onQuery,
    onSearchSubmit,
    searchLabel,
    filters,
    filter,
    onFilter,
    filtersLabel,
    addLabel,
    addTitle,
    addDisabled,
    onAdd,
    children,
}: {
    query: string;
    onQuery: (query: string) => void;
    onSearchSubmit: () => void;
    searchLabel: string;
    filters: { key: K; label: string; count: number | string; alert?: boolean }[];
    filter: K;
    onFilter: (filter: K) => void;
    filtersLabel: string;
    addLabel: string;
    addTitle: string;
    addDisabled?: boolean;
    onAdd: () => void;
    children?: ReactNode;
}) {
    return (
        <div className="drama-rail-head">
            <div className="flex min-w-0 items-center gap-2">
                <label className="drama-search min-w-0 flex-1">
                    <Search className="size-3.5 shrink-0 opacity-40" />
                    <input
                        value={query}
                        onChange={(event) => onQuery(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === "Enter") onSearchSubmit();
                        }}
                        placeholder="集号或标题"
                        aria-label={searchLabel}
                    />
                    {query ? (
                        <button type="button" onClick={() => onQuery("")} aria-label="清空搜索">
                            <X className="size-3.5 opacity-40" />
                        </button>
                    ) : null}
                </label>
                <Tooltip title={addTitle}>
                    <button type="button" className="drama-title-edit !h-8 !w-8" aria-label={addLabel} disabled={addDisabled} onClick={onAdd}>
                        <Plus className="size-4" />
                    </button>
                </Tooltip>
                {children}
            </div>
            <div className="drama-filters" role="group" aria-label={filtersLabel}>
                {filters.map((item) => (
                    <button key={item.key} type="button" className={`drama-filter ${item.alert ? "is-alert" : ""}`} aria-pressed={filter === item.key} onClick={() => onFilter(item.key)}>
                        {item.label}
                        <b>{item.count}</b>
                    </button>
                ))}
            </div>
        </div>
    );
}

export function EpisodeRailSelection({
    number,
    total,
    title,
    tone,
    current,
    status,
    progress,
    to,
    onSelect,
}: {
    number: number;
    total: number;
    title: string;
    tone: string;
    current: boolean;
    status: ReactNode;
    progress: ReactNode;
    to?: string;
    onSelect?: () => void;
}) {
    const content = (
        <>
            <span className="drama-ep-num">{String(number).padStart(total >= 100 ? 3 : 2, "0")}</span>
            <span className="min-w-0">
                <span className="drama-ep-title block" title={title}>
                    {title}
                </span>
                <span className="drama-ep-meta">
                    <span>{status}</span>
                    {progress}
                </span>
            </span>
        </>
    );
    return to ? (
        <Link className={`drama-ep is-${tone}`} aria-current={current} to={to} onClick={onSelect}>
            {content}
        </Link>
    ) : (
        <button type="button" className={`drama-ep is-${tone}`} aria-current={current} onClick={onSelect}>
            {content}
        </button>
    );
}

export function EpisodeRailActions({
    number,
    rename,
    storyboard,
    prompts,
    insertBefore,
    insertAfter,
    remove,
    disabled,
    showDeleteButton = false,
}: {
    number: number;
    rename?: EpisodeAction;
    storyboard?: EpisodeAction;
    prompts?: EpisodeAction;
    insertBefore?: EpisodeAction;
    insertAfter?: EpisodeAction;
    remove?: EpisodeAction;
    disabled?: boolean;
    showDeleteButton?: boolean;
}) {
    const actions = [
        { key: "rename", action: rename, label: "修改名称", icon: <Pencil className="size-3.5" /> },
        { key: "storyboard", action: storyboard, label: "重做分镜及视频提示词", icon: <Clapperboard className="size-3.5" /> },
        { key: "prompts", action: prompts, label: "仅重写本集视频提示词", icon: <FilePenLine className="size-3.5" /> },
        { key: "before", action: insertBefore, label: "在前面插入一集", icon: <ArrowUpToLine className="size-3.5" /> },
        { key: "after", action: insertAfter, label: "在后面插入一集", icon: <ArrowDownToLine className="size-3.5" /> },
    ];
    const items = actions.filter(({ action }) => action).map(({ key, action, label, icon }) => ({ key, label: action?.label ?? label, icon, disabled: disabled || action!.disabled, onClick: action!.run }));
    const menu = [
        ...items,
        ...(remove ? [...(items.length ? [{ type: "divider" as const }] : []), { key: "delete", label: "删除本集", danger: true, icon: <Trash2 className="size-3.5" />, disabled: disabled || remove.disabled, onClick: remove.run }] : []),
    ];
    if (!menu.length) return null;
    return (
        <div className="drama-ep-actions">
            {rename ? (
                <button type="button" className="drama-ep-more" aria-label={`修改第 ${number} 集名称`} title="修改名称" disabled={disabled || rename.disabled} onClick={rename.run}>
                    <Pencil className="size-3.5" />
                </button>
            ) : null}
            <Dropdown trigger={["click"]} placement="bottomRight" menu={{ items: menu }}>
                <button type="button" className="drama-ep-more" aria-label={`第 ${number} 集更多操作`} disabled={disabled}>
                    <MoreHorizontal className="size-4" />
                </button>
            </Dropdown>
            {remove && showDeleteButton ? (
                <button type="button" className="drama-ep-more is-delete" aria-label={`删除第 ${number} 集`} title="删除本集" disabled={disabled || remove.disabled} onClick={remove.run}>
                    <Trash2 className="size-3.5" />
                </button>
            ) : null}
        </div>
    );
}
