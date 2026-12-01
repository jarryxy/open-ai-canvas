import { describe, expect, test } from "bun:test";
import { cliAgentInstruction, cliInstallCommands } from "../src/pages/cli/install-instructions";
import { isGuestWorkspacePath } from "../src/lib/guest-workspace";

describe("CLI installation entry", () => {
    test("uses current origin and identifies the selected Skill", () => {
        const origin = "https://studio.example.com:8443";
        expect(cliInstallCommands(origin).unix).toContain(`${origin}/cli/install.sh`);
        expect(cliAgentInstruction(origin, "drama")).toContain("yingce-drama/SKILL.md");
        expect(cliAgentInstruction(origin, "canvas")).toContain("yingce-canvas/SKILL.md");
        expect(cliAgentInstruction(origin, "canvas")).toContain(`auth login --server '${origin}'`);
    });
    test("refuses shell text, credentials and non-origin URLs", () => {
        for (const origin of ["https://example.com/path", "https://user:pass@example.com", "file:///tmp", "https://example.com/$(id)", "https://example.com?token=secret"]) {
            expect(() => cliInstallCommands(origin)).toThrow();
        }
    });
    test("introduction is public while authorization stays protected", () => {
        expect(isGuestWorkspacePath("/cli")).toBe(true);
        expect(isGuestWorkspacePath("/cli/")).toBe(true);
        expect(isGuestWorkspacePath("/auth/device")).toBe(false);
    });
});
