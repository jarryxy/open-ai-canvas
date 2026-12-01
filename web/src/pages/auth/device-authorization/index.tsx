import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { Alert, Button, Checkbox, Input } from "antd";
import { ShieldCheck } from "lucide-react";
import { clientScopeLabels, decideDeviceChallenge, getDeviceChallenge, type DeviceChallenge } from "@/services/api/external-auth";

export default function DeviceAuthorizationPage() {
    const [params] = useSearchParams();
    const [code, setCode] = useState(params.get("userCode") ?? "");
    const [challenge, setChallenge] = useState<DeviceChallenge | null>(null);
    const [scopes, setScopes] = useState<string[]>([]);
    const [pending, setPending] = useState(false);
    const [error, setError] = useState("");
    const [done, setDone] = useState<"approved" | "denied" | null>(null);

    const load = async () => {
        setPending(true);
        setError("");
        setChallenge(null);
        try {
            const value = await getDeviceChallenge(code.trim().toUpperCase());
            setChallenge(value);
            setScopes(value.scopes.filter((scope) => scope !== "generation.submit"));
        } catch (err) {
            setError(err instanceof Error ? err.message : "无法读取授权请求");
        } finally {
            setPending(false);
        }
    };
    const decide = async (approve: boolean) => {
        if (!challenge || pending) return;
        setPending(true);
        setError("");
        try {
            await decideDeviceChallenge(challenge, approve, scopes);
            setDone(approve ? "approved" : "denied");
        } catch (err) {
            setError(err instanceof Error ? err.message : "授权操作失败");
        } finally {
            setPending(false);
        }
    };

    return (
        <main className="flex min-h-screen items-center justify-center bg-background p-6 text-foreground">
            <section className="w-full max-w-xl space-y-6 rounded-xl border border-border bg-card p-6 shadow-sm" aria-labelledby="device-auth-title">
                <div className="flex items-center gap-3">
                    <ShieldCheck aria-hidden className="size-6" />
                    <h1 id="device-auth-title" className="text-xl font-semibold">
                        授权影策 CLI
                    </h1>
                </div>
                {error && <Alert type="error" showIcon title={error} />}
                {done ? (
                    <>
                        <Alert type={done === "approved" ? "success" : "info"} showIcon title={done === "approved" ? "授权完成，请返回终端继续" : "已拒绝此次授权"} />
                        <Link className="underline" to="/settings?section=profile">
                            管理已授权客户端
                        </Link>
                    </>
                ) : (
                    <>
                        <p className="text-sm text-muted-foreground">仅确认你刚刚在终端发起的请求。请核对终端显示的授权码与设备名称。</p>
                        <form
                            onSubmit={(event) => {
                                event.preventDefault();
                                void load();
                            }}
                            className="flex items-end gap-3"
                        >
                            <label className="flex-1 space-y-2">
                                <span className="text-sm">授权码</span>
                                <Input
                                    autoComplete="off"
                                    value={code}
                                    maxLength={9}
                                    placeholder="ABCD-1234"
                                    onChange={(event) => {
                                        setCode(event.target.value.toUpperCase());
                                        setChallenge(null);
                                    }}
                                />
                            </label>
                            <Button htmlType="submit" loading={pending} disabled={code.trim().length !== 9}>
                                查询请求
                            </Button>
                        </form>
                        {challenge && (
                            <div className="space-y-4 border-t border-border pt-4">
                                <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
                                    <dt>设备</dt>
                                    <dd>{challenge.deviceLabel}</dd>
                                    <dt>应用</dt>
                                    <dd>{challenge.clientId}</dd>
                                    <dt>空间</dt>
                                    <dd>个人空间</dd>
                                    <dt>对象范围</dt>
                                    <dd>{challenge.resourceSelector.mode === "all_in_space" ? "个人空间内全部画布" : challenge.resourceSelector.canvasIds?.join("、")}</dd>
                                    <dt>请求有效至</dt>
                                    <dd>{new Date(challenge.expiresAt).toLocaleString()}</dd>
                                    <dt>授权期限</dt>
                                    <dd>最长 90 天，可随时撤销</dd>
                                </dl>
                                {challenge.status === "pending" ? (
                                    <>
                                        <fieldset className="space-y-2">
                                            <legend className="mb-2 text-sm font-medium">允许的权限</legend>
                                            {challenge.scopes.map((scope) => (
                                                <label key={scope} className="block">
                                                    <Checkbox checked={scopes.includes(scope)} onChange={(event) => setScopes((current) => (event.target.checked ? [...current, scope] : current.filter((item) => item !== scope)))}>
                                                        {clientScopeLabels[scope] ?? scope}
                                                    </Checkbox>
                                                </label>
                                            ))}
                                        </fieldset>
                                        {scopes.includes("generation.submit") && <Alert type="warning" showIcon title="客户端可在每次提交的预算上限内消耗你的积分。撤销授权不会取消已受理的任务。" />}
                                        <div className="flex justify-end gap-3">
                                            <Button disabled={pending} onClick={() => void decide(false)}>
                                                拒绝
                                            </Button>
                                            <Button type="primary" disabled={scopes.length === 0} loading={pending} onClick={() => void decide(true)}>
                                                确认授权
                                            </Button>
                                        </div>
                                    </>
                                ) : (
                                    <Alert type="info" title="该请求已处理，请返回终端查看状态" />
                                )}
                            </div>
                        )}
                    </>
                )}
            </section>
        </main>
    );
}
