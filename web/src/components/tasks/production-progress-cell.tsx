import { Check, CircleAlert, Clock3, Loader2 } from "lucide-react";
import { progressFillStyle } from "@/lib/progress-fill";

export type ProductionProgressState = "done" | "active" | "todo" | "error" | "attention";

export function ProductionProgressCell({ state, label, progress, ariaLabel, onClick, disabled }: { state: ProductionProgressState; label: string; progress?: number; ariaLabel: string; onClick: () => void; disabled?: boolean }) {
    return (
        <button type="button" className={`drama-overview-cell is-${state}`} aria-label={ariaLabel} disabled={disabled} onClick={onClick}>
            {progress !== undefined ? (
                <span className="drama-overview-progress-track drama-overview-cell-meter" aria-hidden>
                    <span style={progressFillStyle(progress)} />
                </span>
            ) : state === "active" ? (
                <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" />
            ) : state === "done" ? (
                <Check className="size-3.5" />
            ) : state === "error" ? (
                <CircleAlert className="size-3.5" />
            ) : state === "attention" ? (
                <Clock3 className="size-3.5" />
            ) : null}
            <span>{label}</span>
        </button>
    );
}
