import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type { BiometricStatus, VaultState } from '../types';
import { Icon } from './Icons';
import { useI18n } from '../i18n';
import { changeLanguage } from '../i18n/apply';
import { errorText, hasErrorCode } from '../i18n/errors';

interface Props {
  vaultState: VaultState;
  onUnlocked: () => void;
  /** The vault was reset (forgot password) and needs a new master password. */
  onReset: () => void;
  /** An AI agent tried to use this host while the vault was locked. */
  agentWaitingAlias?: string;
}

type Mode = 'main' | 'forgot' | 'restore';

export const VaultLockScreen: React.FC<Props> = ({ vaultState, onUnlocked, onReset, agentWaitingAlias }) => {
  const [pwd, setPwd] = useState('');
  const [confirm, setConfirm] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const [mode, setMode] = useState<Mode>('main');
  const [bio, setBio] = useState<BiometricStatus | null>(null);
  const [resetWord, setResetWord] = useState('');
  const [restoreFile, setRestoreFile] = useState('');
  const [restorePwd, setRestorePwd] = useState('');
  const [notice, setNotice] = useState('');
  const { t, lang } = useI18n();

  const isInit = vaultState === 'uninitialized';

  useEffect(() => {
    if (isInit) return;
    api.getBiometricStatus().then(setBio).catch(() => setBio(null));
  }, [isInit]);

  const go = (m: Mode) => {
    setErr('');
    setMode(m);
  };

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

  const unlockBio = async () => {
    setErr('');
    setBusy(true);
    try {
      await api.unlockWithBiometric();
      onUnlocked();
    } catch (ex: any) {
      if (!hasErrorCode(ex, 'biometric.canceled')) setErr(errorText(ex));
      api.getBiometricStatus().then(setBio).catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  const doReset = async () => {
    setBusy(true);
    setErr('');
    try {
      const res = await api.resetVault(resetWord);
      setResetWord('');
      setMode('main');
      setNotice(t('components.lock.resetDone', { kept: res.keptPath || '-' }));
      onReset();
    } catch (ex: any) {
      setErr(errorText(ex));
    } finally {
      setBusy(false);
    }
  };

  const pickRestore = async () => {
    try {
      const p = await api.pickVaultBackupFile();
      if (p) setRestoreFile(p);
    } catch (ex: any) {
      setErr(errorText(ex));
    }
  };

  const doRestore = async () => {
    setBusy(true);
    setErr('');
    try {
      await api.importVaultBackup(restoreFile, restorePwd);
      setRestorePwd('');
      onUnlocked();
    } catch (ex: any) {
      setErr(errorText(ex));
    } finally {
      setBusy(false);
    }
  };

  const errBox = err && <div className="px-3 py-2 rounded-xl bn-err text-[12.5px] text-center">{err}</div>;

  return (
    <div className="fixed inset-0 z-50 lock-backdrop flex items-center justify-center p-4">
      <div className="sheet pop-in w-full max-w-[410px] p-8 text-center">
        <div className="brand w-14 h-14 rounded-2xl mx-auto grid place-items-center">
          <Icon name={isInit || mode !== 'main' ? 'shield' : 'lock'} className="w-6 h-6" />
        </div>

        {mode === 'main' && (
          <>
            <h2 className="mt-5 text-[20px] font-semibold tracking-tight m-0">
              {isInit ? t('components.lock.initTitle') : t('components.lock.lockedTitle')}
            </h2>
            <p className="mt-1.5 text-[13px] text-[var(--mut)] m-0 leading-relaxed">
              {isInit ? t('components.lock.initDesc') : t('components.lock.lockedDesc')}
            </p>
            {notice && <div className="mt-3 px-3 py-2 rounded-xl bn-warn text-[12px] text-left">{notice}</div>}
            {!isInit && agentWaitingAlias && (
              <div className="mt-3 px-3 py-2 rounded-xl bn-warn text-[12px] text-left flex gap-2">
                <Icon name="bot" className="w-3.5 h-3.5 mt-0.5 shrink-0" />
                <span>{t('components.lock.agentWaiting', { alias: agentWaitingAlias })}</span>
              </div>
            )}
            {isInit && (
              <ul className="mt-4 text-left text-[12.5px] text-[var(--mut)] space-y-1.5 list-none p-0">
                <li className="flex gap-2"><Icon name="lock" className="w-3.5 h-3.5 mt-0.5 shrink-0" />{t('components.lock.guide1')}</li>
                <li className="flex gap-2"><Icon name="alert" className="w-3.5 h-3.5 mt-0.5 shrink-0" />{t('components.lock.guide2')}</li>
                <li className="flex gap-2"><Icon name="download" className="w-3.5 h-3.5 mt-0.5 shrink-0" />{t('components.lock.guide3')}</li>
              </ul>
            )}

            <form onSubmit={handleSubmit} className="mt-5 space-y-3 text-left">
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
              {errBox}
              <button type="submit" disabled={busy} className="btn btn-primary btn-lg w-full">
                {busy ? t('common.processing') : isInit ? t('components.lock.createAndEnter') : t('components.lock.unlock')}
              </button>
              {!isInit && bio?.enrolled && bio.available && (
                <button type="button" disabled={busy} onClick={unlockBio} className="btn btn-secondary btn-lg w-full">
                  <Icon name="shield" className="w-4 h-4" />
                  <span>{t('components.lock.touchId')}</span>
                </button>
              )}
            </form>

            <div className="mt-4 flex justify-center gap-3 text-[12px]">
              {isInit ? (
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => go('restore')}>
                  {t('components.lock.restoreLink')}
                </button>
              ) : (
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => go('forgot')}>
                  {t('components.lock.forgotLink')}
                </button>
              )}
            </div>
          </>
        )}

        {mode === 'forgot' && (
          <div className="text-left">
            <h2 className="mt-5 text-[19px] font-semibold tracking-tight m-0 text-center">{t('components.lock.forgotTitle')}</h2>
            <p className="mt-2 text-[12.5px] text-[var(--mut)] leading-relaxed">{t('components.lock.forgotDesc')}</p>
            <ol className="mt-2 pl-5 text-[12.5px] text-[var(--mut)] space-y-1">
              <li>{t('components.lock.forgotStep1')}</li>
              <li>{t('components.lock.forgotStep2')}</li>
              <li>{t('components.lock.forgotStep3')}</li>
            </ol>
            <div className="mt-3 px-3 py-2 rounded-xl bn-err text-[12px]">{t('components.lock.forgotWarn')}</div>
            <input
              className="field mt-3 mono text-center"
              placeholder={t('components.lock.forgotTypePh')}
              value={resetWord}
              onChange={(e) => setResetWord(e.target.value)}
            />
            <div className="mt-3">{errBox}</div>
            <div className="mt-3 flex gap-2">
              <button type="button" className="btn btn-ghost flex-1" onClick={() => go('main')}>
                {t('common.cancel')}
              </button>
              <button type="button" className="btn btn-danger flex-1" disabled={busy || resetWord !== 'RESET'} onClick={doReset}>
                {t('components.lock.forgotConfirm')}
              </button>
            </div>
          </div>
        )}

        {mode === 'restore' && (
          <div className="text-left">
            <h2 className="mt-5 text-[19px] font-semibold tracking-tight m-0 text-center">{t('components.lock.restoreTitle')}</h2>
            <p className="mt-2 text-[12.5px] text-[var(--mut)] leading-relaxed">{t('components.lock.restoreDesc')}</p>
            <div className="mt-3 flex items-center gap-2">
              <button type="button" className="btn btn-secondary btn-sm shrink-0" onClick={pickRestore}>
                {t('settings.sec.pickFile')}
              </button>
              <span className="mono text-[12px] text-[var(--mut)] truncate">{restoreFile || t('settings.sec.noFile')}</span>
            </div>
            <input
              type="password"
              className="field mt-3"
              placeholder={t('settings.sec.backupPwdPh')}
              value={restorePwd}
              onChange={(e) => setRestorePwd(e.target.value)}
            />
            <div className="mt-3">{errBox}</div>
            <div className="mt-3 flex gap-2">
              <button type="button" className="btn btn-ghost flex-1" onClick={() => go('main')}>
                {t('common.cancel')}
              </button>
              <button type="button" className="btn btn-primary flex-1" disabled={busy || !restoreFile || !restorePwd} onClick={doRestore}>
                {t('settings.sec.restoreBtn')}
              </button>
            </div>
          </div>
        )}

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
