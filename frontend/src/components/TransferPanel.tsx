import React, { useState } from 'react';
import { payloadText } from '../i18n/errors';
import type { TransferProgress } from '../types';
import { Icon } from './Icons';
import { useI18n } from '../i18n';

function formatBytes(b: number): string {
  if (!b || b <= 0) return '0 B';
  if (b >= 1073741824) return `${(b / 1073741824).toFixed(2)} GB`;
  if (b >= 1048576) return `${(b / 1048576).toFixed(1)} MB`;
  if (b >= 1024) return `${(b / 1024).toFixed(0)} KB`;
  return `${b} B`;
}

function formatSpeed(bps?: number): string {
  if (!bps || bps <= 0) return '';
  if (bps >= 1048576) return `${(bps / 1048576).toFixed(1)} MB/s`;
  if (bps >= 1024) return `${(bps / 1024).toFixed(0)} KB/s`;
  return `${bps} B/s`;
}

interface Props {
  transfers: TransferProgress[];
  cancelingIds: Set<string>;
  onCancel: (taskId: string) => void;
  onDismiss: (taskId: string) => void;
  onClearDone: () => void;
}

export const TransferPanel: React.FC<Props> = ({
  transfers,
  cancelingIds,
  onCancel,
  onDismiss,
  onClearDone,
}) => {
  const [collapsed, setCollapsed] = useState(false);
  // Aliased: `t` is the loop variable for transfers below.
  const { t: tr } = useI18n();

  if (transfers.length === 0) return null;

  const activeCount = transfers.filter((t) => !t.done).length;
  const doneCount = transfers.length - activeCount;

  return (
    <div
      className="fixed right-5 bottom-5 z-50 w-[380px] max-w-[calc(100vw-2rem)] sheet pop-in overflow-hidden shadow-2xl border hair"
      role="region"
      aria-label={tr('hostDetail.transfer.ariaLabel')}
    >
      <div className="px-4 py-3 flex items-center justify-between gap-2 border-b hair bg-[var(--s1)]">
        <div className="flex items-center gap-2 min-w-0">
          <span
            className={`dot ${
              activeCount > 0 ? 'dot-ok' : 'dot-still dot-off'
            }`}
          />
          <span className="text-[13px] font-semibold truncate">
            {activeCount > 0
              ? tr('hostDetail.transfer.activeTitle', { n: activeCount })
              : tr('hostDetail.transfer.listTitle', { n: transfers.length })}
          </span>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          {doneCount > 0 && (
            <button
              type="button"
              onClick={onClearDone}
              className="btn btn-ghost btn-sm text-[11.5px]"
              title={tr('hostDetail.transfer.clearDoneTitle')}
            >
              {tr('hostDetail.transfer.clearDone')}
            </button>
          )}
          <button
            type="button"
            onClick={() => setCollapsed((v) => !v)}
            className="btn btn-ghost btn-sm btn-icon"
            title={collapsed ? tr('hostDetail.transfer.expand') : tr('hostDetail.transfer.collapse')}
          >
            <Icon name={collapsed ? 'chevronUp' : 'chevronDown'} className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      {!collapsed && (
        <div className="max-h-[280px] overflow-y-auto scroll divide-y divide-[var(--line)]">
          {transfers.map((t) => {
            const isCanceling = cancelingIds.has(t.taskId);
            const isUpload = t.direction === 'upload';
            const speed = !t.done ? formatSpeed(t.speedBps) : '';
            const fileBadge =
              t.fileTotal && t.fileTotal > 1
                ? `${t.fileIndex || 1}/${t.fileTotal}`
                : t.fileIndex && t.fileIndex > 1
                  ? tr('hostDetail.transfer.fileNth', { n: t.fileIndex })
                  : '';

            return (
              <div key={t.taskId} className="px-4 py-3 space-y-2">
                <div className="flex items-start justify-between gap-2.5">
                  <div className="flex items-center gap-2 min-w-0">
                    <span
                      className="w-7 h-7 rounded-lg grid place-items-center shrink-0"
                      style={{
                        background: t.err
                          ? 'rgba(239,68,68,0.14)'
                          : t.canceled
                            ? 'var(--s2)'
                            : t.done
                              ? 'rgba(16,185,129,0.14)'
                              : 'var(--acc-s)',
                        color: t.err
                          ? '#ef4444'
                          : t.canceled
                            ? 'var(--mut)'
                            : t.done
                              ? '#10b981'
                              : 'var(--acc)',
                      }}
                    >
                      <Icon
                        name={
                          t.err
                            ? 'alert'
                            : t.done && !t.canceled
                              ? 'check'
                              : isUpload
                                ? 'upload'
                                : 'download'
                        }
                        className="w-3.5 h-3.5"
                      />
                    </span>
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="text-[13px] font-medium truncate" title={t.filename}>
                          {t.filename || (isUpload ? tr('hostDetail.transfer.uploadFile') : tr('hostDetail.transfer.downloadFile'))}
                        </span>
                        {fileBadge && (
                          <span className="pill text-[10.5px] shrink-0 num">{fileBadge}</span>
                        )}
                      </div>
                      <div className="text-[11.5px] text-[var(--mut)] mt-0.5 flex items-center gap-2 num">
                        {t.done ? (
                          t.canceled ? (
                            <span>{tr('hostDetail.transfer.canceled')}</span>
                          ) : t.err ? (
                            <span className="text-[#ef4444] truncate" title={payloadText(t.errInfo, t.err)}>
                              {tr('hostDetail.transfer.failed', { err: payloadText(t.errInfo, t.err) })}
                            </span>
                          ) : (
                            <span className="text-[#10b981]">
                              {isUpload ? tr('hostDetail.transfer.uploadDone') : tr('hostDetail.transfer.downloadDone')}
                              {t.total > 0 ? ` · ${formatBytes(t.total)}` : ''}
                            </span>
                          )
                        ) : (
                          <>
                            <span>
                              {t.total > 0
                                ? `${formatBytes(t.transferred)} / ${formatBytes(t.total)}`
                                : t.transferred > 0
                                  ? formatBytes(t.transferred)
                                  : tr('hostDetail.transfer.preparing')}
                            </span>
                            {speed && <span>· {speed}</span>}
                          </>
                        )}
                      </div>
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0">
                    {!t.done ? (
                      <button
                        type="button"
                        disabled={isCanceling}
                        onClick={() => onCancel(t.taskId)}
                        className="btn btn-danger btn-sm"
                        title={tr('hostDetail.transfer.cancelTitle')}
                      >
                        <Icon name="x" className="w-3 h-3" />
                        <span>{isCanceling ? tr('hostDetail.transfer.canceling') : tr('common.cancel')}</span>
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={() => onDismiss(t.taskId)}
                        className="btn btn-ghost btn-sm btn-icon"
                        title={tr('common.close')}
                      >
                        <Icon name="x" className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                </div>

                {!t.done && (
                  <div className="flex items-center gap-2.5">
                    <div className="bar flex-1">
                      <i
                        style={{
                          width: `${Math.max(2, Math.min(100, t.pct || 0))}%`,
                        }}
                      />
                    </div>
                    <span className="text-[11.5px] font-medium mono num text-[var(--mut)] w-9 text-right">
                      {t.pct}%
                    </span>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
