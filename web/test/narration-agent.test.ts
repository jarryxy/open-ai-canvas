import { describe, expect, test } from "bun:test";
import { isAgentPageContext, agentPageContextKey } from "../src/lib/agent-page-context";
import { narrationAgentDestination } from "../src/lib/narration/agent-page";

describe("narration agent page boundary", () => {
    test("keeps narration identity separate and validates shot ownership shape", () => {
        expect(isAgentPageContext({ kind: "narration", projectId: "p", episodeId: "e", view: "copy" })).toBe(true);
        expect(isAgentPageContext({ kind: "narration", projectId: "p", shotId: "s" })).toBe(false);
        expect(isAgentPageContext({ kind: "narration", projectId: "p", view: "script" })).toBe(false);
        expect(agentPageContextKey({ kind: "narration", projectId: "p" })).not.toBe(agentPageContextKey({ kind: "drama", projectId: "p" }));
    });
    test("routes stage and project views correctly without crossing projects", () => {
        const current = { kind: "narration", projectId: "p" };
        expect(narrationAgentDestination(current, { kind: "narration", projectId: "p", view: "inbox" })).toBe("/narration/p?view=inbox");
        expect(narrationAgentDestination(current, { kind: "narration", projectId: "p", view: "settings" })).toBe("/narration/p?view=settings");
        expect(narrationAgentDestination(current, { kind: "narration", projectId: "p", episodeId: "e", view: "copy" })).toBe("/narration/p/episodes/e?stage=copy");
        expect(narrationAgentDestination(current, { kind: "narration", projectId: "other", view: "copy" })).toBeUndefined();
        expect(narrationAgentDestination(current, { kind: "drama", projectId: "p", view: "script" })).toBeUndefined();
        expect(narrationAgentDestination({ kind: "narration", projectId: ".." }, { kind: "narration", projectId: "..", view: "copy" })).toBeUndefined();
    });
});
