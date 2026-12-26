import React, { useEffect, useMemo, useRef, useState } from 'react';
import { api } from '../../api/backend';
import type { DBConnMeta, RedisKeyMeta, RedisKeyValue, RedisOverview, ToastLevel } from '../../types';
import type { ConfirmActionSpec } from '../ConfirmActionModal';
import { Icon } from '../Icons';
import { JsonTreeView } from '../JsonTreeView';
import { t as tr, useI18n } from '../../i18n';
import { errorText } from '../../i18n/errors';

interface Props {
  conn: DBConnMeta;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

const TYPE_COLOR: Record<string, string> = {
  string: 'pill-acc',
  hash: 'pill-ok',
  list: 'pill-warn',
  set: '',
  zset: 'pill-err',
};

function fmtTTL(sec: number): string {
  if (sec === -1) return tr('db.redis.noExpiry');
  if (sec === -2) return tr('db.redis.expired');
  if (sec >= 86400) return `${Math.floor(sec / 86400)}d ${Math.floor((sec % 86400) / 3600)}h`;
  if (sec >= 3600) return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
  return `${sec}s`;
}

export const RedisWorkbench: React.FC<Props> = ({ conn, onRequestConfirm, onToast }) => {
  const { t } = useI18n();
  const [subTab, setSubTab] = useState<'keys' | 'console'>('keys');
  const [dbIndex, setDbIndex] = useState(() => Number.parseInt(conn.defaultDb || '0', 10) || 0);
  const [overview, setOverview] = useState<RedisOverview | null>(null);
  const [pattern, setPattern] = useState('*');
  const [keys, setKeys] = useState<RedisKeyMeta[]>([]);
  const [cursor, setCursor] = useState(0);
  const [scanDone, setScanDone] = useState(true);
  const [scanning, setScanning] = useState(false);

  const [selectedKey, setSelectedKey] = useState('');
  const [keyVal, setKeyVal] = useState<RedisKeyValue | null>(null);
  const [loadingVal, setLoadingVal] = useState(false);
  const [strEdit, setStrEdit] = useState('');
  const [strMode, setStrMode] = useState<'raw' | 'json'>('raw');
  const [ttlInput, setTtlInput] = useState('-1');

  // Add item state for hash/list/set/zset
  const [addField, setAddField] = useState('');
  const [addVal, setAddVal] = useState('');
  const [addScore, setAddScore] = useState('0');

  // New Key Modal
  const [newKeyOpen, setNewKeyOpen] = useState(false);
  const [nkName, setNkName] = useState('');
  const [nkType, setNkType] = useState<'string' | 'hash' | 'list' | 'set' | 'zset'>('string');
  const [nkField, setNkField] = useState('');
  const [nkValue, setNkValue] = useState('');
  const [nkScore, setNkScore] = useState('0');
  const [nkTTL, setNkTTL] = useState('-1');

  // Console
  const [cmdInput, setCmdInput] = useState('INFO server');
  const [cmdLogs, setCmdLogs] = useState<Array<{ cmd: string; out: string; ms: number }>>([]);
  const [runningCmd, setRunningCmd] = useState(false);
  const connEpochRef = useRef(0);

  const loadOverviewAndScan = async (db = dbIndex, pat = pattern) => {
    const epoch = connEpochRef.current;
    setScanning(true);
    try {
      const [ov, scan] = await Promise.all([
        api.redisOverview(conn.id, db),
        api.redisScanKeys(conn.id, db, pat || '*', 0, 120),
      ]);
      if (connEpochRef.current !== epoch) return;
      setOverview(ov);
      setKeys(scan.keys);
      setCursor(scan.cursor);
      setScanDone(scan.done);
    } catch (e: any) {
      if (connEpochRef.current === epoch) onToast(t('db.redis.connectFailed', { err: errorText(e) }), 'error');
    } finally {
      if (connEpochRef.current === epoch) setScanning(false);
    }
  };

  useEffect(() => {
    connEpochRef.current += 1;
    const idx = Number.parseInt(conn.defaultDb || '0', 10) || 0;
    setDbIndex(idx);
    setPattern('*');
    setOverview(null);
    setKeys([]);
    setSelectedKey('');
    setKeyVal(null);
    loadOverviewAndScan(idx, '*');
  }, [conn.id]);

  const loadMoreKeys = async () => {
    if (scanDone || scanning) return;
    setScanning(true);
    try {
      const res = await api.redisScanKeys(conn.id, dbIndex, pattern || '*', cursor, 120);
      setKeys((prev) => {
        const seen = new Set(prev.map((k) => k.key));
        return [...prev, ...res.keys.filter((k) => !seen.has(k.key))];
      });
      setCursor(res.cursor);
      setScanDone(res.done);
    } catch (e: any) {
      onToast(t('db.redis.loadFailed', { err: errorText(e) }), 'error');
    } finally {
      setScanning(false);
    }
  };

  const inspectKey = async (k: string) => {
    setSelectedKey(k);
    setLoadingVal(true);
    try {
      const v = await api.redisGetKey(conn.id, dbIndex, k);
      setKeyVal(v);
      setStrEdit(v.stringVal || '');
      setTtlInput(String(v.ttlSec));
      if (v.type === 'string' && v.stringVal) {
        try {
          const t = v.stringVal.trim();
          if ((t.startsWith('{') && t.endsWith('}')) || (t.startsWith('[') && t.endsWith(']'))) {
            JSON.parse(t);
            setStrMode('json');
          } else {
            setStrMode('raw');
          }
        } catch {
          setStrMode('raw');
        }
      }
    } catch (e: any) {
      onToast(t('db.redis.readKeyFailed', { err: errorText(e) }), 'error');
    } finally {
      setLoadingVal(false);
    }
  };

  const parsedJsonVal = useMemo(() => {
    if (keyVal?.type !== 'string') return null;
    try {
      return JSON.parse(strEdit);
    } catch {
      return null;
    }
  }, [keyVal?.type, strEdit]);

  const saveString = async () => {
    if (!keyVal) return;
    try {
      await api.redisSetString(conn.id, dbIndex, keyVal.key, strEdit, -1, true);
      onToast(t('db.redis.stringSaved'));
      inspectKey(keyVal.key);
    } catch (e: any) {
      onToast(t('db.redis.saveFailed', { err: errorText(e) }), 'error');
    }
  };

  const saveTTL = async () => {
    if (!keyVal) return;
    const n = Number.parseInt(ttlInput, 10);
    if (!Number.isFinite(n)) return;
    try {
      await api.redisSetTTL(conn.id, dbIndex, keyVal.key, n);
      onToast(n < 0 ? t('db.redis.ttlPersisted') : t('db.redis.ttlSet', { n }));
      inspectKey(keyVal.key);
    } catch (e: any) {
      onToast(t('db.redis.ttlFailed', { err: errorText(e) }), 'error');
    }
  };

  const deleteKey = (k: string) => {
    onRequestConfirm({
      title: t('db.redis.deleteKeyTitle', { key: k }),
      description: t('db.redis.deleteKeyDesc', { db: dbIndex }),
      confirmLabel: t('db.redis.confirmDelete'),
      risk: 'danger',
      onConfirm: async () => {
        await api.redisDeleteKeys(conn.id, dbIndex, [k]);
        onToast(t('db.redis.keyDeleted', { key: k }));
        setKeys((p) => p.filter((x) => x.key !== k));
        if (selectedKey === k) {
          setSelectedKey('');
          setKeyVal(null);
        }
      },
    });
  };

  const deleteCurrentPrefix = () => {
    const p = pattern.trim();
    if (!p || p === '*') {
      onToast(t('db.redis.prefixRequired'));
      return;
    }
    onRequestConfirm({
      title: t('db.redis.deletePrefixTitle', { pattern: p }),
      description: t('db.redis.deletePrefixDesc', { db: dbIndex, pattern: p }),
      confirmLabel: t('db.redis.confirmDelete'),
      risk: 'danger',
      onConfirm: async () => {
        const n = await api.redisDeletePrefix(conn.id, dbIndex, p);
        onToast(t('db.redis.prefixDeleted', { n }));
        setSelectedKey('');
        setKeyVal(null);
        loadOverviewAndScan(dbIndex, p);
      },
    });
  };

  const createNewKey = async () => {
    const k = nkName.trim();
    if (!k) return;
    const ttl = Number.parseInt(nkTTL, 10) || -1;
    try {
      if (nkType === 'string') {
        await api.redisSetString(conn.id, dbIndex, k, nkValue, ttl > 0 ? ttl : 0, false);
      } else {
        await api.redisMutateCollection(conn.id, dbIndex, {
          key: k,
          type: nkType,
          action: nkType === 'hash' ? 'set' : 'add',
          field: nkField,
          value: nkValue,
          score: Number.parseFloat(nkScore) || 0,
        });
        if (ttl > 0) await api.redisSetTTL(conn.id, dbIndex, k, ttl);
      }
      onToast(t('db.redis.keyCreated', { key: k }));
      setNewKeyOpen(false);
      setNkName('');
      setNkField('');
      setNkValue('');
      loadOverviewAndScan(dbIndex, pattern);
      inspectKey(k);
    } catch (e: any) {
      onToast(t('db.redis.createFailed', { err: errorText(e) }), 'error');
    }
  };

  const execCmd = async () => {
    const line = cmdInput.trim();
    if (!line) return;
    setRunningCmd(true);
    try {
      const res = await api.redisExecCommand(conn.id, dbIndex, line);
      setCmdLogs((prev) => [{ cmd: line, out: res.output, ms: res.durationMs }, ...prev.slice(0, 39)]);
    } catch (e: any) {
      setCmdLogs((prev) => [{ cmd: line, out: `ERROR: ${errorText(e)}`, ms: 0 }, ...prev.slice(0, 39)]);
    } finally {
      setRunningCmd(false);
    }
  };

  return (
    <div className="space-y-4">
      {/* Overview KPI Strip */}
      {overview && (
        <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
          <div className="panel p-3">
            <div className="text-[11px] text-[var(--mut)]">{t('db.redis.version')}</div>
            <div className="mono text-[14px] font-semibold mt-0.5">
              {overview.version} <span className="text-[11px] text-[var(--mut)]">{overview.mode}</span>
            </div>
          </div>
          <div className="panel p-3">
            <div className="text-[11px] text-[var(--mut)]">{t('db.redis.memory')}</div>
            <div className="text-[14px] font-semibold mt-0.5 num">
              {overview.usedMemoryHuman}
              {overview.maxMemory > 0 && (
                <span className="text-[11px] text-[var(--mut)]"> / {overview.maxMemoryHuman}</span>
              )}
            </div>
          </div>
          <div className="panel p-3">
            <div className="text-[11px] text-[var(--mut)]">{t('db.redis.hitRate')}</div>
            <div className="text-[14px] font-semibold mt-0.5 num">{overview.hitRate.toFixed(1)}%</div>
          </div>
          <div className="panel p-3">
            <div className="text-[11px] text-[var(--mut)]">{t('db.redis.opsClients')}</div>
            <div className="text-[14px] font-semibold mt-0.5 num">
              {overview.opsPerSec}/s · {overview.connectedClients}
            </div>
          </div>
          <div className="panel p-3">
            <div className="text-[11px] text-[var(--mut)]">{t('db.redis.totalKeys')}</div>
            <div className="text-[14px] font-semibold mt-0.5 num">{overview.totalKeys}</div>
          </div>
        </div>
      )}

      {/* Toolbar */}
      <div className="flex flex-wrap items-center gap-2.5">
        <div className="seg">
          <button type="button" className={subTab === 'keys' ? 'on' : ''} onClick={() => setSubTab('keys')}>
            {t('db.redis.tabKeys')}
          </button>
          <button type="button" className={subTab === 'console' ? 'on' : ''} onClick={() => setSubTab('console')}>
            {t('db.redis.tabConsole')}
          </button>
        </div>

        <select
          className="field mono"
          style={{ width: 150, height: 32, fontSize: 12.5 }}
          value={dbIndex}
          onChange={(e) => {
            const next = Number(e.target.value);
            setDbIndex(next);
            setSelectedKey('');
            setKeyVal(null);
            loadOverviewAndScan(next, pattern);
          }}
        >
          {Array.from({ length: 16 }, (_, i) => {
            const info = overview?.dbs.find((d) => d.index === i);
            return (
              <option key={i} value={i}>
                db{i} {info ? `(${info.keys} keys)` : ''}
              </option>
            );
          })}
        </select>

        <div className="ml-auto flex items-center gap-2">
          <button type="button" className="btn btn-primary btn-sm" onClick={() => setNewKeyOpen(true)}>
            <Icon name="plus" className="w-3.5 h-3.5" />
            {t('db.redis.newKey')}
          </button>
          <button
            type="button"
            className="btn btn-sm btn-icon"
            onClick={() => loadOverviewAndScan(dbIndex, pattern)}
            disabled={scanning}
          >
            <Icon name="refresh" className={`w-3.5 h-3.5 ${scanning ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* Tab 1: Keys Browser */}
      {subTab === 'keys' && (
        <div className="grid grid-cols-1 lg:grid-cols-[310px_1fr] gap-4">
          <div className="panel flex flex-col max-h-[560px] overflow-hidden">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                loadOverviewAndScan(dbIndex, pattern);
              }}
              className="p-2.5 border-b hair flex items-center gap-1.5"
            >
              <input
                className="field mono flex-1"
                style={{ height: 28, fontSize: 12 }}
                value={pattern}
                onChange={(e) => setPattern(e.target.value)}
                placeholder={t('db.redis.scanPh')}
              />
              <button type="submit" className="btn btn-sm shrink-0">
                {t('db.redis.scan')}
              </button>
              {pattern.trim() && pattern.trim() !== '*' && (
                <button
                  type="button"
                  className="btn btn-sm btn-icon text-[var(--err)] shrink-0"
                  title={t('db.redis.deletePrefixTip')}
                  onClick={deleteCurrentPrefix}
                >
                  <Icon name="trash" className="w-3.5 h-3.5" />
                </button>
              )}
            </form>
            <div className="flex-1 overflow-auto scroll divide-y hair">
              {keys.length === 0 ? (
                <div className="p-8 text-center text-[12px] text-[var(--mut)]">
                  {scanning ? t('db.redis.scanning') : t('db.redis.noKeys')}
                </div>
              ) : (
                keys.map((k) => (
                  <button
                    key={k.key}
                    type="button"
                    onClick={() => inspectKey(k.key)}
                    className={`w-full px-3 py-2 text-left flex items-center gap-2 cursor-pointer transition-colors ${
                      selectedKey === k.key ? 'bg-[var(--acc-s)] text-[var(--acc)]' : 'row-hover'
                    }`}
                  >
                    <span
                      className={`pill uppercase shrink-0 ${TYPE_COLOR[k.type] || ''}`}
                      style={{ height: 18, fontSize: 10, padding: '0 5px' }}
                    >
                      {k.type.slice(0, 3)}
                    </span>
                    <span className="mono text-[12.5px] truncate flex-1">{k.key}</span>
                    <span className="text-[11px] text-[var(--mut)] num shrink-0">
                      {k.ttlSec === -1 ? '∞' : `${k.ttlSec}s`}
                    </span>
                  </button>
                ))
              )}
            </div>
            {!scanDone && (
              <div className="p-2 border-t hair text-center">
                <button type="button" className="btn btn-sm w-full" onClick={loadMoreKeys} disabled={scanning}>
                  {scanning ? t('common.loading') : t('db.redis.loadMore')}
                </button>
              </div>
            )}
          </div>

          {/* Key Inspector */}
          <div className="panel flex flex-col max-h-[560px] overflow-hidden min-w-0">
            {!keyVal ? (
              <div className="p-12 text-center text-[13px] text-[var(--mut)]">
                {loadingVal ? t('db.redis.readingValue') : t('db.redis.pickKey')}
              </div>
            ) : (
              <>
                <div className="px-4 py-3 border-b hair flex flex-wrap items-center gap-2 shrink-0">
                  <span className={`pill uppercase ${TYPE_COLOR[keyVal.type] || ''}`}>{keyVal.type}</span>
                  <span className="mono text-[13.5px] font-semibold break-all flex-1">{keyVal.key}</span>
                  <div className="flex items-center gap-1.5">
                    <span className="text-[11.5px] text-[var(--mut)]">{t('db.redis.ttlLabel')}</span>
                    <input
                      className="field mono num"
                      style={{ width: 84, height: 26, fontSize: 12 }}
                      value={ttlInput}
                      onChange={(e) => setTtlInput(e.target.value)}
                    />
                    <button type="button" className="btn btn-sm" onClick={saveTTL}>
                      {t('db.redis.setTtl')}
                    </button>
                    <button
                      type="button"
                      className="btn btn-sm text-[var(--err)]"
                      onClick={() => deleteKey(keyVal.key)}
                    >
                      {t('common.delete')}
                    </button>
                  </div>
                </div>

                <div className="flex-1 overflow-auto scroll p-4 space-y-3">
                  <div className="text-[11.5px] text-[var(--mut)] flex items-center gap-3">
                    <span>{t('db.redis.currentTtl', { ttl: fmtTTL(keyVal.ttlSec) })}</span>
                    <span>{t('db.redis.size', { size: keyVal.size })}</span>
                    {keyVal.truncated && <span className="text-[var(--warn)]">{t('db.redis.valueTruncated')}</span>}
                  </div>

                  {/* String */}
                  {keyVal.type === 'string' && (
                    <div className="space-y-2.5">
                      <div className="flex items-center justify-between">
                        <div className="seg">
                          <button type="button" className={strMode === 'raw' ? 'on' : ''} onClick={() => setStrMode('raw')}>
                            {t('db.redis.rawEdit')}
                          </button>
                          <button
                            type="button"
                            className={strMode === 'json' ? 'on' : ''}
                            disabled={!parsedJsonVal}
                            onClick={() => setStrMode('json')}
                          >
                            {t('db.redis.jsonTree')}
                          </button>
                        </div>
                        <button
                          type="button"
                          className="btn btn-primary btn-sm"
                          disabled={keyVal.truncated}
                          onClick={saveString}
                        >
                          {t('db.redis.saveChanges')}
                        </button>
                      </div>
                      {strMode === 'json' && parsedJsonVal !== null ? (
                        <div className="code p-3.5 rounded-lg text-[12.5px] overflow-auto max-h-[380px] selectable">
                          <JsonTreeView
                            value={parsedJsonVal}
                            onCopy={(text) => {
                              navigator.clipboard?.writeText(text);
                              onToast(t('common.copied'));
                            }}
                          />
                        </div>
                      ) : (
                        <textarea
                          className="code w-full p-3.5 rounded-lg border border-white/[.08] outline-none text-[12.5px] leading-relaxed"
                          rows={12}
                          value={strEdit}
                          disabled={keyVal.truncated}
                          onChange={(e) => setStrEdit(e.target.value)}
                        />
                      )}
                    </div>
                  )}

                  {/* Hash */}
                  {keyVal.type === 'hash' && (
                    <div className="space-y-3">
                      <div className="flex items-center gap-2">
                        <input
                          className="field mono flex-1"
                          style={{ height: 28, fontSize: 12 }}
                          value={addField}
                          onChange={(e) => setAddField(e.target.value)}
                          placeholder="Field"
                        />
                        <input
                          className="field mono flex-1"
                          style={{ height: 28, fontSize: 12 }}
                          value={addVal}
                          onChange={(e) => setAddVal(e.target.value)}
                          placeholder="Value"
                        />
                        <button
                          type="button"
                          className="btn btn-primary btn-sm"
                          onClick={async () => {
                            if (!addField) return;
                            try {
                              await api.redisMutateCollection(conn.id, dbIndex, {
                                key: keyVal.key,
                                type: 'hash',
                                action: 'set',
                                field: addField,
                                value: addVal,
                              });
                              setAddField('');
                              setAddVal('');
                              inspectKey(keyVal.key);
                            } catch (e: any) {
                              onToast(t('db.redis.writeFailed', { err: errorText(e) }), 'error');
                            }
                          }}
                        >
                          {t('db.redis.write')}
                        </button>
                      </div>
                      <div className="panel divide-y hair text-[12px]">
                        {Object.entries(keyVal.hashVal || {}).map(([f, v]) => (
                          <div key={f} className="px-3 py-2 flex items-center gap-3 row-hover group">
                            <span className="mono font-medium w-40 shrink-0 truncate" title={f}>
                              {f}
                            </span>
                            <span className="mono text-[var(--mut)] flex-1 break-all">{v}</span>
                            <button
                              type="button"
                              className="reveal btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                              onClick={async () => {
                                try {
                                  await api.redisMutateCollection(conn.id, dbIndex, {
                                    key: keyVal.key,
                                    type: 'hash',
                                    action: 'remove',
                                    field: f,
                                  });
                                  inspectKey(keyVal.key);
                                } catch (e: any) {
                                  onToast(t('db.redis.deleteFailed', { err: errorText(e) }), 'error');
                                }
                              }}
                            >
                              <Icon name="trash" className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {/* List / Set */}
                  {(keyVal.type === 'list' || keyVal.type === 'set') && (
                    <div className="space-y-3">
                      <div className="flex items-center gap-2">
                        <input
                          className="field mono flex-1"
                          style={{ height: 28, fontSize: 12 }}
                          value={addVal}
                          onChange={(e) => setAddVal(e.target.value)}
                          placeholder={t('db.redis.newItemPh')}
                        />
                        <button
                          type="button"
                          className="btn btn-primary btn-sm"
                          onClick={async () => {
                            if (!addVal) return;
                            try {
                              await api.redisMutateCollection(conn.id, dbIndex, {
                                key: keyVal.key,
                                type: keyVal.type as 'list' | 'set',
                                action: 'add',
                                value: addVal,
                              });
                              setAddVal('');
                              inspectKey(keyVal.key);
                            } catch (e: any) {
                              onToast(t('db.redis.appendFailed', { err: errorText(e) }), 'error');
                            }
                          }}
                        >
                          {t('db.redis.append')}
                        </button>
                      </div>
                      <div className="panel divide-y hair text-[12px]">
                        {(keyVal.type === 'list' ? keyVal.listVal || [] : keyVal.setVal || []).map((item, idx) => (
                          <div key={idx} className="px-3 py-2 flex items-center gap-3 row-hover group">
                            <span className="mono text-[var(--mut)] w-10 shrink-0 num">{idx}</span>
                            <span className="mono flex-1 break-all">{item}</span>
                            <button
                              type="button"
                              className="reveal btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                              onClick={async () => {
                                try {
                                  await api.redisMutateCollection(conn.id, dbIndex, {
                                    key: keyVal.key,
                                    type: keyVal.type as 'list' | 'set',
                                    action: keyVal.type === 'list' ? 'remove_index' : 'remove',
                                    index: keyVal.type === 'list' ? idx : undefined,
                                    value: item,
                                  });
                                  inspectKey(keyVal.key);
                                } catch (e: any) {
                                  onToast(t('db.redis.deleteFailed', { err: errorText(e) }), 'error');
                                }
                              }}
                            >
                              <Icon name="trash" className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}

                  {/* ZSet */}
                  {keyVal.type === 'zset' && (
                    <div className="space-y-3">
                      <div className="flex items-center gap-2">
                        <input
                          className="field mono flex-1"
                          style={{ height: 28, fontSize: 12 }}
                          value={addVal}
                          onChange={(e) => setAddVal(e.target.value)}
                          placeholder="Member"
                        />
                        <input
                          className="field mono num"
                          style={{ width: 90, height: 28, fontSize: 12 }}
                          value={addScore}
                          onChange={(e) => setAddScore(e.target.value)}
                          placeholder="Score"
                        />
                        <button
                          type="button"
                          className="btn btn-primary btn-sm"
                          onClick={async () => {
                            if (!addVal) return;
                            try {
                              await api.redisMutateCollection(conn.id, dbIndex, {
                                key: keyVal.key,
                                type: 'zset',
                                action: 'add',
                                value: addVal,
                                score: Number.parseFloat(addScore) || 0,
                              });
                              setAddVal('');
                              inspectKey(keyVal.key);
                            } catch (e: any) {
                              onToast(t('db.redis.writeFailed', { err: errorText(e) }), 'error');
                            }
                          }}
                        >
                          {t('db.redis.write')}
                        </button>
                      </div>
                      <div className="panel divide-y hair text-[12px]">
                        {(keyVal.zsetVal || []).map((z) => (
                          <div key={z.member} className="px-3 py-2 flex items-center gap-3 row-hover group">
                            <span className="mono flex-1 break-all">{z.member}</span>
                            <span className="pill num">{z.score}</span>
                            <button
                              type="button"
                              className="reveal btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                              onClick={async () => {
                                try {
                                  await api.redisMutateCollection(conn.id, dbIndex, {
                                    key: keyVal.key,
                                    type: 'zset',
                                    action: 'remove',
                                    value: z.member,
                                  });
                                  inspectKey(keyVal.key);
                                } catch (e: any) {
                                  onToast(t('db.redis.deleteFailed', { err: errorText(e) }), 'error');
                                }
                              }}
                            >
                              <Icon name="trash" className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              </>
            )}
          </div>
        </div>
      )}

      {/* Tab 2: Redis Command Console */}
      {subTab === 'console' && (
        <div className="panel p-4 space-y-3">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              execCmd();
            }}
            className="flex items-center gap-2"
          >
            <input
              className="field mono flex-1"
              value={cmdInput}
              onChange={(e) => setCmdInput(e.target.value)}
              placeholder={t('db.redis.cmdPh')}
            />
            <button type="submit" className="btn btn-primary btn-sm" disabled={runningCmd}>
              <Icon name="play" className="w-3.5 h-3.5" />
              {t('db.redis.run')}
            </button>
          </form>
          <div className="code p-4 rounded-lg max-h-[420px] overflow-auto scroll space-y-3 text-[12.5px] selectable">
            {cmdLogs.length === 0 ? (
              <div className="text-[#8a94a8]">{t('db.redis.cmdHint', { db: dbIndex })}</div>
            ) : (
              cmdLogs.map((l, i) => (
                <div key={i} className="border-b border-white/[.06] pb-2.5 last:border-0">
                  <div className="flex items-center justify-between text-[#88b2ff]">
                    <span>&gt; {l.cmd}</span>
                    <span className="text-[11px] text-[#7a8296] num">{l.ms} ms</span>
                  </div>
                  <pre className="m-0 mt-1 whitespace-pre-wrap text-[#d4dce9]">{l.out}</pre>
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {/* New Key Modal */}
      {newKeyOpen && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setNewKeyOpen(false);
          }}
        >
          <div className="sheet pop-in w-full max-w-[460px] p-5 space-y-3.5">
            <div className="flex items-center justify-between">
              <h3 className="text-[15px] font-semibold m-0">{t('db.redis.newKeyTitle', { db: dbIndex })}</h3>
              <button type="button" className="btn btn-ghost btn-sm btn-icon" onClick={() => setNewKeyOpen(false)}>
                <Icon name="x" className="w-4 h-4" />
              </button>
            </div>
            <div className="space-y-2.5">
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.redis.keyName')}</label>
                <input className="field mono" value={nkName} onChange={(e) => setNkName(e.target.value)} placeholder="app:config:flag" />
              </div>
              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.redis.type')}</label>
                  <select
                    className="field"
                    value={nkType}
                    onChange={(e) => setNkType(e.target.value as any)}
                  >
                    <option value="string">String</option>
                    <option value="hash">Hash</option>
                    <option value="list">List</option>
                    <option value="set">Set</option>
                    <option value="zset">ZSet</option>
                  </select>
                </div>
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.redis.ttlSec')}</label>
                  <input className="field mono num" value={nkTTL} onChange={(e) => setNkTTL(e.target.value)} />
                </div>
              </div>
              {nkType === 'hash' && (
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.redis.initField')}</label>
                  <input className="field mono" value={nkField} onChange={(e) => setNkField(e.target.value)} />
                </div>
              )}
              {nkType === 'zset' && (
                <div>
                  <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.redis.initScore')}</label>
                  <input className="field mono num" value={nkScore} onChange={(e) => setNkScore(e.target.value)} />
                </div>
              )}
              <div>
                <label className="block text-[12px] text-[var(--mut)] mb-1">{t('db.redis.initValue')}</label>
                <textarea className="field mono" rows={4} value={nkValue} onChange={(e) => setNkValue(e.target.value)} />
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <button type="button" className="btn btn-sm" onClick={() => setNewKeyOpen(false)}>
                {t('common.cancel')}
              </button>
              <button type="button" className="btn btn-primary btn-sm" disabled={!nkName.trim()} onClick={createNewKey}>
                {t('common.create')}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
