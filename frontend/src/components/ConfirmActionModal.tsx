import React, { useEffect, useRef, useState } from 'react';
import { Icon, Tile } from './Icons';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

export interface ConfirmActionSpec {
  title: string;
  description: string;
  risk: 'danger' | 'warning';
  hostLabel?: string;
  targetLabel?: string;
  commandPreview?: string;
  confirmLabel?: string;
  onConfirm: () => Promise<void> | void;
}

export const ConfirmActionModal: React.FC<{
  spec: ConfirmActionSpec;
  onClose: () => void;
}> = ({ spec, onClose }) => {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const [errMsg, setErrMsg] = useState('');
  const cancelBtnRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    setErrMsg('');
  }, [spec]);

  // Focus cancel button by default so accidental Enter never triggers destructive ops
  useEffect(() => {
    cancelBtnRef.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [busy, onClose]);

  const handleConfirm = async () => {
    setBusy(true);
    setErrMsg('');
    try {
      await spec.onConfirm();
      onClose();
    } catch (e: any) {
      setErrMsg(errorText(e, t('modals.confirm.failed')));
    } finally {
      setBusy(false);
    }
  };

  const isDanger = spec.risk === 'danger';
  const hue = isDanger ? '#ef4444' : '#f59e0b';

  return (
    <div className="fixed inset-0 z-50 overlay flex items-center justify-center p-4">
      <div className="sheet pop-in w-full max-w-[500px] overflow-hidden">
        <div className="px-6 pt-6 flex items-start gap-3.5">
          <Tile icon="alert" hue={hue} />
          <div className="flex-1 min-w-0">
            <h3 className="text-[17px] font-semibold tracking-tight m-0">{spec.title}</h3>
            <p className="mt-1 text-[13px] text-[var(--mut)] m-0 leading-relaxed">
              {spec.description}
            </p>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="btn btn-ghost btn-sm btn-icon"
          >
            <Icon name="x" className="w-3.5 h-3.5" />
          </button>
        </div>

        <div className="px-6 py-5 space-y-3">
          {(spec.hostLabel || spec.targetLabel) && (
            <div className="rounded-[12px] border hair bg-[var(--s1)] px-3.5 py-2.5 space-y-1.5 text-[12.5px]">
              {spec.hostLabel && (
                <div className="flex items-center justify-between gap-3">
                  <span className="text-[var(--mut)] shrink-0">{t('modals.confirm.host')}</span>
                  <span className="font-medium truncate">{spec.hostLabel}</span>
                </div>
              )}
              {spec.targetLabel && (
                <div className="flex items-center justify-between gap-3">
                  <span className="text-[var(--mut)] shrink-0">{t('modals.confirm.target')}</span>
                  <span className="mono truncate">{spec.targetLabel}</span>
                </div>
              )}
            </div>
          )}

          {spec.commandPreview && (
            <div>
              <div className="text-[11.5px] font-medium text-[var(--mut)] mb-1.5">
                {t('modals.confirm.command')}
              </div>
              <pre className="code px-3.5 py-2.5 m-0 text-[12px] whitespace-pre-wrap break-all selectable">
                {spec.commandPreview}
              </pre>
            </div>
          )}

          {errMsg && (
            <div className="px-3.5 py-2.5 rounded-xl bn-err text-[12.5px] break-words">
              {errMsg}
            </div>
          )}
        </div>

        <div className="px-6 py-4 border-t hair flex items-center justify-end gap-2 bg-[var(--s1)] rounded-b-[20px]">
          <button
            ref={cancelBtnRef}
            type="button"
            disabled={busy}
            onClick={onClose}
            className="btn btn-secondary"
          >
            {t('common.cancel')}
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={handleConfirm}
            className={`btn ${isDanger ? 'btn-danger-solid' : 'btn-primary'}`}
          >
            {busy ? t('modals.confirm.running') : spec.confirmLabel || t('modals.confirm.run')}
          </button>
        </div>
      </div>
    </div>
  );
};
