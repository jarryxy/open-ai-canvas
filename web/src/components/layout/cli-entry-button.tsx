import type { CSSProperties } from "react";
import { Terminal } from "lucide-react";
import { Link, useLocation } from "react-router";

export function CliEntryButton({ className = "", style }: { className?: string; style?: CSSProperties }) {
    const location = useLocation();
    return (
        <Link
            to="/cli"
            state={{ from: location.pathname + location.search }}
            className={`inline-flex shrink-0 items-center justify-center gap-1.5 rounded-lg px-2 py-2 text-xs font-medium hover:opacity-75 focus-visible:outline focus-visible:outline-2 ${className}`}
            style={style}
            aria-label="CLI 安装与使用"
            data-canvas-no-zoom
        >
            <Terminal className="size-4" aria-hidden />
            CLI
        </Link>
    );
}
