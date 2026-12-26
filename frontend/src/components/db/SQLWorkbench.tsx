import React, { useEffect, useRef, useState } from 'react';
import { MOD } from '../../utils/platform';
import { api } from '../../api/backend';
import type {
  DBConnMeta,
  QueryCell,
  QueryResult,
  SQLOverview,
  TableSchema,
  TableSummary,
  ToastLevel,
} from '../../types';
import type { ConfirmActionSpec } from '../ConfirmActionModal';
import { Icon } from '../Icons';
import { TableSchemaDesigner } from './TableSchemaDesigner';
import { t as tr, useI18n } from '../../i18n';
import { errorText } from '../../i18n/errors';

interface Props {
  conn: DBConnMeta;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

type SubTab = 'data' | 'console' | 'overview';

function formatUptime(sec: number): string {
  if (!sec || sec <= 0) return '-';
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return tr('db.sql.uptimeDH', { d, h });
  if (h > 0) return tr('db.sql.uptimeHM', { h, m });
  return tr('db.sql.uptimeM', { m });
}

const PAGE_SIZE_OPTIONS = [20, 50, 100, 200] as const;

export const SQLWorkbench: React.FC<Props> = ({ conn, onRequestConfirm, onToast }) => {
  const { t } = useI18n();
  const isPG = conn.engine === 'postgres';
  const [subTab, setSubTab] = useState<SubTab>('data');
  const [overview, setOverview] = useState<SQLOverview | null>(null);
  const [loadingOv, setLoadingOv] = useState(false);

  const [selectedDB, setSelectedDB] = useState(conn.defaultDb || (isPG ? 'postgres' : ''));
  const [schemas, setSchemas] = useState<string[]>(['public']);
  const [selectedSchema, setSelectedSchema] = useState('public');
  const [tables, setTables] = useState<TableSummary[]>([]);
  const [tableFilter, setTableFilter] = useState('');
  const [selectedTable, setSelectedTable] = useState('');

  const [tableMode, setTableMode] = useState<'rows' | 'schema'>('rows');
  const [schema, setSchema] = useState<TableSchema | null>(null);
  const [rowsRes, setRowsRes] = useState<QueryResult | null>(null);
  const [loadingTable, setLoadingTable] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState<number>(50);
  const [orderBy, setOrderBy] = useState('');
  const [orderDir, setOrderDir] = useState<'asc' | 'desc'>('asc');
  const [whereSQL, setWhereSQL] = useState('');

  // Inline editing state
  const [editingCell, setEditingCell] = useState<{ rowIdx: number; colIdx: number; value: string; isNull: boolean } | null>(null);
  const [insertModalOpen, setInsertModalOpen] = useState(false);
  const [insertValues, setInsertValues] = useState<Record<string, string>>({});
  const [insertNulls, setInsertNulls] = useState<Record<string, boolean>>({});
  const [insertIncluded, setInsertIncluded] = useState<Record<string, boolean>>({});
  const [designerMode, setDesignerMode] = useState<null | 'create' | 'alter'>(null);
  const connEpochRef = useRef(0);
  const tableReqRef = useRef(0);

  // SQL Console state
  const [sqlText, setSqlText] = useState('SELECT 1;');
  const [consoleRes, setConsoleRes] = useState<QueryResult | null>(null);
  const [runningSQL, setRunningSQL] = useState(false);
  const [backingUp, setBackingUp] = useState(false);

  const loadOverview = async (currentDBOverride?: string) => {
    const epoch = connEpochRef.current;
    const targetDB = currentDBOverride !== undefined ? currentDBOverride : selectedDB;
    setLoadingOv(true);
    try {
      const ov = isPG ? await api.pgOverview(conn.id) : await api.mysqlOverview(conn.id);
      if (connEpochRef.current !== epoch) return;
      setOverview(ov);
      if (!targetDB && ov.databases.length > 0) {
        const preferred =
          ov.databases.find((d) => !['information_schema', 'mysql', 'performance_schema', 'sys'].includes(d.name)) ||
          ov.databases[0];
        setSelectedDB(preferred.name);
      }
    } catch (e: any) {
      if (connEpochRef.current === epoch) onToast(t('db.sql.connectFailed', { err: errorText(e) }), 'error');
    } finally {
      if (connEpochRef.current === epoch) setLoadingOv(false);
    }
  };

  useEffect(() => {
    connEpochRef.current += 1;
    tableReqRef.current += 1;
    const initDB = conn.defaultDb || (isPG ? 'postgres' : '');
    setOverview(null);
    setSelectedDB(initDB);
    setSchemas(['public']);
    setSelectedSchema('public');
    setTables([]);
    setSelectedTable('');
    setSchema(null);
    setRowsRes(null);
    setConsoleRes(null);
    setEditingCell(null);
    loadOverview(initDB);
  }, [conn.id]);

  // Load schemas (PG) and tables when selectedDB changes
  useEffect(() => {
    if (!selectedDB) return;
    let active = true;
    (async () => {
      try {
        let curSchema = selectedSchema;
        if (isPG) {
          const sc = await api.pgListSchemas(conn.id, selectedDB);
          if (!active) return;
          setSchemas(sc.length ? sc : ['public']);
          if (!sc.includes(curSchema)) {
            curSchema = sc[0] || 'public';
            setSelectedSchema(curSchema);
          }
        }
        const tbls = isPG
          ? await api.pgListTables(conn.id, selectedDB, curSchema)
          : await api.mysqlListTables(conn.id, selectedDB);
        if (!active) return;
        setTables(tbls);
        if (tbls.length > 0 && !tbls.some((t) => t.name === selectedTable)) {
          setSelectedTable(tbls[0].name);
          setPage(1);
          setOrderBy('');
          setWhereSQL('');
        } else if (tbls.length === 0) {
          setSelectedTable('');
          setSchema(null);
          setRowsRes(null);
        }
      } catch (e: any) {
        if (active) onToast(t('db.sql.loadTablesFailed', { err: errorText(e) }), 'error');
      }
    })();
    return () => {
      active = false;
    };
  }, [conn.id, selectedDB, selectedSchema]);

  const loadTableData = async (
    tbl = selectedTable,
    p = page,
    ob = orderBy,
    od = orderDir,
    wh = whereSQL,
    ps = pageSize,
  ) => {
    if (!selectedDB || !tbl) return;
    const epoch = connEpochRef.current;
    const reqId = ++tableReqRef.current;
    setLoadingTable(true);
    setEditingCell(null);
    try {
      const [sc, qr] = await Promise.all([
        isPG
          ? api.pgTableSchema(conn.id, selectedDB, selectedSchema, tbl)
          : api.mysqlTableSchema(conn.id, selectedDB, tbl),
        isPG
          ? api.pgQueryTableRows(conn.id, selectedDB, selectedSchema, tbl, p, ps, ob, od, wh)
          : api.mysqlQueryTableRows(conn.id, selectedDB, tbl, p, ps, ob, od, wh),
      ]);
      if (connEpochRef.current !== epoch || tableReqRef.current !== reqId) return;
      setSchema(sc);
      setRowsRes(qr);
    } catch (e: any) {
      if (connEpochRef.current === epoch && tableReqRef.current === reqId) {
        onToast(t('db.sql.queryTableFailed', { err: errorText(e) }), 'error');
      }
    } finally {
      if (connEpochRef.current === epoch && tableReqRef.current === reqId) {
        setLoadingTable(false);
      }
    }
  };

  useEffect(() => {
    if (selectedTable) {
      loadTableData(selectedTable, page, orderBy, orderDir, whereSQL, pageSize);
    }
  }, [selectedTable, page, pageSize, orderBy, orderDir]);

  const buildPKKeys = (row: QueryCell[]): Record<string, string | null> | null => {
    if (!schema || !rowsRes || schema.primaryKeys.length === 0) return null;
    const keys: Record<string, string | null> = {};
    for (const pk of schema.primaryKeys) {
      const ci = rowsRes.columns.findIndex((c) => c.name === pk);
      if (ci < 0) return null;
      const cell = row[ci];
      keys[pk] = cell.null ? null : cell.value;
    }
    return keys;
  };

  const commitCellEdit = async () => {
    if (!editingCell || !rowsRes || !schema) return;
    const row = rowsRes.rows[editingCell.rowIdx];
    const col = rowsRes.columns[editingCell.colIdx];
    const keys = buildPKKeys(row);
    if (!keys) {
      onToast(t('db.sql.noPKEdit'), 'warn');
      setEditingCell(null);
      return;
    }
    try {
      const mut = {
        op: 'update' as const,
        keys,
        values: { [col.name]: editingCell.isNull ? null : editingCell.value },
      };
      if (isPG) {
        await api.pgMutateRow(conn.id, selectedDB, selectedSchema, selectedTable, mut);
      } else {
        await api.mysqlMutateRow(conn.id, selectedDB, selectedTable, mut);
      }
      onToast(t('db.sql.updated', { name: col.name }));
      setEditingCell(null);
      loadTableData();
    } catch (e: any) {
      onToast(t('db.sql.updateFailed', { err: errorText(e) }), 'error');
    }
  };

  const deleteRow = (rowIdx: number) => {
    if (!rowsRes) return;
    const keys = buildPKKeys(rowsRes.rows[rowIdx]);
    if (!keys) {
      onToast(t('db.sql.noPKDelete'), 'warn');
      return;
    }
    onRequestConfirm({
      title: t('db.sql.deleteRowTitle', { table: selectedTable }),
      description: t('db.sql.deleteRowDesc', {
        keys: Object.entries(keys)
          .map(([k, v]) => `${k}=${v}`)
          .join(', '),
      }),
      confirmLabel: t('db.sql.confirmDelete'),
      risk: 'danger',
      onConfirm: async () => {
        if (isPG) {
          await api.pgMutateRow(conn.id, selectedDB, selectedSchema, selectedTable, { op: 'delete', keys });
        } else {
          await api.mysqlMutateRow(conn.id, selectedDB, selectedTable, { op: 'delete', keys });
        }
        onToast(t('db.sql.rowDeleted'));
        loadTableData();
      },
    });
  };

  const submitInsertRow = async () => {
    const values: Record<string, string | null> = {};
    for (const k of Object.keys(insertIncluded)) {
      if (!insertIncluded[k]) continue;
      values[k] = insertNulls[k] ? null : (insertValues[k] ?? '');
    }
    try {
      if (isPG) {
        await api.pgMutateRow(conn.id, selectedDB, selectedSchema, selectedTable, { op: 'insert', values });
      } else {
        await api.mysqlMutateRow(conn.id, selectedDB, selectedTable, { op: 'insert', values });
      }
      onToast(t('db.sql.rowInserted'));
      setInsertModalOpen(false);
      setInsertValues({});
      setInsertNulls({});
      setInsertIncluded({});
      loadTableData();
    } catch (e: any) {
      onToast(t('db.sql.insertFailed', { err: errorText(e) }), 'error');
    }
  };

  const dropOrTruncate = (truncate: boolean) => {
    if (!selectedTable) return;
    onRequestConfirm({
      title: truncate
        ? t('db.sql.truncateTitle', { table: selectedTable })
        : t('db.sql.dropTitle', { table: selectedTable }),
      description: truncate
        ? t('db.sql.truncateDesc', { db: selectedDB, table: selectedTable })
        : t('db.sql.dropDesc', { db: selectedDB, table: selectedTable }),
      confirmLabel: truncate ? t('db.sql.confirmTruncate') : t('db.sql.confirmDelete'),
      risk: 'danger',
      onConfirm: async () => {
        if (isPG) {
          await api.pgDropTable(conn.id, selectedDB, selectedSchema, selectedTable, truncate);
        } else {
          await api.mysqlDropTable(conn.id, selectedDB, selectedTable, truncate);
        }
        onToast(truncate ? t('db.sql.truncated', { table: selectedTable }) : t('db.sql.dropped', { table: selectedTable }));
        const tbls = isPG
          ? await api.pgListTables(conn.id, selectedDB, selectedSchema)
          : await api.mysqlListTables(conn.id, selectedDB);
        setTables(tbls);
        if (!truncate) {
          setSelectedTable(tbls[0]?.name || '');
        } else {
          loadTableData();
        }
      },
    });
  };

  const runSQL = async () => {
    if (!sqlText.trim()) return;
    setRunningSQL(true);
    try {
      const res = isPG
        ? await api.pgExecSQL(conn.id, selectedDB, sqlText, 500)
        : await api.mysqlExecSQL(conn.id, selectedDB, sqlText, 500);
      setConsoleRes(res);
    } catch (e: any) {
      onToast(t('db.sql.execFailed', { err: errorText(e) }), 'error');
    } finally {
      setRunningSQL(false);
    }
  };

  const exportRes = async (res: QueryResult | null, fmt: 'csv' | 'json', base: string) => {
    if (!res || res.columns.length === 0) return;
    try {
      const saved = await api.exportQueryResultDialog(res, fmt, base);
      if (saved) onToast(t('db.sql.exported', { path: saved }));
    } catch (e: any) {
      onToast(t('db.sql.exportFailed', { err: errorText(e) }), 'error');
    }
  };

  const runBackup = async (targetDB: string) => {
    setBackingUp(true);
    try {
      const saved = isPG
        ? await api.pgBackupDialog(conn.id, targetDB)
        : await api.mysqlBackupDialog(conn.id, targetDB);
      if (saved) onToast(t('db.sql.backupSaved', { path: saved }));
    } catch (e: any) {
      onToast(t('db.sql.backupFailed', { err: errorText(e) }), 'error');
    } finally {
      setBackingUp(false);
    }
  };

  const filteredTables = tables.filter((t) =>
    !tableFilter.trim() ? true : t.name.toLowerCase().includes(tableFilter.trim().toLowerCase()),
  );
  const totalPages = Math.max(1, Math.ceil((rowsRes?.totalCount || 0) / pageSize));
  const hasPK = Boolean(schema && schema.primaryKeys.length > 0);

  return (
    <div className="space-y-4">
      {/* Top Toolbar */}
      <div className="flex flex-wrap items-center gap-2.5">
        <div className="seg">
          <button type="button" className={subTab === 'data' ? 'on' : ''} onClick={() => setSubTab('data')}>
            {t('db.sql.tabData')}
          </button>
          <button type="button" className={subTab === 'console' ? 'on' : ''} onClick={() => setSubTab('console')}>
            {t('db.sql.tabConsole')}
          </button>
          <button type="button" className={subTab === 'overview' ? 'on' : ''} onClick={() => setSubTab('overview')}>
            {t('db.sql.tabOverview')}
          </button>
        </div>

        <select
          className="field mono"
          style={{ width: 180, height: 32, fontSize: 12.5 }}
          value={selectedDB}
          onChange={(e) => {
            setSelectedDB(e.target.value);
            setSelectedTable('');
          }}
        >
          {overview?.databases.map((d) => (
            <option key={d.name} value={d.name}>
              {d.name} ({d.sizeHuman})
            </option>
          ))}
        </select>

        {isPG && schemas.length > 1 && (
          <select
            className="field mono"
            style={{ width: 130, height: 32, fontSize: 12.5 }}
            value={selectedSchema}
            onChange={(e) => {
              setSelectedSchema(e.target.value);
              setSelectedTable('');
            }}
          >
            {schemas.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
        )}

        <div className="ml-auto flex items-center gap-2">
          {overview?.version && <span className="pill mono">{overview.version.split(' ')[0]}</span>}
          <button
            type="button"
            className="btn btn-sm"
            disabled={backingUp}
            onClick={() => runBackup(selectedDB)}
            title={t('db.sql.backupTip')}
          >
            <Icon name="download" className="w-3.5 h-3.5" />
            {backingUp ? t('db.sql.backingUp') : t('db.sql.backup')}
          </button>
          <button type="button" className="btn btn-sm btn-icon" onClick={() => loadOverview()} disabled={loadingOv} title={t('common.refresh')}>
            <Icon name="refresh" className={`w-3.5 h-3.5 ${loadingOv ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* Tab 1: Tables & Data */}
      {subTab === 'data' && (
        <div className="grid grid-cols-1 lg:grid-cols-[240px_1fr] gap-4">
          {/* Left Table Sidebar */}
          <div className="panel flex flex-col max-h-[600px] overflow-hidden">
            <div className="p-2.5 border-b hair flex items-center gap-1.5">
              <input
                className="field"
                style={{ height: 28, fontSize: 12 }}
                value={tableFilter}
                onChange={(e) => setTableFilter(e.target.value)}
                placeholder={t('db.sql.filterTables', { count: tables.length })}
              />
              <button
                type="button"
                className="btn btn-primary btn-sm btn-icon shrink-0"
                title={t('db.sql.newTable')}
                onClick={() => setDesignerMode('create')}
              >
                <Icon name="plus" className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="flex-1 overflow-auto scroll divide-y hair">
              {filteredTables.length === 0 ? (
                <div className="p-6 text-center text-[12px] text-[var(--mut)]">{t('db.sql.noTables')}</div>
              ) : (
                filteredTables.map((t) => (
                  <button
                    key={t.name}
                    type="button"
                    onClick={() => {
                      setSelectedTable(t.name);
                      setPage(1);
                      setOrderBy('');
                      setWhereSQL('');
                    }}
                    className={`w-full px-3 py-2 text-left flex items-center justify-between gap-2 transition-colors cursor-pointer ${
                      selectedTable === t.name ? 'bg-[var(--acc-s)] text-[var(--acc)]' : 'row-hover'
                    }`}
                  >
                    <div className="min-w-0 flex items-center gap-1.5">
                      <Icon name="table" className="w-3.5 h-3.5 opacity-60 shrink-0" />
                      <span className="mono text-[12.5px] truncate">{t.name}</span>
                    </div>
                    <span className="text-[11px] text-[var(--mut)] num shrink-0">{t.rows}</span>
                  </button>
                ))
              )}
            </div>
          </div>

          {/* Right Table Detail */}
          <div className="panel flex flex-col min-w-0 overflow-hidden max-h-[600px]">
            {!selectedTable ? (
              <div className="p-12 text-center text-[13px] text-[var(--mut)]">{t('db.sql.pickTable')}</div>
            ) : (
              <>
                {/* Sub header */}
                <div className="px-4 py-2.5 border-b hair flex flex-wrap items-center gap-2 shrink-0">
                  <span className="mono text-[13.5px] font-semibold">{selectedTable}</span>
                  <div className="seg">
                    <button
                      type="button"
                      className={tableMode === 'rows' ? 'on' : ''}
                      onClick={() => setTableMode('rows')}
                    >
                      {t('db.sql.browse')}
                    </button>
                    <button
                      type="button"
                      className={tableMode === 'schema' ? 'on' : ''}
                      onClick={() => setTableMode('schema')}
                    >
                      {t('db.sql.structure')}
                    </button>
                  </div>

                  {tableMode === 'rows' ? (
                    <div className="ml-auto flex flex-wrap items-center gap-1.5">
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          setPage(1);
                          loadTableData(selectedTable, 1, orderBy, orderDir, whereSQL);
                        }}
                        className="flex items-center gap-1"
                      >
                        <input
                          className="field mono"
                          style={{ height: 28, width: 180, fontSize: 12 }}
                          value={whereSQL}
                          onChange={(e) => setWhereSQL(e.target.value)}
                          placeholder={t('db.sql.wherePh')}
                        />
                        <button type="submit" className="btn btn-sm">
                          {t('db.sql.filter')}
                        </button>
                      </form>
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => {
                          setInsertValues({});
                          setInsertNulls({});
                          setInsertIncluded({});
                          setInsertModalOpen(true);
                        }}
                      >
                        <Icon name="plus" className="w-3.5 h-3.5" />
                        {t('db.sql.insertRow')}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => exportRes(rowsRes, 'csv', selectedTable)}
                      >
                        CSV
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => exportRes(rowsRes, 'json', selectedTable)}
                      >
                        JSON
                      </button>
                    </div>
                  ) : (
                    <div className="ml-auto flex items-center gap-1.5">
                      <button type="button" className="btn btn-sm" onClick={() => setDesignerMode('alter')}>
                        <Icon name="edit" className="w-3.5 h-3.5" />
                        {t('db.sql.alter')}
                      </button>
                      <button type="button" className="btn btn-sm text-[var(--warn)]" onClick={() => dropOrTruncate(true)}>
                        {t('db.sql.truncate')}
                      </button>
                      <button type="button" className="btn btn-sm text-[var(--err)]" onClick={() => dropOrTruncate(false)}>
                        {t('db.sql.drop')}
                      </button>
                    </div>
                  )}
                </div>

                {/* Content */}
                {tableMode === 'rows' ? (
                  <>
                    <div className="flex-1 overflow-auto scroll">
                      {loadingTable ? (
                        <div className="p-10 text-center text-[12.5px] text-[var(--mut)]">{t('db.sql.loadingData')}</div>
                      ) : !rowsRes || rowsRes.columns.length === 0 ? (
                        <div className="p-10 text-center text-[12.5px] text-[var(--mut)]">{t('common.empty')}</div>
                      ) : (
                        <table className="w-full text-[12px] border-collapse">
                          <thead className="sticky top-0 bg-[var(--s1)] z-10">
                            <tr className="border-b hair text-left text-[var(--mut)]">
                              {rowsRes.columns.map((c) => {
                                const isPK = schema?.primaryKeys.includes(c.name);
                                const activeSort = orderBy === c.name;
                                return (
                                  <th
                                    key={c.name}
                                    onClick={() => {
                                      if (orderBy === c.name) {
                                        setOrderDir((d) => (d === 'asc' ? 'desc' : 'asc'));
                                      } else {
                                        setOrderBy(c.name);
                                        setOrderDir('asc');
                                      }
                                    }}
                                    className="py-2 px-3 mono font-medium whitespace-nowrap cursor-pointer hover:text-[var(--txt)]"
                                  >
                                    {isPK && <span className="text-[var(--warn)] mr-1">🔑</span>}
                                    {c.name}
                                    {activeSort && <span className="ml-1">{orderDir === 'asc' ? '↑' : '↓'}</span>}
                                  </th>
                                );
                              })}
                              {hasPK && <th className="py-2 px-2 w-10"></th>}
                            </tr>
                          </thead>
                          <tbody className="divide-y hair">
                            {rowsRes.rows.length === 0 ? (
                              <tr>
                                <td
                                  colSpan={rowsRes.columns.length + (hasPK ? 1 : 0)}
                                  className="py-10 text-center text-[12.5px] text-[var(--mut)]"
                                >
                                  {t('db.sql.noRows')}
                                </td>
                              </tr>
                            ) : (
                              rowsRes.rows.map((row, ri) => (
                              <tr key={ri} className="row-hover group">
                                {row.map((cell, ci) => {
                                  const isEd = editingCell?.rowIdx === ri && editingCell?.colIdx === ci;
                                  return (
                                    <td
                                      key={ci}
                                      onDoubleClick={() => {
                                        if (!hasPK || cell.isBlob) return;
                                        setEditingCell({
                                          rowIdx: ri,
                                          colIdx: ci,
                                          value: cell.null ? '' : cell.value,
                                          isNull: Boolean(cell.null),
                                        });
                                      }}
                                      className="py-1.5 px-3 mono max-w-[260px] truncate"
                                      title={cell.null ? t('db.sql.nullDblClick') : cell.value}
                                    >
                                      {isEd ? (
                                        <div className="flex items-center gap-1">
                                          <input
                                            autoFocus
                                            className="field mono"
                                            style={{ height: 24, fontSize: 12, minWidth: 96 }}
                                            value={editingCell.isNull ? '' : editingCell.value}
                                            placeholder={editingCell.isNull ? 'NULL' : ''}
                                            onChange={(e) =>
                                              setEditingCell({ ...editingCell, value: e.target.value, isNull: false })
                                            }
                                            onKeyDown={(e) => {
                                              if (e.key === 'Enter') commitCellEdit();
                                              if (e.key === 'Escape') setEditingCell(null);
                                            }}
                                          />
                                          <button
                                            type="button"
                                            className={`btn btn-sm ${editingCell.isNull ? 'btn-secondary' : 'btn-ghost'}`}
                                            style={{ height: 24, padding: '0 5px', fontSize: 11 }}
                                            title={t('db.sql.toggleNull')}
                                            onClick={() =>
                                              setEditingCell({ ...editingCell, isNull: !editingCell.isNull })
                                            }
                                          >
                                            NULL
                                          </button>
                                          <button
                                            type="button"
                                            className="btn btn-primary btn-sm"
                                            style={{ height: 24, padding: '0 6px' }}
                                            onClick={commitCellEdit}
                                          >
                                            {t('db.sql.saveCell')}
                                          </button>
                                        </div>
                                      ) : cell.null ? (
                                        <span className="text-[var(--mut)] italic">NULL</span>
                                      ) : (
                                        cell.value
                                      )}
                                    </td>
                                  );
                                })}
                                {hasPK && (
                                  <td className="py-1 px-2 text-right">
                                    <button
                                      type="button"
                                      onClick={() => deleteRow(ri)}
                                      className="reveal btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                                      title={t('db.sql.deleteRow')}
                                    >
                                      <Icon name="trash" className="w-3 h-3" />
                                    </button>
                                  </td>
                                )}
                                </tr>
                              ))
                            )}
                          </tbody>
                        </table>
                      )}
                    </div>
                    <div className="px-4 py-2 border-t hair flex flex-wrap items-center justify-between gap-2 text-[12px] text-[var(--mut)] shrink-0">
                      <span className="num">
                        {t('db.sql.pageStats', {
                          n: rowsRes?.rows.length ?? 0,
                          total: rowsRes?.totalCount ?? 0,
                          ms: rowsRes?.durationMs ?? 0,
                        })}
                        {hasPK ? t('db.sql.dblClickEdit') : t('db.sql.readOnlyNoPK')}
                      </span>
                      <div className="flex items-center gap-1.5">
                        <select
                          className="field num"
                          style={{ width: 92, height: 26, fontSize: 11.5, padding: '0 6px' }}
                          value={pageSize}
                          onChange={(e) => {
                            const next = Number(e.target.value) || 50;
                            setPageSize(next);
                            setPage(1);
                          }}
                          title={t('db.sql.pageSizeTip')}
                        >
                          {PAGE_SIZE_OPTIONS.map((opt) => (
                            <option key={opt} value={opt}>
                              {t('db.sql.perPage', { n: opt })}
                            </option>
                          ))}
                        </select>
                        <button
                          type="button"
                          className="btn btn-sm"
                          disabled={page <= 1}
                          onClick={() => setPage((p) => Math.max(1, p - 1))}
                        >
                          {t('db.sql.prevPage')}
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
                          {t('db.sql.nextPage')}
                        </button>
                      </div>
                    </div>
                  </>
                ) : (
                  <div className="flex-1 overflow-auto scroll p-4 space-y-4">
                    {schema && (
                      <>
                        <div>
                          <div className="text-[12.5px] font-medium mb-2">{t('db.sql.columnsCount', { count: schema.columns.length })}</div>
                          <div className="panel overflow-x-auto">
                            <table className="w-full text-[12px] border-collapse">
                              <thead>
                                <tr className="border-b hair text-left text-[var(--mut)]">
                                  <th className="py-1.5 px-3">{t('db.sql.colName')}</th>
                                  <th className="py-1.5 px-3">{t('db.sql.colType')}</th>
                                  <th className="py-1.5 px-3">{t('db.sql.colNullable')}</th>
                                  <th className="py-1.5 px-3">{t('db.sql.colKey')}</th>
                                  <th className="py-1.5 px-3">{t('db.sql.colDefault')}</th>
                                  <th className="py-1.5 px-3">{t('db.sql.colComment')}</th>
                                </tr>
                              </thead>
                              <tbody className="divide-y hair">
                                {schema.columns.map((c) => (
                                  <tr key={c.name}>
                                    <td className="py-1.5 px-3 mono font-medium">{c.name}</td>
                                    <td className="py-1.5 px-3 mono text-[var(--mut)]">{c.type}</td>
                                    <td className="py-1.5 px-3">{c.nullable ? 'YES' : 'NO'}</td>
                                    <td className="py-1.5 px-3">
                                      {c.key && <span className="pill pill-acc">{c.key}</span>}
                                    </td>
                                    <td className="py-1.5 px-3 mono text-[var(--mut)]">{c.default ?? 'NULL'}</td>
                                    <td className="py-1.5 px-3 text-[var(--mut)]">{c.comment}</td>
                                  </tr>
                                ))}
                              </tbody>
                            </table>
                          </div>
                        </div>

                        {schema.indexes.length > 0 && (
                          <div>
                            <div className="text-[12.5px] font-medium mb-2">{t('db.sql.indexesCount', { count: schema.indexes.length })}</div>
                            <div className="panel divide-y hair text-[12px]">
                              {schema.indexes.map((ix) => (
                                <div key={ix.name} className="px-3 py-2 flex items-center gap-2">
                                  <span className="mono font-medium">{ix.name}</span>
                                  {ix.primary && <span className="pill pill-warn">PRIMARY</span>}
                                  {!ix.primary && ix.unique && <span className="pill pill-acc">UNIQUE</span>}
                                  <span className="mono text-[var(--mut)] ml-auto">({ix.columns.join(', ')})</span>
                                </div>
                              ))}
                            </div>
                          </div>
                        )}

                        <div>
                          <div className="flex items-center justify-between mb-1.5">
                            <span className="text-[12.5px] font-medium">{t('db.sql.ddl')}</span>
                            <button
                              type="button"
                              className="btn btn-sm"
                              onClick={() => {
                                navigator.clipboard?.writeText(schema.ddl);
                                onToast(t('db.sql.ddlCopied'));
                              }}
                            >
                              <Icon name="copy" className="w-3.5 h-3.5" />
                              {t('db.sql.copyDdl')}
                            </button>
                          </div>
                          <pre className="code p-3.5 m-0 text-[12px] overflow-auto selectable">{schema.ddl}</pre>
                        </div>
                      </>
                    )}
                  </div>
                )}
              </>
            )}
          </div>
        </div>
      )}

      {/* Tab 2: SQL Console */}
      {subTab === 'console' && (
        <div className="space-y-3">
          <div className="panel p-3 space-y-2.5">
            <textarea
              className="code w-full p-3.5 rounded-lg border border-white/[.08] outline-none resize-y text-[13px] leading-relaxed"
              rows={7}
              value={sqlText}
              onChange={(e) => setSqlText(e.target.value)}
              onKeyDown={(e) => {
                if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
                  e.preventDefault();
                  runSQL();
                }
              }}
              placeholder={t('db.sql.consolePh', { mod: MOD })}
            />
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-1.5 text-[11.5px]">
                <span className="text-[var(--mut)]">{t('db.sql.currentDb', { db: selectedDB || t('db.sql.defaultDb') })}</span>
                {selectedTable && (
                  <button
                    type="button"
                    className="chipbtn"
                    onClick={() =>
                      setSqlText(
                        isPG
                          ? `SELECT * FROM "${selectedSchema}"."${selectedTable}" LIMIT 50;`
                          : `SELECT * FROM \`${selectedTable}\` LIMIT 50;`,
                      )
                    }
                  >
                    {t('db.sql.top50')}
                  </button>
                )}
              </div>
              <div className="flex items-center gap-2">
                {consoleRes && consoleRes.columns.length > 0 && (
                  <>
                    <button type="button" className="btn btn-sm" onClick={() => exportRes(consoleRes, 'csv', 'query')}>
                      {t('db.sql.exportCsv')}
                    </button>
                    <button type="button" className="btn btn-sm" onClick={() => exportRes(consoleRes, 'json', 'query')}>
                      {t('db.sql.exportJson')}
                    </button>
                  </>
                )}
                <button type="button" className="btn btn-primary btn-sm" disabled={runningSQL} onClick={runSQL}>
                  <Icon name="play" className="w-3.5 h-3.5" />
                  {runningSQL ? t('db.sql.running') : t('db.sql.run', { mod: MOD })}
                </button>
              </div>
            </div>
          </div>

