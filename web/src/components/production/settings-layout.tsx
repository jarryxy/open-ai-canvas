import { useState, type ReactNode } from "react";
import { Clapperboard, Cpu, SlidersHorizontal, UsersRound } from "lucide-react";

const sections = [
    { id: "workflow", label: "流程与配额", Icon: SlidersHorizontal },
    { id: "storyboard", label: "分镜与剧本", Icon: Clapperboard },
    { id: "models", label: "模型与步骤", Icon: Cpu },
    { id: "assets", label: "参考图方案", Icon: UsersRound },
] as const;
type SectionId = (typeof sections)[number]["id"];

export function SettingsTitle({ title, detail, icon }: { title: string; detail?: string; icon?: ReactNode }) {
    return (
        <div className="drama-settings-title">
            <h3>
                {icon}
                {title}
            </h3>
            {detail ? <span>{detail}</span> : null}
        </div>
    );
}

export function ProductionSettingsLayout({
    idPrefix,
    storyboardLabel,
    summary,
    summaryDetail,
    panels,
}: {
    idPrefix: string;
    storyboardLabel?: string;
    summary: { label: string; value: string }[];
    summaryDetail?: string;
    panels: Record<SectionId, ReactNode>;
}) {
    const [active, setActive] = useState<SectionId>("workflow");
    return (
        <div className="drama-cfg">
            <aside className="drama-cfg-nav" aria-label="设置分组">
                <div className="drama-cfg-tablist" role="tablist" aria-label="设置分组" aria-orientation="vertical">
                    {sections.map(({ id, label, Icon }) => (
                        <button key={id} id={`${idPrefix}-tab-${id}`} type="button" role="tab" aria-selected={active === id} aria-controls={`${idPrefix}-panel-${id}`} className="drama-cfg-anchor" onClick={() => setActive(id)}>
                            <Icon className="size-4" />
                            <span>{id === "storyboard" && storyboardLabel ? storyboardLabel : label}</span>
                        </button>
                    ))}
                </div>
                <section className="drama-cfg-card drama-cfg-summary">
                    <SettingsTitle title="作品信息" detail={summaryDetail} />
                    <dl className="drama-cfg-kv">
                        {summary.map(({ label, value }) => (
                            <div key={label}>
                                <dt>{label}</dt>
                                <dd title={value}>{value || "—"}</dd>
                            </div>
                        ))}
                    </dl>
                </section>
            </aside>
            <div className="drama-cfg-main">
                {sections.map(({ id }) => (
                    <div key={id} id={`${idPrefix}-panel-${id}`} role="tabpanel" aria-labelledby={`${idPrefix}-tab-${id}`} hidden={active !== id} className="drama-cfg-panel">
                        {panels[id]}
                    </div>
                ))}
            </div>
        </div>
    );
}
