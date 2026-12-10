import type { ReactNode } from "react";
import { Button } from "antd";
import { AppModal } from "@/components/ui/product/app-modal";

export function BatchSettingsSection({ title, children }: { title: string; children: ReactNode }) {
    return (
        <section className="drama-batch-section">
            <h3>{title}</h3>
            {children}
        </section>
    );
}

export function BatchSettingsRow({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
    return (
        <div className="drama-batch-row">
            <div className="drama-batch-row-text">
                <span>{label}</span>
                {hint && <small>{hint}</small>}
            </div>
            {children}
        </div>
    );
}

export function BatchSettingsDialog({ children, pending, saveDisabled, onClose, onAdvanced, onSave }: { children: ReactNode; pending: boolean; saveDisabled?: boolean; onClose: () => void; onAdvanced: () => void; onSave: () => void }) {
    return (
        <AppModal
            open
            onCancel={pending ? undefined : onClose}
            title="批产设置"
            centered
            width={520}
            rootClassName="drama-root drama-batch-modal"
            footer={
                <div className="drama-batch-footer">
                    <Button disabled={pending} onClick={onAdvanced}>
                        完整制作设置
                    </Button>
                    <div className="drama-batch-footer-actions">
                        <Button disabled={pending} onClick={onClose}>
                            取消
                        </Button>
                        <Button type="primary" disabled={saveDisabled} loading={pending} onClick={onSave}>
                            保存设置
                        </Button>
                    </div>
                </div>
            }
        >
            <div className="drama-batch-options">{children}</div>
        </AppModal>
    );
}
