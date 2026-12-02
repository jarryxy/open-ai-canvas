import { describe, expect, test } from "bun:test";
import { cliAgentInstruction, cliInstallCommands } from "../src/pages/cli/install-instructions";
import { isGuestWorkspacePath } from "../src/lib/guest-workspace";

describe("CLI installation entry", () => {
    test("copies unified installation instructions for the current origin", () => {
        const origin = "https://studio.example.com:8443";
        expect(cliInstallCommands(origin).unix).toContain(`${origin}/cli/install.sh`);
        const instruction = cliAgentInstruction(origin);
        for (const command of Object.values(cliInstallCommands(origin))) expect(instruction).toContain(command);
        expect(instruction).toEndWith("安装后请阅读 Skill，引导我完成可用性验证、登录和授权。");
        expect(instruction).not.toContain("--scopes");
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
