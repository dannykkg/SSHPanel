import type zh from '../zh-CN/agent';

const agent: Record<keyof typeof zh, string> = {
  'agent.title': 'AI access',
  'agent.vaultOnly': 'Vault-only mode',
  'agent.summary':
    'AI tools connect to servers with native ssh / scp / rsync without ever seeing passwords or private keys. The first call to a host asks for your approval; once approved, single-use short-lived channels are issued automatically until the vault locks.',
  'agent.apiOn': 'API enabled',
  'agent.apiOff': 'API disabled',
  'agent.autoDisconnect': 'Disconnects when the vault locks',

  'agent.hosts.title': 'Host access',
  'agent.hosts.allowedCount': '{allowed} / {total} allowed',
  'agent.hosts.empty': 'No remote hosts',
  'agent.hosts.approvedTip': 'Approved for this vault session; expires when the vault locks',
  'agent.hosts.approved': 'Approved this session',
  'agent.hosts.fpPendingTip': 'Confirm the fingerprint on first connection to allow AI calls',
  'agent.hosts.fpPending': 'Fingerprint pending',
  'agent.hosts.authKey': 'Single-use key signing',
  'agent.hosts.authBuiltin': 'Built-in secure channel',
  'agent.hosts.bypassTun': 'Bypass TUN',
  'agent.hosts.revokeTip': 'Revoke the approval for this vault session; the next call will ask again',
  'agent.hosts.revoke': 'Revoke',
  'agent.hosts.test': 'Test',

  'agent.logs.title': 'Recent calls',
  'agent.logs.empty': 'No external calls yet. Click "Test" on a host row above to check the policy.',
  'agent.logs.allowed': 'Allowed',
  'agent.logs.blocked': 'Blocked',

  'agent.quick.title': 'Quick start',
  'agent.quick.installing': 'Installing…',
  'agent.quick.install': 'Install sp to PATH',
  'agent.quick.installed': 'Linked the sp command to {dst}',
  'agent.quick.installFailed': 'Install failed: {err}',
  'agent.quick.copyBriefTip': 'Copy one sentence that tells the AI to run sp guide for instructions',
  'agent.quick.copyBrief': 'Copy short prompt',
  'agent.quick.copyFullTip': 'Copy the full instructions and the list of authorized hosts',
  'agent.quick.copyFull': 'Copy full prompt',
  'agent.copiedFull': 'Copied the full AI prompt. Paste it into your agent.',
  'agent.copiedBrief': 'Copied the short prompt (the AI runs sp guide itself)',

  'agent.prompt.cardTitle': 'Setup instructions for AI agents',
  'agent.prompt.cardSub': 'No agent config changes needed. Just copy and paste.',
  'agent.prompt.modeFull': 'Full prompt',
  'agent.prompt.modeBrief': 'Short (runs sp guide)',
  'agent.prompt.brief':
    'When you need to connect to or work on a remote server, use the locally installed `sp` command (authentication is handled by the SSHPanel encrypted vault). Do not search ~/.ssh or ask for passwords or private keys. Before first use, run `sp guide` to get full usage and the list of authorized host aliases.',
  'agent.prompt.hostAuthKey': 'key signing',
  'agent.prompt.hostAuthBuiltin': 'built-in secure channel',
  'agent.prompt.hostBypassTun': 'bypass TUN',
  'agent.prompt.hostSysRoute': 'system routing',
  'agent.prompt.hostFpPending': ' (fingerprint to be confirmed on first connection)',
  'agent.prompt.hostLine': '- `{alias}` ({name} · {auth} · {net}{fp})',
  'agent.prompt.noHosts': '- Not listed yet. Run `sp list` to see the authorized host aliases.',
  'agent.prompt.full': `When you need to connect to or work on a remote server, use the local command-line tool \`sp\` (the SSHPanel encrypted vault provides password-free direct access):

## Rules
- Do not read \`~/.ssh\` and do not ask me for server IPs, passwords, or private keys. Call \`sp\` with the host alias directly.
- List authorized hosts: \`sp list\` (or \`sp list --json\`). Full instructions: \`sp guide\`.
- Run a remote command: \`sp ssh <alias> "<command>"\` (prefer one-shot, non-interactive commands).
- Upload / download files: \`sp scp <local> <alias>:<remote>\` or \`sp scp <alias>:<remote> <local>\`.
- Sync a directory: \`rsync -avz -e "sp ssh" <local_dir>/ <alias>:<remote_dir>/\`.
- If you see messages such as "vault locked", "switch disabled", or "fingerprint pending", tell me to unlock or confirm in SSHPanel.

## Authorized hosts
{hosts}`,

  'agent.sec.title': 'Security',
  'agent.sec.keyTitle': 'Single-use key signing',
  'agent.sec.keyDesc': 'Each call gets a burn-after-use channel valid for 15 seconds and at most 2 signatures. Keys are never shared across hosts.',
  'agent.sec.pwdTitle': 'Passwords stay in-process',
  'agent.sec.pwdDesc': 'Password hosts are reached through the SSHPanel built-in channel. The plaintext password is never returned.',
  'agent.sec.cfgTitle': 'Encrypted, tamper-proof config',
  'agent.sec.cfgDesc': 'The host list and AI access policy are encrypted together in vault.enc, so they cannot be read or altered directly.',
  'agent.sp.ok': 'sp is installed: {path}',
  'agent.sp.pathPending': 'sp.exe is installed at {path} and added to your user PATH. Open a new terminal (or restart the AI tool) to use it.',
  'agent.sp.other': 'The sp on PATH is not the one shipped with this app: {path}. Install to replace it.',
  'agent.sp.notInstalled': 'sp is not on your command-line PATH yet.',
  'agent.sp.noBinary': 'The sp binary shipped with this app was not found (dev builds: build bin/sp first).',
  'agent.sp.check': 'Run sp status in a terminal to check SSHPanel, the Vault lock state and the AI master switch.',
  'agent.sp.installedWin': 'Installed to {dst} and added to your user PATH; new terminals can run sp',
};

export default agent;
