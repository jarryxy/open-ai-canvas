import { useState } from "react";
import { Button, Dropdown, Popconfirm } from "antd";
import { Brush, Film, FileDown, FileUp, Inbox, Package, RotateCcw, Settings } from "lucide-react";
import { useNavigate } from "react-router";
import { CliEntryButton } from "@/components/layout/cli-entry-button";
import type { NarrationRetryScope, NarrationWorkbench } from "@/services/api/narration";
import { openNarrationCanvasPath } from "@/services/narration-canvas";
import { useNarrationAgent } from "./use-narration-agent";
import { NarrationModelMenu } from "./narration-settings";

export function NarrationTopbar({
    workbench,
    episodeId,
    view,
    busy,
    onView,
    onOpenFinal,
    onPackage,
    onRetry,
    onChanged,
    onError,
}: {
    workbench: NarrationWorkbench;
    episodeId?: string;
    view: "overview" | "copy" | "assets" | "studio" | "final" | "inbox" | "settings";
    busy: boolean;
    onView: (view: "inbox" | "settings") => void;
    onOpenFinal?: () => void;
    onPackage: (mode: "export" | "import") => void;
    onRetry: (scope: NarrationRetryScope) => Promise<void>;
    onChanged: () => Promise<unknown>;
    onError: (error: unknown) => void;
}) {
    const navigate = useNavigate();
    const [launcherHost, setLauncherHost] = useState<HTMLSpanElement | null>(null);
    const [opening, setOpening] = useState(false);
    const { project, inbox, counts } = workbench;
    useNarrationAgent({ project, episodeId: ["overview", "inbox", "settings"].includes(view) ? undefined : episodeId, view, launcherHost });
    const isFinal = view === "final";
    return (
        <div className="drama-topbar-controls">
            <div className="drama-topbar-actions" role="group" aria-label="制作操作">
                <CliEntryButton />
                {!isFinal && (
                    <button
                        type="button"
                        className={`drama-topbar-icon drama-topbar-command drama-inbox-trigger${counts.failed ? " is-alert" : ""}`}
                        aria-label={`待处理 ${inbox.length} 项`}
                        aria-current={view === "inbox" ? "page" : undefined}
                        onClick={() => onView("inbox")}
                    >
                        <span className="drama-inbox-icon">
                            <Inbox size={16} />
                            {inbox.length > 0 && <span className="drama-inbox-count">{inbox.length > 99 ? "99+" : inbox.length}</span>}
                        </span>
                        <span>待处理</span>
                    </button>
                )}
                <Dropdown
                    trigger={["click"]}
                    placement="bottomRight"
                    menu={{
                        items: [
                            { key: "export", icon: <FileDown size={14} />, label: "一键打包全部资产", onClick: () => onPackage("export") },
                            { key: "import", icon: <FileUp size={14} />, label: "导入资产包", onClick: () => onPackage("import") },
                        ],
                    }}
                >
                    <Button type="text" className="drama-topbar-icon drama-topbar-command" icon={<Package />} aria-label="资产包">
                        资产包
                    </Button>
                </Dropdown>
                {!isFinal && (
                    <>
                        <Button
                            type="text"
                            className="drama-topbar-icon drama-topbar-command"
                            icon={<Brush />}
                            loading={opening}
                            disabled={busy}
                            aria-label="精修画布"
                            title="打开精修画布，投送本集资产与镜头"
                            onClick={async () => {
                                setOpening(true);
                                try {
                                    navigate(await openNarrationCanvasPath(project, episodeId));
                                } catch (error) {
                                    onError(error);
                                } finally {
                                    setOpening(false);
                                }
                            }}
                        >
                            精修
                        </Button>
                        {episodeId && view !== "overview" && onOpenFinal && (
                            <Button type="text" className="drama-topbar-icon drama-topbar-command" icon={<Film />} onClick={onOpenFinal} aria-label="合成">
                                合成
                            </Button>
                        )}
                        {counts.failed > 0 && (
                            <Popconfirm title="重试当前失败项？" description={"只重试当前版本的失败目标，将按所用模型重新计费。"} onConfirm={() => onRetry("all")}>
                                <Button type="text" className="drama-topbar-icon drama-topbar-command" icon={<RotateCcw />} disabled={busy} aria-label="重试失败任务">
                                    重试
                                </Button>
                            </Popconfirm>
                        )}
                    </>
                )}
            </div>
            <div className="drama-topbar-tools" role="group" aria-label="模型与工具">
                <NarrationModelMenu project={project} onChanged={onChanged} disabled={busy} />
                <span className="inline-flex empty:hidden" ref={setLauncherHost} />
                <button className="drama-batch-trigger" type="button" aria-label="批产设置" title="批产设置" aria-current={view === "settings" ? "page" : undefined} onClick={() => onView("settings")}>
                    <Settings size={16} />
                    <strong>批产设置</strong>
                </button>
            </div>
        </div>
    );
}
