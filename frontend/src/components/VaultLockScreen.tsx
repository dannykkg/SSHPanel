import React, { useState } from 'react';
import { api } from '../api/backend';
import type { VaultState } from '../types';
import { Icon } from './Icons';
import { useI18n } from '../i18n';
import { changeLanguage } from '../i18n/apply';
import { errorText } from '../i18n/errors';

interface Props {
  vaultState: VaultState;
  onUnlocked: () => void;
}

export const VaultLockScreen: React.FC<Props> = ({ vaultState, onUnlocked }) => {
  const [pwd, setPwd] = useState('');
  const [confirm, setConfirm] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const { t, lang } = useI18n();

  const isInit = vaultState === 'uninitialized';

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr('');
    if (pwd.length < 4) {
      setErr(t('components.lock.pwdTooShort'));
      return;
    }
    if (isInit && pwd !== confirm) {
      setErr(t('components.lock.pwdMismatch'));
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
      setErr(errorText(ex, t('components.lock.unlockFailed')));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 lock-backdrop flex items-center justify-center p-4">
      <div className="sheet pop-in w-full max-w-[390px] p-8 text-center">
        <div className="brand w-14 h-14 rounded-2xl mx-auto grid place-items-center">
          <Icon name={isInit ? 'shield' : 'lock'} className="w-6 h-6" />
        </div>
        <h2 className="mt-5 text-[20px] font-semibold tracking-tight m-0">
          {isInit ? t('components.lock.initTitle') : t('components.lock.lockedTitle')}
        </h2>
        <p className="mt-1.5 text-[13px] text-[var(--mut)] m-0 leading-relaxed">
          {isInit ? t('components.lock.initDesc') : t('components.lock.lockedDesc')}
        </p>

        <form onSubmit={handleSubmit} className="mt-6 space-y-3 text-left">
          <input
            type="password"
            autoFocus
            value={pwd}
            onChange={(e) => setPwd(e.target.value)}
            placeholder={isInit ? t('components.lock.initPlaceholder') : t('components.lock.unlockPlaceholder')}
            className="field text-center"
            style={{ height: 42, fontSize: 15 }}
          />
          {isInit && (
            <input
              type="password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              placeholder={t('components.lock.confirmPlaceholder')}
              className="field text-center"
              style={{ height: 42, fontSize: 15 }}
            />
          )}
          {isInit && pwd.length > 0 && pwd.length < 8 && (
            <div className="px-3 py-1.5 rounded-xl bg-amber-500/10 border border-amber-500/25 text-amber-400 text-[11.5px] text-center">
              {t('components.lock.weakPwd')}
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
            {busy ? t('common.processing') : isInit ? t('components.lock.createAndEnter') : t('components.lock.unlock')}
          </button>
        </form>

        <div className="mt-5 text-[12px] text-[var(--mut)]">{t('components.lock.footer')}</div>

        <div className="mt-3 flex justify-center gap-1 text-[12px]">
          {(['zh-CN', 'en'] as const).map((l) => (
            <button
              key={l}
              type="button"
              onClick={() => void changeLanguage(l).catch(() => {})}
              className={`btn btn-ghost btn-sm ${lang === l ? 'text-[var(--txt)]' : 'text-[var(--mut)]'}`}
              aria-pressed={lang === l}
            >
              {l === 'zh-CN' ? t('common.langZh') : t('common.langEn')}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
};
