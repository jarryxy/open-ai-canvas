import { useCallback, useState, type ComponentProps, type ReactNode } from "react";
import { Film, Play } from "lucide-react";
import { Button } from "antd";
import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { StoryboardThumbnail, type ObserveStoryboardCard } from "./storyboard-thumbnail";

export const STORYBOARD_PAGE_SIZE = 24;

export function SegmentNavigation({
    previousDisabled,
    nextDisabled,
    disabled = false,
    onPrevious,
    onNext,
    onClose,
}: {
    previousDisabled: boolean;
    nextDisabled: boolean;
    disabled?: boolean;
    onPrevious: () => void;
    onNext: () => void;
    onClose: () => void;
}) {
    return (
        <>
            <Tooltip title="上一段">
                <Button icon={<ChevronLeft className="size-4" />} aria-label="上一段" disabled={disabled || previousDisabled} onClick={onPrevious} />
            </Tooltip>
            <Tooltip title="下一段">
                <Button icon={<ChevronRight className="size-4" />} aria-label="下一段" disabled={disabled || nextDisabled} onClick={onNext} />
            </Tooltip>
            <Button type="text" icon={<X className="size-4" />} aria-label="关闭" disabled={disabled} onClick={onClose} />
        </>
    );
}

export function storyboardPage<T>(items: T[], focusedPosition: number) {
    const page = Math.floor(Math.max(0, Math.min(items.length - 1, focusedPosition)) / STORYBOARD_PAGE_SIZE);
    const start = page * STORYBOARD_PAGE_SIZE;
    return { page, start, count: Math.ceil(items.length / STORYBOARD_PAGE_SIZE), items: items.slice(start, start + STORYBOARD_PAGE_SIZE) };
}

export function StoryboardPagination({ page, count, onPage }: { page: number; count: number; onPage: (page: number) => void }) {
    if (count <= 1) return null;
    return (
        <nav className="drama-board-pages" aria-label="分镜分页">
            <Button type="text" size="small" icon={<ChevronLeft className="size-3.5" />} aria-label="上一页分镜" disabled={page === 0} onClick={() => onPage(page - 1)} />
            <span aria-live="polite">
                {page + 1} / {count}
            </span>
            <Button type="text" size="small" icon={<ChevronRight className="size-3.5" />} aria-label="下一页分镜" disabled={page + 1 >= count} onClick={() => onPage(page + 1)} />
        </nav>
    );
}

type CardClasses = { head?: string; number: string; title: string; body: string; cover: string; duration: string; play: string; main: string; meta: string; foot?: string };
const defaultClasses: CardClasses = {
    head: "drama-sg-head",
    number: "drama-seg-num",
    title: "drama-sg-title",
    body: "drama-sg-body",
    cover: "drama-sg-cover",
    duration: "drama-sg-cover-dur",
    play: "drama-sg-cover-play",
    main: "drama-sg-main",
    meta: "drama-sg-meta",
    foot: "drama-sg-foot",
};

export function StoryboardCard({
    observeCard,
    article,
    classes = defaultClasses,
    number,
    title,
    leading,
    trailing,
    coverResourceId,
    coverAlt = "",
    openLabel,
    onOpen,
    aspectRatio,
    duration,
    hasVideo,
    meta,
    children,
    footer,
}: {
    observeCard: ObserveStoryboardCard;
    article: ComponentProps<"article"> & { "data-segment"?: number; "data-current"?: boolean; "data-shot-id"?: string };
    classes?: CardClasses;
    number: ReactNode;
    title: string;
    leading?: ReactNode;
    trailing?: ReactNode;
    coverResourceId?: string;
    coverAlt?: string;
    openLabel: string;
    onOpen: () => void;
    aspectRatio: string;
    duration?: string;
    hasVideo: boolean;
    meta: ReactNode;
    children: (thumbnailsVisible: boolean) => ReactNode;
    footer: ReactNode;
}) {
    const [visible, setVisible] = useState(() => typeof IntersectionObserver === "undefined");
    const attach = useCallback((card: HTMLElement | null) => (card ? observeCard(card, setVisible) : undefined), [observeCard]);
    return (
        <article {...article} ref={attach}>
            <header className={classes.head}>
                {leading}
                <span className={classes.number}>{number}</span>
                <button type="button" className={classes.title} title={title} onClick={onOpen}>
                    {title}
                </button>
                {trailing}
            </header>
            <div className={classes.body}>
                <button type="button" className={classes.cover} style={{ aspectRatio: aspectRatio.replace(":", "/") }} onClick={onOpen} aria-label={openLabel}>
                    {coverResourceId ? <StoryboardThumbnail resourceId={coverResourceId} alt={coverAlt} visible={visible} /> : <Film className="size-4" aria-hidden />}
                    {hasVideo && (
                        <>
                            {duration && <span className={classes.duration}>实长 {duration}</span>}
                            <span className={classes.play}>
                                <Play className="size-3" aria-hidden />
                            </span>
                        </>
                    )}
                </button>
                <div className={classes.main}>
                    <div className={classes.meta}>{meta}</div>
                    {children(visible)}
                </div>
            </div>
            <footer className={classes.foot}>{footer}</footer>
        </article>
    );
}
