package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshpanel/internal/agentvault"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/version"
)

// OpenSSH single-letter flags that take an argument (for accurate parsing of `sp ssh` and `rsync -e "sp ssh"`).
const sshFlagsWithArg = "BbcDEeFIiJLlmOopQRSWw"
const scpFlagsWithArg = "cDFiJloPS"

func socketPath() string {
	if custom := os.Getenv("SSHPANEL_SOCK"); custom != "" {
		return custom
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".sshpanel", "vault.sock")
}

func rpcCall(req agentvault.RPCRequest) (agentvault.RPCResponse, error) {
	conn, err := net.Dial("unix", socketPath())
	if err != nil {
		return agentvault.RPCResponse{}, fmt.Errorf("无法连接 SSHPanel（请确认 SSHPanel 已打开并解锁 Vault）: %w", err)
	}
	defer conn.Close()

	b, _ := json.Marshal(req)
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return agentvault.RPCResponse{}, err
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return agentvault.RPCResponse{}, err
	}
	var resp agentvault.RPCResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return agentvault.RPCResponse{}, err
	}
	if !resp.OK {
		return resp, errors.New(friendlyError(resp.Error))
	}
	return resp, nil
}

// friendlyError adds what to do next to the gateway's common refusals.
func friendlyError(msg string) string {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "vault is locked"):
		return msg + "\n提示：SSHPanel 的 Vault 已锁定。请让用户在 SSHPanel 中输入主密码解锁后重试（锁定期间不会放行任何 AI 请求）。"
	case strings.Contains(low, "not initialized"):
		return msg + "\n提示：SSHPanel 尚未创建主密码。"
	case strings.Contains(low, "master switch is off"):
		return msg + "\n提示：请让用户在 SSHPanel「AI 鉴权」页开启总开关。"
	case strings.Contains(low, "denied"):
		return msg + "\n提示：用户在 SSHPanel 中拒绝了这次请求，请不要自动重试。"
	case strings.Contains(low, "timed out waiting for approval"):
		return msg + "\n提示：用户没有在 SSHPanel 中及时确认。"
	}
	return msg
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "--known-hosts":
		if len(os.Args) < 3 {
			os.Exit(1)
		}
		os.Exit(runKnownHosts(os.Args[2]))
	case "--dial":
		if len(os.Args) < 3 {
			os.Exit(1)
		}
		os.Exit(runDial(os.Args[2]))
	case "--version", "-V", "version":
		fmt.Printf("sp %s (%s/%s)\n", version.Version, runtime.GOOS, runtime.GOARCH)
		os.Exit(0)
	case "status":
		os.Exit(runStatus())
	case "help", "-h", "--help":
		printHelp(os.Stdout)
		os.Exit(0)
	case "guide":
		os.Exit(runGuide())
	case "list":
		os.Exit(runList(os.Args[2:]))
	case "ssh":
		os.Exit(runSSH(os.Args[2:]))
	case "scp":
		os.Exit(runSCP(os.Args[2:]))
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	printHelp(os.Stderr)
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `sp — SSHPanel 伴随命令行工具（面向用户与 AI Agent 的免密直连入口）

原理说明:
  本工具通过本机 SSHPanel 加密 Vault 鉴权：
  - SSH 密钥主机：签发 15 秒 / 最多 2 次签名的即焚 SSH Agent 代签，私钥不出进程。
  - 密码登录主机：由 SSHPanel 内置 SSH/SFTP 通道直接执行与传输，明文密码永不离开 SSHPanel 进程。`)
	fmt.Fprintln(w, `
常用命令:
  sp guide                                  输出面向 AI Agent 的完整使用说明与当前已授权主机列表
  sp list [--json]                          查看已授权给 AI / CLI 的主机别名列表
  sp ssh [ssh参数...] <主机别名> [命令...]   免密执行远程命令或登录（兼容 rsync -e "sp ssh"）
  sp scp [scp参数...] <源路径> <目标路径>    使用 <主机别名>:<远端路径> 上传或下载文件
  sp status                                 检查 SSHPanel 是否在运行、Vault 是否已解锁、AI 总开关
  sp --version                              显示版本
  sp --help                                 显示本帮助信息

典型示例:
  sp list
  sp ssh <alias> "uptime && df -h"
  sp scp ./app.tar.gz <alias>:/tmp/
  sp scp <alias>:/etc/nginx/nginx.conf ./nginx.conf
  rsync -avz -e "sp ssh" ./dist/ <alias>:/var/www/app/
  GIT_SSH_COMMAND="sp ssh" git clone <alias>:/srv/repo.git

给 AI Agent 的快速指引:
  可直接执行 "sp guide" 获取完整调用规范与当前可用主机别名。`)
}

