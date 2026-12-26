import React, { useEffect, useState } from 'react';
import { IS_MAC } from '../utils/platform';
import type { AgentApprovalRequest } from '../types';
import { Icon, Tile } from './Icons';
import { useI18n } from '../i18n';

interface Props {
  request: AgentApprovalRequest;
  queuedCount: number;
  onResolve: (id: string, approved: boolean) => void;
  /** Allow just this request; the host is asked again next time. */
  onAllowOnce: (id: string) => void;
}

export const AgentApprovalModal: React.FC<Props> = ({ request, queuedCount, onResolve, onAllowOnce }) => {
  const { t } = useI18n();
  const [remainSec, setRemainSec] = useState(() =>
    Math.max(0, Math.ceil((request.expiresAt - Date.now()) / 1000)),
  );
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const update = () => {
      setRemainSec(Math.max(0, Math.ceil((request.expiresAt - Date.now()) / 1000)));
    };
    update();
    const timer = window.setInterval(update, 500);
    return () => window.clearInterval(timer);
  }, [request.id, request.expiresAt]);

  const handle = async (approved: boolean | 'once') => {
    if (submitting) return;
    setSubmitting(true);
    try {
      if (approved === 'once') await onAllowOnce(request.id);
      else await onResolve(request.id, approved);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 overlay flex items-center justify-center p-4">
      <div className="sheet pop-in w-full max-w-[520px] overflow-hidden">
        <div className="px-6 pt-6 flex items-start gap-3.5">
          <Tile icon="shield" hue="#7c6cff" />
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <h3 className="text-[17px] font-semibold tracking-tight m-0">
                {t('modals.agentApproval.title')}
              </h3>
              {queuedCount > 1 && (
                <span className="pill pill-warn">{t('modals.agentApproval.queued', { n: queuedCount - 1 })}</span>
              )}
            </div>
            <p className="mt-1 text-[13px] text-[var(--mut)] m-0 leading-relaxed">
              {t('modals.agentApproval.desc')}
            </p>
          </div>
        </div>

        <div className="p-6 space-y-4">
          <div className="p-3.5 rounded-xl bg-[var(--s1)] border hair flex items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="text-[14px] font-semibold truncate">{request.hostName}</div>
              <div className="flex items-center gap-2 mt-0.5 text-[12px] text-[var(--mut)]">
                <span className="mono">{request.alias}</span>
                <span className="opacity-40">·</span>
                <span>{request.authType === 'ssh_key' ? t('modals.agentApproval.keySign') : t('modals.agentApproval.builtinChannel')}</span>
                {IS_MAC && request.bypassTun && (
                  <>
                    <span className="opacity-40">·</span>
                    <span>{t('modals.agentApproval.bypassTun')}</span>
                  </>
                )}
              </div>
            </div>
            <span className="pill pill-acc shrink-0 num">{remainSec}s</span>
          </div>

          <div>
            <div className="label">{t('modals.agentApproval.command')}</div>
            <pre className="code p-3 m-0 whitespace-pre-wrap break-all selectable max-h-[140px] overflow-auto">
              {request.command}
            </pre>
            <div className="mt-2 text-[12px] text-[var(--mut)] leading-relaxed">{t('modals.agentApproval.scopeNote')}</div>
          </div>
        </div>

        <div className="px-6 py-4 border-t hair flex items-center justify-between gap-3 bg-[var(--s1)]">
          <span className="text-[12px] text-[var(--mut)]">
            {t('modals.agentApproval.revokeHint')}
          </span>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              disabled={submitting}
              onClick={() => handle(false)}
              className="btn btn-secondary"
            >
              {t('modals.agentApproval.deny')}
            </button>
            <button
              type="button"
              disabled={submitting}
              onClick={() => handle('once')}
              className="btn btn-secondary"
              title={t('modals.agentApproval.onceTip')}
            >
              {t('modals.agentApproval.once')}
            </button>
            <button
              type="button"
              disabled={submitting}
              onClick={() => handle(true)}
              className="btn btn-primary"
            >
              <Icon name="check" className="w-3.5 h-3.5" />
              <span>{t('modals.agentApproval.allow')}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
