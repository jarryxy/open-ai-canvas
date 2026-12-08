import { getResourceAccess, resolveResourceAccessURL } from "./api/resources";

// 浏览器处理必须按分发协议选择地址和凭据，不能带登录态跟随展示地址跳转到 CDN。
export async function readNarrationMedia(resourceId: string, signal: AbortSignal, range?: string): Promise<Response> {
    signal.throwIfAborted();
    const access = await getResourceAccess(`resource:${resourceId}`, "browser-process");
    signal.throwIfAborted();
    const signed = access.url.includes("/public/resources/");
    const credentials = !signed && (access.delivery === "platform-local" || access.delivery === "platform-proxy") ? "include" : "omit";
    try {
        const response = await fetch(resolveResourceAccessURL(access.url), {
            credentials,
            mode: "cors",
            cache: credentials === "include" ? "no-store" : "default",
            signal,
            ...(range ? { headers: { Range: range } } : {}),
        });
        if (!response.ok) {
            await response.body?.cancel();
            throw new Error(`媒体读取失败（${response.status}）`);
        }
        return response;
    } catch (cause) {
        signal.throwIfAborted();
        if (cause instanceof TypeError) throw new Error("无法读取媒体，请检查资源存储的网络连接与跨域访问设置", { cause });
        throw cause;
    }
}
