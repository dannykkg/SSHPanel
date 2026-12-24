package services

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type GitCommit struct {
	Hash string `json:"hash"`
	Msg  string `json:"msg"`
	Time string `json:"time"`
}

type GitRepoStatus struct {
	Binding   store.GitRepoBinding `json:"binding"`
	Branch    string               `json:"branch"`
	Branches  []string             `json:"branches"`
	Remote    string               `json:"remote"`
	Clean     bool                 `json:"clean"`
	Behind    int                  `json:"behind"`
	Commits   []GitCommit          `json:"commits"`
	Error     string               `json:"error,omitempty"`
	ErrorInfo *apperr.Payload      `json:"errorInfo,omitempty"`
}

type GitPullOptions struct {
	AuthMode     string `json:"authMode"`
	Branch       string `json:"branch"`
	PullStrategy string `json:"pullStrategy"` // "ff-only" | "rebase" | "reset"
	WithRestart  bool   `json:"withRestart"`
}

type GitPullStep struct {
	RepoID string `json:"repoId"`
	Index  int    `json:"index"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Status string `json:"status"` // "ok" | "error"
	// ErrorInfo is set on error steps whose Detail is an error message.
	ErrorInfo *apperr.Payload `json:"errorInfo,omitempty"`
}

// Strict host/authority patterns preventing shell metacharacters (quotes, $, backticks, spaces) in rewritten URLs.
var sshRemoteRe = regexp.MustCompile(`^(?:ssh://)?git@([A-Za-z0-9._\-\[\]:]+)[:/](.+)$`)
var httpsRemoteRe = regexp.MustCompile(`^https?://(?:[^@/\s]+@)?([A-Za-z0-9._\-\[\]:]+)/(.+)$`)

func InspectGitRepo(ctx context.Context, pool *sshpool.Pool, binding store.GitRepoBinding) GitRepoStatus {
	st := GitRepoStatus{
		Binding:  binding,
		Branch:   binding.Branch,
		Branches: []string{},
		Remote:   binding.Remote,
		Clean:    true,
		Commits:  []GitCommit{},
	}
	var out string
	var err error
	if pool.IsWindowsHost(binding.HostID) && binding.WSLDistro == "" {
		psScript := `Write-Output "===BRANCH==="
git rev-parse --abbrev-ref HEAD 2>$null
Write-Output "===BRANCHES==="
git branch --format="%(refname:short)" 2>$null
Write-Output "===REMOTE==="
git remote get-url origin 2>$null
Write-Output "===STATUS==="
git status --porcelain 2>$null
Write-Output "===BEHIND==="
$b = git rev-list --count "HEAD..@{u}" 2>$null
if ($b) { Write-Output $b } else { Write-Output "0" }
Write-Output "===LOG==="
git log -n 5 --pretty=format:"%h%x09%s%x09%cr" 2>$null`
		out, err = pool.Exec(ctx, binding.HostID, binding.Path, psScript)
	} else {
		script := `echo "===BRANCH==="; git rev-parse --abbrev-ref HEAD 2>/dev/null; echo "===BRANCHES==="; git branch --format='%(refname:short)' 2>/dev/null; echo "===REMOTE==="; git remote get-url origin 2>/dev/null; echo "===STATUS==="; git status --porcelain 2>/dev/null; echo "===BEHIND==="; git rev-list --count 'HEAD..@{u}' 2>/dev/null || echo 0; echo "===LOG==="; git log -n 5 --pretty=format:'%h%x09%s%x09%cr' 2>/dev/null`
		if pool.IsWindowsHost(binding.HostID) && binding.WSLDistro != "" {
			out, err = pool.ExecWSL(ctx, binding.HostID, binding.WSLDistro, binding.Path, script)
		} else {
			out, err = pool.Exec(ctx, binding.HostID, binding.Path, script)
		}
	}
	if err != nil && out == "" {
		st.Error, st.ErrorInfo = err.Error(), apperr.ToPayload(err)
		return st
	}

	sec := splitMarkerSections(out)
	if b := strings.TrimSpace(sec["BRANCH"]); b != "" {
		st.Branch = b
	}
	for _, line := range strings.Split(sec["BRANCHES"], "\n") {
		if b := strings.TrimSpace(line); b != "" {
			st.Branches = append(st.Branches, b)
		}
	}
	if len(st.Branches) == 0 && st.Branch != "" {
		st.Branches = []string{st.Branch}
	}
	if r := strings.TrimSpace(sec["REMOTE"]); r != "" {
		st.Remote = r
	}
	st.Clean = strings.TrimSpace(sec["STATUS"]) == ""
	if n, err := strconv.Atoi(strings.TrimSpace(sec["BEHIND"])); err == nil {
		st.Behind = n
	}
	for _, line := range strings.Split(sec["LOG"], "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) >= 3 {
			st.Commits = append(st.Commits, GitCommit{
				Hash: parts[0],
				Msg:  parts[1],
				Time: parts[2],
			})
		}
	}
	return st
}

// PullGitRepo performs a zero-leakage git pull supporting 3 authentication modes:
// 1. Vault SSH Key via ScopedAgentRouter (temporary Agent Forwarding, zero remote disk writes)
// 2. Vault PAT Token via SSH StdinPipe -> remote sh private env -> inline credential.helper (zero cmdline/disk leak)
// 3. Server local credentials
func PullGitRepo(ctx context.Context, st *store.Store, v *vault.Vault, pool *sshpool.Pool, repoID string, opts GitPullOptions, emit func(GitPullStep)) ([]GitPullStep, error) {
	binding, ok := st.GetGitRepo(repoID)
	if !ok {
		return nil, apperr.New("services.git_repo_not_found", "Git repository {id} not found", "id", repoID)
	}
	branch := opts.Branch
	if branch == "" {
		branch = binding.Branch
	}
	if branch == "" {
		branch = "main"
	}
	strategy := opts.PullStrategy
	if strategy == "" {
		strategy = binding.PullStrategy
	}
	if strategy == "" {
		strategy = "ff-only"
	}
	authMode := opts.AuthMode
	if authMode == "" {
		authMode = binding.AuthMode
	}

	// Persist latest user selection back to state.json
	binding.Branch = branch
	binding.PullStrategy = strategy
	binding.AuthMode = authMode
	_, _ = st.SaveGitRepo(binding)

	isWinNative := pool.IsWindowsHost(binding.HostID) && binding.WSLDistro == ""
	isWinWSL := pool.IsWindowsHost(binding.HostID) && binding.WSLDistro != ""

	// Query live origin URL for protocol alignment
	var originRaw string
	if isWinNative {
		originRaw, _ = pool.Exec(ctx, binding.HostID, binding.Path, "git remote get-url origin 2>$null")
	} else if isWinWSL {
		originRaw, _ = pool.ExecWSL(ctx, binding.HostID, binding.WSLDistro, binding.Path, "git remote get-url origin 2>/dev/null")
	} else {
		originRaw, _ = pool.Exec(ctx, binding.HostID, binding.Path, "git remote get-url origin 2>/dev/null")
	}
	originURL := strings.TrimSpace(originRaw)
	if originURL == "" {
		originURL = binding.Remote
	}

	var steps []GitPullStep
	push := func(title, detail, status string, cause ...error) {
		step := GitPullStep{
			RepoID: repoID,
			Index:  len(steps),
			Title:  title,
			Detail: detail,
			Status: status,
		}
		if len(cause) > 0 && cause[0] != nil {
			step.ErrorInfo = apperr.ToPayload(cause[0])
		}
		steps = append(steps, step)
		if emit != nil {
			emit(step)
		}
	}

	var pullOut string
	var pullErr error

	if isWinNative {
		pullOut, pullErr = pullGitRepoWindowsPS(ctx, v, pool, binding, branch, strategy, authMode, originURL, push)
	} else {
		qBranch := sshpool.ShellQuote(branch)
		// Fetch target branch first (with auth), then checkout local branch or create tracking branch from origin/<branch>.
		buildPOSIXAction := func(authFlags string) string {
			fetchStep := fmt.Sprintf("git %s fetch origin %s 2>&1", authFlags, qBranch)
			checkoutStep := fmt.Sprintf("(git checkout %s 2>&1 || git checkout -b %s --track origin/%s 2>&1)", qBranch, qBranch, qBranch)
			switch strategy {
			case "rebase":
				return fmt.Sprintf("%s && %s && git %s pull --rebase origin %s 2>&1", fetchStep, checkoutStep, authFlags, qBranch)
			case "reset":
				return fmt.Sprintf("%s && %s && git reset --hard origin/%s 2>&1", fetchStep, checkoutStep, qBranch)
			default:
				return fmt.Sprintf("%s && %s && git %s pull --ff-only origin %s 2>&1", fetchStep, checkoutStep, authFlags, qBranch)
			}
		}

		execFn := func(cmd string, stdin []byte) (string, error) {
			if isWinWSL {
				return pool.ExecWSLWithStdin(ctx, binding.HostID, binding.WSLDistro, binding.Path, cmd, stdin)
			}
			return pool.ExecWithStdin(ctx, binding.HostID, binding.Path, cmd, stdin)
		}

		if authMode == "" || authMode == "server_local" {
			push(i18n.T("services.git.step_server_creds"), i18n.T("services.git.step_server_creds_detail"), "ok")
			cmd := "GIT_TERMINAL_PROMPT=0 " + buildPOSIXAction("")
			pullOut, pullErr = execFn(cmd, nil)
		} else {
			gitSec, gerr := v.GetGitSecretCopy(authMode)
			if gerr != nil {
				push(i18n.T("services.git.step_vault_failed"), gerr.Error(), "error", gerr)
				return steps, gerr
			}
			defer gitSec.Zero()

			if gitSec.Kind == "ssh_key" {
				extraCfg := alignURLForSSHPOSIX(originURL)
				push(i18n.T("services.git.step_agent"), i18n.T("services.git.step_agent_detail"), "ok")
				gitEnv := `export GIT_SSH_COMMAND="ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new" GIT_TERMINAL_PROMPT=0; `
				cmd := gitEnv + buildPOSIXAction(extraCfg)
				if isWinWSL {
					pullOut, pullErr = pool.ExecWSLWithGitAgent(ctx, binding.HostID, binding.WSLDistro, binding.Path, cmd, gitSec.PrivateKeyPEM, gitSec.Passphrase)
				} else {
					pullOut, pullErr = pool.ExecWithGitAgent(ctx, binding.HostID, binding.Path, cmd, gitSec.PrivateKeyPEM, gitSec.Passphrase)
				}
			} else {
				extraCfg := alignURLForHTTPSPOSIX(originURL)
				user := gitSec.Username
				if user == "" {
					user = "x-access-token"
				}
				push(i18n.T("services.git.step_token"), i18n.T("services.git.step_token_detail"), "ok")
				helperFlag := fmt.Sprintf(`%s -c credential.helper='!f() { printf "%%s\n" "username=%s" "password=$_SP_TOK"; }; f'`, extraCfg, sanitizeHelperUser(user))
				cmd := fmt.Sprintf(`IFS= read -r _SP_TOK && export _SP_TOK GIT_TERMINAL_PROMPT=0 && %s`, buildPOSIXAction(helperFlag))
				stdinBytes := append(append([]byte{}, gitSec.Token...), '\n')
				defer clear(stdinBytes)
				pullOut, pullErr = execFn(cmd, stdinBytes)
			}
		}
	}

	if pullErr != nil {
		push(i18n.T("services.git.step_pull_failed"), strings.TrimSpace(pullOut+"\n"+pullErr.Error()), "error")
		return steps, pullErr
	}
	briefOut := strings.TrimSpace(pullOut)
	if briefOut == "" {
		briefOut = "Already up to date."
	}
	push(i18n.T("services.git.step_pull_done"), i18n.T("services.git.step_pull_done_detail", "output", briefOut), "ok")

	if opts.WithRestart && strings.TrimSpace(binding.PostPullCmd) != "" {
		var rOut string
		var rErr error
		if isWinWSL {
			rOut, rErr = pool.ExecWSL(ctx, binding.HostID, binding.WSLDistro, binding.Path, binding.PostPullCmd+" 2>&1")
		} else {
			rOut, rErr = pool.Exec(ctx, binding.HostID, binding.Path, binding.PostPullCmd+" 2>&1")
		}
		if rErr != nil {
			push(i18n.T("services.git.step_restart_failed"), strings.TrimSpace(rOut+"\n"+rErr.Error()), "error")
			return steps, rErr
		}
		push(i18n.T("services.git.step_restarted"), binding.PostPullCmd, "ok")
	}

	return steps, nil
}

func pullGitRepoWindowsPS(
	ctx context.Context,
	v *vault.Vault,
	pool *sshpool.Pool,
	binding store.GitRepoBinding,
	branch, strategy, authMode, originURL string,
	push func(title, detail, status string, cause ...error),
) (string, error) {
	qBranch := sshpool.PSQuote(branch)
	buildAction := func(extraArgsSlice []string) string {
		var b strings.Builder
		b.WriteString("$env:GIT_TERMINAL_PROMPT = '0'\n")
		b.WriteString("$_gitExtra = @(")
		for i, a := range extraArgsSlice {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(sshpool.PSQuote(a))
		}
		b.WriteString(")\n")
		fmt.Fprintf(&b, "& git @_gitExtra fetch origin %s 2>&1\n", qBranch)
		b.WriteString("if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }\n")
		fmt.Fprintf(&b, "& git checkout %s 2>&1\n", qBranch)
		fmt.Fprintf(&b, "if ($LASTEXITCODE -ne 0) { & git checkout -b %s --track ('origin/' + %s) 2>&1 }\n", qBranch, qBranch)
		b.WriteString("if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }\n")
		switch strategy {
		case "rebase":
			fmt.Fprintf(&b, "& git @_gitExtra pull --rebase origin %s 2>&1\n", qBranch)
		case "reset":
			fmt.Fprintf(&b, "& git reset --hard ('origin/' + %s) 2>&1\n", qBranch)
		default:
			fmt.Fprintf(&b, "& git @_gitExtra pull --ff-only origin %s 2>&1\n", qBranch)
		}
		b.WriteString("exit $LASTEXITCODE\n")
		return b.String()
	}

	if authMode == "" || authMode == "server_local" {
		push(i18n.T("services.git.step_server_creds"), i18n.T("services.git.step_server_creds_detail_win"), "ok")
		return pool.Exec(ctx, binding.HostID, binding.Path, buildAction(nil))
	}

	gitSec, gerr := v.GetGitSecretCopy(authMode)
	if gerr != nil {
		push(i18n.T("services.git.step_vault_failed"), gerr.Error(), "error", gerr)
		return "", gerr
	}
	defer gitSec.Zero()

	if gitSec.Kind == "ssh_key" {
		extraArgs := alignURLForSSHArgs(originURL)
		push(i18n.T("services.git.step_agent"), i18n.T("services.git.step_agent_detail_win"), "ok")
		ps := "$env:GIT_SSH_COMMAND = 'ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new'\n" + buildAction(extraArgs)
		return pool.ExecWithGitAgent(ctx, binding.HostID, binding.Path, ps, gitSec.PrivateKeyPEM, gitSec.Passphrase)
	}

	extraArgs := alignURLForHTTPSArgs(originURL)
	user := gitSec.Username
	if user == "" {
		user = "x-access-token"
	}
	push(i18n.T("services.git.step_token"), i18n.T("services.git.step_token_detail_win"), "ok")
	helperVal := fmt.Sprintf(`credential.helper=!f() { printf '%%s\n' 'username=%s' "password=$_SP_TOK"; }; f`, sanitizeHelperUser(user))
	extraArgs = append(extraArgs, "-c", helperVal)
	ps := "$env:_SP_TOK = [Console]::In.ReadLine()\n" + buildAction(extraArgs)
	stdinBytes := append(append([]byte{}, gitSec.Token...), '\n')
	defer clear(stdinBytes)
	return pool.ExecWithStdin(ctx, binding.HostID, binding.Path, ps, stdinBytes)
}

func alignURLForSSHArgs(originURL string) []string {
	m := httpsRemoteRe.FindStringSubmatch(strings.TrimSpace(originURL))
	if len(m) != 3 {
		return nil
	}
	host := m[1]
	// Custom ports (e.g. git.example.com:3000) require ssh://git@host:port/ syntax instead of SCP-style git@host:port:.
	sshTarget := fmt.Sprintf("git@%s:", host)
	if strings.Contains(host, ":") {
		sshTarget = fmt.Sprintf("ssh://git@%s/", host)
	}
	return []string{
		"-c", fmt.Sprintf("url.%s.insteadOf=https://%s/", sshTarget, host),
		"-c", fmt.Sprintf("url.%s.insteadOf=http://%s/", sshTarget, host),
	}
}

func alignURLForHTTPSArgs(originURL string) []string {
	m := sshRemoteRe.FindStringSubmatch(strings.TrimSpace(originURL))
	if len(m) != 3 {
		return nil
	}
	host := m[1]
	if strings.HasPrefix(strings.TrimSpace(originURL), "ssh://") {
		return []string{
			"-c", fmt.Sprintf("url.https://%s/.insteadOf=ssh://git@%s/", host, host),
		}
	}
	return []string{
		"-c", fmt.Sprintf("url.https://%s/.insteadOf=git@%s:", host, host),
	}
}

func alignURLForSSHPOSIX(originURL string) string {
	args := alignURLForSSHArgs(originURL)
	if len(args) == 0 {
		return ""
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = sshpool.ShellQuote(a)
	}
	return strings.Join(quoted, " ")
}

func alignURLForHTTPSPOSIX(originURL string) string {
	args := alignURLForHTTPSArgs(originURL)
	if len(args) == 0 {
		return ""
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = sshpool.ShellQuote(a)
	}
	return strings.Join(quoted, " ")
}

func sanitizeHelperUser(u string) string {
	return strings.NewReplacer(`"`, "", `'`, "", "\n", "", "\r", "", "$", "").Replace(u)
}

func splitMarkerSections(out string) map[string]string {
	res := make(map[string]string)
	cur := ""
	var buf []string
	flush := func() {
		if cur != "" {
			res[cur] = strings.TrimSpace(strings.Join(buf, "\n"))
		}
		buf = nil
	}
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "===") && strings.HasSuffix(trim, "===") && len(trim) > 6 {
			flush()
			cur = strings.TrimSuffix(strings.TrimPrefix(trim, "==="), "===")
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return res
}
