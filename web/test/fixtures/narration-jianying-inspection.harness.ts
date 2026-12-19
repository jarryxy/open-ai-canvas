import { afterAll, expect, test, spyOn, mock } from "bun:test";
import { Window } from "happy-dom";
const dom = new Window({ url: "http://localhost/narration" });
Object.defineProperty(globalThis, "document", { configurable: true, value: dom.document });
const { downloadNarrationJianying } = await import("../../src/services/narration-jianying-download");
afterAll(() => {
    mock.restore();
    return dom.happyDOM.abort();
});

test("原生表单提交预检指纹，关闭观察不移除下载，错误信封可读", () => {
    let fields: Record<string, string> = {};
    let action = "";
    let policy = "";
    spyOn(dom.HTMLFormElement.prototype, "submit").mockImplementation(function (this: HTMLFormElement) {
        fields = Object.fromEntries([...this.querySelectorAll<HTMLInputElement>("input")].map((input) => [input.name, input.value]));
        action = this.action;
        policy = this.ownerDocument.querySelector<HTMLMetaElement>('meta[name="referrer"]')!.content;
    });
    const failed = mock(() => {});
    const sourceVolumes = { shot: { resourceId: "video", volume: 0.45 } };
    const download = downloadNarrationJianying("episode", { draftRoot: "/Users/editor/Drafts", mode: "rough", captions: true, revision: "checked", allowIncomplete: true, allowStale: true, sourceVolumes }, failed);
    expect(action).toContain("/narration/episodes/episode/jianying-draft");
    expect(action).not.toContain("Drafts");
    expect(fields).toEqual({ draftRoot: "/Users/editor/Drafts", mode: "rough", captions: "1", revision: "checked", allowIncomplete: "1", allowStale: "1", sourceVolumes: JSON.stringify(sourceVolumes) });
    expect(policy).toBe("strict-origin");
    const frame = dom.document.querySelector("iframe")!;
    download.stopObserving();
    expect(frame.isConnected).toBe(true);
    expect(frame.onload).toBeNull();
    downloadNarrationJianying("episode", { draftRoot: "/Users/editor/Drafts", captions: false, revision: "old", allowIncomplete: false, allowStale: false }, failed);
    const errorFrame = dom.document.querySelectorAll("iframe")[1];
    errorFrame.contentDocument!.body.textContent = JSON.stringify({ code: 409, msg: "导出清单已变化" });
    errorFrame.dispatchEvent(new dom.Event("load"));
    expect(failed).toHaveBeenCalledWith("导出清单已变化");
    expect(errorFrame.isConnected).toBe(false);
});
