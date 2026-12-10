import { useState } from "react";
import { SegmentedControl } from "@/components/ui/base/segmented-control";

type BoardLayout = "pipeline" | "grid";
export function useBoardLayout(key: string) {
    const [layout, setLayout] = useState<BoardLayout>(() => (localStorage.getItem(key) === "grid" ? "grid" : "pipeline"));
    const change = (next: BoardLayout) => {
        setLayout(next);
        localStorage.setItem(key, next);
    };
    return [layout, change] as const;
}

export function BoardLayoutControl({ value, onChange }: { value: BoardLayout; onChange: (value: BoardLayout) => void }) {
    return (
        <SegmentedControl<BoardLayout>
            size="sm"
            ariaLabel="片场视图"
            value={value}
            onChange={onChange}
            options={[
                { value: "pipeline", label: "流水线" },
                { value: "grid", label: "卡片网格" },
            ]}
        />
    );
}
export function PipelineTableHead({ scriptLabel = "动作与对白" }: { scriptLabel?: string }) {
    return (
        <div className="drama-sheet-head">
            <span>镜号 / 时长</span>
            <span>视频预览</span>
            <span>参考资产</span>
            <span>视频提示词</span>
            <span>{scriptLabel}</span>
            <span>操作</span>
        </div>
    );
}

export function previewBoxStyle(aspectRatio: string) {
    const [w, h] = aspectRatio.split(":").map(Number);
    const portrait = w > 0 && h > 0 && h > w;
    const square = w > 0 && h > 0 && w === h;
    return {
        aspectRatio: w && h ? `${w} / ${h}` : "9 / 16",
        width: portrait ? "50px" : square ? "64px" : "96px",
    };
}
