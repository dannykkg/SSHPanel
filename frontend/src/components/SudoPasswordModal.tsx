import React, { useEffect, useState } from 'react';
import { useEscape } from '../utils/useEscape';
import { api } from '../api/backend';
import type { HostMeta, ToastLevel } from '../types';
import { Icon, Tile } from './Icons';
import { useI18n } from '../i18n';
import { errorText, hasErrorMarker } from '../i18n/errors';

export function isSudoRequiredError(err: any): boolean {
  return hasErrorMarker(err, 'SUDO_PASSWORD_REQUIRED');
}

export interface SudoPromptState {
  host: HostMeta;
  actionDesc?: string;
  onSuccess: () => void | Promise<void>;
}

interface Props {
  prompt: SudoPromptState | null;
  onClose: () => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

export const SudoPasswordModal: React.FC<Props> = ({ prompt, onClose, onToast }) => {
  const { t } = useI18n();
  const [pwd, setPwd] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  useEscape(onClose, !busy);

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
      onToast(t('modals.sudo.cached', { name: prompt.host.name }));
      const cb = prompt.onSuccess;
      onClose();
      await cb();
    } catch (e: any) {
      setErr(errorText(e));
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
            <h3 className="text-[16px] font-semibold m-0">{t('modals.sudo.title')}</h3>
            <p className="text-[12.5px] text-[var(--mut)] mt-1 mb-0">
              {t('modals.sudo.descHost')} <span className="text-[var(--txt)] font-medium">{prompt.host.name}</span>{t('modals.sudo.descOpen')}
              <span className="mono">{prompt.host.username}</span>
              {prompt.actionDesc ? t('modals.sudo.descAction', { action: prompt.actionDesc }) : t('modals.sudo.descGeneric')}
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
            <label className="block text-[12px] text-[var(--mut)] mb-1">{t('modals.sudo.label')}</label>
            <input
              type="password"
              autoFocus
              className="field"
              value={pwd}
              onChange={(e) => setPwd(e.target.value)}
              placeholder={t('modals.sudo.placeholder', { user: prompt.host.username })}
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
                {t('modals.sudo.useSsh')}
              </button>
            ) : (
              <span />
            )}

            <div className="flex items-center gap-2">
              <button type="button" className="btn btn-sm" onClick={onClose} disabled={busy}>
                {t('common.cancel')}
              </button>
              <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !pwd}>
                {busy ? t('modals.sudo.verifying') : t('modals.sudo.verify')}
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  );
};
