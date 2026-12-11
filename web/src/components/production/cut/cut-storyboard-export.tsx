import { useState, type ReactNode } from "react";
import { Button } from "antd";
import { ChevronRight } from "lucide-react";

export function CutStoryboardExport({ missing, stale, disabled, onStart, onExport, renderDraft }: { missing: number; stale: number; disabled: boolean; onStart?: () => void; onExport: () => void; renderDraft: (onClose: () => void) => ReactNode }) {
    const [draftOpen, setDraftOpen] = useState(false);
    return (
        <details className="cut-original">
            <summary>
                <ChevronRight />
                分镜合成与剪映导出
            </summary>
            <div className="cut-original-body">
                <p>
                    使用本集分镜顺序。
                    {missing > 0 && `跳过 ${missing} 段未就绪视频。`}
                    {stale > 0 && `${stale} 段沿用旧版视频。`}
                </p>
                <div className="cut-actions">
                    {onStart && (
                        <Button size="small" disabled={disabled} onClick={onStart}>
                            从分镜开始剪辑
                        </Button>
                    )}
                    <Button size="small" disabled={disabled} onClick={onExport}>
                        按分镜在本机合成 MP4
                    </Button>
                    <Button size="small" aria-expanded={draftOpen} onClick={() => setDraftOpen(!draftOpen)}>
                        导出剪映草稿
                    </Button>
                </div>
                {draftOpen && renderDraft(() => setDraftOpen(false))}
            </div>
        </details>
    );
}