func formatGuide(hosts []agentvault.AllowedHost, listErr error) string {
	var b strings.Builder
	b.WriteString(`# SSHPanel (sp) — AI Agent 服务器操作指南

## 定位与安全约定
- ` + "`sp`" + ` 是本机 SSHPanel 加密 Vault 提供的免密 SSH/SCP 命令行工具。
- 所有主机地址、端口、用户名、密码与私钥均加密保存在 SSHPanel Vault 内：密钥主机由临时即焚 Agent 代签，密码主机由 SSHPanel 内置安全通道直连执行，全程自动完成主机指纹强校验与绕过 TUN 直连。
- **不要**读取本机 ` + "`~/.ssh`" + `，**不要**向用户索要服务器密码、IP、端口或私钥；直接使用主机别名（` + "`<alias>`" + `）调用 ` + "`sp`" + ` 即可。
- 每次解锁 Vault 后首次访问某台主机时，SSHPanel 会弹窗请求用户确认；用户点击允许后，本次解锁期间对该主机的后续调用将直接放行。

## 可用命令
1. 查看已授权主机别名（每次不确定别名时先执行）：
   - ` + "`sp list`" + `（表格输出）
   - ` + "`sp list --json`" + `（JSON 输出，便于程序解析）
2. 执行远程命令（优先单次非交互命令，避免打开交互式 Shell）：
   - ` + "`sp ssh <alias> \"<command>\"`" + `
   - 支持透传标准 OpenSSH 参数（如 ` + "`-L`" + ` 端口转发、` + "`-o`" + ` 等）
3. 传输文件：
   - 上传：` + "`sp scp <local_path> <alias>:<remote_path>`" + `
   - 下载：` + "`sp scp <alias>:<remote_path> <local_path>`" + `
   - 目录同步：` + "`rsync -avz -e \"sp ssh\" <local_dir>/ <alias>:<remote_dir>/`" + `
   - Git over SSH：` + "`GIT_SSH_COMMAND=\"sp ssh\" git ...`" + `

## 当前已授权主机
`)

	switch {
	case listErr != nil:
		fmt.Fprintf(&b, "- 当前暂不可用：%s\n", listErr.Error())
		b.WriteString("- 请提示用户：打开 SSHPanel、解锁 Vault，并在「AI 鉴权」页面开启总开关及目标主机的「允许 AI 调用」。\n")
	case len(hosts) == 0:
		b.WriteString("- 当前没有已授权主机。\n")
		b.WriteString("- 请提示用户在 SSHPanel 的「AI 鉴权」页面为目标主机开启「允许 AI 调用」。\n")
	default:
		for _, h := range hosts {
			netMode := "系统路由"
			if h.BypassTun {
				netMode = "绕过TUN"
			}
			authMode := "密钥代签"
			if h.AuthType == "password" {
				authMode = "内置安全通道"
			}
			extra := ""
			if h.OSFamily != "" {
				extra += " · " + h.OSFamily
				if h.ShellType != "" {
					extra += "/" + h.ShellType
				}
			}
			if h.OSName != "" {
				extra += " · " + h.OSName
			}
			if h.DefaultWSLDistro != "" {
				extra += " · WSL:" + h.DefaultWSLDistro
			}
			if !h.HostKeyReady {
				extra += " · [待首连确认指纹，需用户先在 SSHPanel 中连接一次]"
			}
			fmt.Fprintf(&b, "- `%s`（%s · %s · %s%s）\n", h.Alias, h.Name, authMode, netMode, extra)
		}
		sample := hosts[0].Alias
		if hosts[0].OSFamily == "windows" {
			fmt.Fprintf(&b, "\n## 快速示例（Windows 主机）\n- `sp ssh %s \"powershell -NoProfile -Command 'nvidia-smi; Get-Date'\"`\n- `sp ssh %s \"wsl -e sh -c 'uname -a && tmux ls'\"`\n- `sp scp ./local.txt %s:/C:/Users/Public/`\n", sample, sample, sample)
		} else {
			fmt.Fprintf(&b, "\n## 快速示例\n- `sp ssh %s \"uname -a && uptime\"`\n- `sp scp ./local.txt %s:/tmp/`\n", sample, sample)
		}
	}

	b.WriteString(`
## 常见报错处理
- 若提示「无法连接 SSHPanel / Vault 已锁定」：请让用户先打开 SSHPanel 并输入主密码解锁。
- 若提示「AI 鉴权总开关已关闭」或「未开启允许 AI 调用」：请让用户在 SSHPanel「AI 鉴权」页开启对应开关。
- 若提示「尚未完成首次连接指纹确认」：请让用户先在 SSHPanel 界面中连接一次该主机以确认指纹。
`)
	return b.String()
}

