export function readNarrationVideo(file: File) {
    if (!file.type.startsWith("video/")) return Promise.reject(new Error("请选择视频文件"));
    return new Promise<{ durationMs: number; width: number; height: number }>((resolve, reject) => {
        const video = document.createElement("video");
        const url = URL.createObjectURL(file);
        const cleanup = () => {
            clearTimeout(timer);
            video.onloadedmetadata = null;
            video.onerror = null;
            video.removeAttribute("src");
            video.load();
            URL.revokeObjectURL(url);
        };
        const fail = () => {
            cleanup();
            reject(new Error("无法读取视频时长，请选择浏览器支持的视频文件"));
        };
        const timer = window.setTimeout(fail, 15000);
        video.preload = "metadata";
        video.onloadedmetadata = () => {
            const metadata = { durationMs: Math.round(video.duration * 1000), width: video.videoWidth, height: video.videoHeight };
            if (!Number.isFinite(metadata.durationMs) || metadata.durationMs <= 0) {
                fail();
                return;
            }
            if (metadata.width <= 0 || metadata.height <= 0) {
                cleanup();
                reject(new Error("文件没有可用的视频画面，请选择包含视频轨的文件"));
                return;
            }
            cleanup();
            resolve(metadata);
        };
        video.onerror = fail;
        video.src = url;
    });
}
