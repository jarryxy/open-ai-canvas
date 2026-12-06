import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("制作队列真实组件展开、筛选、详情及收起状态回归", () => {
    const run = Bun.spawnSync([process.execPath, "test", "./test/fixtures/production-queue.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60_000 });
    const output = new TextDecoder().decode(run.stdout) + new TextDecoder().decode(run.stderr);
    expect(run.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 65_000);