func runGuide() int {
	resp, err := rpcCall(agentvault.RPCRequest{Action: "list_allowed"})
	var hosts []agentvault.AllowedHost
	if err == nil {
		hosts = resp.AllowedHosts
	}
	_, _ = io.WriteString(os.Stdout, formatGuide(hosts, err))
	return 0
}

func runList(args []string) int {
	jsonOut := false
	for _, a := range args {
		if a == "--json" {
			jsonOut = true
		} else if a == "-h" || a == "--help" {
			fmt.Fprintln(os.Stdout, "用法: sp list [--json]")
			return 0
		}
	}
	resp, err := rpcCall(agentvault.RPCRequest{Action: "list_allowed"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp:", err)
		return 1
	}
	if jsonOut {
		hosts := resp.AllowedHosts
		if hosts == nil {
			hosts = []agentvault.AllowedHost{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(hosts)
		return 0
	}
	if len(resp.AllowedHosts) == 0 {
		fmt.Fprintln(os.Stdout, "暂无已授权给 AI/CLI 的主机（请在 SSHPanel 的「AI 鉴权」页开启主机授权）")
		return 0
	}
	fmt.Printf("%-18s %-20s %-10s %-10s %-10s %s\n", "ALIAS", "NAME", "OS", "AUTH", "NETWORK", "STATUS")
	for _, h := range resp.AllowedHosts {
		tun := "系统路由"
		if h.BypassTun {
			tun = "绕过TUN"
		}
		osCol := h.OSFamily
		if osCol == "" {
			osCol = "linux"
		}
		status := "就绪"
		if !h.HostKeyReady {
			status = "待确认指纹"
		}
		if h.OSName != "" {
			status += " (" + h.OSName + ")"
		}
		fmt.Printf("%-18s %-20s %-10s %-10s %-10s %s\n", h.Alias, h.Name, osCol, h.AuthType, tun, status)
	}
	return 0
}

func runKnownHosts(ticket string) int {
	resp, err := rpcCall(agentvault.RPCRequest{
		Action: "known_hosts",
		Ticket: ticket,
	})
	if err != nil {
		return 1
	}
	_, _ = io.WriteString(os.Stdout, resp.KnownHostLine)
	return 0
}

func runDial(ticket string) int {
	conn, err := net.Dial("unix", socketPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp dial:", err)
		return 1
	}
	defer conn.Close()

	b, _ := json.Marshal(agentvault.RPCRequest{Action: "dial", Ticket: ticket})
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return 1
	}
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return 1
	}
	var resp agentvault.RPCResponse
	if err := json.Unmarshal(line, &resp); err != nil || !resp.OK {
		fmt.Fprintln(os.Stderr, "sp dial:", resp.Error)
		return 1
	}

	outDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		if cw, ok := conn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}()
	go func() {
		defer close(outDone)
		_, _ = io.Copy(os.Stdout, reader)
	}()
	<-outDone
	_ = conn.Close()
	return 0
}

// ParseSSHArgs locates the host alias index among standard OpenSSH flags (handling rsync -e "sp ssh"
// and combined short flags such as -tl root or -4p 2222).
func ParseSSHArgs(args []string) (aliasIdx int, alias string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if i+1 < len(args) {
				return i + 1, stripUserPrefix(args[i+1]), nil
			}
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			for j := 1; j < len(a); j++ {
				if strings.ContainsRune(sshFlagsWithArg, rune(a[j])) {
					// If this arg-taking flag is the last char in the cluster, consume next argv item.
					if j == len(a)-1 {
						i++
					}
					break
				}
			}
			continue
		}
		return i, stripUserPrefix(a), nil
	}
	return -1, "", errors.New("未指定目标主机别名")
}

