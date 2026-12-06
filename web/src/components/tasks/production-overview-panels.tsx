import { ArrowRight, Check, CircleAlert, Clock3, MessageSquare, Settings2 } from "lucide-react";
import { useId, type ReactNode } from "react";

export function ProductionParameters({ items, onSettings }: { items: { label: string; value: ReactNode }[]; onSettings: () => void }) {
    const titleId = useId();
    return (
        <section className="drama-overview-section" aria-labelledby={titleId}>
            <div className="drama-overview-section-head">
                <h3 id={titleId}>当前制作参数</h3>
                <button type="button" className="drama-text-action" onClick={onSettings}>
                    <Settings2 className="size-3.5" />
                    制作设置
                </button>
            </div>
            <dl className="drama-overview-parameters">
                {items.map(({ label, value }) => (
                    <div key={label}>
                        <dt>{label}</dt>
                        <dd>{value}</dd>
                    </div>
                ))}
            </dl>
        </section>
    );
}

export type ProductionAttentionItem = { id: string; title: string; detail?: string; error: boolean; onClick: () => void; icon?: ReactNode; action?: ReactNode };
export function ProductionAttention({ items, total, hasFailures, onMore }: { items: ProductionAttentionItem[]; total: number; hasFailures: boolean; onMore: () => void }) {
    const titleId = useId();
    return (
        <section className="drama-overview-section drama-attention" aria-labelledby={titleId}>
            <div className="drama-overview-section-head">
                <h3 id={titleId}>待处理事项</h3>
                {total > 0 && <span className={`drama-overview-count ${hasFailures ? "is-error" : ""}`}>{total}</span>}
            </div>
            {items.length ? (
                <div className="drama-attention-list">
                    {items.map((item) => (
                        <div className={`drama-attention-item is-${item.error ? "error" : "review"}`} key={item.id}>
                            <button type="button" className="drama-attention-main" onClick={item.onClick}>
                                <span className="drama-attention-icon">{item.icon || (item.error ? <CircleAlert className="size-4" /> : <Clock3 className="size-4" />)}</span>
                                <span>
                                    <strong>{item.title}</strong>
                                    <small>{item.detail}</small>
                                </span>
                            </button>
                            {item.action}
                        </div>
                    ))}
                    {total > items.length && (
                        <button type="button" className="drama-overview-more" onClick={onMore}>
                            查看全部 {total} 项
                        </button>
                    )}
                </div>
            ) : (
                <div className="drama-overview-empty">
                    <Check className="size-4" />
                    当前没有待处理事项
                </div>
            )}
        </section>
    );
}

export function ProductionAssistant({ actions }: { actions: { label: string; onClick: () => void }[] }) {
    const titleId = useId();
    return (
        <section className="drama-overview-section drama-live-status" aria-labelledby={titleId}>
            <div className="drama-overview-section-head">
                <h3 id={titleId}>小影制作助手</h3>
                <MessageSquare className="size-4" aria-hidden />
            </div>
            <div className="drama-overview-shortcuts">
                {actions.map(({ label, onClick }) => (
                    <button type="button" key={label} onClick={onClick}>
                        {label}
                        <ArrowRight />
                    </button>
                ))}
            </div>
        </section>
    );
}
