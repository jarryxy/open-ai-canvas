import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("片场批量目标、快照保护和单段核对", () => {
    const run = Bun.spawnSync([process.execPath, "test", "./test/fixtures/narration-review-ui.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60_000 });
    expect(run.exitCode, new TextDecoder().decode(run.stdout) + new TextDecoder().decode(run.stderr)).toBe(0);
}, 60_000);
