import { scopedLocalStorage } from "@/lib/user-scope";

/** 剪映草稿目录是本机路径，只作为当前账号的界面偏好保存在本地。 */
export function readJianyingDraftRoot(key: string) {
    try {
        return scopedLocalStorage.getItem(key) || "";
    } catch {
        return "";
    }
}

export function writeJianyingDraftRoot(key: string, value: string) {
    try {
        scopedLocalStorage.setItem(key, value.trim());
    } catch {
        /* 偏好写入失败不影响本次导出。 */
    }
}
