import type { ReactNode } from "react";
import { Button, Input } from "antd";
import { AlertCircle, ArrowUpRight, Check, ChevronDown, Clapperboard, Search, ZoomIn } from "lucide-react";

export function AssetAuditEpisodes({ episodes, selected, onSelect }: { episodes: { id: string; number: number; title: string; detail?: string }[]; selected?: string; onSelect: (id: string) => void }) {
    return (
        <nav className="drama-audit-episodes thin-scrollbar" aria-label="选择核查的集">
            {episodes.map((episode) => (
                <button type="button" key={episode.id} className="drama-audit-episode" aria-pressed={episode.id === selected} onClick={() => onSelect(episode.id)}>
                    <span>第 {episode.number} 集</span>
                    <strong>{episode.title}</strong>
                    <small>
                        {episode.detail && `${episode.detail} · `}
                        {episode.id === selected ? "当前核查" : "点击查看"}
                    </small>
                </button>
            ))}
        </nav>
    );
}

export function AssetAuditFilters<K extends string>({
    search,
    onSearch,
    kinds,
    kind,
    onKind,
    issuesOnly,
    onIssuesOnly,
}: {
    search: string;
    onSearch: (search: string) => void;
    kinds: { id: K; label: string; count: number }[];
    kind: K;
    onKind: (kind: K) => void;
    issuesOnly: boolean;
    onIssuesOnly: (value: boolean) => void;
}) {
    return (
        <div className="drama-audit-toolbar">
            <Input aria-label="搜索本集资产" placeholder="搜索本集资产" prefix={<Search className="size-4" />} value={search} allowClear onChange={(event) => onSearch(event.target.value)} />
            <div className="drama-audit-filters" role="group" aria-label="资产类型">
                {kinds.map((item) => (
                    <button type="button" key={item.id} aria-pressed={kind === item.id} onClick={() => onKind(item.id)}>
                        {item.label}
                        <span>{item.count}</span>
                    </button>
                ))}
            </div>
            <Button aria-pressed={issuesOnly} icon={<AlertCircle className="size-4" />} onClick={() => onIssuesOnly(!issuesOnly)}>
                只看待核查
            </Button>
        </div>
    );
}

export function AssetAuditCard({
    name,
    kind,
    kindLabel,
    kindIcon,
    media,
    onPreview,
    onOpen,
    reference,
    issue,
    readyLabel,
    detail,
}: {
    name: string;
    kind: string;
    kindLabel: string;
    kindIcon?: ReactNode;
    media: ReactNode;
    onPreview?: () => void;
    onOpen?: () => void;
    reference?: string;
    issue?: string;
    readyLabel: string;
    detail?: string;
}) {
    return (
        <article className="drama-audit-asset">
            <button type="button" className="drama-audit-asset-media" disabled={!onPreview} aria-label={`预览${name}`} onClick={onPreview}>
                {media}
                {onPreview && <ZoomIn className="drama-audit-zoom size-4" aria-hidden />}
            </button>
            <div className="drama-audit-asset-body">
                <div className="drama-audit-asset-title">
                    <strong title={name}>{name}</strong>
                    {onOpen && <Button type="text" size="small" icon={<ArrowUpRight className="size-3.5" />} aria-label={`打开${name}的资产设定`} onClick={onOpen} />}
                </div>
                <span className="drama-audit-asset-meta">
                    <span className="drama-asset-kind" data-asset-kind={kind}>
                        {kindIcon}
                        {kindLabel}
                    </span>
                    {reference && <span>{reference}</span>}
                </span>
                <span className={`drama-audit-asset-state ${issue ? "has-issue" : ""}`}>
                    {issue ? <AlertCircle className="size-3.5" /> : <Check className="size-3.5" />}
                    {issue || readyLabel}
                </span>
                {detail && <small>{detail}</small>}
            </div>
        </article>
    );
}

export function AssetAuditSegment({ number, title, description, onOpen, assets, shots, shotCount }: { number: number; title: string; description: ReactNode; onOpen: () => void; assets: ReactNode[]; shots?: ReactNode; shotCount: number }) {
    return (
        <section className="drama-audit-segment" aria-label={`第 ${number} 段资产配置`}>
            <header className="drama-audit-segment-head">
                <span className="drama-audit-segment-index">{String(number).padStart(2, "0")}</span>
                <div className="drama-audit-segment-heading">
                    <h3>{title}</h3>
                    <span>{description}</span>
                </div>
                <Button icon={<ArrowUpRight className="size-4" />} onClick={onOpen}>
                    进入剧情段
                </Button>
            </header>
            {assets.length ? <div className="drama-audit-assets">{assets}</div> : <p className="drama-audit-note">本段尚未配置资产或参考图，可进入剧情段补充。</p>}
            {shotCount > 0 && (
                <details className="drama-audit-shot-details">
                    <summary>
                        <Clapperboard className="size-4" />
                        查看 {shotCount} 个镜头的资产配置
                        <ChevronDown className="size-4" />
                    </summary>
                    {shots}
                </details>
            )}
        </section>
    );
}
