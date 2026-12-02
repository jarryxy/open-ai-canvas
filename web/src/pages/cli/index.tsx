import { App, Button } from "antd";
import copy from "copy-to-clipboard";
import { Check, Copy, Terminal } from "lucide-react";
import Cursor from "@lobehub/icons/es/Cursor/components/Mono";
import Grok from "@lobehub/icons/es/Grok/components/Mono";
import Kimi from "@lobehub/icons/es/Kimi/components/Mono";
import DeepSeek from "@lobehub/icons/es/DeepSeek/components/Color";
import { BrandLogo } from "@/components/brand/brand-logo";
import { cliAgentInstruction } from "./install-instructions";
import "./cli.css";

const featureGroups = [
    ["创建画布，编辑节点与连接关系", "上传素材，复用图片、视频与音频", "查询模型，确认报价后提交生成"],
    ["查询任务进度，恢复中断操作", "下载生成结果，检查画布回写", "创建短剧草稿，编辑角色与分集"],
];

export default function CliPage() {
    const { message } = App.useApp();
    const copyInstruction = () => {
        try {
            if (!copy(cliAgentInstruction(window.location.origin))) throw new Error("clipboard unavailable");
            void message.success("已复制，粘贴给 Agent 即可开始");
        } catch {
            void message.error("复制失败，请检查浏览器剪贴板权限后重试");
        }
    };
    return (
        <main className="cli-page">
            <header className="cli-hero">
                <div className="cli-agent-icons" aria-hidden="true">
                    <svg className="cli-icon-filters" width="0" height="0" focusable="false">
                        <defs>
                            <filter id="cli-cloud-cutout" colorInterpolationFilters="sRGB">
                                <feColorMatrix type="matrix" values="1 0 0 0 0  0 1 0 0 0  0 0 1 0 0  0 0 5 0 -0.51" />
                            </filter>
                        </defs>
                    </svg>
                    <span className="cli-agent-tile">
                        <img className="cli-avatar-icon" src="/cli-icons/doubao.png" alt="" />
                    </span>
                    <span className="cli-agent-tile">
                        <Cursor />
                    </span>
                    <span className="cli-agent-tile">
                        <Grok />
                    </span>
                    <span className="cli-agent-tile cli-agent-tile-brand">
                        <BrandLogo className="cli-brand-image" fallback={<span className="cli-brand-symbol" />} />
                    </span>
                    <span className="cli-agent-tile">
                        <img className="cli-cloud-icon" src="/cli-icons/terminal-cloud.png" alt="" />
                    </span>
                    <span className="cli-agent-tile">
                        <Kimi />
                    </span>
                    <span className="cli-agent-tile">
                        <DeepSeek />
                    </span>
                </div>
                <h1>在你的 Agent 里用影策创作</h1>
                <p>连接画布、素材与生成任务，适用所有主流 Agent</p>
            </header>
            <section className="cli-card" aria-labelledby="cli-title">
                <div className="cli-card-heading">
                    <div className="cli-card-identity">
                        <span className="cli-card-icon">
                            <Terminal aria-hidden="true" />
                        </span>
                        <div>
                            <h2 id="cli-title">CLI</h2>
                            <p>让 Agent 在画布中组织素材与创作</p>
                        </div>
                    </div>
                    <Button className="cli-copy-button" type="primary" icon={<Copy className="size-4" />} onClick={copyInstruction}>
                        复制命令给 Agent
                    </Button>
                </div>
                <div className="cli-feature-groups">
                    {featureGroups.map((features, index) => (
                        <ul key={index}>
                            {features.map((feature) => (
                                <li key={feature}>
                                    <Check aria-hidden="true" />
                                    <span>{feature}</span>
                                </li>
                            ))}
                        </ul>
                    ))}
                </div>
            </section>
        </main>
    );
}
