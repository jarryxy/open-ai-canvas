import { apiBaseURL } from "@/services/api/request";

// 在同源空白文档中提交表单，保留 POST Origin；附件交由浏览器处理，关闭面板只停止观察。
export function submitArchiveForm(path: string, fields: Array<[string, string]>, onError: (message: string) => void, title: string) {
    const frame = document.createElement("iframe");
    frame.hidden = true;
    frame.title = title;
    frame.onload = () => {
        try {
            const raw = frame.contentDocument?.body?.textContent;
            if (!raw) return;
            let failure: { code?: number; msg?: string };
            try {
                failure = JSON.parse(raw);
            } catch {
                onError("下载收到无法识别的响应，请检查浏览器下载列表后重试");
                frame.remove();
                return;
            }
            onError(failure.code ? failure.msg || "导出失败，请重试" : "没有收到 ZIP 附件，请重新检查后重试");
            frame.remove();
        } catch {
            // 跨域附件响应无法从 iframe 读取；页面不能因此断言下载完成或失败。
        }
    };
    document.body.append(frame);
    const downloadDocument = frame.contentDocument!;
    const referrer = downloadDocument.createElement("meta");
    referrer.name = "referrer";
    referrer.content = "strict-origin";
    downloadDocument.head.append(referrer);
    const form = document.createElement("form");
    form.method = "post";
    form.action = new URL(`${String(apiBaseURL).replace(/\/+$/, "")}${path}`, document.baseURI).href;
    form.hidden = true;
    for (const [name, value] of fields) {
        const input = document.createElement("input");
        input.type = "hidden";
        input.name = name;
        input.value = value;
        form.append(input);
    }
    downloadDocument.body.append(form);
    try {
        form.submit();
    } catch (error) {
        frame.remove();
        throw error;
    } finally {
        form.remove();
    }
    // 关闭弹窗只停止回调，不能移除仍在传输附件的 iframe。
    return {
        stopObserving: () => {
            frame.onload = null;
            frame.onerror = null;
        },
    };
}
