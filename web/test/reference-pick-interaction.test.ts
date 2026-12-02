import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("canvas pick pointer lifecycle", () => {
    const result = Bun.spawnSync([process.execPath, "test", "./test/fixtures/reference-pick-interaction.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 15000 });
    const output = new TextDecoder().decode(result.stdout) + new TextDecoder().decode(result.stderr);
    expect(result.exitCode, output).toBe(0);
});
