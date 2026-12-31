import { useStore, type StoreApi } from "zustand";
import type { CutRenderProgress } from "@/services/drama-cut-render";
import { ProductionTaskProgress } from "@/components/production/cut-controls";

export function CutTaskProgress({ store, onCancel }: { store: StoreApi<CutRenderProgress | null>; onCancel?: () => void }) {
    const progress = useStore(store);
    return progress ? <ProductionTaskProgress label={progress.label} percent={progress.kind === "determinate" ? progress.percent : undefined} onCancel={onCancel} /> : null;
}
