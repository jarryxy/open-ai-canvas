import { useId, type ReactNode } from "react";
import { ChevronDown, ChevronUp } from "lucide-react";

export function CollapsibleQueue({ open, onOpenChange, summary, children, footer }: { open: boolean; onOpenChange: (open: boolean) => void; summary: ReactNode; children: ReactNode; footer?: ReactNode }) {
    const panelId = useId();
    return (
        <div className="drama-queue">
            <div className="drama-queue-bar">
                {summary}
                <button type="button" className="drama-queue-toggle" aria-expanded={open} aria-controls={panelId} onClick={() => onOpenChange(!open)}>
                    {open ? <ChevronDown className="size-3.5" /> : <ChevronUp className="size-3.5" />}
                    {open ? "收起队列" : "展开队列"}
                </button>
            </div>
            {open ? (
                <div id={panelId} className="drama-queue-panel">
                    {children}
                </div>
            ) : null}
            {footer}
        </div>
    );
}
