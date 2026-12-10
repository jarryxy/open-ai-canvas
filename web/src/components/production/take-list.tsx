import type { ReactNode } from "react";
import { History } from "lucide-react";
import { formatRelativeTime } from "@/lib/relative-time";

export type ProductionTake = { id: string; version: number; current: boolean; source: string; sourceLabel: string; createdAt: string; meta?: ReactNode; thumbnail?: ReactNode };

export function ProductionTakeList<T extends ProductionTake>({
    takes,
    limit = 6,
    previewTakeId,
    onPreview,
    previewLabel,
    renderAction,
    empty,
}: {
    takes: T[];
    limit?: number;
    previewTakeId?: string;
    onPreview?: (take: T) => void;
    previewLabel?: (take: T) => string;
    renderAction?: (take: T) => ReactNode;
    empty?: ReactNode;
}) {
    if (!takes.length) return empty ?? null;
    return (
        <section className="drama-takes" aria-label="版本记录">
            <div className="drama-takes-head">
                <History className="size-3.5" aria-hidden />
                <span>版本记录</span>
                <small>{takes.length}</small>
            </div>
            <ol className="drama-takes-list">
                {takes.slice(0, limit).map((take) => {
                    const previewing = previewTakeId === take.id && !take.current;
                    const body = (
                        <>
                            {take.thumbnail && <span className="drama-take-thumb">{take.thumbnail}</span>}
                            <b>V{take.version}</b>
                            <span className={`drama-take-source is-${take.source}`}>{take.sourceLabel}</span>
                            {take.meta && <span className="drama-take-meta">{take.meta}</span>}
                            <time dateTime={take.createdAt}>{formatRelativeTime(take.createdAt)}</time>
                        </>
                    );
                    return (
                        <li key={take.id} className={take.current ? "is-current" : previewing ? "is-preview" : undefined}>
                            {onPreview ? (
                                <button
                                    type="button"
                                    className="drama-take-preview"
                                    aria-pressed={previewTakeId === take.id}
                                    aria-label={previewLabel?.(take) ?? (take.current ? `预览当前版本 V${take.version}` : `预览 V${take.version}，不切换当前版本`)}
                                    onClick={() => onPreview(take)}
                                >
                                    {body}
                                </button>
                            ) : (
                                body
                            )}
                            {take.current ? <em>当前</em> : previewing ? <em>预览中</em> : null}
                            {renderAction?.(take)}
                        </li>
                    );
                })}
            </ol>
            {takes.length > limit && <p className="drama-takes-more">另有 {takes.length - limit} 个更早的版本</p>}
        </section>
    );
}
