import { useId, useState, type ComponentProps, type ReactNode } from "react";
import { ProductionProgressCell } from "@/components/tasks/production-progress-cell";

type ProgressCell = ComponentProps<typeof ProductionProgressCell>;

export function ProductionMetrics({ label, items }: { label: string; items: { label: string; value: ReactNode; detail?: ReactNode }[] }) {
    return (
        <dl className="drama-overview-metrics" aria-label={label}>
            {items.map((item) => (
                <div key={item.label}>
                    <dt>{item.label}</dt>
                    <dd>{item.value}</dd>
                    {item.detail != null && <span>{item.detail}</span>}
                </div>
            ))}
        </dl>
    );
}

export function ProductionEpisodeMap({
    columns,
    rows,
    action,
    empty,
}: {
    columns: { key: string; label: string; icon: ReactNode }[];
    rows: { id: string; number: number; title: string; description: ReactNode; onOpen: () => void; cells: ProgressCell[] }[];
    action?: ReactNode;
    empty: ReactNode;
}) {
    const titleId = useId();
    const [limit, setLimit] = useState(8);
    const visible = rows.slice(0, limit);
    return (
        <section className="drama-overview-section drama-overview-matrix" aria-labelledby={titleId}>
            <div className="drama-overview-section-head">
                <h3 id={titleId}>分集制作地图</h3>
                {action}
            </div>
            {rows.length ? (
                <div className="drama-overview-table" role="table" aria-label="分集制作进度">
                    <div className="drama-overview-table-row is-head" role="row">
                        <span role="columnheader">分集</span>
                        {columns.map((column) => (
                            <span key={column.key} role="columnheader">
                                {column.icon}
                                {column.label}
                            </span>
                        ))}
                    </div>
                    {visible.map((row) => (
                        <div className="drama-overview-table-row" role="row" key={row.id}>
                            <button type="button" className="drama-overview-episode" onClick={row.onOpen}>
                                <span className="drama-overview-episode-number">{String(row.number).padStart(2, "0")}</span>
                                <span className="drama-overview-episode-copy">
                                    <strong>{row.title}</strong>
                                    <small>{row.description}</small>
                                </span>
                            </button>
                            {row.cells.map((cell, index) => (
                                <ProductionProgressCell key={columns[index].key} {...cell} />
                            ))}
                        </div>
                    ))}
                </div>
            ) : (
                empty
            )}
            {visible.length < rows.length && (
                <button type="button" className="drama-overview-more" onClick={() => setLimit((count) => count + 20)}>
                    展开更多分集 · 已显示 {visible.length}/{rows.length}
                </button>
            )}
        </section>
    );
}

export function ProductionProjectInfo({ name, children }: { name: string; children: ReactNode }) {
    return (
        <details className="drama-overview-info">
            <summary>作品信息</summary>
            <div className="drama-overview-info-content">
                <strong>{name}</strong>
                {children}
            </div>
        </details>
    );
}
