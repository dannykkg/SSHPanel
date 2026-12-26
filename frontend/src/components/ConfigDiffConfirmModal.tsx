import React, { useMemo, useState } from 'react';
import { useEscape } from '../utils/useEscape';
import { payloadText } from '../i18n/errors';
import type { ConfigApplyResult, ReloadCapability } from '../types';
import { buildSplitRows, computeLineDiff, type DiffLine } from '../utils/diff';
import { Icon, Tile } from './Icons';
import { useI18n } from '../i18n';

export interface StructuredChangeSummary {
  path: string;
  op: 'set' | 'add' | 'delete';
  before?: string;
  after?: string;
}

interface Props {
  hostLabel: string;
  filePath: string;
  oldText: string;
  newText: string;
  writeCommandPreview: string;
  reloadCapability: ReloadCapability;
  changeSummaries?: StructuredChangeSummary[];
  /** Custom label overrides (e.g. Nginx save & reload) */
  saveAndRestartLabel?: string;
  saveOnlyLabel?: string;
  /** Result from last apply attempt (shows error / conflict / rollback UI inline) */
  applyResult?: ConfigApplyResult | null;
  busy?: boolean;
  rollingBack?: boolean;
  onClose: () => void;
  onConfirm: (opts: { doRestart: boolean; force?: boolean }) => Promise<void> | void;
  onRollback?: (backupPath: string) => Promise<void> | void;
}

function lineClass(kind: DiffLine['kind']): string {
  if (kind === 'add') return 'diff-add';
  if (kind === 'del') return 'diff-del';
  return 'diff-ctx';
}

function lineMark(kind: DiffLine['kind']): string {
  if (kind === 'add') return '+';
  if (kind === 'del') return '-';
  return ' ';
}

