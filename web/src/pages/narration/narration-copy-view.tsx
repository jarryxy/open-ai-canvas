import { ScreenplayScene, ScreenplaySelection, SourceComparisonToggle, SourceComparisonPane } from "@/components/production/script-controls";
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ChangeEvent, type ReactNode } from "react";
import { Button } from "antd";
import { WorkspaceState } from "@/components/layout/workspace-state";
import { ArrowLeft, ArrowDownToLine, BookOpen, Pencil, Quote, Upload } from "lucide-react";

import { narrationFrames, narrationSceneIds } from "@/lib/narration/segments";
import { narrationPromptStatus } from "@/lib/narration/review";
import type { NarrationCue, NarrationDetail, NarrationShot } from "@/services/api/narration";

import { NarrationBatchReview } from "./narration-review-actions";
import "./narration-copy-view.css";

type NarrationCopyViewProps = {
    detail: NarrationDetail;
    busy: boolean;
    replacingDisabled?: boolean;
    onEditShot: (shot: NarrationShot) => boolean | void;
    onReplace: (event: ChangeEvent<HTMLInputElement>) => void;
    onDownload: () => void;
    planningControls: ReactNode;
    editingShotId?: string;
    shotEditor?: ReactNode;
    requestedShot?: string;
    onOpenStudio?: (shot: NarrationShot) => void;
};

function formatTime(milliseconds: number) {
    const value = Math.max(0, Math.round(milliseconds));
    const hours = Math.floor(value / 3_600_000);
    const minutes = Math.floor((value % 3_600_000) / 60_000);
    const seconds = Math.floor((value % 60_000) / 1_000);
    return `${hours ? `${String(hours).padStart(2, "0")}:` : ""}${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}.${String(value % 1_000).padStart(3, "0")}`;
}

function durationLabel(milliseconds: number) {
    return `${(Math.max(0, milliseconds) / 1_000).toFixed(1)} 秒`;
}

// 只移动对照栏自身，避免 scrollIntoView 连带滚动整个制作台。
function scrollWithinPane(pane: HTMLElement | null, target: HTMLElement | undefined) {
    if (!pane || !target) return;
    const top = target.getBoundingClientRect().top - pane.getBoundingClientRect().top + pane.scrollTop;
    pane.scrollTo({ top: Math.max(0, top - 16), behavior: "instant" });
}

