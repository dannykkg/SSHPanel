import React, { useEffect, useMemo, useRef, useState } from 'react';
import { api } from '../api/backend';
import { isSudoRequiredError } from './SudoPasswordModal';
import type {
  ConfigApplyResult,
  ConfigInspectResult,
  ConfigNode,
  ConfigPatch,
  ConfigValueType,
  ToastLevel,
} from '../types';
import { ConfigDiffConfirmModal, type StructuredChangeSummary } from './ConfigDiffConfirmModal';
import { Icon } from './Icons';
import { useI18n } from '../i18n';
import { errorText, payloadText } from '../i18n/errors';

interface Props {
  hostId: string;
  hostLabel: string;
  filePath: string;
  itemId?: string;
  readOnly?: boolean;
  initialRawReadOnly?: string;
  onClose: () => void;
  onApplied?: () => void;
  onToast: (msg: string, level?: ToastLevel) => void;
  onNeedSudo?: (retry: () => void) => void;
}

const SENSITIVE_KEY_RE = /(pass|passwd|password|secret|token|apikey|api_key|private|credential|auth_key)/i;

const FORMAT_LABELS: Record<string, string> = {
  json: 'JSON',
  yaml: 'YAML',
  ini: 'INI',
  env: '.ENV',
};

function pathKey(p: string[]): string {
  return p.join('\u0000');
}

function pathLabel(p: string[]): string {
  return p
    .map((seg, i) => (i > 0 && /^\d+$/.test(seg) ? `[${seg}]` : i === 0 ? seg : `.${seg}`))
    .join('');
}

function cloneNodes(nodes: ConfigNode[]): ConfigNode[] {
  return nodes.map((n) => ({
    ...n,
    path: [...n.path],
    children: n.children ? cloneNodes(n.children) : undefined,
  }));
}

function findNodeValue(nodes: ConfigNode[], targetPath: string[]): string | undefined {
  const tk = pathKey(targetPath);
  for (const n of nodes) {
    if (pathKey(n.path) === tk) return n.value;
    if (n.children) {
      const found = findNodeValue(n.children, targetPath);
      if (found !== undefined) return found;
    }
  }
  return undefined;
}

function applyPatchToTree(nodes: ConfigNode[], patch: ConfigPatch): ConfigNode[] {
  const p = patch.path;
  if (p.length === 0) return nodes;

  const updateChildren = (list: ConfigNode[], depth: number): ConfigNode[] => {
    const seg = p[depth];
    const isLeaf = depth === p.length - 1;

    if (isLeaf) {
      if (patch.op === 'delete') {
        const next = list.filter((n) => n.path[depth] !== seg);
        // Re-index array sibling paths if deleting array item
        if (/^\d+$/.test(seg) && next.every((n) => n.key.startsWith('['))) {
          return next.map((n, idx) => reindexSubtree(n, depth, idx));
        }
        return next;
      }

      const idx = list.findIndex((n) => n.path[depth] === seg);
      if (idx >= 0) {
        return list.map((n, i) =>
          i === idx
            ? {
                ...n,
                valueType: patch.valueType || n.valueType,
                value: patch.value ?? '',
              }
            : n,
        );
      }

      // Adding new item
      const isArrAppend = seg === '-';
      const realSeg = isArrAppend ? String(list.length) : seg;
      const fullPath = [...p.slice(0, depth), realSeg];
      const newNode: ConfigNode = {
        path: fullPath,
        key: isArrAppend ? `[${realSeg}]` : realSeg,
        valueType: patch.valueType || 'string',
        value: patch.value ?? '',
        children: patch.valueType === 'object' || patch.valueType === 'array' ? [] : undefined,
      };
      return [...list, newNode];
    }

    return list.map((n) => {
      if (n.path[depth] === seg && n.children) {
        return { ...n, children: updateChildren(n.children, depth + 1) };
      }
      return n;
    });
  };

  return updateChildren(nodes, 0);
}

function reindexSubtree(node: ConfigNode, depth: number, newIndex: number): ConfigNode {
  const idxStr = String(newIndex);
  const nextPath = [...node.path];
  nextPath[depth] = idxStr;
  const updateDesc = (n: ConfigNode): ConfigNode => {
    const np = [...n.path];
    np[depth] = idxStr;
    return {
      ...n,
      path: np,
      children: n.children ? n.children.map(updateDesc) : undefined,
    };
  };
  return {
    ...node,
    key: `[${idxStr}]`,
    path: nextPath,
    children: node.children ? node.children.map(updateDesc) : undefined,
  };
}

