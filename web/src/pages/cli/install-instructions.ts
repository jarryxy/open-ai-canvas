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

export function cliAgentInstruction(origin: string) {
    const commands = cliInstallCommands(origin);
    return `请帮我安装影策 CLI 与配套 Skill，根据当前系统执行对应命令：

macOS / Linux：
${commands.unix}

Windows PowerShell：
${commands.powershell}

Windows CMD：
${commands.cmd}

安装后请阅读 Skill，引导我完成可用性验证、登录和授权。`;
}