// stripUserAndPortFlags removes -l <user> (and combined e.g. -tl <user> -> -t) so callers like rsync
// cannot override the authoritative Vault username.
func stripLoginFlag(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			out = append(out, args[i:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			var kept strings.Builder
			kept.WriteByte('-')
			skipNext := false
			for j := 1; j < len(a); j++ {
				ch := a[j]
				if ch == 'l' {
					if j == len(a)-1 {
						skipNext = true
					}
					break
				}
				if strings.ContainsRune(sshFlagsWithArg, rune(ch)) {
					kept.WriteString(a[j:])
					if j == len(a)-1 && i+1 < len(args) {
						out = append(out, kept.String(), args[i+1])
						i++
						kept.Reset()
					}
					break
				}
				kept.WriteByte(ch)
			}
			if kept.Len() > 1 {
				out = append(out, kept.String())
			}
			if skipNext && i+1 < len(args) {
				i++
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func quoteOpenSSHPath(p string) string {
	if strings.ContainsAny(p, " \t\"'") {
		return `"` + strings.ReplaceAll(p, `"`, `\"`) + `"`
	}
	return p
}

// writeAgentIdentityPub asks the ephemeral agent for its key and writes the public
// half to a private temp file. Passing that file as IdentityFile together with
// IdentitiesOnly=yes makes OpenSSH offer only the agent key; without it, once the
// short-lived agent has expired OpenSSH would silently fall back to ~/.ssh/id_*.
// The caller must remove the returned path.
func writeAgentIdentityPub(agentSock string) (string, error) {
	conn, err := net.Dial("unix", agentSock)
	if err != nil {
		return "", fmt.Errorf("无法连接临时签名代理: %w", err)
	}
	defer conn.Close()
	keys, err := agent.NewClient(conn).List()
	if err != nil {
		return "", fmt.Errorf("读取临时签名代理密钥失败: %w", err)
	}
	if len(keys) == 0 {
		return "", errors.New("临时签名代理中没有可用密钥")
	}
	pub, err := ssh.ParsePublicKey(keys[0].Blob)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "sp-id-*.pub")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(ssh.MarshalAuthorizedKey(pub)); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func buildCommonOpenSSHOpts(selfExe string, resp agentvault.RPCResponse, identityPub string) ([]string, []string) {
	quotedSelf := sshpool.ShellQuote(selfExe)
	opts := []string{
		"-F", "/dev/null",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "GlobalKnownHostsFile=/dev/null",
		"-o", fmt.Sprintf("KnownHostsCommand=%s --known-hosts %s", quotedSelf, resp.SessionTicket),
		"-o", "IdentitiesOnly=yes",
		"-o", "IdentityFile=" + quoteOpenSSHPath(identityPub),
		"-o", "PasswordAuthentication=no",
		"-o", "KbdInteractiveAuthentication=no",
		"-o", "IdentityAgent=" + quoteOpenSSHPath(resp.AgentSock),
	}
	if resp.BypassTun {
		opts = append(opts, "-o", fmt.Sprintf("ProxyCommand=%s --dial %s", quotedSelf, resp.SessionTicket))
	}

	env := append([]string{}, os.Environ()...)
	env = setEnv(env, "SSH_AUTH_SOCK", resp.AgentSock)
	return opts, env
}

func runBuiltinExec(ticket string, args []string, aliasIdx int) int {
	forceTTY := false
	disableTTY := false
	isSubsystem := false
	for i := 0; i < aliasIdx; i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") || len(a) < 2 {
			continue
		}
		for j := 1; j < len(a); j++ {
			ch := a[j]
			if strings.ContainsRune(sshFlagsWithArg, rune(ch)) {
				if j == len(a)-1 {
					i++
				}
				break
			}
			switch ch {
			case 't':
				forceTTY = true
			case 'T':
				disableTTY = true
			case 's':
				isSubsystem = true
			}
		}
	}

	remoteArgs := args[aliasIdx+1:]
	remoteCmd := strings.Join(remoteArgs, " ")
	subsystem := ""
	if isSubsystem && len(remoteArgs) > 0 {
		subsystem = remoteArgs[0]
		remoteCmd = ""
	}

	stdinFd := int(os.Stdin.Fd())
	stdinTTY := isTerminal(stdinFd)
	wantTTY := false
	if !disableTTY && !isSubsystem {
		if forceTTY || remoteCmd == "" {
			wantTTY = stdinTTY
		}
	}

	cols, rows := 100, 24
	if wantTTY {
		cols, rows = getTermSize(stdinFd)
	}

	conn, err := net.Dial("unix", socketPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp ssh:", err)
		return 1
	}
	defer conn.Close()

	req := agentvault.RPCRequest{
		Action:    "exec",
		Ticket:    ticket,
		Command:   remoteCmd,
		Subsystem: subsystem,
		TTY:       wantTTY,
		Cols:      cols,
		Rows:      rows,
	}
	b, _ := json.Marshal(req)
	if _, err := conn.Write(append(b, '\n')); err != nil {
		fmt.Fprintln(os.Stderr, "sp ssh:", err)
		return 1
	}
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp ssh:", err)
		return 1
	}
	var ack agentvault.RPCResponse
	if err := json.Unmarshal(line, &ack); err != nil || !ack.OK {
		fmt.Fprintln(os.Stderr, "sp ssh:", ack.Error)
		return 1
	}

	var writeMu sync.Mutex
	sendFrame := func(typ byte, payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return agentvault.WriteFrame(conn, typ, payload)
	}

	if wantTTY {
		restore, rerr := makeRawTerminal(stdinFd)
		if rerr == nil {
			defer restore()
		}
		stopResize := watchTermResize(stdinFd, func(c, r int) {
			_ = sendFrame(agentvault.FrameResize, agentvault.EncodeResize(c, r))
		})
		defer stopResize()
	}

	// Forward stdin -> remote (runs in background so remote exit doesn't block on tty stdin read)
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, rerr := os.Stdin.Read(buf)
			if n > 0 {
				if werr := sendFrame(agentvault.FrameStdin, buf[:n]); werr != nil {
					return
				}
			}
			if rerr != nil {
				_ = sendFrame(agentvault.FrameStdinEOF, nil)
				return
			}
		}
	}()

	for {
		typ, payload, rerr := agentvault.ReadFrame(reader)
		if rerr != nil {
			return 1
		}
		switch typ {
		case agentvault.FrameStdout:
			if len(payload) > 0 {
				_, _ = os.Stdout.Write(payload)
			}
		case agentvault.FrameStderr:
			if len(payload) > 0 {
				_, _ = os.Stderr.Write(payload)
			}
		case agentvault.FrameExit:
			return agentvault.DecodeExit(payload)
		}
	}
}

