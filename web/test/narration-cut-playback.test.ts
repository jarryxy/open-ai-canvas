import { expect, test } from "bun:test";
import { resolve } from "node:path";

test("剪辑预览允许部分视频就绪并在缺失镜头暂停", () => {
    const run = Bun.spawnSync([process.execPath, "test", "./test/fixtures/narration-cut-playback.harness.tsx"], { cwd: resolve(import.meta.dir, ".."), timeout: 60000 });
    const output = new TextDecoder().decode(run.stdout) + new TextDecoder().decode(run.stderr);
    expect(run.exitCode, output).toBe(0);
    expect(output).toContain("0 fail");
}, 65000);
