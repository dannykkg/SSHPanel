import React, { useState } from 'react';
import { api } from '../api/backend';
import type { VaultState } from '../types';
import { Icon } from './Icons';

interface Props {
  vaultState: VaultState;
  onUnlocked: () => void;
}

export const VaultLockScreen: React.FC<Props> = ({ vaultState, onUnlocked }) => {
  const [pwd, setPwd] = useState('');
  const [confirm, setConfirm] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const isInit = vaultState === 'uninitialized';

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr('');
    if (pwd.length < 4) {
      setErr('主密码至少 4 位');
      return;
    }
    if (isInit && pwd !== confirm) {
      setErr('两次输入的主密码不一致');
      return;
    }
    setBusy(true);
    try {
      if (isInit) {
        await api.initVault(pwd);
      } else {
        await api.unlockVault(pwd);
      }
      setPwd('');
      setConfirm('');
      onUnlocked();
    } catch (ex: any) {
      setErr(String(ex?.message || ex || '解锁失败'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 overlay flex items-center justify-center p-4">
      <div className="sheet pop-in w-full max-w-[390px] p-8 text-center">
        <div className="brand w-14 h-14 rounded-2xl mx-auto grid place-items-center">
          <Icon name={isInit ? 'shield' : 'lock'} className="w-6 h-6" />
        </div>
        <h2 className="mt-5 text-[20px] font-semibold tracking-tight m-0">
          {isInit ? '创建本地加密 Vault' : 'Vault 已锁定'}
        </h2>
        <p className="mt-1.5 text-[13px] text-[var(--mut)] m-0 leading-relaxed">
          {isInit
            ? '设置一个主密码保护所有服务器密码、SSH 密钥与 Git 凭据。'
            : '输入主密码继续。锁定期间 AI 鉴权自动断开。'}
        </p>

        <form onSubmit={handleSubmit} className="mt-6 space-y-3 text-left">
          <input
            type="password"
            autoFocus
            value={pwd}
            onChange={(e) => setPwd(e.target.value)}
            placeholder={isInit ? '设置主密码（至少 4 位）' : '输入主密码'}
            className="field text-center"
            style={{ height: 42, fontSize: 15 }}
          />
          {isInit && (
            <input
              type="password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              placeholder="再次确认主密码"
              className="field text-center"
              style={{ height: 42, fontSize: 15 }}
            />
          )}
          {isInit && pwd.length > 0 && pwd.length < 8 && (
            <div className="px-3 py-1.5 rounded-xl bg-amber-500/10 border border-amber-500/25 text-amber-400 text-[11.5px] text-center">
              当前密码较短（少于 8 位），建议使用更长的主密码以提升离线抗破解强度
            </div>
          )}
          {err && (
            <div className="px-3 py-2 rounded-xl bn-err text-[12.5px] text-center">{err}</div>
          )}
          <button
            type="submit"
            disabled={busy}
            className="btn btn-primary btn-lg w-full"
          >
            {busy ? '处理中…' : isInit ? '创建并进入工作台' : '解锁'}
          </button>
        </form>

        <div className="mt-5 text-[12px] text-[var(--mut)]">
          Argon2id · AES-256-GCM · 仅存于本机，不读写 ~/.ssh
        </div>
      </div>
    </div>
  );
};
