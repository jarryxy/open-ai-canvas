import { describe, expect, it } from "bun:test";
import { narrationGenerationSeconds } from "../src/lib/narration/model-duration";

describe("narration model duration", () => {
    it("keeps a 2.7 second shot inside the next supported generation length", () => {
        expect(narrationGenerationSeconds(2700, { values: [10, 5] })).toBe(5);
    });
    it("honors a range and step without producing shorter footage", () => {
        expect(narrationGenerationSeconds(5100, { min: 2, max: 10, step: 2 })).toBe(6);
        expect(narrationGenerationSeconds(4000, { min: 2, max: 10, step: 2 })).toBe(4);
    });
    it("rejects shots beyond model limits and invalid target duration", () => {
        expect(() => narrationGenerationSeconds(11000, { values: [5, 10] })).toThrow();
        expect(() => narrationGenerationSeconds(10100, { min: 2, max: 10, step: 2 })).toThrow();
        expect(() => narrationGenerationSeconds(0)).toThrow();
    });
});
