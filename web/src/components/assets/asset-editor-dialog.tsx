import type { ReactNode } from "react";
import { Button } from "antd";
import { Link2, X } from "lucide-react";
import { AppModal } from "@/components/ui/product/app-modal";

export function AssetEditorDialog({ open, name, children, onClose, closeDisabled }: { open: boolean; name: string; children: ReactNode; onClose: () => void; closeDisabled?: boolean }) {
    return (
        <AppModal
            open={open}
            centered
            flush
            closable={false}
            footer={null}
            title={null}
            width="min(960px, calc(100vw - 48px))"
            rootClassName="drama-root drama-cast-modal"
            aria-label={`编辑 ${name}`}
            onCancel={onClose}
            keyboard={!closeDisabled}
            mask={{ closable: !closeDisabled }}
        >
            {children}
        </AppModal>
    );
}

export function AssetEditorLayout({
    name,
    kind,
    linked,
    lock,
    media,
    children,
    footer,
    onClose,
    closeDisabled,
}: {
    name: string;
    kind: string;
    linked?: boolean;
    lock?: ReactNode;
    media: ReactNode;
    children: ReactNode;
    footer: ReactNode;
    onClose: () => void;
    closeDisabled?: boolean;
}) {
    return (
        <div className="drama-cast-modal-shell">
            <header className="drama-cast-modal-head">
                <div className="drama-cast-modal-title">
                    <span className="drama-eyebrow">{kind}设定</span>
                    <h3>{name}</h3>
                    {linked && (
                        <span className="drama-cast-modal-badge">
                            <Link2 className="size-3" />
                            已关联其他作品素材
                        </span>
                    )}
                </div>
                <div className="drama-cast-modal-head-ops">
                    {lock}
                    <Button type="text" icon={<X className="size-4" />} aria-label="关闭设定弹窗" disabled={closeDisabled} onClick={onClose} />
                </div>
            </header>
            <div className="drama-cast-modal-body">
                <div className="drama-cast-modal-media thin-scrollbar">{media}</div>
                <div className="drama-cast-modal-form thin-scrollbar">{children}</div>
            </div>
            <footer className="drama-cast-modal-foot">{footer}</footer>
        </div>
    );
}
