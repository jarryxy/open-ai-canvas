import { AlertCircle, Check, Loader2 } from "lucide-react";

export function ProductionSegmentStatus({ tone, label, detail }: { tone: string; label: string; detail?: string }) {
    return (
        <span className={`drama-sg-status is-${tone}`} title={detail}>
            {tone === "busy" ? <Loader2 className="size-3 motion-safe:animate-spin" aria-hidden /> : tone === "failed" ? <AlertCircle className="size-3" aria-hidden /> : tone === "ready" ? <Check className="size-3" aria-hidden /> : <i aria-hidden />}
            {label}
        </span>
    );
}