func runSSH(args []string) int {
	aliasIdx, alias, err := ParseSSHArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp ssh:", err)
		return 2
	}
	resp, err := rpcCall(agentvault.RPCRequest{
		Action:   "prepare",
		ClientOS: runtime.GOOS,
		Alias:    alias,
		Command:  "sp ssh " + strings.Join(args, " "),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp ssh:", err)
		return 1
	}

	if resp.ExecMode == "builtin" || resp.AuthType == "password" {
		return runBuiltinExec(resp.SessionTicket, args, aliasIdx)
	}

	identityPub, err := writeAgentIdentityPub(resp.AgentSock)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp ssh:", err)
		return 1
	}
	defer os.Remove(identityPub)

	selfExe, _ := os.Executable()
	opts, env := buildCommonOpenSSHOpts(selfExe, resp, identityPub)

	sshArgs := append([]string{}, opts...)
	sshArgs = append(sshArgs, "-p", strconv.Itoa(resp.Port))
	sshArgs = append(sshArgs, stripLoginFlag(args[:aliasIdx])...)
	sshArgs = append(sshArgs, fmt.Sprintf("%s@%s", resp.Username, resp.Host))
	sshArgs = append(sshArgs, args[aliasIdx+1:]...)

	return execNative(resolveNativeBin("ssh", "/usr/bin/ssh"), sshArgs, env)
}

func resolveNativeBin(name, fallback string) string {
	if p, err := exec.LookPath(name); err == nil && p != "" {
		return p
	}
	return fallback
}

