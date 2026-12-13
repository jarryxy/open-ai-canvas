import { useEffect, useMemo, useState } from "react";
import { App, Dropdown } from "antd";
import { ListFilter } from "lucide-react";
import { scopedLocalStorage, scopedStorageKey } from "@/lib/user-scope";
import { narrationFrames } from "@/lib/narration/segments";
import type { NarrationDetail, NarrationShot } from "@/services/api/narration";

const manual = ["接戏异常", "重复动作", "口型错误", "提前揭露", "动作错时", "道具角度", "多余推拉"] as const;
const checks = ["时长不足", "衔接待核", "动作重复待核"] as const;
type Issue = (typeof manual)[number] | (typeof checks)[number];
type Marks = Record<string, Issue[]>;

function takeKey(shot: NarrationShot) {
    return JSON.stringify([shot.id, shot.resourceId]);
}

function readMarks(key: string): Marks {
    try {
        const saved = JSON.parse(scopedLocalStorage.getItem(key) || "{}");
        if (saved && typeof saved === "object") {
            const marks: Marks = {};
            for (const [id, value] of Object.entries(saved)) {
                if (Array.isArray(value) && value.every((issue) => manual.includes(issue))) marks[id] = value;
            }
            return marks;
        }
    } catch {
        // Storage can be disabled. A write failure is shown at the point of use.
    }
    return {};
}

// Timing and shot descriptions can flag a potential mismatch. Only a viewer
// can verify the performance, including mouth movements and reveal timing.
export function narrationReviewChecks(detail: NarrationDetail, index: number): Issue[] {
    const shot = detail.shots[index];
    const take = detail.videoTakes?.[shot.id]?.find((item) => item.resourceId === shot.resourceId);
    const result: Issue[] = [];
    if (take && take.durationMs > 0 && take.durationMs - (shot.sourceInMs ?? 0) < shot.endMs - shot.startMs) result.push("时长不足");
    const previous = detail.shots[index - 1];
    if ((previous && previous.endMs !== shot.startMs) || ((detail.videoPredecessors?.[shot.id] || shot.continuity === "scene_tail" || shot.continuity === "reframe") && (!previous?.resourceId || previous.assetsStale))) result.push("衔接待核");
    const frames = narrationFrames(shot);
    const before = previous && narrationFrames(previous).at(-1);
    if (frames.some((frame, i) => frame.action.trim() && frame.action.trim() === (i ? frames[i - 1] : before)?.action.trim())) result.push("动作重复待核");
    return result;
}

export function useNarrationReview(detail: NarrationDetail) {
    const { message } = App.useApp();
    const key = "narration-review:" + detail.episode.id;
    const scope = scopedStorageKey(key);
    const [filter, setFilter] = useState<Issue>();
    const [stored, setStored] = useState(() => ({ scope, marks: readMarks(key) }));
    useEffect(() => {
        setFilter(undefined);
        setStored({ scope, marks: readMarks(key) });
    }, [scope, key]);
    const issues = useMemo(() => detail.shots.map((shot, i) => [...narrationReviewChecks(detail, i), ...(stored.scope === scope && shot.resourceId ? (stored.marks[takeKey(shot)] ?? []) : [])]), [detail, stored, scope]);
    function toggle(shot: NarrationShot, issue: Issue) {
        if (!shot.resourceId || stored.scope !== scope || scopedStorageKey(key) !== scope) return;
        const id = takeKey(shot);
        const marks = readMarks(key);
        const list = marks[id] ?? [];
        marks[id] = list.includes(issue) ? list.filter((value) => value !== issue) : [...list, issue];
        if (!marks[id].length) delete marks[id];
        try {
            scopedLocalStorage.setItem(key, JSON.stringify(marks));
            setStored({ scope, marks });
        } catch {
            message.error("本机未能保存审片标记，请检查浏览器存储空间");
        }
    }
    const selector = (
        <Dropdown
            trigger={["click"]}
            menu={{
                selectedKeys: [filter ?? "all"],
                items: [{ key: "all", label: "全部镜头" }, ...[...checks, ...manual].map((issue) => ({ key: issue, label: issue + " · " + issues.filter((row) => row.includes(issue)).length }))],
                onClick: ({ key }) => setFilter(key === "all" ? undefined : (key as Issue)),
            }}
        >
            <button type="button" className="drama-sheet-tool" aria-label="按审片问题筛选">
                <ListFilter size={14} />
                {filter ?? "审片问题"}
            </button>
        </Dropdown>
    );
    return { selector, issues, toggle, clear: () => setFilter(undefined), matches: (index: number) => !filter || issues[index].includes(filter) };
}

export function NarrationStudioReview({ detail, index, issues, onToggle, onSeek }: { detail: NarrationDetail; index: number; issues: Issue[]; onToggle: (shot: NarrationShot, issue: Issue) => void; onSeek: (ms: number) => void }) {
    const shot = detail.shots[index];
    const cues = detail.cues.filter((cue) => cue.startMs < shot.endMs && cue.endMs > shot.startMs);
    const seconds = (ms: number) => (ms / 1000).toFixed(3);
    return (
        <details className="text-xs">
            <summary className="cursor-pointer">审片{issues.length ? " · " + issues.join("、") : " · 核对动作与字幕"}</summary>
            <div className="flex flex-col gap-2 py-2">
                <span>点击字幕定位原素材。以下为段内计划时间，需人工核对画面。</span>
                {cues.map((cue) => {
                    const start = Math.max(0, cue.startMs - shot.startMs);
                    const end = Math.min(shot.endMs, cue.endMs) - shot.startMs;
                    return (
                        <button key={cue.id} type="button" className="text-left hover:underline" onClick={() => onSeek(start + (shot.sourceInMs ?? 0))}>
                            {seconds(start)}–{seconds(end)} 秒 · {cue.text}
                        </button>
                    );
                })}
                <div className="flex flex-wrap gap-1" role="group" aria-label="本机审片标记">
                    {manual.map((issue) => (
                        <button type="button" key={issue} className="drama-filter" aria-pressed={issues.includes(issue)} onClick={() => onToggle(shot, issue)}>
                            {issue}
                        </button>
                    ))}
                </div>
                <span>标记仅保存在本机，随当前视频版本显示。可在片场按问题筛选。</span>
            </div>
        </details>
    );
}
