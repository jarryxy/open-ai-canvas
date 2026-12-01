import { http } from "./request";

export type ClientSelector = { mode: "selected" | "all_in_space"; canvasIds?: string[] };
export type DeviceChallenge = {
    userCode: string;
    clientId: string;
    deviceLabel: string;
    scopes: string[];
    resourceSelector: ClientSelector;
    space: string;
    status: string;
    expiresAt: string;
    csrfToken: string;
};
export type ClientGrant = {
    id: string;
    clientId: string;
    deviceLabel: string;
    scopes: string[];
    resourceSelector: ClientSelector;
    expiresAt: string;
    lastUsedAt: string | null;
    revokedAt: string | null;
    createdAt: string;
};
export const getDeviceChallenge = (code: string) => http.get<DeviceChallenge>(`/auth/device-challenges/${encodeURIComponent(code)}`);
export const decideDeviceChallenge = (challenge: DeviceChallenge, approve: boolean, scopes: string[]) =>
    http.post<{ approved: boolean }>(`/auth/device-challenges/${encodeURIComponent(challenge.userCode)}/decision`, { approve, scopes }, { headers: { "X-Canvas-CSRF": challenge.csrfToken } });
export const getClientGrants = (signal?: AbortSignal) => http.get<{ items: ClientGrant[]; csrfToken: string }>("/profile/client-grants", { signal });
export const revokeClientGrant = (id: string, csrfToken: string) => http.delete<{ revoked: boolean }>(`/profile/client-grants/${encodeURIComponent(id)}`, { headers: { "X-Canvas-CSRF": csrfToken } });

export const clientScopeLabels: Record<string, string> = {
    "canvas.read": "读取画布与节点",
    "canvas.write": "创建与修改画布",
    "resource.read": "读取和下载素材",
    "resource.write": "上传和导入素材",
    "generation.submit": "提交付费生成任务",
    "drama.read": "读取短剧作品",
    "drama.write": "修改短剧作品",
};