function filterNodeTree(nodes: ConfigNode[], q: string): ConfigNode[] {
  if (!q) return nodes;
  const low = q.toLowerCase();
  const out: ConfigNode[] = [];
  for (const n of nodes) {
    const selfMatch =
      n.key.toLowerCase().includes(low) ||
      pathLabel(n.path).toLowerCase().includes(low) ||
      n.value.toLowerCase().includes(low) ||
      (n.comment && n.comment.toLowerCase().includes(low));
    if (n.children) {
      const matchedChildren = filterNodeTree(n.children, q);
      if (selfMatch || matchedChildren.length > 0) {
        out.push({ ...n, children: selfMatch ? n.children : matchedChildren });
      }
    } else if (selfMatch) {
      out.push(n);
    }
  }
  return out;
}

export const ConfigEditorModal: React.FC<Props> = ({
  hostId,
  hostLabel,
  filePath,
  itemId = '',
  readOnly = false,
  initialRawReadOnly,
  onClose,
  onApplied,
  onToast,
  onNeedSudo,
}) => {
  const { t } = useI18n();
  const [loading, setLoading] = useState(!readOnly || initialRawReadOnly === undefined);
  const [loadError, setLoadError] = useState('');
  const [inspect, setInspect] = useState<ConfigInspectResult | null>(null);

  const [mode, setMode] = useState<'visual' | 'raw'>('raw');
  const [nodes, setNodes] = useState<ConfigNode[]>([]);
  const [patches, setPatches] = useState<ConfigPatch[]>([]);
  const [rawText, setRawText] = useState(initialRawReadOnly || '');
  const [rawEdited, setRawEdited] = useState(false);

  const [query, setQuery] = useState('');
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  const [revealed, setRevealed] = useState<Record<string, boolean>>({});
  const [addingAt, setAddingAt] = useState<string | null>(null);
  const [addKey, setAddKey] = useState('');
  const [addType, setAddType] = useState<ConfigValueType>('string');
  const [addVal, setAddVal] = useState('');

  // Diff confirmation & apply state
  const [diffOpen, setDiffOpen] = useState(false);
  const [pendingNewText, setPendingNewText] = useState('');
  const [applying, setApplying] = useState(false);
  const [rollingBack, setRollingBack] = useState(false);
  const [applyResult, setApplyResult] = useState<ConfigApplyResult | null>(null);
  const originalBackupRef = useRef<string>('');

  const loadConfig = async () => {
    setLoading(true);
    setLoadError('');
    originalBackupRef.current = '';
    try {
      const res = await api.inspectConfigFile(hostId, filePath, itemId);
      setInspect(res);
      setNodes(cloneNodes(res.doc.nodes || []));
      setRawText(res.doc.raw);
      setPatches([]);
      setRawEdited(false);
      setMode(res.doc.supported && !readOnly ? 'visual' : 'raw');
    } catch (err: any) {
      if (isSudoRequiredError(err) && onNeedSudo) {
        onNeedSudo(() => {
          loadConfig();
        });
        return;
      }
      setLoadError(errorText(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (readOnly && initialRawReadOnly !== undefined) {
      setLoading(false);
      setMode('raw');
      setRawText(initialRawReadOnly);
      return;
    }
    loadConfig();
  }, [hostId, filePath, itemId]);

  const modifiedPathSet = useMemo(() => {
    const s = new Set<string>();
    for (const p of patches) {
      if (p.op === 'set' || p.op === 'add') s.add(pathKey(p.path));
    }
    return s;
  }, [patches]);

  const recordPatch = (patch: ConfigPatch) => {
    setNodes((prev) => applyPatchToTree(prev, patch));
    setPatches((prev) => {
      // Compact repeated 'set' on the exact same scalar path when no structural op follows
      if (patch.op === 'set') {
        const pk = pathKey(patch.path);
        const lastIdx = prev.length - 1;
        if (lastIdx >= 0 && prev[lastIdx].op === 'set' && pathKey(prev[lastIdx].path) === pk) {
          const next = [...prev];
          next[lastIdx] = patch;
          return next;
        }
      }
      return [...prev, patch];
    });
  };

  const resetChanges = () => {
    if (!inspect) return;
    setNodes(cloneNodes(inspect.doc.nodes || []));
    setRawText(inspect.doc.raw);
    setPatches([]);
    setRawEdited(false);
  };

  const switchMode = async (next: 'visual' | 'raw') => {
    if (next === mode || !inspect) return;
    if (next === 'raw') {
      if (patches.length > 0) {
        try {
          const preview = await api.previewConfigPatches(
            inspect.doc.path,
            inspect.doc.raw,
            inspect.doc.format,
            patches,
          );
          setRawText(preview);
        } catch (err: any) {
          onToast(t('config.editor.previewFailed', { err: errorText(err) }), 'error');
          return;
        }
      } else {
        setRawText(inspect.doc.raw);
      }
      setMode('raw');
    } else {
      if (rawEdited) {
        onToast(t('config.editor.rawEditedNoVisual'), 'warn');
        return;
      }
      setMode('visual');
    }
  };

  const changeSummaries = useMemo<StructuredChangeSummary[]>(() => {
    if (!inspect || rawEdited || patches.length === 0) return [];
    // Deduplicate sequential sets on same path for clean summary
    const seen = new Map<string, StructuredChangeSummary>();
    const list: StructuredChangeSummary[] = [];
    for (const p of patches) {
      const label = pathLabel(p.path);
      if (p.op === 'set') {
        const before = findNodeValue(inspect.doc.nodes || [], p.path);
        const existing = seen.get(label);
        if (existing) {
          existing.after = p.value ?? '';
        } else {
          const item: StructuredChangeSummary = {
            path: label,
            op: 'set',
            before: before ?? '',
            after: p.value ?? '',
          };
          seen.set(label, item);
          list.push(item);
        }
      } else if (p.op === 'add') {
        list.push({ path: label, op: 'add', after: p.value ?? '' });
      } else if (p.op === 'delete') {
        list.push({ path: label, op: 'delete' });
      }
    }
    return list;
  }, [inspect, patches, rawEdited]);

  const handleOpenDiff = async () => {
    if (!inspect) return;
    let nextContent = rawText;
    if (mode === 'visual' && !rawEdited) {
      if (patches.length === 0) {
        onToast(t('config.editor.noChanges'), 'warn');
        return;
      }
      try {
        nextContent = await api.previewConfigPatches(
          inspect.doc.path,
          inspect.doc.raw,
          inspect.doc.format,
          patches,
        );
      } catch (err: any) {
        onToast(t('config.editor.buildFailed', { err: errorText(err) }), 'error');
        return;
      }
    }

    if (nextContent === inspect.doc.raw) {
      onToast(t('config.editor.contentUnchanged'), 'warn');
      return;
    }

    setPendingNewText(nextContent);
    setApplyResult(null);
    setDiffOpen(true);
  };

  const handleConfirmApply = async (opts: { doRestart: boolean; force?: boolean }) => {
    if (!inspect) return;
    setApplying(true);
    setApplyResult(null);
    try {
      const res = await api.applyConfigUpdate({
        hostId,
        filePath,
        itemId: itemId || inspect.reloadCapability.serviceId || '',
        newContent: pendingNewText,
        expectedHash: inspect.doc.hash,
        force: opts.force,
        doRestart: opts.doRestart,
      });
      if (res.written) {
        if (!originalBackupRef.current && res.backupPath) {
          originalBackupRef.current = res.backupPath;
        }
        setInspect((prev) =>
          prev
            ? {
                ...prev,
                doc: {
                  ...prev.doc,
                  hash: res.newHash || prev.doc.hash,
                  raw: pendingNewText,
                },
              }
            : prev,
        );
      }
      if (res.ok) {
        if (res.restarted) {
          onToast(t('config.editor.savedRestarted', { name: inspect.doc.name, service: inspect.reloadCapability.serviceName }));
        } else if (res.warning) {
          onToast(res.warning, 'warn');
        } else {
          onToast(t('config.editor.saved', { name: inspect.doc.name }));
        }
        setDiffOpen(false);
        onApplied?.();
        onClose();
      } else {
        if (isSudoRequiredError(res.error) && onNeedSudo) {
          onNeedSudo(() => {
            handleConfirmApply(opts);
          });
          return;
        }
        setApplyResult({
          ...res,
          backupPath: originalBackupRef.current || res.backupPath,
        });
      }
    } catch (err: any) {
      if (isSudoRequiredError(err) && onNeedSudo) {
        onNeedSudo(() => {
          handleConfirmApply(opts);
        });
        return;
      }
      setApplyResult({
        ok: false,
        written: false,
        restarted: false,
        restartAttempt: false,
        writeCommand: inspect.writeCmdPreview,
        error: errorText(err),
      });
    } finally {
      setApplying(false);
    }
  };

  const handleRollback = async (backupPath: string) => {
    setRollingBack(true);
    try {
      await api.rollbackConfigBackup(hostId, filePath, backupPath);
      onToast(t('config.editor.rolledBack'));
      setDiffOpen(false);
      await loadConfig();
    } catch (err: any) {
      if (isSudoRequiredError(err) && onNeedSudo) {
        onNeedSudo(() => {
          handleRollback(backupPath);
        });
        return;
      }
      onToast(t('config.editor.rollbackFailed', { err: errorText(err) }), 'error');
    } finally {
      setRollingBack(false);
    }
  };

  const submitAddField = (parentPath: string[], parentType: 'object' | 'array') => {
    if (parentType === 'object' && !addKey.trim()) return;
    const seg = parentType === 'array' ? '-' : addKey.trim();
    recordPatch({
      op: 'add',
      path: [...parentPath, seg],
      valueType: addType,
      value: addType === 'bool' ? (addVal === 'true' ? 'true' : 'false') : addVal,
    });
    setAddingAt(null);
    setAddKey('');
    setAddVal('');
    setAddType('string');
  };

  const filteredNodes = useMemo(() => filterNodeTree(nodes, query.trim()), [nodes, query]);

  const renderNode = (node: ConfigNode, depth = 0): React.ReactNode => {
    const pk = pathKey(node.path);
    const isContainer = node.valueType === 'object' || node.valueType === 'array';
    const isCollapsed = Boolean(collapsed[pk]) && !query.trim();
    const isDirty = modifiedPathSet.has(pk);

    if (isContainer) {
      const childCount = node.children?.length || 0;
      const isAddingHere = addingAt === pk;
      return (
        <div
          key={pk}
          className={`rounded-[13px] border hair overflow-hidden ${
            depth === 0 ? 'bg-[var(--s1)]' : 'bg-[var(--card)]'
          }`}
        >
          <div className="px-3.5 py-2.5 flex items-center justify-between gap-2">
            <button
              type="button"
              onClick={() => setCollapsed((p) => ({ ...p, [pk]: !p[pk] }))}
              className="flex items-center gap-2 min-w-0 text-left cursor-pointer flex-1"
            >
              <Icon
                name={isCollapsed ? 'chevronRight' : 'chevronDown'}
                className="w-3.5 h-3.5 text-[var(--mut)] shrink-0"
              />
              <span className="mono text-[13px] font-semibold text-[var(--acc)] truncate">
                {node.key}
              </span>
              <span className="pill num" style={{ height: 18, fontSize: 11, padding: '0 6px' }}>
                {node.valueType === 'array' ? `[${childCount}]` : t('config.editor.itemCount', { count: childCount })}
              </span>
              {node.comment && (
                <span className="text-[11.5px] text-[var(--mut)] truncate">{node.comment}</span>
              )}
            </button>
            {!readOnly && (
              <div className="flex items-center gap-1 shrink-0">
                <button
                  type="button"
                  onClick={() => {
                    setCollapsed((p) => ({ ...p, [pk]: false }));
                    setAddingAt(isAddingHere ? null : pk);
                    setAddKey('');
                    setAddVal('');
                    setAddType('string');
                  }}
                  className="btn btn-ghost btn-sm"
                  style={{ height: 24, padding: '0 8px', fontSize: 11.5 }}
                >
                  <Icon name="plus" className="w-3 h-3" />
                  <span>{node.valueType === 'array' ? t('config.editor.addItem') : t('config.editor.addKey')}</span>
                </button>
                {inspect?.doc.format !== 'ini' && depth > 0 && (
                  <button
                    type="button"
                    onClick={() => recordPatch({ op: 'delete', path: node.path })}
                    className="btn btn-danger btn-sm btn-icon"
                    style={{ height: 24, width: 24 }}
                    title={t('config.editor.deleteGroup')}
                  >
                    <Icon name="trash" className="w-3 h-3" />
                  </button>
                )}
              </div>
            )}
          </div>

          {!isCollapsed && (
            <div className="px-3.5 pb-3.5 space-y-2 border-t hair pt-2.5">
              {childCount === 0 && !isAddingHere && (
                <div className="text-[12px] text-[var(--mut)] py-1">{t('config.editor.empty')}</div>
              )}
              {(node.children || []).map((child) => renderNode(child, depth + 1))}

              {isAddingHere && (
                <div className="rounded-[10px] border border-[var(--acc)]/40 bg-[var(--s2)] p-2.5 flex flex-wrap items-center gap-2">
                  {node.valueType === 'object' && (
                    <input
                      className="field mono flex-1 min-w-[120px]"
                      style={{ height: 30, fontSize: 12 }}
                      value={addKey}
                      onChange={(e) => setAddKey(e.target.value)}
                      placeholder={t('config.editor.keyPlaceholder')}
                    />
                  )}
                  {inspect?.doc.format !== 'ini' && inspect?.doc.format !== 'env' && (
                    <select
                      className="field"
                      style={{ height: 30, width: 88, fontSize: 12 }}
                      value={addType}
                      onChange={(e) => setAddType(e.target.value as ConfigValueType)}
                    >
                      <option value="string">{t('config.editor.typeText')}</option>
                      <option value="number">{t('config.editor.typeNumber')}</option>
                      <option value="bool">{t('config.editor.typeBool')}</option>
                    </select>
                  )}
                  {addType === 'bool' ? (
                    <select
                      className="field mono"
                      style={{ height: 30, width: 92, fontSize: 12 }}
                      value={addVal || 'false'}
                      onChange={(e) => setAddVal(e.target.value)}
                    >
                      <option value="true">true</option>
                      <option value="false">false</option>
                    </select>
                  ) : (
                    <input
                      className="field mono flex-1 min-w-[140px]"
                      style={{ height: 30, fontSize: 12 }}
                      value={addVal}
                      onChange={(e) => setAddVal(e.target.value)}
                      placeholder={t('config.editor.valuePlaceholder')}
                    />
                  )}
                  <button
                    type="button"
                    onClick={() => submitAddField(node.path, node.valueType as 'object' | 'array')}
                    className="btn btn-primary btn-sm"
                  >
                    {t('config.editor.ok')}
                  </button>
                  <button
                    type="button"
                    onClick={() => setAddingAt(null)}
                    className="btn btn-ghost btn-sm"
                  >
                    {t('common.cancel')}
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      );
    }

    // Scalar leaf node
    const isSensitive = SENSITIVE_KEY_RE.test(node.key);
    const isRevealed = Boolean(revealed[pk]);
    const isMultiline = node.value.includes('\n') || node.value.length > 96;

    return (
      <div
        key={pk}
        className={`rounded-[10px] border px-3 py-2 transition-colors ${
          isDirty
            ? 'border-[var(--acc)] bg-[color-mix(in_srgb,var(--acc)_6%,var(--card))]'
            : 'hair bg-[var(--card)]'
        }`}
      >
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="min-w-[150px] max-w-[240px] flex-shrink-0">
            <div className="flex items-center gap-1.5">
              <span className="mono text-[12.5px] font-medium truncate" title={pathLabel(node.path)}>
                {node.key}
              </span>
              {isDirty && (
                <span
                  className="w-1.5 h-1.5 rounded-full bg-[var(--acc)] shrink-0"
                  title={t('config.editor.modified')}
                />
              )}
            </div>
            {node.comment && (
              <div className="text-[11px] text-[var(--mut)] truncate mt-0.5" title={node.comment}>
                {node.comment}
              </div>
            )}
          </div>

          <div className="flex-1 min-w-[180px] flex items-center gap-1.5">
            {node.valueType === 'bool' ? (
              <label className="inline-flex items-center gap-2.5 cursor-pointer">
                <input
                  type="checkbox"
                  className="swc"
                  disabled={readOnly}
                  checked={node.value.toLowerCase() === 'true'}
                  onChange={(e) =>
                    recordPatch({
                      op: 'set',
                      path: node.path,
                      valueType: 'bool',
                      value: e.target.checked ? 'true' : 'false',
                    })
                  }
                />
                <span className="mono text-[12.5px] text-[var(--mut)]">
                  {node.value.toLowerCase() === 'true' ? 'true' : 'false'}
                </span>
              </label>
            ) : node.valueType === 'number' ? (
              <input
                type="number"
                step="any"
                disabled={readOnly}
                className="field mono"
                style={{ height: 32, fontSize: 12.5 }}
                value={node.value}
                onChange={(e) =>
                  recordPatch({
                    op: 'set',
                    path: node.path,
                    valueType: 'number',
                    value: e.target.value,
                  })
                }
              />
            ) : isMultiline ? (
              <textarea
                disabled={readOnly}
                rows={Math.min(5, Math.max(2, node.value.split('\n').length))}
                className="field mono"
                style={{ fontSize: 12.5 }}
                value={node.value}
                onChange={(e) =>
                  recordPatch({
                    op: 'set',
                    path: node.path,
                    valueType: 'string',
                    value: e.target.value,
                  })
                }
              />
            ) : (
              <>
                <input
                  type={isSensitive && !isRevealed ? 'password' : 'text'}
                  disabled={readOnly}
                  className="field mono"
                  style={{ height: 32, fontSize: 12.5 }}
                  value={node.value}
                  placeholder={node.valueType === 'null' ? 'null' : ''}
                  onChange={(e) =>
                    recordPatch({
                      op: 'set',
                      path: node.path,
                      valueType: 'string',
                      value: e.target.value,
                    })
                  }
                />
                {isSensitive && (
                  <button
                    type="button"
                    onClick={() => setRevealed((p) => ({ ...p, [pk]: !p[pk] }))}
                    className="btn btn-ghost btn-sm btn-icon shrink-0"
                    title={isRevealed ? t('config.editor.hideSecret') : t('config.editor.showSecret')}
                  >
                    <Icon name={isRevealed ? 'eyeOff' : 'eye'} className="w-3.5 h-3.5" />
                  </button>
                )}
              </>
            )}
          </div>

          {!readOnly && (
            <button
              type="button"
              onClick={() => recordPatch({ op: 'delete', path: node.path })}
              className="btn btn-danger btn-sm btn-icon shrink-0 opacity-60 hover:opacity-100"
              title={t('config.editor.deleteItem')}
            >
              <Icon name="trash" className="w-3.5 h-3.5" />
            </button>
          )}
        </div>
      </div>
    );
  };

  const hasPendingChanges = rawEdited ? rawText !== (inspect?.doc.raw ?? '') : patches.length > 0;
  const isAddingRoot = addingAt === '__root__';
  const isRootArray = useMemo(
    () =>
      (inspect?.doc.format === 'json' || inspect?.doc.format === 'yaml') &&
      nodes.length > 0 &&
      nodes.every((n) => n.path.length === 1 && /^\d+$/.test(n.path[0])),
    [inspect?.doc.format, nodes],
  );

  return (
    <>
      <div className="fixed inset-0 z-40 overlay flex items-center justify-center p-4">
        <div className="sheet pop-in w-full max-w-[880px] max-h-[88vh] flex flex-col overflow-hidden">
          {/* Header */}
          <div className="px-6 pt-5 pb-4 border-b hair flex items-start justify-between gap-4 shrink-0">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-[17px] font-semibold tracking-tight m-0 truncate">
                  {filePath.split('/').pop() || filePath}
                </h3>
                {inspect && (
                  <span className="pill pill-acc">
                    {inspect.doc.format === 'raw' ? t('config.editor.formatRaw') : FORMAT_LABELS[inspect.doc.format] || inspect.doc.format.toUpperCase()}
                  </span>
                )}
                {readOnly && <span className="pill">{t('config.editor.readOnly')}</span>}
                {inspect && !readOnly && (
                  inspect.reloadCapability.supported ? (
                    <span className="pill pill-ok">
                      {t('config.editor.linkedRestart', { service: inspect.reloadCapability.serviceName })}
                    </span>
                  ) : (
                    <span className="pill pill-warn">{t('config.editor.noRestart')}</span>
                  )
                )}
              </div>
              <div className="mt-1 mono text-[12px] text-[var(--mut)] truncate">
                {hostLabel} · {filePath}
              </div>
            </div>
            <button type="button" onClick={onClose} className="btn btn-ghost btn-sm btn-icon">
              <Icon name="x" className="w-3.5 h-3.5" />
            </button>
          </div>

          {/* Body */}
          {loading ? (
            <div className="p-12 text-center text-[13px] text-[var(--mut)]">{t('config.editor.loading')}</div>
          ) : loadError ? (
            <div className="p-6">
              <div className="px-4 py-3 rounded-xl bn-err text-[13px] break-all">{loadError}</div>
            </div>
          ) : (
            <div className="p-5 flex-1 min-h-0 flex flex-col gap-3.5 overflow-hidden">
              {/* Fallback notice */}
              {inspect && !inspect.doc.supported && !readOnly && (
                <div className="px-3.5 py-2 rounded-xl bn-warn text-[12px] flex items-center gap-2 shrink-0">
                  <Icon name="alert" className="w-3.5 h-3.5 shrink-0" />
                  <span>{payloadText(inspect.doc.fallbackReasonInfo, inspect.doc.fallbackReason) || t('config.editor.unsupported')}</span>
                </div>
              )}

              {/* Toolbar */}
              {!readOnly && inspect && (
                <div className="flex flex-wrap items-center justify-between gap-2 shrink-0">
                  <div className="flex items-center gap-2">
                    {inspect.doc.supported && (
                      <div className="seg">
                        <button
                          type="button"
                          className={mode === 'visual' ? 'on' : ''}
                          onClick={() => switchMode('visual')}
                        >
                          <Icon name="blocks" className="w-3.5 h-3.5" />
                          {t('config.editor.modeVisual')}
                        </button>
                        <button
                          type="button"
                          className={mode === 'raw' ? 'on' : ''}
                          onClick={() => switchMode('raw')}
                        >
                          <Icon name="code" className="w-3.5 h-3.5" />
                          {t('config.modeRaw')}
                        </button>
                      </div>
                    )}
                    {hasPendingChanges && (
                      <button
                        type="button"
                        onClick={resetChanges}
                        className="btn btn-ghost btn-sm"
                        title={t('config.editor.resetTip')}
                      >
                        <Icon name="undo" className="w-3.5 h-3.5" />
                        <span>{t('config.editor.reset')}</span>
                      </button>
                    )}
                  </div>

                  {mode === 'visual' && (
                    <div className="flex items-center gap-2">
                      <div className="relative w-56">
                        <span className="absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--mut)]">
                          <Icon name="search" className="w-3.5 h-3.5" />
                        </span>
                        <input
                          className="field"
                          style={{ paddingLeft: 30, height: 30, fontSize: 12.5 }}
                          value={query}
                          onChange={(e) => setQuery(e.target.value)}
                          placeholder={t('config.editor.searchPlaceholder')}
                        />
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          setAddingAt(isAddingRoot ? null : '__root__');
                          setAddKey('');
                          setAddVal('');
                          setAddType(inspect.doc.format === 'ini' ? 'object' : 'string');
                        }}
                        className="btn btn-secondary btn-sm"
                      >
                        <Icon name="plus" className="w-3.5 h-3.5" />
                        <span>{inspect.doc.format === 'ini' ? t('config.editor.addSection') : t('config.editor.addEntry')}</span>
                      </button>
                    </div>
                  )}
                </div>
              )}

              {/* Content area */}
              {mode === 'visual' && inspect?.doc.supported ? (
                <div className="flex-1 min-h-0 overflow-y-auto scroll space-y-2.5 pr-1">
                  {isAddingRoot && (
                    <div className="rounded-[12px] border border-[var(--acc)]/50 bg-[var(--s2)] p-3 flex flex-wrap items-center gap-2">
                      {!isRootArray && (
                        <input
                          className="field mono flex-1 min-w-[140px]"
                          style={{ height: 32, fontSize: 12.5 }}
                          value={addKey}
                          onChange={(e) => setAddKey(e.target.value)}
                          placeholder={
                            inspect.doc.format === 'ini' ? t('config.editor.sectionPlaceholder') : t('config.editor.topKeyPlaceholder')
                          }
                        />
                      )}
                      {inspect.doc.format !== 'ini' && (
                        <>
                          {inspect.doc.format !== 'env' && (
                            <select
                              className="field"
                              style={{ height: 32, width: 92, fontSize: 12.5 }}
                              value={addType}
                              onChange={(e) => {
                                const nextType = e.target.value as ConfigValueType;
                                setAddType(nextType);
                                if (nextType === 'bool' && addVal !== 'true' && addVal !== 'false') {
                                  setAddVal('false');
                                }
                              }}
                            >
                              <option value="string">{t('config.editor.typeText')}</option>
                              <option value="number">{t('config.editor.typeNumber')}</option>
                              <option value="bool">{t('config.editor.typeBool')}</option>
                            </select>
                          )}
                          {addType === 'bool' && inspect.doc.format !== 'env' ? (
                            <select
                              className="field mono flex-1 min-w-[140px]"
                              style={{ height: 32, fontSize: 12.5 }}
                              value={addVal === 'true' ? 'true' : 'false'}
                              onChange={(e) => setAddVal(e.target.value)}
                            >
                              <option value="true">true</option>
                              <option value="false">false</option>
                            </select>
                          ) : (
                            <input
                              className="field mono flex-1 min-w-[140px]"
                              style={{ height: 32, fontSize: 12.5 }}
                              value={addVal}
                              onChange={(e) => setAddVal(e.target.value)}
                              placeholder={isRootArray ? t('config.editor.arrayValuePlaceholder') : t('config.editor.valuePlaceholder')}
                            />
                          )}
                        </>
                      )}
                      <button
                        type="button"
                        onClick={() => {
                          if (!isRootArray && !addKey.trim()) return;
                          const k = isRootArray
                            ? '-'
                            : inspect.doc.format === 'ini' && !addKey.trim().startsWith('[')
                              ? `[${addKey.trim()}]`
                              : addKey.trim();
                          recordPatch({
                            op: 'add',
                            path: [k],
                            valueType: inspect.doc.format === 'ini' ? 'object' : addType,
                            value:
                              inspect.doc.format === 'ini'
                                ? ''
                                : addType === 'bool' && inspect.doc.format !== 'env'
                                  ? addVal === 'true'
                                    ? 'true'
                                    : 'false'
                                  : addVal,
                          });
                          setAddingAt(null);
                          setAddKey('');
                          setAddVal('');
                        }}
                        className="btn btn-primary btn-sm"
                      >
                        {t('config.editor.confirmAdd')}
                      </button>
                      <button
                        type="button"
                        onClick={() => setAddingAt(null)}
                        className="btn btn-ghost btn-sm"
                      >
                        {t('common.cancel')}
                      </button>
                    </div>
                  )}

                  {filteredNodes.length === 0 ? (
                    <div className="py-10 text-center text-[13px] text-[var(--mut)]">
                      {t('config.editor.noMatch')}
                    </div>
                  ) : (
                    filteredNodes.map((n) => renderNode(n, 0))
                  )}
                </div>
              ) : (
                <textarea
                  className="code flex-1 min-h-[340px]"
                  spellCheck={false}
                  readOnly={readOnly}
                  value={rawText}
                  onChange={(e) => {
                    setRawText(e.target.value);
                    setRawEdited(true);
                  }}
                />
              )}
            </div>
          )}

          {/* Footer */}
          <div className="px-6 py-4 border-t hair flex items-center justify-between gap-2 bg-[var(--s1)] shrink-0">
            <span className="text-[12px] text-[var(--mut)]">
              {readOnly
                ? t('config.editor.footerReadOnly')
                : hasPendingChanges
                ? t('config.editor.footerPending')
                : t('config.editor.footerNoEdits')}
            </span>
            <div className="flex items-center gap-2">
              <button type="button" onClick={onClose} className="btn btn-ghost">
                {readOnly ? t('common.close') : t('common.cancel')}
              </button>
              {!readOnly && !loading && !loadError && (
                <button
                  type="button"
                  disabled={!hasPendingChanges}
                  onClick={handleOpenDiff}
                  className="btn btn-primary"
                >
                  <Icon name="check" className="w-4 h-4" />
                  <span>{t('config.editor.diffAndSave')}</span>
                </button>
              )}
            </div>
          </div>
        </div>
      </div>

      {diffOpen && inspect && (
        <ConfigDiffConfirmModal
          hostLabel={hostLabel}
          filePath={filePath}
          oldText={inspect.doc.raw}
          newText={pendingNewText}
          writeCommandPreview={inspect.writeCmdPreview}
          reloadCapability={inspect.reloadCapability}
          changeSummaries={changeSummaries}
          applyResult={applyResult}
          busy={applying}
          rollingBack={rollingBack}
          onClose={() => setDiffOpen(false)}
          onConfirm={handleConfirmApply}
          onRollback={handleRollback}
        />
      )}
    </>
  );
};
