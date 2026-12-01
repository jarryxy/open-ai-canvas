import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Skeleton } from "antd";
import { clientScopeLabels, getClientGrants, revokeClientGrant } from "@/services/api/external-auth";
import { useUserStore } from "@/stores/use-user-store";

export function AuthorizedClientsPane() {
    const userId = useUserStore((state) => state.user?.id);
    const queryClient = useQueryClient();
    const queryKey = ["authorized-clients", userId];
    const query = useQuery({ queryKey, queryFn: ({ signal }) => getClientGrants(signal), enabled: !!userId });
    const [pending, setPending] = useState("");
    const [error, setError] = useState("");
    const revoke = async (id: string) => {
        if (!query.data || pending) return;
        setPending(id);
        setError("");
        try {
            await revokeClientGrant(id, query.data.csrfToken);
            await queryClient.invalidateQueries({ queryKey });
        } catch (err) {
            setError(err instanceof Error ? err.message : "撤销失败");
        } finally {
            setPending("");
        }
    };
    return (
        <section className="settings-section mt-6 space-y-4" aria-labelledby="authorized-clients-title">
            <h2 id="authorized-clients-title" className="text-base font-semibold">
                已授权客户端
            </h2>
            {query.isPending && <Skeleton active paragraph={{ rows: 2 }} />}
            {(error || query.error) && <Alert type="error" showIcon title={error || query.error?.message} />}
            {query.data?.items.length === 0 && <p className="text-sm text-muted-foreground">尚未授权 CLI 客户端。</p>}
            {query.data?.items.map((item) => (
                <article key={item.id} className="flex flex-wrap items-start justify-between gap-4 rounded-lg border border-border p-4">
                    <div className="min-w-0 space-y-2">
                        <h3 className="font-medium">{item.deviceLabel}</h3>
                        <p className="text-sm text-muted-foreground">{item.scopes.map((scope) => clientScopeLabels[scope] ?? scope).join("、")}</p>
                        <p className="text-sm text-muted-foreground">
                            {item.resourceSelector.mode === "all_in_space" ? "个人空间全部画布" : `指定 ${item.resourceSelector.canvasIds?.length ?? 0} 个画布`} · 到期 {new Date(item.expiresAt).toLocaleDateString()}
                        </p>
                        <p className="text-xs text-muted-foreground">最近使用：{item.lastUsedAt ? new Date(item.lastUsedAt).toLocaleString() : "尚未使用"}</p>
                    </div>
                    {item.revokedAt ? (
                        <span className="text-sm text-muted-foreground">已撤销</span>
                    ) : (
                        <Button danger loading={pending === item.id} disabled={!!pending} onClick={() => void revoke(item.id)}>
                            撤销授权
                        </Button>
                    )}
                </article>
            ))}
        </section>
    );
}
