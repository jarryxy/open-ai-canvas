import { CheckCircle2, Clock3, Loader2, XCircle } from "lucide-react";

export function JobStatusIcon({ status }: { status: string }) {
    if (status === "running" || status === "dispatching") return <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none text-[var(--workspace-accent)]" />;
    if (status === "succeeded") return <CheckCircle2 className="size-3.5 text-[var(--status-success)]" />;
    if (status === "failed" || status === "rejected") return <XCircle className="size-3.5 text-[var(--status-error)]" />;
    if (status === "canceled" || status === "cancelled") return <XCircle className="size-3.5 opacity-35" />;
    return <Clock3 className="size-3.5 opacity-50" />;
}
