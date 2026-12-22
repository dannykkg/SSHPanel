import React, { useState } from 'react';
import { api } from '../api/backend';
import type { AgentLog, HostMeta } from '../types';
import { Icon, Tile } from '../components/Icons';

interface Props {
  enabled: boolean;
  hosts: HostMeta[];
  logs: AgentLog[];
  approvedHostIds: string[];
  onToggleGlobal: (v: boolean) => void;
  onToggleHost: (hostId: string, v: boolean) => void;
  onRevokeApproval: (hostId: string) => void;
  onSimulate: (alias: string) => void;
  onToast: (msg: string) => void;
}

export const AgentVaultView: React.FC<Props> = ({
  enabled,
  hosts,
  logs,
  approvedHostIds,
  onToggleGlobal,
  onToggleHost,
  onRevokeApproval,
  onSimulate,
  onToast,
}) => {
  const [installing, setInstalling] = useState(false);
  const [promptMode, setPromptMode] = useState<'full' | 'brief'>('full');

  const remoteHosts = hosts.filter((h) => !h.isLocal);
  const allowedHosts = remoteHosts.filter((h) => h.allowAgent);
  const sampleAlias = allowedHosts[0]?.alias || remoteHosts[0]?.alias || 'aliyun-main';

  const briefPrompt = `需要连接或操作远程服务器时，请使用本机已安装的 \`sp\` 命令（由 SSHPanel 加密 Vault 托管鉴权），不要翻找 ~/.ssh 或索要密码/私钥。首次使用请先运行 \`sp guide\` 获取完整用法和当前已授权的主机别名列表。`;

  const hostLines =
    allowedHosts.length > 0
      ? allowedHosts
          .map((h) => {
            const auth = h.authType === 'ssh_key' ? '密钥代签' : '内置安全通道';
            const net = h.bypassTun ? '绕过TUN' : '系统路由';
            const fp = h.hostKeyPub ? '' : '（待首连确认指纹）';
            return `- \`${h.alias}\`（${h.name} · ${auth} · ${net}${fp}）`;
          })
          .join('\n')
      : '- 暂未列出，请先运行 `sp list` 查看当前已授权主机别名';

  const fullPrompt = `当你需要连接或操作远程服务器时，请使用本机命令行工具 \`sp\`（SSHPanel 加密 Vault 提供免密直连）：

## 使用规则
- 不要读取 \`~/.ssh\`，也不要向我索要服务器 IP、密码或私钥，直接使用主机别名调用 \`sp\`。
- 查看当前已授权主机：\`sp list\`（或 \`sp list --json\`），查看完整说明：\`sp guide\`。
- 执行远程命令：\`sp ssh <alias> "<command>"\`（优先单次非交互命令）。
- 上传 / 下载文件：\`sp scp <local> <alias>:<remote>\` 或 \`sp scp <alias>:<remote> <local>\`。
- 目录同步：\`rsync -avz -e "sp ssh" <local_dir>/ <alias>:<remote_dir>/\`。
- 若遇到「Vault 已锁定 / 开关未开启 / 待确认指纹」等提示，请直接告知我在 SSHPanel 中解锁或确认。

## 当前已授权主机
${hostLines}`;

  const activePrompt = promptMode === 'full' ? fullPrompt : briefPrompt;

  const copyPrompt = (mode: 'full' | 'brief') => {
    const text = mode === 'full' ? fullPrompt : briefPrompt;
    navigator.clipboard?.writeText(text).catch(() => {});
    onToast(mode === 'full' ? '已复制完整 AI 提示词，可直接粘贴给 Agent' : '已复制极简引导语（让 AI 自行执行 sp guide）');
  };

  const installSp = async () => {
    setInstalling(true);
    try {
      const dst = await api.installSpCliSymlink();
      onToast(`已将 sp 命令行软链到 ${dst}`);
    } catch (err: any) {
      onToast(`安装失败：${err?.message || err}`);
    } finally {
      setInstalling(false);
    }
  };

  return (
    <div className="@container max-w-[1720px] mx-auto px-8 py-8 space-y-5 fade-in">
      {/* Page header: title, one-line summary, the master switch */}
      <section className="flex flex-wrap items-center justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-[22px] font-semibold tracking-tight m-0 flex items-center gap-2.5 flex-wrap">
            AI 鉴权
            <span className="pill pill-acc">
              <Icon name="sparkles" className="w-3.5 h-3.5" />
              纯 Vault 模式
            </span>
          </h1>
          <p className="mt-1.5 text-[13px] text-[var(--mut)] m-0 max-w-[72ch] leading-relaxed">
            AI 用原生 ssh / scp / rsync 直连服务器，却碰不到密码和私钥。首次访问某台主机时弹窗确认，放行后在本次解锁期间自动签发单次短命通道。
          </p>
        </div>
        <label className="flex items-center gap-4 pl-4 pr-3 py-2.5 rounded-[14px] bg-[var(--card)] border hair cursor-pointer">
          <div>
            <div className="text-[14px] font-semibold">{enabled ? '接口已开启' : '接口已关闭'}</div>
            <div className="text-[12px] text-[var(--mut)] mt-0.5">Vault 锁定时自动断开</div>
          </div>
          <input
            type="checkbox"
            className="swc"
            checked={enabled}
            onChange={(e) => onToggleGlobal(e.target.checked)}
          />
        </label>
      </section>

      <div className="grid grid-cols-1 @5xl:grid-cols-[minmax(0,1fr)_420px] gap-5 items-start">
        {/* Main column: what you check and change often */}
        <div className="space-y-5 min-w-0">
          {/* Host Authorization Matrix */}
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center justify-between border-b hair">
              <span className="text-[14px] font-semibold">主机授权</span>
              <span className="text-[12px] text-[var(--mut)]">
                {allowedHosts.length} / {remoteHosts.length} 已允许
              </span>
            </div>
            <div className="divide">
              {remoteHosts.length === 0 ? (
                <div className="py-10 text-center text-[13px] text-[var(--mut)]">暂无远程主机</div>
              ) : (
                remoteHosts.map((h) => (
                  <div key={h.id} className="group row-hover flex items-center gap-4 px-5 py-3.5">
                    <Tile icon="server" hue={h.hue} sm />
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-[13.5px] font-medium truncate">{h.name}</span>
                        {approvedHostIds.includes(h.id) && (
                          <span className="pill pill-ok" title="本次 Vault 解锁期间已弹窗放行，锁定后自动失效">
                            本次已放行
                          </span>
                        )}
                        {!h.hostKeyPub && (
                          <span className="pill pill-warn" title="首次连接确认指纹后即可放行 AI 调用">
                            待确认指纹
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-2 mt-0.5 text-[12px] text-[var(--mut)]">
                        <span className="mono">sp ssh {h.alias}</span>
                        <span className="opacity-40">·</span>
                        <span>{h.authType === 'ssh_key' ? '单次密钥代签' : '内置安全通道'}</span>
                        {h.bypassTun && (
                          <>
                            <span className="opacity-40">·</span>
                            <span>绕过 TUN</span>
                          </>
                        )}
                      </div>
                    </div>
                    {approvedHostIds.includes(h.id) && (
                      <button
                        onClick={() => onRevokeApproval(h.id)}
                        className="btn btn-ghost btn-sm text-[var(--mut)]"
                        title="撤销本次解锁期间的放行状态，下次调用将重新弹窗确认"
                      >
                        <span>撤销</span>
                      </button>
                    )}
                    <button
                      onClick={() => onSimulate(h.alias)}
                      className="btn btn-ghost btn-sm reveal"
                    >
                      <Icon name="play" className="w-3.5 h-3.5" />
                      <span>测试</span>
                    </button>
                    <input
                      type="checkbox"
                      className="swc"
                      checked={h.allowAgent}
                      onChange={(e) => onToggleHost(h.id, e.target.checked)}
                    />
                  </div>
                ))
              )}
            </div>
          </section>

          {/* Recent Auth Logs */}
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center border-b hair">
              <span className="text-[14px] font-semibold">最近调用</span>
            </div>
            <div className="divide">
              {logs.length === 0 ? (
                <div className="py-10 text-center text-[13px] text-[var(--mut)]">
                  暂无外部调用记录，可点击上方主机行的「测试」验证策略。
                </div>
              ) : (
                logs.map((l) => (
                  <div key={l.id} className="flex items-center gap-4 px-5 py-3">
                    <span className={`dot ${l.ok ? 'dot-ok dot-still' : 'dot-err'}`} />
                    <div className="flex-1 min-w-0">
                      <div className="mono text-[12.5px] truncate">{l.cmd}</div>
                      <div className="text-[12px] text-[var(--mut)] mt-0.5">{l.mech}</div>
                    </div>
                    <span className={`pill ${l.ok ? 'pill-ok' : 'pill-err'}`}>
                      {l.ok ? '已放行' : '已拦截'}
                    </span>
                    <span className="text-[12px] text-[var(--mut)] num w-16 text-right">{l.time}</span>
                  </div>
                ))
              )}
            </div>
          </section>
        </div>

        {/* Side column: setup and reference; shown first when the page is a single column */}
        <div className="space-y-5 min-w-0 order-first @5xl:order-none">
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center border-b hair">
              <span className="text-[14px] font-semibold">快速开始</span>
            </div>
            <div className="p-4 space-y-3">
              <div className="code px-4 py-3 flex items-center gap-3">
                <span className="c-com">$</span>
                <span className="flex-1 truncate selectable">
                  <span className="c-key">sp</span> ssh {sampleAlias}{' '}
                  <span className="c-str">&quot;pm2 status&quot;</span>
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                <button onClick={installSp} disabled={installing} className="btn btn-secondary btn-sm">
                  <Icon name="terminal" className="w-3.5 h-3.5" />
                  {installing ? '安装中…' : '安装 sp 到 PATH'}
                </button>
                <button
                  onClick={() => copyPrompt('brief')}
                  className="btn btn-ghost btn-sm"
                  title="复制一句话，让 AI 自己运行 sp guide 获取说明"
                >
                  <Icon name="bot" className="w-3.5 h-3.5" />
                  复制引导语
                </button>
                <button
                  onClick={() => copyPrompt('full')}
                  className="btn btn-ghost btn-sm"
                  title="复制完整使用说明与当前已授权主机列表"
                >
                  <Icon name="copy" className="w-3.5 h-3.5" />
                  复制完整提示词
                </button>
              </div>
            </div>
          </section>

          {/* AI Prompt Preview & Copy Card */}
          <section className="panel overflow-hidden">
            <div className="px-5 py-3 flex flex-wrap items-center justify-between gap-2 border-b hair">
              <div className="min-w-0">
                <div className="text-[14px] font-semibold">给 AI Agent 的接入说明</div>
                <div className="text-[12px] text-[var(--mut)] mt-0.5">无需改写对方配置，复制粘贴即可用</div>
              </div>
              <button onClick={() => copyPrompt(promptMode)} className="btn btn-secondary btn-sm">
                <Icon name="copy" className="w-3.5 h-3.5" />
                <span>复制</span>
              </button>
            </div>
            <div className="p-4 space-y-3">
              <div className="seg">
                <button className={promptMode === 'full' ? 'on' : ''} onClick={() => setPromptMode('full')}>
                  完整提示词
                </button>
                <button className={promptMode === 'brief' ? 'on' : ''} onClick={() => setPromptMode('brief')}>
                  极简（自查 sp guide）
                </button>
              </div>
              <pre className="code p-3.5 m-0 whitespace-pre-wrap break-words selectable max-h-[300px] overflow-auto">
                {activePrompt}
              </pre>
            </div>
          </section>

          {/* Security mechanisms */}
          <section className="panel overflow-hidden">
            <div className="px-5 h-12 flex items-center border-b hair">
              <span className="text-[14px] font-semibold">安全机制</span>
            </div>
            <div className="divide">
              {[
                ['key', '#7c6cff', '单次密钥代签', '每次调用生成 15 秒 / 限签 2 次的即焚通道，不共享跨主机密钥'],
                ['shield', '#10b981', '密码不出进程', '密码主机由 SSHPanel 内置通道直连执行，绝不向外返回明文密码'],
                ['zap', '#f59e0b', '配置密文防篡改', '主机清单与 AI 权限策略整体加密存入 vault.enc，防直读防偷改'],
              ].map(([ic, hue, t, d]) => (
                <div key={t} className="flex gap-3 px-5 py-3.5">
                  <Tile icon={ic} hue={hue} sm />
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold">{t}</div>
                    <div className="text-[12.5px] text-[var(--mut)] mt-0.5 leading-relaxed">{d}</div>
                  </div>
                </div>
              ))}
            </div>
          </section>
        </div>
      </div>
    </div>
  );
};
