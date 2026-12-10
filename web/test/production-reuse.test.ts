import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("制作台共用参考图、缩略帧、分集操作和候选改写保持业务边界", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/production-reuse.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 60000);