          {consoleRes && (
            <div className="panel overflow-hidden">
              <div className="px-4 py-2 border-b hair text-[12px] text-[var(--mut)] flex items-center justify-between">
                <span>
                  {consoleRes.message || t('db.sql.returnedRows', { n: consoleRes.rows.length })}
                  {consoleRes.truncated ? t('db.sql.truncated500') : ''}
                </span>
                <span className="num">{t('db.sql.elapsed', { ms: consoleRes.durationMs })}</span>
              </div>
              {consoleRes.columns.length > 0 && (
                <div className="overflow-auto max-h-[380px] scroll">
                  <table className="w-full text-[12px] border-collapse">
                    <thead className="sticky top-0 bg-[var(--s1)]">
                      <tr className="border-b hair text-left text-[var(--mut)]">
                        {consoleRes.columns.map((c, idx) => (
                          <th key={idx} className="py-2 px-3 mono whitespace-nowrap">
                            {c.name}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody className="divide-y hair">
                      {consoleRes.rows.map((row, ri) => (
                        <tr key={ri} className="row-hover">
                          {row.map((cell, ci) => (
                            <td key={ci} className="py-1.5 px-3 mono max-w-[300px] truncate" title={cell.value}>
                              {cell.null ? <span className="text-[var(--mut)] italic">NULL</span> : cell.value}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          )}
        </div>
      )}

      {/* Tab 3: Overview & Active Processes */}
      {subTab === 'overview' && overview && (
        <div className="space-y-4">
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div className="panel p-3.5">
              <div className="text-[11.5px] text-[var(--mut)]">{t('db.sql.version')}</div>
              <div className="mono text-[14px] font-semibold mt-1 truncate">{overview.version || '-'}</div>
            </div>
            <div className="panel p-3.5">
              <div className="text-[11.5px] text-[var(--mut)]">{t('db.sql.uptime')}</div>
              <div className="text-[14px] font-semibold mt-1 num">{formatUptime(overview.uptimeSec)}</div>
            </div>
            <div className="panel p-3.5">
              <div className="text-[11.5px] text-[var(--mut)]">{t('db.sql.connsMax')}</div>
              <div className="text-[14px] font-semibold mt-1 num">
                {overview.connections} / {overview.maxConns || '-'}
              </div>
            </div>
            <div className="panel p-3.5">
              <div className="text-[11.5px] text-[var(--mut)]">{t('db.sql.dbCount')}</div>
              <div className="text-[14px] font-semibold mt-1 num">{overview.databases.length}</div>
            </div>
          </div>

          <div className="panel overflow-hidden">
            <div className="px-4 py-2.5 border-b hair text-[13px] font-medium">
              {t('db.sql.sessions', { count: overview.processes.length })}
            </div>
            <div className="overflow-auto max-h-[340px] scroll">
              <table className="w-full text-[12px] border-collapse">
                <thead>
                  <tr className="border-b hair text-left text-[var(--mut)]">
                    <th className="py-2 px-3">ID</th>
                    <th className="py-2 px-3">{t('db.sql.procUser')}</th>
                    <th className="py-2 px-3">{t('db.sql.procDb')}</th>
                    <th className="py-2 px-3">{t('common.status')}</th>
                    <th className="py-2 px-3">{t('db.sql.procTime')}</th>
                    <th className="py-2 px-3">{t('db.sql.procStmt')}</th>
                    <th className="py-2 px-3 w-16"></th>
                  </tr>
                </thead>
                <tbody className="divide-y hair">
                  {overview.processes.map((p) => (
                    <tr key={p.id} className="row-hover group">
                      <td className="py-1.5 px-3 mono num">{p.id}</td>
                      <td className="py-1.5 px-3 mono">{p.user}</td>
                      <td className="py-1.5 px-3 mono">{p.db || '-'}</td>
                      <td className="py-1.5 px-3">{p.command || p.state}</td>
                      <td className="py-1.5 px-3 num">{p.timeSec}s</td>
                      <td className="py-1.5 px-3 mono max-w-[300px] truncate" title={p.info}>
                        {p.info || '-'}
                      </td>
                      <td className="py-1.5 px-3 text-right">
                        <button
                          type="button"
                          className="reveal btn btn-ghost btn-sm text-[var(--err)]"
                          onClick={async () => {
                            try {
                              if (isPG) await api.pgKillProcess(conn.id, p.id);
                              else await api.mysqlKillProcess(conn.id, p.id);
                              onToast(t('db.sql.killed', { id: p.id }));
                              loadOverview();
                            } catch (e: any) {
                              onToast(t('db.sql.killFailed', { err: errorText(e) }), 'error');
                            }
                          }}
                        >
                          {t('db.sql.kill')}
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {/* Insert Row Modal */}
      {insertModalOpen && schema && (
        <div
          className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setInsertModalOpen(false);
          }}
        >
          <div className="sheet pop-in w-full max-w-[520px] max-h-[82vh] flex flex-col overflow-hidden">
            <div className="px-5 py-4 border-b hair flex items-center justify-between">
              <h3 className="text-[15px] font-semibold m-0">{t('db.sql.insertTitle', { table: selectedTable })}</h3>
              <button type="button" className="btn btn-ghost btn-sm btn-icon" onClick={() => setInsertModalOpen(false)}>
                <Icon name="x" className="w-4 h-4" />
              </button>
            </div>
            <div className="p-5 overflow-auto scroll space-y-3">
              {schema.columns.map((c) => {
                const isNull = Boolean(insertNulls[c.name]);
                const included = Boolean(insertIncluded[c.name]);
                return (
                <div key={c.name}>
                  <div className="flex items-center justify-between gap-2 mb-1">
                    <label className="block text-[12px]">
                      <span className="mono font-medium">{c.name}</span>
                      <span className="text-[var(--mut)] ml-1.5 mono text-[11px]">{c.type}</span>
                      {c.extra && <span className="text-[var(--acc)] ml-1.5 text-[11px]">({c.extra})</span>}
                    </label>
                    <div className="flex items-center gap-2 text-[11px] text-[var(--mut)]">
                      {c.nullable && (
                        <label className="flex items-center gap-1 cursor-pointer">
                          <input
                            type="checkbox"
                            checked={isNull}
                            onChange={(e) => {
                              const checked = e.target.checked;
                              setInsertNulls((p) => ({ ...p, [c.name]: checked }));
                              setInsertIncluded((p) => ({ ...p, [c.name]: checked || (insertValues[c.name] ?? '') !== '' }));
                            }}
                          />
                          NULL
                        </label>
                      )}
                      {!isNull && (
                        <button
                          type="button"
                          className={`hover:underline cursor-pointer ${included && (insertValues[c.name] ?? '') === '' ? 'text-[var(--acc)]' : ''}`}
                          title={t('db.sql.emptyStrTip')}
                          onClick={() => {
                            setInsertValues((p) => ({ ...p, [c.name]: '' }));
                            setInsertNulls((p) => ({ ...p, [c.name]: false }));
                            setInsertIncluded((p) => ({ ...p, [c.name]: true }));
                          }}
                        >
                          {t('db.sql.emptyStr')}
                        </button>
                      )}
                      {included && (
                        <button
                          type="button"
                          className="hover:underline cursor-pointer"
                          title={t('db.sql.skipTip')}
                          onClick={() => {
                            setInsertValues((p) => {
                              const next = { ...p };
                              delete next[c.name];
                              return next;
                            });
                            setInsertNulls((p) => ({ ...p, [c.name]: false }));
                            setInsertIncluded((p) => ({ ...p, [c.name]: false }));
                          }}
                        >
                          {t('db.sql.useDefault')}
                        </button>
                      )}
                    </div>
                  </div>
                  <input
                    className="field mono"
                    disabled={isNull}
                    value={isNull ? '' : (insertValues[c.name] ?? '')}
                    onChange={(e) => {
                      const val = e.target.value;
                      setInsertValues((p) => ({ ...p, [c.name]: val }));
                      setInsertNulls((p) => ({ ...p, [c.name]: false }));
                      setInsertIncluded((p) => ({ ...p, [c.name]: true }));
                    }}
                    placeholder={
                      isNull
                        ? 'NULL'
                        : included && (insertValues[c.name] ?? '') === ''
                          ? t('db.sql.phEmptyStr')
                          : c.default
                            ? t('db.sql.phDefault', { value: c.default })
                            : c.nullable
                              ? t('db.sql.phNullable')
                              : t('db.sql.phRequired')
                    }
                  />
                </div>
                );
              })}
            </div>
            <div className="px-5 py-3 border-t hair flex justify-end gap-2">
              <button type="button" className="btn btn-sm" onClick={() => setInsertModalOpen(false)}>
                {t('common.cancel')}
              </button>
              <button type="button" className="btn btn-primary btn-sm" onClick={submitInsertRow}>
                {t('db.sql.insert')}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Visual Create/Alter Table Designer */}
      {designerMode && (
        <TableSchemaDesigner
          engine={isPG ? 'postgres' : 'mysql'}
          connId={conn.id}
          dbName={selectedDB}
          schemaName={selectedSchema}
          existing={designerMode === 'alter' ? schema : null}
          onClose={() => setDesignerMode(null)}
          onExecuted={async (tblName) => {
            setDesignerMode(null);
            const tbls = isPG
              ? await api.pgListTables(conn.id, selectedDB, selectedSchema)
              : await api.mysqlListTables(conn.id, selectedDB);
            setTables(tbls);
            setSelectedTable(tblName);
            loadTableData(tblName);
          }}
          onToast={onToast}
        />
      )}
    </div>
  );
};
