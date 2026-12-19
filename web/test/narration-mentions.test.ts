import { expect, test } from "bun:test";
import { narrationMentions, narrationMentionToken } from "../src/lib/narration/mentions";
import { splitMentionText } from "../src/components/canvas/canvas-mention-editable";

const refs = ["continuation", "room", "look"].map((id) => ({ id, storageKey: "resource:" + id }));
const names = { 林晚: "look", 晚晚: "look", "林晚 · 婚服": "look", 客厅: "room", 客厅挂钟: "prop" };

test("引用编辑器保留中文原文、别名和手动令牌，不插入多余空格", () => {
    const body = "林晚回头，晚晚走近@[林晚 · 婚服]。";
    const { matches } = narrationMentions(body, names, refs);
    const parts = splitMentionText(body, [{ id: "look", nodeId: "", kind: "image", label: "参考图3", title: "婚服", active: true, mentionToken: "@[林晚 · 婚服]", inlineMatches: matches }]);
    expect(parts.filter((p) => p.type === "mention")).toHaveLength(3);
    expect(parts.map((p) => (p.type === "mention" ? p.token : p.text)).join("")).toBe(body);
});

test("有声预览只给画面中的引用标图号，保留台词中的人名和场景名", () => {
    const body = '林晚说：“我叫林晚。”指着@[客厅]说：「去@[客厅]。」又说："晚晚。"';
    const { rendered, matches } = narrationMentions(body, names, refs, true);
    expect(rendered).toBe('林晚（参考图3）说：“我叫林晚。”指着客厅（参考图2）说：「去客厅。」又说："晚晚。"');
    expect(matches.map((m) => m.slot)).toEqual([3, 2]);
    expect(narrationMentions(body, names, refs).matches.map((m) => m.slot)).toEqual([3, 3, 2, 2, 3]);
});

test("场景、角色与造型按实发顺序引用，保留缺图的长名称", () => {
    const body = "林晚进入客厅，晚晚看向客厅挂钟。@[林晚 · 婚服]回头。";
    const result = narrationMentions(body, names, refs);
    expect(result.rendered).toBe("林晚（参考图3）进入客厅（参考图2），晚晚（参考图3）看向客厅挂钟。林晚 · 婚服（参考图3）回头。");
    expect(result.matches.map((m) => m.slot)).toEqual([3, 2, 3, undefined, 3]);
    for (const m of result.matches) expect(body.slice(m.offset, m.offset + m.text.length)).toBe(m.text);
    expect(narrationMentionToken(names, "look", "林晚 · 婚服")).toBe("@[林晚 · 婚服]");
});

test("手动绑定按 ID 跟随图号，歧义名称和缺图不冒用其他参考图", () => {
    const ambiguous = { ...names, 林晚: "", "@[婚服]": "look", 婚服: "room" };
    const body = "林晚，@[婚服]，参考图1";
    expect(narrationMentions(body, ambiguous, refs.slice(1)).rendered).toBe("林晚，婚服（参考图2），参考图1");
    expect(narrationMentions(body, ambiguous, refs.slice(0, 2)).rendered).toBe("林晚，婚服，参考图1");
    expect(narrationMentions("林晚（参考图3）", names, refs).rendered).toBe("林晚（参考图3）");
});