func stripUserPrefix(hostArg string) string {
	if idx := strings.LastIndex(hostArg, "@"); idx >= 0 {
		return hostArg[idx+1:]
	}
	return hostArg
}

func formatSCPHost(host string) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return "[" + host + "]"
	}
	return host
}

func isRemoteSCPArg(a string) (alias, remotePath string, ok bool) {
	colon := strings.IndexByte(a, ':')
	if colon <= 0 {
		return "", "", false
	}
	prefix := a[:colon]
	if strings.Contains(prefix, "/") || strings.Contains(prefix, `\`) {
		return "", "", false
	}
	// Avoid misinterpreting Windows drive letters like C:\foo as remote alias
	if len(prefix) == 1 && len(a) > 2 && (a[2] == '\\' || a[2] == '/') {
		return "", "", false
	}
	return stripUserPrefix(prefix), a[colon+1:], true
}

func runBuiltinSFTPTransfer(ticket, direction string, localPaths []string, localIsDir bool, remotePaths []string, recursive bool) error {
	conn, err := net.Dial("unix", socketPath())
	if err != nil {
		return fmt.Errorf("无法连接 SSHPanel: %w", err)
	}
	defer conn.Close()

	b, _ := json.Marshal(agentvault.RPCRequest{Action: "sftp_pipe", Ticket: ticket})
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return err
	}
	reader := bufio.NewReader(conn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return err
	}
	var ack agentvault.RPCResponse
	if err := json.Unmarshal(line, &ack); err != nil || !ack.OK {
		if ack.Error != "" {
			return errors.New(ack.Error)
		}
		return errors.New("SFTP 通道建立失败")
	}

	sc, err := sftp.NewClientPipe(reader, conn)
	if err != nil {
		return fmt.Errorf("初始化 SFTP 客户端失败: %w", err)
	}
	defer sc.Close()

	switch direction {
	case "upload":
		remoteDst := ""
		if len(remotePaths) > 0 {
			remoteDst = remotePaths[0]
		}
		return agentvault.SFTPUploadAll(sc, localPaths, remoteDst, recursive)
	case "download":
		return agentvault.SFTPDownloadAll(sc, remotePaths, localPaths[0], localIsDir, recursive)
	default:
		return errors.New("不支持的传输方向")
	}
}

func runSCP(args []string) int {
	var alias string
	recursive := false
	type posArg struct {
		idx        int
		val        string
		isRemote   bool
		remotePath string
	}
	var positionals []posArg
	afterDoubleDash := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !afterDoubleDash && a == "--" {
			afterDoubleDash = true
			continue
		}
		if !afterDoubleDash && strings.HasPrefix(a, "-") && len(a) > 1 {
			for j := 1; j < len(a); j++ {
				ch := a[j]
				if ch == 'r' {
					recursive = true
				}
				if strings.ContainsRune(scpFlagsWithArg, rune(ch)) {
					if j == len(a)-1 {
						i++
					}
					break
				}
			}
			continue
		}
		pa := posArg{idx: i, val: a}
		if al, rp, ok := isRemoteSCPArg(a); ok {
			pa.isRemote = true
			pa.remotePath = rp
			if alias == "" {
				alias = al
			} else if alias != al {
				fmt.Fprintln(os.Stderr, "sp scp: 不支持同时在两个不同远端主机之间传输")
				return 2
			}
		}
		positionals = append(positionals, pa)
	}
	if alias == "" || len(positionals) < 2 {
		fmt.Fprintln(os.Stderr, "sp scp: 未在参数中找到 <主机别名>:<远端路径>")
		return 2
	}

	resp, err := rpcCall(agentvault.RPCRequest{
		Action:   "prepare",
		ClientOS: runtime.GOOS,
		Alias:    alias,
		Command:  "sp scp " + strings.Join(args, " "),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp scp:", err)
		return 1
	}

	if resp.ExecMode == "builtin" || resp.AuthType == "password" {
		last := positionals[len(positionals)-1]
		var direction string
		var localPaths []string
		var remotePaths []string
		var localIsDir bool
		if last.isRemote {
			direction = "upload"
			remotePaths = []string{last.remotePath}
			for _, p := range positionals[:len(positionals)-1] {
				if p.isRemote {
					fmt.Fprintln(os.Stderr, "sp scp: 上传模式的源路径必须是本地文件")
					return 2
				}
				abs, aerr := filepath.Abs(p.val)
				if aerr != nil {
					fmt.Fprintln(os.Stderr, "sp scp:", aerr)
					return 1
				}
				localPaths = append(localPaths, abs)
			}
		} else {
			direction = "download"
			localIsDir = strings.HasSuffix(last.val, "/") || strings.HasSuffix(last.val, string(os.PathSeparator))
			abs, aerr := filepath.Abs(last.val)
			if aerr != nil {
				fmt.Fprintln(os.Stderr, "sp scp:", aerr)
				return 1
			}
			localPaths = []string{abs}
			for _, p := range positionals[:len(positionals)-1] {
				if !p.isRemote {
					fmt.Fprintln(os.Stderr, "sp scp: 下载模式的源路径必须是远端路径")
					return 2
				}
				remotePaths = append(remotePaths, p.remotePath)
			}
		}
		if err := runBuiltinSFTPTransfer(resp.SessionTicket, direction, localPaths, localIsDir, remotePaths, recursive); err != nil {
			fmt.Fprintln(os.Stderr, "sp scp:", err)
			return 1
		}
		return 0
	}

	identityPub, err := writeAgentIdentityPub(resp.AgentSock)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sp scp:", err)
		return 1
	}
	defer os.Remove(identityPub)

	selfExe, _ := os.Executable()
	opts, env := buildCommonOpenSSHOpts(selfExe, resp, identityPub)

	rewritten := make([]string, len(args))
	copy(rewritten, args)
	scpHost := formatSCPHost(resp.Host)
	for _, p := range positionals {
		if p.isRemote {
			rewritten[p.idx] = fmt.Sprintf("%s@%s:%s", resp.Username, scpHost, p.remotePath)
		}
	}

	scpArgs := append([]string{}, opts...)
	scpArgs = append(scpArgs, "-P", strconv.Itoa(resp.Port))
	scpArgs = append(scpArgs, rewritten...)

	return execNative(resolveNativeBin("scp", "/usr/bin/scp"), scpArgs, env)
}

func execNative(bin string, args []string, env []string) int {
	cmd := exec.Command(bin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = env
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "sp:", err)
		return 1
	}
	return 0
}

func setEnv(env []string, key, val string) []string {
	prefix := key + "="
	for i, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			env[i] = prefix + val
			return env
		}
	}
	return append(env, prefix+val)
}

// runStatus prints whether SSHPanel can serve requests and why not. Exit code
// 0 = ready, 1 = SSHPanel not reachable, 3 = reachable but not ready.
func runStatus() int {
	conn, err := net.Dial("unix", socketPath())
	if err != nil {
		fmt.Println("SSHPanel: 未运行或无法连接（" + socketPath() + "）")
		fmt.Println("请打开 SSHPanel 桌面应用。")
		return 1
	}
	_ = conn.Close()
	resp, err := rpcCall(agentvault.RPCRequest{Action: "status"})
	if err != nil || resp.Status == nil {
		// Older SSHPanel without the status action.
		fmt.Println("SSHPanel: 运行中（版本较旧，无法读取详细状态）")
		return 0
	}
	st := resp.Status
	fmt.Println("SSHPanel: 运行中")
	switch st.Vault {
	case "unlocked":
		fmt.Println("Vault:    已解锁")
	case "locked":
		fmt.Println("Vault:    已锁定 —— 请在 SSHPanel 中输入主密码解锁，AI 请求会在锁定期间被拒绝")
	default:
		fmt.Println("Vault:    尚未初始化 —— 请先在 SSHPanel 中创建主密码")
	}
	if st.MasterSwitch {
		fmt.Println("AI 总开关: 已开启")
	} else {
		fmt.Println("AI 总开关: 已关闭 —— 在 SSHPanel「AI 鉴权」页开启")
	}
	if st.Vault == "unlocked" {
		fmt.Printf("可用主机:  %d 台已允许 AI 访问，%d 台本次解锁期间已放行\n", st.AllowedHosts, st.ApprovedHosts)
	}
	if st.Vault == "unlocked" && st.MasterSwitch && st.AllowedHosts > 0 {
		return 0
	}
	return 3
}
