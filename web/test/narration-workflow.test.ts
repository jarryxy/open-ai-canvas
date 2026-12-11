import { describe, expect, test } from "bun:test";
import { narrationWorkflow } from "../src/lib/narration/workflow";
import type { NarrationDetail, NarrationSettings } from "../src/services/api/narration";

const detail = { shots: [{ videoPrompt: "推门" }], needsReview: false } as NarrationDetail;
describe("narration workflow actions", () => {
    for (const reviewMode of ["every", "sample", "auto"] as const) {
        for (const mediaMode of ["manual", "auto"] as const) {
            test(`${reviewMode}/${mediaMode}`, () => {
                const settings: NarrationSettings = { reviewMode, mediaMode, models: {}, concurrency: 2 };
                const pending = narrationWorkflow(detail, settings, true);
                expect(pending.review).toBe(reviewMode === "every");
                expect(pending.generate).toBe(reviewMode !== "every" && mediaMode === "manual");
                const approved = narrationWorkflow({ ...detail, approved: true }, settings, true);
                expect(approved.review).toBe(false);
                expect(approved.generate).toBe(mediaMode === "manual");
                expect(narrationWorkflow({ ...detail, approved: true, mediaReleased: true }, settings, true).generate).toBe(false);
            });
        }
    }
    test("sample only on completed first episode, stale SRT blocks actions", () => {
        const settings: NarrationSettings = { reviewMode: "sample", models: {}, concurrency: 2 };
        const footage = { ...detail, shots: [{ ...detail.shots[0], resourceId: "video" }] };
        expect(narrationWorkflow(footage, settings, true).sample).toBe(false);
        const completed = { ...footage, final: { resourceId: "sample", renderHash: "hash", savedAt: "now" } };
        expect(narrationWorkflow({ ...completed, finalStale: true }, settings, true).sample).toBe(false);
        expect(narrationWorkflow(completed, settings, true).sample).toBe(true);
        expect(narrationWorkflow(completed, settings, false).sample).toBe(false);
        expect(narrationWorkflow({ ...completed, sampleApproved: true }, settings, true).sample).toBe(false);
        expect(narrationWorkflow({ ...completed, needsReview: true }, settings, true)).toEqual({ review: false, generate: false, sample: false });
    });
});