export const ConfigDiffConfirmModal: React.FC<Props> = ({
  hostLabel,
  filePath,
  oldText,
  newText,
  writeCommandPreview,
  reloadCapability,
  changeSummaries,
  saveAndRestartLabel,
  saveOnlyLabel,
  applyResult,
  busy = false,
  rollingBack = false,
  onClose,
  onConfirm,
  onRollback,
}) => {
  const { t } = useI18n();
  const [viewMode, setViewMode] = useState<'unified' | 'split'>('unified');
  useEscape(onClose, !busy);
  const [expandAll, setExpandAll] = useState(false);
  const [showCmd, setShowCmd] = useState(false);

  const diff = useMemo(() => computeLineDiff(oldText, newText, 3), [oldText, newText]);
  const visibleLines = useMemo(() => {
    if (expandAll) return diff.lines;
    return diff.hunks.flatMap((h) => h.lines);
  }, [diff, expandAll]);
  const splitRows = useMemo(() => buildSplitRows(visibleLines), [visibleLines]);

  const hasConflict = Boolean(applyResult?.conflict);
  const canRollback = Boolean(applyResult && !applyResult.ok && applyResult.written && applyResult.backupPath && onRollback);

  return (
    <div className="fixed inset-0 z-50 overlay flex items-center justify-center p-4">
      <div className="sheet pop-in w-full max-w-[920px] max-h-[90vh] flex flex-col overflow-hidden">
        {/* Header */}
        <div className="px-6 pt-5 pb-4 border-b hair flex items-start justify-between gap-4 shrink-0">
          <div className="flex items-start gap-3 min-w-0">
            <Tile icon="blocks" hue="#7c6cff" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-[17px] font-semibold tracking-tight m-0">{t('config.diff.title')}</h3>
                <span className="pill">{hostLabel}</span>
                <span className="pill pill-ok num">+{diff.added}</span>
                <span className="pill pill-err num">-{diff.removed}</span>
              </div>
              <div className="mt-1 mono text-[12px] text-[var(--mut)] truncate">{filePath}</div>
            </div>
          </div>
          <button
            type="button"
            disabled={busy || rollingBack}
            onClick={onClose}
            className="btn btn-ghost btn-sm btn-icon"
          >
            <Icon name="x" className="w-3.5 h-3.5" />
          </button>
        </div>

        {/* Scrollable Body */}
        <div className="p-6 space-y-4 overflow-y-auto scroll flex-1 min-h-0">
          {/* Reload capability warning when no restart command */}
          {!reloadCapability.supported ? (
            <div className="px-3.5 py-2.5 rounded-xl bn-warn text-[12.5px] flex items-start gap-2.5">
              <Icon name="alert" className="w-4 h-4 mt-0.5 shrink-0" />
              <div className="leading-relaxed">
                <div className="font-medium">{t('config.diff.noReloadTitle')}</div>
                <div className="opacity-90 mt-0.5">
                  {reloadCapability.warning ||
                    t('config.diff.noReloadDesc')}
                </div>
              </div>
            </div>
          ) : (
            <div className="px-3.5 py-2.5 rounded-xl border hair bg-[var(--s1)] text-[12.5px] flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2 min-w-0">
                <span className="dot dot-ok dot-still" />
                <span className="font-medium">
                  {t('config.diff.linkedService', { name: reloadCapability.serviceName })}
                </span>
                <span className="text-[var(--mut)]">{t('config.diff.restartSupported')}</span>
              </div>
              {reloadCapability.restartCmd && (
                <span className="mono text-[12px] text-[var(--mut)] truncate max-w-[420px]">
                  {reloadCapability.restartCmd}
                </span>
              )}
            </div>
          )}

          {/* Error / Conflict / Rollback banner */}
          {applyResult && !applyResult.ok && (
            <div className="px-4 py-3 rounded-xl bn-err text-[12.5px] space-y-2">
              <div className="flex items-start gap-2">
                <Icon name="alert" className="w-4 h-4 mt-0.5 shrink-0" />
                <div className="flex-1 min-w-0">
                  <div className="font-medium break-all">{payloadText(applyResult.errorInfo, applyResult.error) || t('config.diff.applyFailed')}</div>
                  {applyResult.restartOutput && (
                    <pre className="code mt-2 p-2.5 text-[11.5px] max-h-28 overflow-auto whitespace-pre-wrap selectable">
                      {applyResult.restartOutput}
                    </pre>
                  )}
                </div>
              </div>
              {canRollback && (
                <div className="flex justify-end">
                  <button
                    type="button"
                    disabled={rollingBack}
                    onClick={() => onRollback!(applyResult.backupPath!)}
                    className="btn btn-danger-solid btn-sm"
                  >
                    <Icon name="undo" className="w-3.5 h-3.5" />
                    <span>{rollingBack ? t('config.diff.rollingBack') : t('config.diff.rollback')}</span>
                  </button>
                </div>
              )}
            </div>
          )}

          {/* Structured key-level change summary */}
          {changeSummaries && changeSummaries.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-[12px] font-medium text-[var(--mut)]">
                {t('config.diff.changedItems', { count: changeSummaries.length })}
              </div>
              <div className="rounded-[12px] border hair bg-[var(--s1)] divide max-h-32 overflow-y-auto scroll">
                {changeSummaries.map((c, idx) => (
                  <div
                    key={c.path + idx}
                    className="px-3 py-1.5 text-[12px] flex flex-wrap items-center gap-2"
                  >
                    <span
                      className={`pill ${
                        c.op === 'add' ? 'pill-ok' : c.op === 'delete' ? 'pill-err' : 'pill-acc'
                      }`}
                      style={{ height: 18, fontSize: 11, padding: '0 6px' }}
                    >
                      {c.op === 'add' ? t('config.diff.opAdd') : c.op === 'delete' ? t('config.diff.opDelete') : t('config.diff.opSet')}
                    </span>
                    <span className="mono font-medium">{c.path}</span>
                    {c.op === 'set' && (
                      <span className="mono text-[var(--mut)] truncate">
                        {c.before ?? ''} → <span className="text-[var(--foreground)]">{c.after ?? ''}</span>
                      </span>
                    )}
                    {c.op === 'add' && (
                      <span className="mono text-[var(--success)] truncate">= {c.after ?? ''}</span>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Diff Toolbar */}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="seg">
              <button
                type="button"
                className={viewMode === 'unified' ? 'on' : ''}
                onClick={() => setViewMode('unified')}
              >
                {t('config.diff.unified')}
              </button>
              <button
                type="button"
                className={viewMode === 'split' ? 'on' : ''}
                onClick={() => setViewMode('split')}
              >
                {t('config.diff.split')}
              </button>
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setExpandAll((p) => !p)}
                className="btn btn-ghost btn-sm"
              >
                {expandAll ? t('config.diff.contextOnly') : t('config.diff.expandAll', { count: diff.lines.length })}
              </button>
              <button
                type="button"
                onClick={() => setShowCmd((p) => !p)}
                className="btn btn-ghost btn-sm"
              >
                <Icon name="terminal" className="w-3.5 h-3.5" />
                <span>{showCmd ? t('config.diff.hideCmd') : t('config.diff.showCmd')}</span>
              </button>
            </div>
          </div>

          {/* Collapsible command preview */}
          {showCmd && (
            <div className="rounded-[12px] border hair bg-[var(--s1)] p-3 space-y-2 fade-in">
              <div className="text-[11.5px] font-medium text-[var(--mut)]">
                {t('config.diff.writeCmd')}
              </div>
              <pre className="code p-2.5 m-0 text-[11.5px] whitespace-pre-wrap break-all selectable">
                {writeCommandPreview}
              </pre>
              {reloadCapability.supported && reloadCapability.restartCmd && (
                <>
                  <div className="text-[11.5px] font-medium text-[var(--mut)] pt-1">
                    {t('config.diff.restartCmd')}
                  </div>
                  <pre className="code p-2.5 m-0 text-[11.5px] whitespace-pre-wrap break-all selectable">
                    {reloadCapability.restartCmd}
                  </pre>
                </>
              )}
            </div>
          )}

          {/* Diff Viewer */}
          <div className="code overflow-auto max-h-[38vh] selectable">
            {viewMode === 'unified' ? (
              <div className="min-w-max py-1.5 text-[12px] leading-[1.6]">
                {expandAll
                  ? diff.lines.map((l, idx) => (
                      <div key={idx} className={`flex px-2 ${lineClass(l.kind)}`}>
                        <span className="w-10 text-right pr-2 opacity-40 select-none shrink-0 num">
                          {l.oldLineNo ?? ''}
                        </span>
                        <span className="w-10 text-right pr-2 opacity-40 select-none shrink-0 num">
                          {l.newLineNo ?? ''}
                        </span>
                        <span className="w-4 text-center select-none shrink-0 font-semibold">
                          {lineMark(l.kind)}
                        </span>
                        <span className="whitespace-pre pr-4">{l.text}</span>
                      </div>
                    ))
                  : diff.hunks.map((h, hi) => (
                      <React.Fragment key={hi}>
                        {h.collapsedBefore > 0 && (
                          <div className="px-4 py-1 text-[11.5px] text-[#7c88a1] bg-white/[0.03] border-y border-white/[0.05]">
                            {t('config.diff.collapsed', { count: h.collapsedBefore })}
                          </div>
                        )}
                        {h.lines.map((l, li) => (
                          <div key={`${hi}-${li}`} className={`flex px-2 ${lineClass(l.kind)}`}>
                            <span className="w-10 text-right pr-2 opacity-40 select-none shrink-0 num">
                              {l.oldLineNo ?? ''}
                            </span>
                            <span className="w-10 text-right pr-2 opacity-40 select-none shrink-0 num">
                              {l.newLineNo ?? ''}
                            </span>
                            <span className="w-4 text-center select-none shrink-0 font-semibold">
                              {lineMark(l.kind)}
                            </span>
                            <span className="whitespace-pre pr-4">{l.text}</span>
                          </div>
                        ))}
                      </React.Fragment>
                    ))}
              </div>
            ) : (
              <div className="grid grid-cols-2 min-w-[680px] text-[12px] leading-[1.6] py-1.5">
                <div className="border-r border-white/[0.08]">
                  {splitRows.map((row, idx) => (
                    <div
                      key={idx}
                      className={`flex px-2 min-h-[19px] ${
                        row.left ? lineClass(row.left.kind) : 'bg-white/[0.015]'
                      }`}
                    >
                      <span className="w-9 text-right pr-2 opacity-40 select-none shrink-0 num">
                        {row.left?.oldLineNo ?? ''}
                      </span>
                      <span className="whitespace-pre overflow-hidden text-ellipsis pr-2">
                        {row.left ? `${lineMark(row.left.kind)} ${row.left.text}` : ''}
                      </span>
                    </div>
                  ))}
                </div>
                <div>
                  {splitRows.map((row, idx) => (
                    <div
                      key={idx}
                      className={`flex px-2 min-h-[19px] ${
                        row.right ? lineClass(row.right.kind) : 'bg-white/[0.015]'
                      }`}
                    >
                      <span className="w-9 text-right pr-2 opacity-40 select-none shrink-0 num">
                        {row.right?.newLineNo ?? ''}
                      </span>
                      <span className="whitespace-pre overflow-hidden text-ellipsis pr-2">
                        {row.right ? `${lineMark(row.right.kind)} ${row.right.text}` : ''}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>

        {/* Footer Actions */}
        <div className="px-6 py-4 border-t hair flex flex-wrap items-center justify-between gap-2 bg-[var(--s1)] shrink-0">
          <span className="text-[12px] text-[var(--mut)]">
            {t('config.diff.backupNote').split('{path}')[0]}
            <span className="mono">/tmp/.sshpanel_cfg_*.bak</span>
            {t('config.diff.backupNote').split('{path}')[1]}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={busy || rollingBack}
              onClick={onClose}
              className="btn btn-ghost"
            >
              {t('config.diff.backToEdit')}
            </button>
            {hasConflict ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => onConfirm({ doRestart: reloadCapability.supported, force: true })}
                className="btn btn-danger-solid"
              >
                {busy ? t('config.diff.forcing') : t('config.diff.forceOverwrite')}
              </button>
            ) : reloadCapability.supported ? (
              <>
                <button
                  type="button"
                  disabled={busy || rollingBack}
                  onClick={() => onConfirm({ doRestart: false })}
                  className="btn btn-secondary"
                >
                  {saveOnlyLabel || t('config.diff.saveOnly')}
                </button>
                <button
                  type="button"
                  disabled={busy || rollingBack}
                  onClick={() => onConfirm({ doRestart: true })}
                  className="btn btn-primary"
                >
                  <Icon name="refresh" className="w-3.5 h-3.5" />
                  <span>{busy ? t('config.diff.applying') : saveAndRestartLabel || t('config.diff.saveAndRestart')}</span>
                </button>
              </>
            ) : (
              <button
                type="button"
                disabled={busy || rollingBack}
                onClick={() => onConfirm({ doRestart: false })}
                className="btn btn-primary"
              >
                <Icon name="check" className="w-4 h-4" />
                <span>{busy ? t('common.saving') : saveOnlyLabel || t('config.diff.confirmSave')}</span>
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};
