// 节点提示词面板的参考素材区：已连接参考的缩略图货架、自动 @ 引用工具与拖拽排序。

import { Dropdown, Popover } from "antd";
import { AtSign, FileText, ImageIcon, Link2, LocateFixed, Replace, Music2, Pencil, Plus, SlidersHorizontal, UserRound, Video, X } from "lucide-react";
import { CANVAS_REFERENCE_DRAG } from "@/lib/canvas/reference-drag";
import type { ReferencePickSource } from "@/lib/canvas/reference-drag";
import { type CanvasResourceReference } from "@/lib/canvas/canvas-resource-references";
import { useRef, useState } from "react";
import { usePopoverAnchorAlign } from "@/hooks/use-popover-anchor-align";
import { CanvasNodeType } from "@/types/canvas";
import type { CanvasTheme } from "./canvas-node-prompt-panel";

export function ReferenceToolsPopover({
    canAutoMention,
    autoLinkEnabled,
    onAutoMention,
    onAutoLinkEnabledChange,
    accent,
    compact,
}: {
    canAutoMention: boolean;
    autoLinkEnabled: boolean;
    onAutoMention: () => void;
    onAutoLinkEnabledChange: (enabled: boolean) => void;
    accent: string;
    compact: boolean;
}) {
    const [open, setOpen] = useState(false);
    const popoverRef = usePopoverAnchorAlign(open);
    return (
        <Popover
            ref={popoverRef}
            open={open}
            onOpenChange={setOpen}
            trigger="click"
            placement="topRight"
            rootClassName="canvas-reference-tools-popover"
            arrow={false}
            align={{ offset: [0, -8] }}
            styles={{ root: { width: "min(280px, calc(100vw - 24px))" }, container: { width: "100%" }, content: { width: "100%", padding: 12 } }}
            content={
                <div className="space-y-2">
                    <div>
                        <div className="text-sm font-medium leading-5">智能引用</div>
                        <div className="mt-0.5 text-xs leading-4 text-black/50 dark:text-white/50">输入素材序号或名称后按 Tab，可快速引用</div>
                    </div>
                    <div className="flex min-h-6 items-center justify-between gap-3">
                        <div className="flex items-center gap-2 text-sm">
                            <Link2 className="size-3.5" />
                            AutoLink
                        </div>
                        <button
                            type="button"
                            role="switch"
                            aria-checked={autoLinkEnabled}
                            aria-label={autoLinkEnabled ? "关闭 AutoLink" : "开启 AutoLink"}
                            className="canvas-reference-autolink-switch relative inline-flex h-5 w-9 items-center rounded-full border transition-colors"
                            style={{ background: autoLinkEnabled ? `${accent}14` : "transparent", borderColor: autoLinkEnabled ? accent : "color-mix(in srgb, currentColor 22%, transparent)", color: accent }}
                            onClick={() => onAutoLinkEnabledChange(!autoLinkEnabled)}
                        >
                            <span className={`size-3.5 rounded-full shadow-sm transition-transform ${autoLinkEnabled ? "translate-x-[18px]" : "translate-x-0.5"}`} style={{ background: autoLinkEnabled ? accent : "currentColor" }} />
                        </button>
                    </div>
                    <button
                        type="button"
                        className="canvas-reference-tools-mention-button flex h-7 w-full items-center justify-center gap-2 rounded-md border px-2 text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-45"
                        style={{ borderColor: accent, color: accent, background: "transparent" }}
                        disabled={!canAutoMention}
                        onClick={onAutoMention}
                    >
                        <AtSign className="size-3.5" />
                        一键引用全文
                    </button>
                </div>
            }
        >
            <button type="button" className={`canvas-node-composer-settings-trigger canvas-node-composer-reference-tools-trigger inline-flex shrink-0 items-center gap-1 ${compact ? "is-compact" : ""}`} aria-label="打开智能引用" title="智能引用">
                <SlidersHorizontal className="size-3.5" />
                {!compact ? <span>引用</span> : null}
            </button>
        </Popover>
    );
}

export function referenceShelfHeading(references: CanvasResourceReference[]) {
    const label = references.every((reference) => reference.kind === "image" || reference.kind === "character") ? "参考图" : "参考素材";
    return `${label} · ${references.length}`;
}

