import { App, Button } from "antd";
import copy from "copy-to-clipboard";
import { ArrowLeft, ArrowUpRight, Check, Clapperboard, Copy, Download, KeyRound, Terminal, Workflow } from "lucide-react";
import { Link, useLocation } from "react-router";
import { cliAgentInstruction, cliInstallCommands } from "./install-instructions";
import "./cli.css";

const cards = [
    { kind: "canvas" as const, title: "全能画布 CLI", icon: Workflow, description: "让 Agent 在画布中组织素材与创作", features: ["创建画布、编辑节点与连接关系", "上传素材，生成图片、视频与音频", "查询任务、断点恢复与结果回写", "报价确认与工作流编排"] },
    { kind: "drama" as const, title: "短剧创作 CLI", icon: Clapperboard, description: "把剧本与制作素材交给 Agent 协作", features: ["创建短剧草稿与读取项目", "编辑角色、章节与分集对象", "暂停制作与导出项目", "配套 Skill 指导分步创作"] },
];

export default function CliPage() {
    const { message } = App.useApp();
    const { state } = useLocation();
    const from = typeof state?.from === "string" && state.from.startsWith("/") && !state.from.startsWith("//") && !state.from.startsWith("/cli") ? state.from : "/";
    const origin = window.location.origin;
    const commands = cliInstallCommands(origin);
    const copyText = async (text: string) => {
        try {
            if (!(await copy(text))) throw new Error("clipboard unavailable");
            void message.success("已复制，粘贴给 Agent 即可开始");
        } catch {
            void message.error("复制失败，请选择下方命令手动复制");
        }
    };
    return (
        <main className="cli-page">
            <Link to={from} className="cli-back">
                <ArrowLeft className="size-4" />
                返回工作台
            </Link>
            <div className="cli-hero">
                <div className="cli-hero-mark">
                    <Terminal aria-hidden />
                </div>
                <p className="cli-eyebrow">影策 CLI + Skill</p>
                <h1>在你的 Agent 里用影策创作</h1>
                <p>将安装指令粘贴给 Codex、Claude Code 等 Agent，从素材到画布接续创作。</p>
            </div>
            <div className="cli-cards">
                {cards.map(({ kind, title, icon: Icon, description, features }) => (
                    <section key={kind} className="cli-card" aria-labelledby={`cli-${kind}`}>
                        <div className="cli-card-heading">
                            <h2 id={`cli-${kind}`}>
                                <Icon className="size-5" />
                                {title}
                            </h2>
                            <Button type="primary" icon={<Copy className="size-4" />} onClick={() => copyText(cliAgentInstruction(origin, kind))}>
                                复制命令给 Agent
                            </Button>
                        </div>
                        <p>{description}</p>
                        <ul>
                            {features.map((feature) => (
                                <li key={feature}>
                                    <Check className="size-4" aria-hidden />
                                    {feature}
                                </li>
                            ))}
                        </ul>
                        <p className="cli-card-note">{kind === "canvas" ? "生成前确认报价与权限，任务结果同步回网页画布。" : "当前支持草稿与对象编辑；付费自动制作尚未开放给 CLI。"}</p>
                        <a href="#cli-guide">
                            使用指南 <ArrowUpRight className="size-3.5" />
                        </a>
                    </section>
                ))}
            </div>
            <section className="cli-install" aria-label="手动安装">
                <details>
                    <summary>查看各系统安装命令</summary>
                    <p>两种创作方式共用一个 yingce 命令，同时安装两份 Skill。安装目录为用户目录，无需管理员权限。</p>
                    {(
                        [
                            ["macOS / Linux", commands.unix],
                            ["Windows PowerShell", commands.powershell],
                            ["Windows CMD", commands.cmd],
                        ] as const
                    ).map(([label, command]) => (
                        <div className="cli-command" key={label}>
                            <div>
                                <strong>{label}</strong>
                                <Button type="text" size="small" icon={<Copy className="size-3.5" />} onClick={() => copyText(command)} aria-label={`复制 ${label} 安装命令`}>
                                    复制
                                </Button>
                            </div>
                            <pre>
                                <code>{command}</code>
                            </pre>
                        </div>
                    ))}
                    <a href="/cli/releases/manifest.json" target="_blank" rel="noreferrer">
                        查看当前发行清单 <ArrowUpRight className="size-3.5" />
                    </a>
                </details>
            </section>
            <section id="cli-guide" className="cli-guide" aria-label="使用指南">
                <div>
                    <Download className="size-5" />
                    <h3>1. 安装</h3>
                    <p>复制指令给 Agent，完成 CLI 与 Skill 安装，并运行 version、doctor 检查环境。</p>
                </div>
                <div>
                    <KeyRound className="size-5" />
                    <h3>2. 授权</h3>
                    <p>
                        运行 auth login，在浏览器登录本站并选择权限。可在<Link to="/settings#authorized-clients-title">已授权客户端</Link>撤销。
                    </p>
                </div>
                <div>
                    <Workflow className="size-5" />
                    <h3>3. 创作</h3>
                    <p>告诉 Agent 要操作的画布或项目。先读取当前服务能力，再上传素材或创建任务。</p>
                </div>
            </section>
            <p className="cli-footer">安装和复制指令不会自动授权，也不会扣费。当前 CLI 面向个人空间。</p>
        </main>
    );
}
