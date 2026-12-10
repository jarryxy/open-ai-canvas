/** 剪映专业版默认草稿目录模板；用户名无法从浏览器读取，需要用户替换。 */
export function defaultJianyingDraftRoot(platform: "windows" | "macos" = /windows/i.test(navigator.userAgent) ? "windows" : "macos") {
    return platform === "windows" ? "C:\\Users\\你的用户名\\AppData\\Local\\JianyingPro\\User Data\\Projects\\com.lveditor.draft" : "/Users/你的用户名/Movies/JianyingPro/User Data/Projects/com.lveditor.draft";
}

/** 即时提示与后端规则同步；服务端仍会重做权威校验。 */
export function jianyingDraftRootProblem(value: string) {
    const root = value.trim();
    if (!root) return "请填写剪映草稿目录";
    if (root.includes("你的用户名")) return "请把路径里的「你的用户名」换成电脑上的实际用户名";
    if ([...root].length > 400 || /[\p{Cc}"]/u.test(root)) return "剪映草稿目录包含无效字符";
    const windows = /^[A-Za-z]:[\\/]/.test(root);
    const unc = root.startsWith("\\\\") || root.startsWith("//");
    if (!windows && !unc && !root.startsWith("/")) return "需要绝对路径，例如 /Users/name/Movies/… 或 C:\\Users\\name\\…";
    const canonical = windows || unc ? root.replaceAll("\\", "/") : root;
    if (windows || unc) {
        const body = windows ? canonical.slice(3) : canonical.slice(2);
        if (/[:*?<>|]/.test(body)) return "Windows 草稿目录包含无效字符";
        const parts = body.replace(/\/+$/, "").split("/");
        if (unc && parts.length < 3) return "请填写共享目录下的草稿文件夹，不能使用共享根目录";
        if (parts.some((part) => !part || /[. ]$/.test(part) || /^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(?:\.|$)/i.test(part))) return "Windows 草稿目录包含无效的文件夹名称";
    }
    if (canonical.split("/").some((part) => part === "." || part === "..")) return "剪映草稿目录不能包含 . 或 .. 路径段";
    const trimmed = canonical.replace(/\/+$/, "");
    if (!trimmed || (windows && trimmed.length <= 2)) return "剪映草稿目录不能是磁盘根目录";
    return "";
}
