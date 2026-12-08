import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("文案解说剪映预检与打包", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/narration-jianying-inspection.harness.ts"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 60000);

test("文案解说剪映面板交互", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/narration-jianying-panel.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 60000);
