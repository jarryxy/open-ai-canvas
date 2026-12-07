import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("文案解说候选生成独立于保存锁，并保留采用冲突保护", () => {
    const run = Bun.spawnSync([process.execPath, "test", "./test/fixtures/narration-prompt-rewrite.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60_000 });
    expect(run.exitCode, new TextDecoder().decode(run.stdout) + new TextDecoder().decode(run.stderr)).toBe(0);
}, 60_000);