export function ConnectedReferenceShelf({
    targetNodeId,
    references,
    theme,
    onInsert,
    onPrepareInsert,
    onPick,
    onChoose,
    onLocate,
    canLocate,
    readOnly = false,
    onRemove,
    onReorder,
    onReplaceReference,
    onReplaceReferenceFiles,
}: {
    targetNodeId?: string;
    references: CanvasResourceReference[];
    theme: CanvasTheme;
    onInsert: (reference: CanvasResourceReference) => void;
    onPrepareInsert?: () => void;
    onPick?: () => void;
    onChoose?: (source: ReferencePickSource, old?: CanvasResourceReference) => void;
    onLocate?: (reference: CanvasResourceReference) => void;
    canLocate?: (reference: CanvasResourceReference) => boolean;
    readOnly?: boolean;
    onRemove?: (reference: CanvasResourceReference) => void;
    onReorder?: (orderedNodeIds: string[]) => void;
    onReplaceReference?: (oldReference: CanvasResourceReference, sourceNodeId: string) => void;
    onReplaceReferenceFiles?: (oldReference: CanvasResourceReference, files: File[]) => void;
}) {
    const suppressClick = useRef(false);
    const activeReferences = references.filter((item) => item.active && item.kind !== "skill" && item.kind !== "tool");
    const [imagePreview, setImagePreview] = useState<CanvasResourceReference | null>(null);
    const [draggedReferenceId, setDraggedReferenceId] = useState<string | null>(null);
    const [dropTargetReferenceId, setDropTargetReferenceId] = useState<string | null>(null);
    const [dropAfter, setDropAfter] = useState(false);
    const [replacementMenuId, setReplacementMenuId] = useState<string | null>(null);
    if (!activeReferences.length && !onPick && !onChoose) return null;
    const menu = (old?: CanvasResourceReference) => ({
        items: [...(old ? [{ key: "heading", label: "替换参考图片", disabled: true }] : []), { key: "upload", label: "上传参考内容" }, { key: "asset", label: "从资产库添加" }, { key: "canvas", label: "从画布选择" }],
        onClick: ({ key }: { key: string }) => {
            setImagePreview(null);
            setReplacementMenuId(null);
            onChoose?.(key as ReferencePickSource, old);
        },
    });

    const moveReference = (sourceId: string, targetId: string, after?: boolean) => {
        if (!onReorder || sourceId === targetId) return;
        const sourceIndex = activeReferences.findIndex((reference) => reference.nodeId === sourceId);
        const targetIndex = activeReferences.findIndex((reference) => reference.nodeId === targetId);
        if (sourceIndex < 0 || targetIndex < 0) return;
        const ordered = [...activeReferences];
        const [moved] = ordered.splice(sourceIndex, 1);
        const insertionIndex = after === undefined ? targetIndex : targetIndex - (sourceIndex < targetIndex ? 1 : 0) + (after ? 1 : 0);
        ordered.splice(insertionIndex, 0, moved);
        onReorder(ordered.map((reference) => reference.nodeId));
    };

    const moveReferenceByOffset = (sourceId: string, offset: -1 | 1) => {
        const sourceIndex = activeReferences.findIndex((reference) => reference.nodeId === sourceId);
        const target = activeReferences[sourceIndex + offset];
        if (!target) return;
        moveReference(sourceId, target.nodeId);
    };

    return (
        <>
            <div className="canvas-node-composer-references" role="group" aria-label="已连接素材">
                <div className="canvas-node-composer-references-track thin-scrollbar">
                    {activeReferences.map((reference, index) => {
                        const canPreview = Boolean(reference.previewUrl) && (reference.kind === "image" || reference.kind === "character" || reference.kind === "video");
                        const isDropTarget = dropTargetReferenceId === reference.id;
                        return (
                            <span
                                key={reference.id}
                                className="canvas-node-reference-chip relative"
                                data-reference-chip="true"
                                data-reference-id={reference.id}
                                data-reference-node-id={reference.nodeId}
                                data-reference-label={reference.label}
                                data-reference-title={reference.title || reference.label}
                                data-target-node-id={targetNodeId}
                                data-dragging={draggedReferenceId === reference.nodeId || undefined}
                                data-drop-target={isDropTarget ? "true" : undefined}
                                style={
                                    isDropTarget && draggedReferenceId
                                        ? { borderInlineStart: !dropAfter ? "var(--stroke-2) solid var(--control-focus-ring)" : undefined, borderInlineEnd: dropAfter ? "var(--stroke-2) solid var(--control-focus-ring)" : undefined }
                                        : undefined
                                }
                                onMouseDown={(event) => {
                                    if (!(event.target as Element).closest(".canvas-node-reference-remove")) onPrepareInsert?.();
                                }}
                                onPointerDown={(event) => event.stopPropagation()}
                                onDragOver={(event) => {
                                    if (draggedReferenceId) {
                                        if (!onReorder || readOnly) return;
                                        event.stopPropagation();
                                        setDropTargetReferenceId(reference.id);
                                        const targetBounds = event.currentTarget.getBoundingClientRect();
                                        setDropAfter(event.clientX > targetBounds.left + targetBounds.width / 2);
                                        const track = event.currentTarget.parentElement;
                                        if (track) {
                                            const rect = track.getBoundingClientRect();
                                            if (event.clientX < rect.left + 30) track.scrollLeft -= 18;
                                            else if (event.clientX > rect.right - 30) track.scrollLeft += 18;
                                        }
                                        event.preventDefault();
                                        event.dataTransfer.dropEffect = "move";
                                        return;
                                    }
                                    const hasImageNode = event.dataTransfer.types.includes("application/x-canvas-image-node-id");
                                    const hasFiles = event.dataTransfer.types.includes("Files");
                                    if (hasImageNode || hasFiles) {
                                        event.preventDefault();
                                        event.stopPropagation();
                                        event.dataTransfer.dropEffect = "copy";
                                        if (dropTargetReferenceId !== reference.id) {
                                            setDropTargetReferenceId(reference.id);
                                        }
                                    }
                                }}
                                onDragLeave={(event) => {
                                    if (!event.currentTarget.contains(event.relatedTarget as Node)) {
                                        if (dropTargetReferenceId === reference.id) {
                                            setDropTargetReferenceId(null);
                                        }
                                    }
                                }}
                                onDrop={(event) => {
                                    if (readOnly) return;
                                    if (dropTargetReferenceId === reference.id) {
                                        setDropTargetReferenceId(null);
                                    }
                                    if (draggedReferenceId) {
                                        event.preventDefault();
                                        event.stopPropagation();
                                        const sourceId = draggedReferenceId || event.dataTransfer.getData("text/plain");
                                        setDraggedReferenceId(null);
                                        const bounds = event.currentTarget.getBoundingClientRect();
                                        moveReference(sourceId, reference.nodeId, event.clientX > bounds.left + bounds.width / 2);
                                        return;
                                    }
                                    const sourceNodeId = event.dataTransfer.getData("application/x-canvas-image-node-id");
                                    if (sourceNodeId && sourceNodeId !== reference.nodeId && onReplaceReference) {
                                        event.preventDefault();
                                        event.stopPropagation();
                                        onReplaceReference(reference, sourceNodeId);
                                        return;
                                    }
                                    const files = Array.from(event.dataTransfer.files).filter((f) => f.type.startsWith("image/"));
                                    if (files.length && onReplaceReferenceFiles) {
                                        event.preventDefault();
                                        event.stopPropagation();
                                        onReplaceReferenceFiles(reference, files);
                                        return;
                                    }
                                }}
                            >
                                <span className="canvas-node-reference-order" aria-hidden>
                                    {index + 1}
                                </span>
                                <Popover
                                    open={(imagePreview?.id === reference.id || replacementMenuId === reference.id) && !draggedReferenceId}
                                    onOpenChange={(open) => setImagePreview(open && canPreview ? reference : null)}
                                    trigger="hover"
                                    mouseEnterDelay={0.25}
                                    mouseLeaveDelay={0.2}
                                    placement="topLeft"
                                    arrow={false}
                                    content={
                                        <div className="relative" data-canvas-no-zoom onPointerDown={(event) => event.stopPropagation()}>
                                            <img draggable={false} src={reference.previewUrl} alt={reference.title} className="max-h-72 max-w-64 rounded-md object-contain" />
                                            <div className="absolute bottom-1 right-1 flex gap-1">
                                                {canLocate?.(reference) && (
                                                    <button
                                                        type="button"
                                                        className="rounded bg-[var(--background)] p-2 shadow"
                                                        title="定位"
                                                        aria-label="定位引用节点"
                                                        onClick={() => {
                                                            setImagePreview(null);
                                                            onLocate?.(reference);
                                                        }}
                                                    >
                                                        <LocateFixed className="size-4" />
                                                    </button>
                                                )}
                                                {onChoose && !readOnly && (
                                                    <Dropdown menu={menu(reference)} trigger={["click"]} onOpenChange={(open) => setReplacementMenuId(open ? reference.id : null)}>
                                                        <button type="button" className="rounded bg-[var(--background)] p-2 shadow" title="替换参考图片" aria-label="替换参考图片">
                                                            <Replace className="size-4" />
                                                        </button>
                                                    </Dropdown>
                                                )}
                                            </div>
                                        </div>
                                    }
                                >
                                    <button
                                        type="button"
                                        className="canvas-node-reference-preview"
                                        disabled={readOnly}
                                        style={{ background: theme.toolbar.itemHover, color: theme.node.text, outlineColor: theme.node.activeStroke, cursor: "grab" }}
                                        aria-label={`插入 @${reference.label}；拖动排序`}
                                        draggable={!readOnly}
                                        onDragStart={(event) => {
                                            event.stopPropagation();
                                            suppressClick.current = true;
                                            setImagePreview(null);
                                            setDraggedReferenceId(reference.nodeId);
                                            event.dataTransfer.effectAllowed = "copyMove";
                                            event.dataTransfer.setData(CANVAS_REFERENCE_DRAG, JSON.stringify({ targetNodeId, referenceId: reference.id }));
                                        }}
                                        onDragEnd={() => {
                                            setDraggedReferenceId(null);
                                            setDropTargetReferenceId(null);
                                            setTimeout(() => {
                                                suppressClick.current = false;
                                            }, 0);
                                        }}
                                        onClick={() => {
                                            if (!suppressClick.current) onInsert(reference);
                                        }}
                                        onKeyDown={(event) => {
                                            if (event.altKey && (event.key === "ArrowLeft" || event.key === "ArrowRight")) {
                                                event.preventDefault();
                                                moveReferenceByOffset(reference.nodeId, event.key === "ArrowLeft" ? -1 : 1);
                                            }
                                        }}
                                    >
                                        <ReferenceThumbnail reference={reference} />
                                    </button>
                                </Popover>
                                <button
                                    type="button"
                                    className="canvas-node-reference-label"
                                    aria-label={`插入 @${reference.label}`}
                                    title={`插入 @${reference.label}`}
                                    disabled={readOnly}
                                    onClick={() => {
                                        if (!suppressClick.current) onInsert(reference);
                                    }}
                                >
                                    <span className="opacity-55">@</span>
                                    <span className="truncate">{reference.displayLabel || reference.title || reference.label}</span>
                                </button>
                                {onRemove && !readOnly ? (
                                    <button
                                        type="button"
                                        className="canvas-node-reference-remove"
                                        style={{ background: theme.toolbar.panel, borderColor: theme.node.stroke, color: theme.node.text }}
                                        title="移除参考并删除连接"
                                        aria-label={`移除参考 ${reference.label}`}
                                        onClick={(event) => {
                                            event.stopPropagation();
                                            onRemove(reference);
                                        }}
                                        onPointerDown={(event) => event.stopPropagation()}
                                    >
                                        <X className="size-3" />
                                    </button>
                                ) : null}
                            </span>
                        );
                    })}
                    {!readOnly && onChoose ? (
                        <Dropdown menu={menu()} trigger={["click"]}>
                            <button type="button" className="canvas-node-reference-add" aria-label="添加参考图片" onMouseDown={(event) => event.preventDefault()}>
                                <Plus aria-hidden />
                            </button>
                        </Dropdown>
                    ) : !readOnly && onPick ? (
                        <button type="button" className="canvas-node-reference-add" aria-label="添加参考素材" onMouseDown={(event) => event.preventDefault()} onClick={onPick}>
                            <Plus aria-hidden />
                        </button>
                    ) : null}
                </div>
            </div>
        </>
    );
}

export function ReferenceThumbnail({ reference }: { reference: CanvasResourceReference }) {
    if (reference.kind === "image" && reference.previewUrl) return <img draggable={false} src={reference.previewUrl} alt="" className="size-full object-cover" />;
    if (reference.kind === "video" && reference.previewUrl) return <img draggable={false} src={reference.previewUrl} alt="" className="size-full bg-black object-cover" loading="lazy" decoding="async" />;
    if (reference.kind === "character" && reference.previewUrl) return <img draggable={false} src={reference.previewUrl} alt="" className="size-full bg-black/5 object-contain" />;

    const Icon = reference.sourceType === CanvasNodeType.Drawing ? Pencil : reference.kind === "character" ? UserRound : reference.kind === "audio" ? Music2 : reference.kind === "video" ? Video : reference.kind === "image" ? ImageIcon : FileText;
    return (
        <span className="grid size-full place-items-center bg-black/10 text-current dark:bg-white/10">
            <Icon className="size-3.5 opacity-75" />
        </span>
    );
}
