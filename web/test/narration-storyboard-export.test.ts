import { expect, test } from "bun:test";
import { narrationStoryboardSettings } from "../src/lib/narration/storyboard-export";
import { narrationEditClips, validateNarrationEdits } from "../src/lib/narration/cut-editor";
import type { NarrationClip } from "../src/lib/narration/cut";

test("分镜导出采用源顺序、取用起点和 SRT 时间，不携带当前剪辑", () => {
    const sources: NarrationClip[] = [
        { id: "a", title: "镜头 1", url: "url-a", resourceId: "video-a", startMs: 0, endMs: 1500, sourceInMs: 800, sourceDurationMs: 5000 },
        { id: "b", title: "镜头 2", url: "url-b", resourceId: "video-b", startMs: 1500, endMs: 4000, sourceDurationMs: 5000 },
    ];
    const cut = narrationStoryboardSettings(sources, false);
    const clips = narrationEditClips(sources, cut);
    expect(clips.map((clip) => [clip.resourceId, clip.startMs, clip.endMs, clip.sourceInMs])).toEqual([
        ["video-a", 0, 1500, 800],
        ["video-b", 1500, 4000, 0],
    ]);
    expect(cut.captions).toBe(false);
    expect(cut.audioResourceId).toBeUndefined();
    expect(cut.audioTracks).toBeUndefined();
    expect(cut.overlay).toBeUndefined();
    expect(() => validateNarrationEdits(clips, 4000, true)).not.toThrow();
    clips[0].sourceInMs = 0;
    expect(sources[0].sourceInMs).toBe(800);
});

test("缺段不可通过分镜导出压缩 SRT 时间", () => {
    const sources: NarrationClip[] = [{ id: "missing", title: "缺失镜头", url: "", startMs: 0, endMs: 2000 }];
    const clips = narrationEditClips(sources, narrationStoryboardSettings(sources));
    expect(() => validateNarrationEdits(clips, 2000, true)).toThrow("可用视频");
    expect(clips[0].endMs).toBe(2000);
});