export default function NarrationCopyView({ detail, busy, replacingDisabled = busy, onEditShot, onReplace, onDownload, planningControls, editingShotId, shotEditor, requestedShot, onOpenStudio }: NarrationCopyViewProps) {
    const { episode, cues, shots, assets, needsReview } = detail;
    const [sourceOpen, setSourceOpen] = useState(true);
    const [mobileSource, setMobileSource] = useState(false);
    const [selectedShotId, setSelectedShotId] = useState("");
    const [selectedCueId, setSelectedCueId] = useState("");
    const sourcePane = useRef<HTMLDivElement>(null);
    const mainPane = useRef<HTMLDivElement>(null);
    const fileInput = useRef<HTMLInputElement>(null);
    const sourceRows = useRef(new Map<string, HTMLElement>());
    const mainRows = useRef(new Map<string, HTMLElement>());
    const pendingMainTarget = useRef("");
    const cueById = useMemo(() => new Map(cues.map((cue) => [cue.id, cue])), [cues]);
    const [collapsedScenes, setCollapsedScenes] = useState<Set<string>>(new Set());
    const [expandedSegments, setExpandedSegments] = useState<Set<string>>(new Set());
    const [reviewOnly, setReviewOnly] = useState(false);
    const reviewCount = shots.filter((shot) => narrationPromptStatus(shot) === "review").length;
    const selectedShot = shots.find((shot) => shot.id === selectedShotId);
    const selectedCueIds = useMemo(() => new Set(selectedShot && !needsReview ? selectedShot.cueIds : selectedCueId ? [selectedCueId] : []), [selectedShot, selectedCueId, needsReview]);
    const groups = useMemo(() => {
        const sceneById = new Map(assets.filter((asset) => asset.kind === "scene").map((asset) => [asset.id, asset]));
        const result: { key: string; sceneKey: string; name: string; shots: { shot: NarrationShot; position: number; firstFrame: number }[] }[] = [];
        let firstFrame = 1;
        shots.forEach((shot, position) => {
            const scenes = narrationSceneIds(shot, assets)
                .map((id) => sceneById.get(id))
                .filter((asset) => asset !== undefined);
            const sceneKey = scenes
                .map((scene) => scene.id)
                .sort()
                .join("|");
            const previous = result[result.length - 1];
            if (previous && previous.sceneKey === sceneKey) previous.shots.push({ shot, position, firstFrame });
            else result.push({ key: shot.id, sceneKey, name: scenes.map((scene) => scene.name).join(" / ") || "未关联场景", shots: [{ shot, position, firstFrame }] });
            firstFrame += narrationFrames(shot).length;
        });
        return result;
    }, [assets, shots]);
    function needsAttention(s: NarrationShot) {
        return needsReview || narrationPromptStatus(s) === "review" || s.videoStatus === "review" || s.videoStatus === "stale" || (!s.videoStatus && !!s.assetsStale);
    }
    function reveal(shot: NarrationShot) {
        const group = groups.find((g) => g.shots.some((row) => row.shot.id === shot.id));
        if (group)
            setCollapsedScenes((prev) => {
                const next = new Set(prev);
                next.delete(group.key);
                return next;
            });
        setExpandedSegments((prev) => new Set(prev).add(shot.id));
        if (!needsAttention(shot)) setReviewOnly(false);
    }
    const excerpt = cues
        .slice(0, 3)
        .map((cue) => cue.text)
        .join(" ");
    const firstSelectedCueId = cues.find((cue) => selectedCueIds.has(cue.id))?.id;

    useEffect(() => {
        setSelectedShotId("");
        setCollapsedScenes(new Set());
        setExpandedSegments(new Set());
        setReviewOnly(false);
        setSelectedCueId("");
        setMobileSource(false);
        mainPane.current?.scrollTo({ top: 0 });
        sourcePane.current?.scrollTo({ top: 0 });
    }, [episode.id]);

    useEffect(() => {
        const shot = shots.find((s) => s.id === requestedShot);
        if (shot) {
            reveal(shot);
            setSelectedShotId(shot.id);
            pendingMainTarget.current = shot.id;
        }
    }, [requestedShot, episode.id]);
    useEffect(() => {
        if (firstSelectedCueId && (sourceOpen || mobileSource)) scrollWithinPane(sourcePane.current, sourceRows.current.get(firstSelectedCueId));
    }, [firstSelectedCueId, sourceOpen, mobileSource]);

    useLayoutEffect(() => {
        if (pendingMainTarget.current) {
            scrollWithinPane(mainPane.current, mainRows.current.get(pendingMainTarget.current));
            pendingMainTarget.current = "";
        }
    });

    const selectShot = (shot: NarrationShot) => {
        if (!busy && shot.id !== editingShotId && onEditShot(shot) === false) return;
        reveal(shot);
        setSelectedShotId(shot.id);
        setSelectedCueId("");
        if (!needsReview) {
            const firstCue = cues.find((cue) => shot.cueIds.includes(cue.id));
            if (firstCue) scrollWithinPane(sourcePane.current, sourceRows.current.get(firstCue.id));
        }
    };

    const selectCue = (cue: NarrationCue) => {
        const relatedShot = !needsReview ? (selectedShot?.cueIds.includes(cue.id) ? selectedShot : shots.find((shot) => shot.cueIds.includes(cue.id))) : undefined;
        if (relatedShot && !busy && relatedShot.id !== editingShotId && onEditShot(relatedShot) === false) return;
        if (relatedShot) reveal(relatedShot);
        pendingMainTarget.current = relatedShot?.id || cue.id;
        setSelectedShotId(relatedShot?.id || "");
        setSelectedCueId(cue.id);
        if (selectedShotId === (relatedShot?.id || "") && selectedCueId === cue.id) {
            scrollWithinPane(mainPane.current, mainRows.current.get(pendingMainTarget.current));
            pendingMainTarget.current = "";
        }
    };

    return (
        <div className={`drama-scriptv narration-copy-view${sourceOpen ? "" : " is-source-hidden"}${mobileSource ? " is-mobile-source" : ""}`}>
            <input ref={fileInput} type="file" accept=".srt" hidden disabled={replacingDisabled} onChange={onReplace} aria-label="替换本集 SRT 字幕文件" />
            <div ref={mainPane} className="drama-scriptv-main narration-copy-main thin-scrollbar">
                <section className="drama-scriptv-brief">
                    <div className="drama-scriptv-brief-head flex-wrap">
                        <span className="drama-eyebrow">本集文案</span>
                        <span className="drama-scriptv-format">素材：SRT 字幕</span>
                        <div className="narration-copy-brief-actions">
                            <SourceComparisonToggle className="narration-copy-desktop-toggle" open={sourceOpen} onToggle={() => setSourceOpen((open) => !open)} />
                            <Button className="narration-copy-mobile-toggle" size="small" type="text" icon={<BookOpen size={14} />} onClick={() => setMobileSource(true)}>
                                对照原文
                            </Button>
                        </div>
                    </div>
                    <p className="drama-scriptv-synopsis break-words">{excerpt ? `${excerpt.slice(0, 220)}${excerpt.length > 220 || cues.length > 3 ? "…" : ""}` : "本集尚无字幕内容。"}</p>
                    <div className="drama-scriptv-rules">
                        <span>文案摘录</span>
                        <b>
                            {cues.length} 条字幕 · {durationLabel(episode.durationMs)}
                        </b>
                        <span>· {shots.length ? `已规划 ${groups.length} 场 · ${shots.length} 段 · ${shots.reduce((sum, s) => sum + narrationFrames(s).length, 0)} 镜` : "尚未规划分镜"}</span>
                    </div>
                    {!!shots.length && (
                        <button type="button" className="drama-filter" aria-pressed={reviewOnly} onClick={() => setReviewOnly(!reviewOnly)}>
                            仅看待核对
                        </button>
                    )}
                    {reviewCount > 0 && <NarrationBatchReview key={detail.stateHash} detail={detail} count={reviewCount} disabled={busy || replacingDisabled || needsReview} />}
                    {planningControls ? <div className="narration-copy-planning">{planningControls}</div> : null}
                    {detail.warnings.length ? (
                        <div className="narration-copy-warnings" role="status" aria-label="SRT 解析提示">
                            {detail.warnings.map((warning, index) => (
                                <p key={`${index}-${warning}`}>{warning}</p>
                            ))}
                        </div>
                    ) : null}
                </section>

                {shots.length ? (
                    <div className="narration-screenplay">
                        {reviewOnly && !shots.some(needsAttention) && <p>没有待核对的分镜或视频</p>}
                        {groups.map(
                            (group, sceneIndex) =>
                                (!reviewOnly || group.shots.some(({ shot }) => needsAttention(shot))) && (
                                    <ScreenplayScene
                                        key={group.key}
                                        classPrefix="narration-screenplay"
                                        number={sceneIndex + 1}
                                        title={group.name}
                                        detail={
                                            <button
                                                type="button"
                                                aria-expanded={!collapsedScenes.has(group.key)}
                                                onClick={() =>
                                                    setCollapsedScenes((prev) => {
                                                        const next = new Set(prev);
                                                        if (next.has(group.key)) next.delete(group.key);
                                                        else next.add(group.key);
                                                        return next;
                                                    })
                                                }
                                            >
                                                {group.shots.length} 段 · {group.shots.reduce((sum, row) => sum + narrationFrames(row.shot).length, 0)} 镜 · {durationLabel(group.shots.reduce((sum, { shot }) => sum + shot.endMs - shot.startMs, 0))} ·{" "}
                                                {collapsedScenes.has(group.key) ? "展开" : "收起"}
                                            </button>
                                        }
                                    >
                                        {!collapsedScenes.has(group.key) &&
                                            group.shots.map(({ shot, position, firstFrame }) => {
                                                if (reviewOnly && !needsAttention(shot)) return null;
                                                const frames = narrationFrames(shot);
                                                const linkedCues = shot.cueIds.map((id) => cueById.get(id)).filter((cue) => cue !== undefined);
                                                const missingCount = shot.cueIds.length - linkedCues.length;
                                                const sourceLabel = needsReview ? "文案关联待核对" : missingCount ? `${missingCount} 条文案未匹配` : linkedCues.length ? "有原文出处" : "未关联文案";
                                                return (
                                                    <article
                                                        key={shot.id}
                                                        ref={(element) => {
                                                            if (element) mainRows.current.set(shot.id, element);
                                                            else mainRows.current.delete(shot.id);
                                                        }}
                                                        className="narration-screenplay-shot"
                                                        data-current={selectedShotId === shot.id}
                                                    >
                                                        <ScreenplaySelection className="narration-screenplay-select" selected={selectedShotId === shot.id} aria-label={`选择第 ${position + 1} 段，${sourceLabel}`} onSelect={() => selectShot(shot)}>
                                                            <span className="narration-screenplay-index">{String(position + 1).padStart(2, "0")}</span>
                                                            <div className="narration-screenplay-content">
                                                                <div className="narration-screenplay-tags">
                                                                    <span>
                                                                        第 {position + 1} 段 · {frames.length} 镜
                                                                    </span>
                                                                    <span>{{ ready: "提示词已同步", review: "提示词待核对", missing: "缺少提示词" }[narrationPromptStatus(shot)]}</span>
                                                                    {shot.resourceId && <span>{shot.videoStatus === "review" ? "视频待核对" : shot.videoStatus === "stale" || (!shot.videoStatus && shot.assetsStale) ? "旧版视频" : "已采用视频"}</span>}
                                                                    <span>{((shot.endMs - shot.startMs) / 1_000).toFixed(1)}s</span>
                                                                    <span>
                                                                        {formatTime(shot.startMs)} – {formatTime(shot.endMs)}
                                                                    </span>
                                                                    <span className={needsReview || missingCount ? "is-unmatched" : "is-source"}>
                                                                        <Quote size={12} />
                                                                        {sourceLabel}
                                                                    </span>
                                                                </div>
                                                                <p className={`narration-screenplay-action${shot.action ? "" : " is-empty"}`}>
                                                                    {frames[0].action || "尚未填写画面与动作"}
                                                                    {frames.length > 1 ? " …" : ""}
                                                                </p>
                                                                {!needsReview && linkedCues.length ? (
                                                                    <div className="narration-screenplay-line">
                                                                        <b>文案</b>
                                                                        <p>{linkedCues.map((cue) => cue.text).join("\n")}</p>
                                                                    </div>
                                                                ) : null}
                                                            </div>
                                                        </ScreenplaySelection>
                                                        <div className="narration-copy-segment-tools">
                                                            <Button
                                                                size="small"
                                                                type="text"
                                                                disabled={editingShotId === shot.id}
                                                                aria-expanded={editingShotId === shot.id || expandedSegments.has(shot.id)}
                                                                onClick={() =>
                                                                    setExpandedSegments((prev) => {
                                                                        const next = new Set(prev);
                                                                        if (next.has(shot.id)) next.delete(shot.id);
                                                                        else next.add(shot.id);
                                                                        return next;
                                                                    })
                                                                }
                                                            >
                                                                {expandedSegments.has(shot.id) ? "收起镜头" : "查看本段镜头"}
                                                            </Button>
                                                            {onOpenStudio && (
                                                                <Button size="small" type="link" disabled={busy} onClick={() => onOpenStudio(shot)}>
                                                                    前往片场
                                                                </Button>
                                                            )}
                                                        </div>
                                                        {expandedSegments.has(shot.id) && editingShotId !== shot.id && (
                                                            <ol className="narration-copy-frame-list">
                                                                {frames.map((frame, i) => (
                                                                    <li key={frame.id}>
                                                                        <b>段内镜 {i + 1}</b> · 全集第 {firstFrame + i} 镜 · {(frame.startMs - shot.startMs) / 1000}–{(frame.endMs - shot.startMs) / 1000} 秒{frame.shotSize && " · " + frame.shotSize}
                                                                        {frame.camera && " · " + frame.camera}
                                                                        {frame.transition && " · " + frame.transition}
                                                                        <p>{frame.action}</p>
                                                                        {frame.imagePrompt && <p>画面　{frame.imagePrompt}</p>}
                                                                        {frame.movement && <p>运动　{frame.movement}</p>}
                                                                        <p>
                                                                            场景　
                                                                            {narrationSceneIds(frame, assets, narrationSceneIds(shot, assets))
                                                                                .map((id) => assets.find((a) => a.id === id)?.name)
                                                                                .filter(Boolean)
                                                                                .join("、") || "未关联场景"}
                                                                        </p>
                                                                        {frame.assetIds.length > 0 && <p>出镜资产　{frame.assetIds.map((id) => assets.find((a) => a.id === id)?.name || id).join("、")}</p>}
                                                                    </li>
                                                                ))}
                                                            </ol>
                                                        )}
                                                        {editingShotId === shot.id && shotEditor ? (
                                                            <div className="narration-screenplay-editor" onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.stopPropagation()}>
                                                                {shotEditor}
                                                            </div>
                                                        ) : null}
                                                        <Button
                                                            className="narration-screenplay-edit"
                                                            size="small"
                                                            type="text"
                                                            disabled={busy}
                                                            icon={<Pencil size={14} />}
                                                            aria-label={`编辑第 ${position + 1} 段分镜`}
                                                            title="编辑分镜"
                                                            onClick={(event) => {
                                                                event.stopPropagation();
                                                                selectShot(shot);
                                                            }}
                                                            onKeyDown={(event) => event.stopPropagation()}
                                                        />
                                                    </article>
                                                );
                                            })}
                                    </ScreenplayScene>
                                ),
                        )}
                    </div>
                ) : (
                    <section className="narration-screenplay narration-copy-reading" aria-label="本集字幕文案">
                        <div className="narration-copy-reading-head">
                            <strong>字幕文案</strong>
                            <span>规划分镜后，按场景查看画面与动作</span>
                        </div>
                        {cues.map((cue, index) => (
                            <div
                                key={cue.id}
                                ref={(element) => {
                                    if (element) mainRows.current.set(cue.id, element);
                                    else mainRows.current.delete(cue.id);
                                }}
                                className="narration-copy-reading-row"
                                role="button"
                                tabIndex={0}
                                aria-current={selectedCueIds.has(cue.id)}
                                aria-label={`字幕 ${index + 1}，定位原文`}
                                onClick={() => {
                                    setSelectedCueId(cue.id);
                                    scrollWithinPane(sourcePane.current, sourceRows.current.get(cue.id));
                                }}
                                onKeyDown={(event) => {
                                    if (event.key === "Enter" || event.key === " ") {
                                        event.preventDefault();
                                        setSelectedCueId(cue.id);
                                        scrollWithinPane(sourcePane.current, sourceRows.current.get(cue.id));
                                    }
                                }}
                            >
                                <span className="narration-screenplay-index">{String(index + 1).padStart(2, "0")}</span>
                                <div>
                                    <span className="narration-copy-cue-time">
                                        {formatTime(cue.startMs)} – {formatTime(cue.endMs)}
                                    </span>
                                    <p>{cue.text}</p>
                                </div>
                            </div>
                        ))}
                        {!cues.length ? <WorkspaceState compact title="暂无字幕内容" description="请上传有效的 SRT 字幕文件。" /> : null}
                    </section>
                )}
            </div>

            <SourceComparisonPane
                classPrefix="narration-copy-source"
                label="SRT 原文对照"
                bodyRef={sourcePane}
                heading={
                    <div className="narration-copy-source-title">
                        <Button
                            className="narration-copy-mobile-toggle"
                            size="small"
                            type="text"
                            icon={<ArrowLeft size={14} />}
                            onClick={() => {
                                setMobileSource(false);
                                requestAnimationFrame(() => scrollWithinPane(mainPane.current, mainRows.current.get(selectedShotId || selectedCueId)));
                            }}
                        >
                            返回文案
                        </Button>
                        <span className="drama-eyebrow">
                            <BookOpen size={14} />
                            原文对照
                        </span>
                        <div className="narration-copy-source-actions">
                            <Button size="small" type="text" icon={<Upload size={14} />} disabled={replacingDisabled} onClick={() => fileInput.current?.click()}>
                                替换 SRT
                            </Button>
                            <Button size="small" type="text" icon={<ArrowDownToLine size={14} />} onClick={onDownload} aria-label="下载 SRT" title="下载 SRT" />
                        </div>
                    </div>
                }
                navigation={
                    <div className="narration-copy-source-file">
                        <span title={episode.fileName}>{episode.fileName || `${episode.title}.srt`}</span>
                        <span>
                            {cues.length} 条 · {durationLabel(episode.durationMs)}
                        </span>
                    </div>
                }
                footer={
                    <div className="narration-copy-source-foot" aria-live="polite">
                        {needsReview
                            ? "SRT 已替换，镜头与文案的对应关系待核对"
                            : selectedShot
                              ? `第 ${shots.indexOf(selectedShot) + 1} 段 · 已定位 ${cues.filter((cue) => selectedCueIds.has(cue.id)).length} 条字幕`
                              : "点选生成段可查看对应字幕，也可从原文定位生成段"}
                    </div>
                }
            >
                {cues.map((cue, index) => (
                    <button
                        key={cue.id}
                        type="button"
                        ref={(element) => {
                            if (element) sourceRows.current.set(cue.id, element);
                            else sourceRows.current.delete(cue.id);
                        }}
                        className="narration-copy-source-cue"
                        aria-pressed={selectedCueIds.has(cue.id)}
                        onClick={() => selectCue(cue)}
                    >
                        <span className="narration-copy-cue-time">
                            {String(index + 1).padStart(2, "0")} · {formatTime(cue.startMs)} – {formatTime(cue.endMs)}
                        </span>
                        <span className="narration-copy-source-cue-body">{cue.text}</span>
                    </button>
                ))}
                {!cues.length ? <WorkspaceState compact title="暂无字幕内容" description="请上传有效的 SRT 字幕文件。" /> : null}
            </SourceComparisonPane>
        </div>
    );
}
