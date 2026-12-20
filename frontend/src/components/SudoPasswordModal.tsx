import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type { HostMeta } from '../types';
import { Icon, Tile } from './Icons';

export function isSudoRequiredError(err: any): boolean {
  const msg = String(err?.message || err || '');
  return msg.includes('SUDO_PASSWORD_REQUIRED');
}

export interface SudoPromptState {
  host: HostMeta;
  actionDesc?: string;
  onSuccess: () => void | Promise<void>;
}

interface Props {
  prompt: SudoPromptState | null;
  onClose: () => void;
  onToast: (msg: string) => void;
}

export const SudoPasswordModal: React.FC<Props> = ({ prompt, onClose, onToast }) => {
  const [pwd, setPwd] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  // Always clear password buffer when prompt changes, closes, or switches host.
  useEffect(() => {
    setPwd('');
    setErr('');
    setBusy(false);
  }, [prompt?.host.id, prompt]);

  if (!prompt) return null;

  const handleClose = () => {
    setPwd('');
    setErr('');
    onClose();
  };

  const submit = async (useHostSSH: boolean) => {
    setBusy(true);
    setErr('');
    try {
      await api.setHostSudoPassword(prompt.host.id, useHostSSH ? '' : pwd, useHostSSH);
      setPwd('');
      onToast(`已缓存 ${prompt.host.name} 的 sudo 会话授权（仅本次连接有效）`);
      const cb = prompt.onSuccess;
      onClose();
      await cb();
    } catch (e: any) {
      setErr(String(e?.message || e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy) handleClose();
      }}
    >
      <div className="sheet pop-in w-full max-w-[440px] p-6 space-y-4">
        <div className="flex items-start gap-3">
          <Tile icon="shield" hue="#f59e0b" />
          <div className="min-w-0 flex-1">
            <h3 className="text-[16px] font-semibold m-0">需要 sudo 密码</h3>
            <p className="text-[12.5px] text-[var(--mut)] mt-1 mb-0">
              主机 <span className="text-[var(--txt)] font-medium">{prompt.host.name}</span>（
              <span className="mono">{prompt.host.username}</span>）
              {prompt.actionDesc ? `执行「${prompt.actionDesc}」` : '执行当前管理操作'}需要提权。密码仅缓存在内存中，断开主机或锁定保险库后自动清零。
            </p>
          </div>
          <button type="button" onClick={handleClose} className="btn btn-ghost btn-sm btn-icon" disabled={busy}>
            <Icon name="x" className="w-3.5 h-3.5" />
          </button>
        </div>

        <form
          onSubmit={(e) => {
            e.preventDefault();
            submit(false);
          }}
          className="space-y-3"
        >
          <div>
            <label className="block text-[12px] text-[var(--mut)] mb-1">sudo 密码</label>
            <input
              type="password"
              autoFocus
              className="field"
              value={pwd}
              onChange={(e) => setPwd(e.target.value)}
              placeholder={`输入 ${prompt.host.username} 的 sudo 密码`}
            />
          </div>

          {err && (
            <div className="text-[12.5px] text-[var(--err)] bg-[var(--err)]/10 border border-[var(--err)]/20 rounded-lg px-3 py-2">
              {err}
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            {prompt.host.authType === 'password' ? (
              <button
                type="button"
                className="btn btn-sm"
                disabled={busy}
                onClick={() => submit(true)}
              >
                <Icon name="key" className="w-3.5 h-3.5" />
                使用当前 SSH 登录密码
              </button>
            ) : (
              <span />
            )}

            <div className="flex items-center gap-2">
              <button type="button" className="btn btn-sm" onClick={onClose} disabled={busy}>
                取消
              </button>
              <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !pwd}>
                {busy ? '验证中…' : '验证并继续'}
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  );
};
