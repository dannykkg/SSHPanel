import React, { useEffect, useRef, useState } from 'react';
import { api } from '../../api/backend';
import type {
  DBConnMeta,
  MongoCollectionSummary,
  MongoIndexInfo,
  MongoOverview,
  MongoQueryResult,
  ToastLevel,
} from '../../types';
import type { ConfirmActionSpec } from '../ConfirmActionModal';
import { Icon } from '../Icons';
import { JsonTreeView } from '../JsonTreeView';
import { useI18n } from '../../i18n';
import { errorText } from '../../i18n/errors';

interface Props {
  conn: DBConnMeta;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

export const MongoWorkbench: React.FC<Props> = ({ conn, onRequestConfirm, onToast }) => {
  const { t } = useI18n();
  const [overview, setOverview] = useState<MongoOverview | null>(null);
  const [selectedDB, setSelectedDB] = useState(conn.defaultDb || '');
  const [collections, setCollections] = useState<MongoCollectionSummary[]>([]);
  const [selectedColl, setSelectedColl] = useState('');
  const [subMode, setSubMode] = useState<'docs' | 'indexes'>('docs');

  const [filterJSON, setFilterJSON] = useState('{}');
  const [sortJSON, setSortJSON] = useState('{"_id": -1}');
  const [page, setPage] = useState(1);
  const [pageSize] = useState(25);
  const [result, setResult] = useState<MongoQueryResult | null>(null);
  const [indexes, setIndexes] = useState<MongoIndexInfo[]>([]);
  const [loading, setLoading] = useState(false);

  const [editorModal, setEditorModal] = useState<{ isNew: boolean; text: string } | null>(null);
  const [backingUp, setBackingUp] = useState(false);
  const connEpochRef = useRef(0);
  const queryReqRef = useRef(0);

  const loadOverview = async (currentDBOverride?: string) => {
    const epoch = connEpochRef.current;
    const targetDB = currentDBOverride !== undefined ? currentDBOverride : selectedDB;
    try {
      const ov = await api.mongoOverview(conn.id);
      if (connEpochRef.current !== epoch) return;
      setOverview(ov);
      if (!targetDB && ov.databases.length > 0) {
        const pref = ov.databases.find((d) => !['admin', 'local', 'config'].includes(d.name)) || ov.databases[0];
        setSelectedDB(pref.name);
      }
    } catch (e: any) {
      if (connEpochRef.current === epoch) onToast(t('db.mongo.connectFailed', { err: errorText(e) }), 'error');
    }
  };

  useEffect(() => {
    connEpochRef.current += 1;
    queryReqRef.current += 1;
    const initDB = conn.defaultDb || '';
    setOverview(null);
    setSelectedDB(initDB);
    setCollections([]);
    setSelectedColl('');
    setResult(null);
    setIndexes([]);
    loadOverview(initDB);
  }, [conn.id]);

  useEffect(() => {
    if (!selectedDB) return;
    let active = true;
    api
      .mongoListCollections(conn.id, selectedDB)
      .then((list) => {
        if (!active) return;
        setCollections(list);
        if (list.length > 0 && !list.some((c) => c.name === selectedColl)) {
          setSelectedColl(list[0].name);
          setPage(1);
        } else if (list.length === 0) {
          setSelectedColl('');
          setResult(null);
        }
      })
      .catch((e: any) => {
        if (active) onToast(t('db.mongo.loadCollsFailed', { err: errorText(e) }), 'error');
      });
    return () => {
      active = false;
    };
  }, [conn.id, selectedDB]);

  const queryDocs = async (coll = selectedColl, p = page, f = filterJSON, s = sortJSON) => {
    if (!selectedDB || !coll) return;
    const epoch = connEpochRef.current;
    const reqId = ++queryReqRef.current;
    setLoading(true);
    try {
      const [qr, ix] = await Promise.all([
        api.mongoQueryDocs(conn.id, selectedDB, coll, f, s, p, pageSize),
        api.mongoListIndexes(conn.id, selectedDB, coll),
      ]);
      if (connEpochRef.current !== epoch || queryReqRef.current !== reqId) return;
      setResult(qr);
      setIndexes(ix);
    } catch (e: any) {
      if (connEpochRef.current === epoch && queryReqRef.current === reqId) {
        onToast(t('db.mongo.queryFailed', { err: errorText(e) }), 'error');
      }
    } finally {
      if (connEpochRef.current === epoch && queryReqRef.current === reqId) {
        setLoading(false);
      }
    }
  };

  useEffect(() => {
    if (selectedColl) {
      queryDocs(selectedColl, page, filterJSON, sortJSON);
    }
  }, [selectedColl, page]);

  const saveDocument = async () => {
    if (!editorModal || !selectedColl) return;
    try {
      await api.mongoSaveDoc(conn.id, selectedDB, selectedColl, editorModal.text, editorModal.isNew);
      onToast(editorModal.isNew ? t('db.mongo.docInserted') : t('db.mongo.docSaved'));
      setEditorModal(null);
      queryDocs();
    } catch (e: any) {
      onToast(t('db.mongo.saveFailed', { err: errorText(e) }), 'error');
    }
  };

  const deleteDocument = (rawDoc: string) => {
    try {
      const parsed = JSON.parse(rawDoc);
      if (parsed._id === undefined) {
        onToast(t('db.mongo.noId'), 'warn');
        return;
      }
      const idFilter = JSON.stringify({ _id: parsed._id });
      onRequestConfirm({
        title: t('db.mongo.deleteTitle', { coll: selectedColl }),
        description: t('db.mongo.deleteDesc', { id: JSON.stringify(parsed._id) }),
        confirmLabel: t('db.mongo.confirmDelete'),
        risk: 'danger',
        onConfirm: async () => {
          await api.mongoDeleteDoc(conn.id, selectedDB, selectedColl, idFilter);
          onToast(t('db.mongo.docDeleted'));
          queryDocs();
        },
      });
    } catch {
      onToast(t('db.mongo.badId'), 'warn');
    }
  };

  const runBackup = async () => {
    setBackingUp(true);
    try {
      const saved = await api.mongoBackupDialog(conn.id, selectedDB);
      if (saved) onToast(t('db.mongo.backupSaved', { path: saved }));
    } catch (e: any) {
      onToast(t('db.mongo.backupFailed', { err: errorText(e) }), 'error');
    } finally {
      setBackingUp(false);
    }
  };

  const totalPages = Math.max(1, Math.ceil((result?.totalCount || 0) / pageSize));

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2.5">
        <select
          className="field mono"
          style={{ width: 190, height: 32, fontSize: 12.5 }}
          value={selectedDB}
          onChange={(e) => {
            setSelectedDB(e.target.value);
            setSelectedColl('');
          }}
        >
          {overview?.databases.map((d) => (
            <option key={d.name} value={d.name}>
              {d.name} ({d.sizeHuman})
            </option>
          ))}
        </select>

        {overview && (
          <div className="flex flex-wrap items-center gap-1.5 text-[12px]">
            <span className="pill mono">v{overview.version || '?'}</span>
            {overview.storageEngine && <span className="pill">{overview.storageEngine}</span>}
            <span className="pill num">{t('db.mongo.connections', { n: overview.connections })}</span>
          </div>
        )}

        <div className="ml-auto flex items-center gap-2">
          <button type="button" className="btn btn-sm" disabled={backingUp} onClick={runBackup}>
            <Icon name="download" className="w-3.5 h-3.5" />
            {backingUp ? t('db.mongo.backingUp') : t('db.mongo.backup')}
          </button>
          <button type="button" className="btn btn-sm btn-icon" onClick={() => loadOverview()}>
            <Icon name="refresh" className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-[240px_1fr] gap-4">
        <div className="panel max-h-[580px] overflow-auto scroll divide-y hair">
          {collections.length === 0 ? (
            <div className="p-6 text-center text-[12px] text-[var(--mut)]">{t('db.mongo.noColls')}</div>
          ) : (
            collections.map((c) => (
              <button
                key={c.name}
                type="button"
                onClick={() => {
                  setSelectedColl(c.name);
                  setPage(1);
                }}
                className={`w-full px-3 py-2.5 text-left flex items-center justify-between gap-2 cursor-pointer ${
                  selectedColl === c.name ? 'bg-[var(--acc-s)] text-[var(--acc)]' : 'row-hover'
                }`}
              >
                <span className="mono text-[12.5px] truncate">{c.name}</span>
                <span className="text-[11px] text-[var(--mut)] num shrink-0">{c.count}</span>
              </button>
            ))
          )}
        </div>

        <div className="panel flex flex-col max-h-[580px] overflow-hidden min-w-0">
          {!selectedColl ? (
            <div className="p-12 text-center text-[13px] text-[var(--mut)]">{t('db.mongo.pickColl')}</div>
          ) : (
            <>
              <div className="px-4 py-2.5 border-b hair flex flex-wrap items-center gap-2 shrink-0">
                <span className="mono text-[13.5px] font-semibold">{selectedColl}</span>
                <div className="seg">
                  <button type="button" className={subMode === 'docs' ? 'on' : ''} onClick={() => setSubMode('docs')}>
                    {t('db.mongo.docsCount', { count: result?.totalCount ?? 0 })}
                  </button>
                  <button
                    type="button"
                    className={subMode === 'indexes' ? 'on' : ''}
                    onClick={() => setSubMode('indexes')}
                  >
                    {t('db.mongo.indexesCount', { count: indexes.length })}
                  </button>
                </div>
                <button
                  type="button"
                  className="btn btn-primary btn-sm ml-auto"
                  onClick={() => setEditorModal({ isNew: true, text: '{\n  \n}' })}
                >
                  <Icon name="plus" className="w-3.5 h-3.5" />
                  {t('db.mongo.insertDoc')}
                </button>
              </div>

              {subMode === 'docs' ? (
                <>
                  <form
                    onSubmit={(e) => {
                      e.preventDefault();
                      setPage(1);
                      queryDocs(selectedColl, 1, filterJSON, sortJSON);
                    }}
                    className="px-4 py-2 border-b hair flex flex-wrap items-center gap-2 shrink-0"
                  >
                    <input
                      className="field mono flex-1 min-w-[180px]"
                      style={{ height: 28, fontSize: 12 }}
                      value={filterJSON}
                      onChange={(e) => setFilterJSON(e.target.value)}
                      placeholder={t('db.mongo.filterPh')}
                    />
                    <input
                      className="field mono"
                      style={{ width: 150, height: 28, fontSize: 12 }}
                      value={sortJSON}
                      onChange={(e) => setSortJSON(e.target.value)}
                      placeholder='Sort {"_id":-1}'
                    />
                    <button type="submit" className="btn btn-sm">
                      {t('db.mongo.query')}
                    </button>
                  </form>

                  <div className="flex-1 overflow-auto scroll p-3 space-y-2.5">
                    {loading ? (
                      <div className="p-8 text-center text-[12.5px] text-[var(--mut)]">{t('db.mongo.querying')}</div>
                    ) : !result || result.documents.length === 0 ? (
                      <div className="p-8 text-center text-[12.5px] text-[var(--mut)]">{t('db.mongo.noDocs')}</div>
                    ) : (
                      result.documents.map((raw, idx) => {
                        let parsed: any = null;
                        try {
                          parsed = JSON.parse(raw);
                        } catch {}
                        return (
                          <div key={idx} className="code p-3 rounded-lg text-[12px] relative group">
                            <div className="absolute right-2.5 top-2 flex items-center gap-1 opacity-0 group-hover:opacity-100 transition-opacity">
                              <button
                                type="button"
                                className="btn btn-sm"
                                style={{ height: 24, fontSize: 11 }}
                                onClick={() =>
                                  setEditorModal({
                                    isNew: false,
                                    text: parsed ? JSON.stringify(parsed, null, 2) : raw,
                                  })
                                }
                              >
                                {t('common.edit')}
                              </button>
                              <button
                                type="button"
                                className="btn btn-sm text-[var(--err)]"
                                style={{ height: 24, fontSize: 11 }}
                                onClick={() => deleteDocument(raw)}
                              >
                                {t('common.delete')}
                              </button>
                            </div>
                            {parsed ? (
                              <JsonTreeView
                                value={parsed}
                                depth={0}
                                onCopy={(text) => {
                                  navigator.clipboard?.writeText(text);
                                  onToast(t('common.copied'));
                                }}
                              />
                            ) : (
                              <pre className="m-0 whitespace-pre-wrap">{raw}</pre>
                            )}
                          </div>
                        );
                      })
                    )}
                  </div>

                  <div className="px-4 py-2 border-t hair flex items-center justify-between text-[12px] text-[var(--mut)] shrink-0">
                    <span className="num">
                      {t('db.mongo.pageStats', { total: result?.totalCount ?? 0, ms: result?.durationMs ?? 0 })}
                    </span>
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        className="btn btn-sm"
                        disabled={page <= 1}
                        onClick={() => setPage((p) => Math.max(1, p - 1))}
                      >
                        {t('db.mongo.prevPage')}
                      </button>
                      <span className="num px-1">
                        {page} / {totalPages}
                      </span>
                      <button
                        type="button"
                        className="btn btn-sm"
                        disabled={page >= totalPages}
                        onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                      >
                        {t('db.mongo.nextPage')}
                      </button>
                    </div>
                  </div>
                </>
              ) : (
                <div className="flex-1 overflow-auto scroll divide-y hair text-[12.5px]">
                  {indexes.map((ix) => (
                    <div key={ix.name} className="px-4 py-2.5 flex items-center gap-3">
                      <span className="mono font-medium">{ix.name}</span>
                      {ix.unique && <span className="pill pill-acc">UNIQUE</span>}
                      <span className="mono text-[var(--mut)] ml-auto">{ix.keys}</span>
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
        </div>
      </div>

      {/* Document JSON Editor Modal */}
      {editorModal && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setEditorModal(null);
          }}
        >
          <div className="sheet pop-in w-full max-w-[640px] p-5 space-y-3">
            <div className="flex items-center justify-between">
              <h3 className="text-[15px] font-semibold m-0">
                {editorModal.isNew
                  ? t('db.mongo.insertTitle', { coll: selectedColl })
                  : t('db.mongo.editTitle', { coll: selectedColl })}
              </h3>
              <button type="button" className="btn btn-ghost btn-sm btn-icon" onClick={() => setEditorModal(null)}>
                <Icon name="x" className="w-4 h-4" />
              </button>
            </div>
            <textarea
              className="code w-full p-3.5 rounded-lg border border-white/[.08] outline-none text-[12.5px] leading-relaxed"
              rows={16}
              value={editorModal.text}
              onChange={(e) => setEditorModal({ ...editorModal, text: e.target.value })}
            />
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-sm" onClick={() => setEditorModal(null)}>
                {t('common.cancel')}
              </button>
              <button type="button" className="btn btn-primary btn-sm" onClick={saveDocument}>
                {t('common.save')}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
