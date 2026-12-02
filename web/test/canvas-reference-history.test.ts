import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("reference history and keyboard integration", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/canvas-reference-history.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 15000 });
    expect(result.exitCode, new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr)).toBe(0);
});
