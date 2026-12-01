export function cliInstallCommands(origin: string) {
    // Only an origin is interpolated into commands; route/query data never enters a shell.
    const url = new URL(origin);
    if (!/^https?:$/.test(url.protocol) || url.origin !== origin || /['"`$%\r\n]/.test(origin)) throw new Error("无效站点地址");
    return {
        unix: `curl -fsSL '${origin}/cli/install.sh' | bash -s -- --server '${origin}'`,
        powershell: `& ([scriptblock]::Create((Invoke-WebRequest -UseBasicParsing '${origin}/cli/install.ps1').Content)) -Server '${origin}'`,
        cmd: `curl.exe -fsSLo install-yingce.bat "${origin}/cli/install.bat" && install-yingce.bat "${origin}"`,
    };
}

export function cliAgentInstruction(origin: string, kind: "canvas" | "drama") {
    const commands = cliInstallCommands(origin);
    const local = new URL(origin).protocol === "http:" ? " --allow-local-http" : "";
    const server = `--server '${origin}'${local}`;
    const scopes = kind === "drama" ? " --scopes canvas.read,canvas.write,resource.read,resource.write,drama.read,drama.write" : "";
    return `请帮我安装影策 CLI 与配套 Skill，根据当前系统执行对应命令：

macOS / Linux：
${commands.unix}

Windows PowerShell：
${commands.powershell}

Windows CMD：
${commands.cmd}

安装后将用户目录的 .local/bin 加入 PATH，阅读 ~/.agents/skills/yingce-${kind}/SKILL.md（Windows 使用用户主目录），运行 yingce version --json 和 yingce doctor ${server} --json 验证可用性，然后运行 yingce auth login ${server}${scopes}，引导我在该站点登录并选择授权范围，完成后用 yingce auth status ${server} --json 和 yingce capabilities ${server} --json 确认授权和服务能力。若系统凭据 helper 不可用，说明原因并让我选择配置 helper 或显式使用 --credential-store file，不要静默降低凭据保护。不要把打开授权页当成已授权。生成付费任务前先获取报价并征得我确认；不要自动申请生成权限或提交任务。`;
}
