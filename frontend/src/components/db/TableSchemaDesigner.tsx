import React, { useEffect, useState } from 'react';
import { api } from '../../api/backend';
import type { DDLColumnSpec, DDLIndexSpec, DDLTableSpec, TableSchema } from '../../types';
import { Icon } from '../Icons';

const MYSQL_TYPES = [
  'BIGINT UNSIGNED',
  'BIGINT',
  'INT',
  'TINYINT',
  'VARCHAR(64)',
  'VARCHAR(255)',
  'TEXT',
  'LONGTEXT',
  'DECIMAL(12,2)',
  'DOUBLE',
  'BOOLEAN',
  'JSON',
  'DATETIME',
  'TIMESTAMP',
  'DATE',
];

const PG_TYPES = [
  'BIGINT',
  'INTEGER',
  'SMALLINT',
  'VARCHAR(64)',
  'VARCHAR(255)',
  'TEXT',
  'NUMERIC(12,2)',
  'DOUBLE PRECISION',
  'BOOLEAN',
  'JSONB',
  'TIMESTAMPTZ',
  'TIMESTAMP',
  'DATE',
  'UUID',
];

interface Props {
  engine: 'mysql' | 'postgres';
  connId: string;
  dbName: string;
  schemaName?: string;
  existing?: TableSchema | null;
  onClose: () => void;
  onExecuted: (tableName: string) => void;
  onToast: (msg: string) => void;
}

export const TableSchemaDesigner: React.FC<Props> = ({
  engine,
  connId,
  dbName,
  schemaName,
  existing,
  onClose,
  onExecuted,
  onToast,
}) => {
  const isAlter = Boolean(existing);
  const [tableName, setTableName] = useState(existing?.table || '');
  const [comment, setComment] = useState('');
  const [columns, setColumns] = useState<DDLColumnSpec[]>(() => {
    if (existing) {
      return existing.columns.map((c) => ({
        originalName: c.name,
        name: c.name,
        type: c.type,
        nullable: c.nullable,
        primaryKey: c.key === 'PRI' || existing.primaryKeys.includes(c.name),
        autoIncrement: c.extra.toLowerCase().includes('auto_increment') || c.extra === 'serial',
        default: c.default,
        comment: c.comment,
      }));
    }
    return [
      {
        name: 'id',
        type: engine === 'mysql' ? 'BIGINT UNSIGNED' : 'BIGINT',
        nullable: false,
        primaryKey: true,
        autoIncrement: true,
        default: null,
        comment: '主键ID',
      },
      {
        name: 'name',
        type: 'VARCHAR(128)',
        nullable: false,
        primaryKey: false,
        autoIncrement: false,
        default: null,
        comment: '',
      },
      {
        name: 'created_at',
        type: engine === 'mysql' ? 'DATETIME' : 'TIMESTAMPTZ',
        nullable: false,
        primaryKey: false,
        autoIncrement: false,
        default: 'CURRENT_TIMESTAMP',
        comment: '创建时间',
      },
    ];
  });
  const [indexes, setIndexes] = useState<DDLIndexSpec[]>(() => {
    if (!existing) return [];
    return existing.indexes
      .filter((i) => !i.primary)
      .map((i) => ({ originalName: i.name, name: i.name, unique: i.unique, columns: [...i.columns] }));
  });
  const [indexColsDraft, setIndexColsDraft] = useState<Record<number, string>>({});
  const [previewSQL, setPreviewSQL] = useState('');
  const [previewErr, setPreviewErr] = useState('');
  const [running, setRunning] = useState(false);

  const buildSpec = (): DDLTableSpec => {
    const diffColumns = columns.map((c) => {
      if (!isAlter || !existing || !c.originalName || c.drop) {
        return { ...c, unchanged: false, dropDefault: false };
      }
      const orig = existing.columns.find((o) => o.name === c.originalName);
      if (!orig) return { ...c, unchanged: false, dropDefault: false };
      const sameDefault = (c.default ?? null) === (orig.default ?? null);
      const unchanged =
        c.name === orig.name &&
        c.type === orig.type &&
        c.nullable === orig.nullable &&
        sameDefault &&
        (c.comment || '') === (orig.comment || '');
      const dropDefault = orig.default != null && c.default == null;
      return { ...c, unchanged, dropDefault };
    });

    const diffIndexes = indexes.map((ix) => {
      if (!isAlter || !existing || !ix.originalName || ix.drop) {
        return { ...ix, unchanged: false };
      }
      const orig = existing.indexes.find((o) => !o.primary && o.name === ix.originalName);
      if (!orig) return { ...ix, unchanged: false };
      const unchanged =
        ix.name === orig.name &&
        ix.unique === orig.unique &&
        ix.columns.join('\u0000') === orig.columns.join('\u0000');
      return { ...ix, unchanged };
    });

    return {
      database: dbName,
      schema: schemaName || 'public',
      table: tableName.trim(),
      comment,
      columns: diffColumns,
      indexes: diffIndexes,
    };
  };

  useEffect(() => {
    let active = true;
    const timer = window.setTimeout(async () => {
      if (!tableName.trim()) {
        setPreviewSQL('');
        setPreviewErr('请填写表名');
        return;
      }
      try {
        const spec = buildSpec();
        const sql =
          engine === 'mysql'
            ? await api.previewMySQLDDL(spec, isAlter)
            : await api.previewPGDDL(spec, isAlter);
        if (active) {
          setPreviewSQL(sql);
          setPreviewErr('');
        }
      } catch (e: any) {
        if (active) {
          setPreviewSQL('');
          setPreviewErr(String(e?.message || e));
        }
      }
    }, 180);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [tableName, comment, columns, indexes, engine, isAlter, dbName, schemaName]);

  const updateCol = (idx: number, patch: Partial<DDLColumnSpec>) => {
    setColumns((prev) => prev.map((c, i) => (i === idx ? { ...c, ...patch } : c)));
  };

  const addCol = () => {
    setColumns((prev) => [
      ...prev,
      {
        name: '',
        type: 'VARCHAR(128)',
        nullable: true,
        primaryKey: false,
        autoIncrement: false,
        default: null,
        comment: '',
      },
    ]);
  };

  const removeOrDropCol = (idx: number) => {
    setColumns((prev) => {
      const target = prev[idx];
      if (isAlter && target.originalName) {
        return prev.map((c, i) => (i === idx ? { ...c, drop: !c.drop } : c));
      }
      return prev.filter((_, i) => i !== idx);
    });
  };

  const addIndex = () => {
    const firstCol = columns.find((c) => !c.drop && c.name)?.name || '';
    setIndexes((prev) => [...prev, { name: '', unique: false, columns: firstCol ? [firstCol] : [] }]);
  };

  const executeDDL = async () => {
    if (!previewSQL) return;
    setRunning(true);
    try {
      if (engine === 'mysql') {
        await api.mysqlExecSQL(connId, dbName, previewSQL, 100);
      } else {
        await api.pgExecSQL(connId, dbName, previewSQL, 100);
      }
      onToast(isAlter ? `表 ${tableName} 结构修改成功` : `表 ${tableName} 创建成功`);
      onExecuted(tableName.trim());
    } catch (e: any) {
      onToast(`执行 DDL 失败：${e?.message || e}`);
    } finally {
      setRunning(false);
    }
  };

  const typeHints = engine === 'mysql' ? MYSQL_TYPES : PG_TYPES;

  return (
    <div
      className="fixed inset-0 z-50 overlay flex items-center justify-center p-4"
      onClick={(e) => {
        if (e.target === e.currentTarget && !running) onClose();
      }}
    >
      <div className="sheet pop-in w-full max-w-[960px] max-h-[90vh] flex flex-col overflow-hidden">
        <div className="px-6 py-4 border-b hair flex items-center justify-between gap-3 shrink-0">
          <div>
            <h3 className="text-[16px] font-semibold m-0">
              {isAlter ? `修改表结构 · ${existing?.table}` : `新建数据表 · ${dbName}`}
            </h3>
            <p className="text-[12px] text-[var(--mut)] m-0 mt-0.5">
              可视化编辑字段与索引，下方实时生成可执行 SQL
            </p>
          </div>
          <button type="button" onClick={onClose} className="btn btn-ghost btn-sm btn-icon">
            <Icon name="x" className="w-4 h-4" />
          </button>
        </div>

        <div className="flex-1 overflow-auto p-6 space-y-5 scroll">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-[12px] text-[var(--mut)] mb-1">表名</label>
              <input
                className="field mono"
                value={tableName}
                disabled={isAlter}
                onChange={(e) => setTableName(e.target.value)}
                placeholder="例如 users"
              />
            </div>
            <div>
              <label className="block text-[12px] text-[var(--mut)] mb-1">表备注（可选）</label>
              <input
                className="field"
                value={comment}
                onChange={(e) => setComment(e.target.value)}
                placeholder="用途说明"
              />
            </div>
          </div>

          {/* Columns */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-[13px] font-medium">字段定义</span>
              <button type="button" onClick={addCol} className="btn btn-sm">
                <Icon name="plus" className="w-3.5 h-3.5" />
                添加字段
              </button>
            </div>
            <div className="panel overflow-x-auto">
              <table className="w-full text-[12px] border-collapse">
                <thead>
                  <tr className="border-b hair text-[var(--mut)] text-left">
                    <th className="py-2 px-2.5">字段名</th>
                    <th className="py-2 px-2.5">类型</th>
                    <th className="py-2 px-2 text-center">可空</th>
                    {!isAlter && <th className="py-2 px-2 text-center">主键</th>}
                    {!isAlter && <th className="py-2 px-2 text-center">自增</th>}
                    <th className="py-2 px-2.5">默认值</th>
                    <th className="py-2 px-2.5">备注</th>
                    <th className="py-2 px-2 w-10"></th>
                  </tr>
                </thead>
                <tbody>
                  {columns.map((c, idx) => (
                    <tr
                      key={idx}
                      className={`border-b hair last:border-0 ${c.drop ? 'opacity-45 line-through' : ''}`}
                    >
                      <td className="p-1.5">
                        <input
                          className="field mono"
                          style={{ height: 28, fontSize: 12 }}
                          value={c.name}
                          disabled={c.drop}
                          onChange={(e) => updateCol(idx, { name: e.target.value })}
                          placeholder="column_name"
                        />
                      </td>
                      <td className="p-1.5">
                        <input
                          list={`ddl-types-${engine}`}
                          className="field mono"
                          style={{ height: 28, fontSize: 12, minWidth: 135 }}
                          value={c.type}
                          disabled={c.drop}
                          onChange={(e) => updateCol(idx, { type: e.target.value })}
                        />
                      </td>
                      <td className="p-1.5 text-center">
                        <input
                          type="checkbox"
                          checked={c.nullable}
                          disabled={c.drop || c.primaryKey}
                          onChange={(e) => updateCol(idx, { nullable: e.target.checked })}
                        />
                      </td>
                      {!isAlter && (
                        <td className="p-1.5 text-center">
                          <input
                            type="checkbox"
                            checked={c.primaryKey}
                            onChange={(e) =>
                              updateCol(idx, {
                                primaryKey: e.target.checked,
                                nullable: e.target.checked ? false : c.nullable,
                              })
                            }
                          />
                        </td>
                      )}
                      {!isAlter && (
                        <td className="p-1.5 text-center">
                          <input
                            type="checkbox"
                            checked={c.autoIncrement}
                            onChange={(e) => updateCol(idx, { autoIncrement: e.target.checked })}
                          />
                        </td>
                      )}
                      <td className="p-1.5">
                        <input
                          className="field mono"
                          style={{ height: 28, fontSize: 12, minWidth: 100 }}
                          value={c.default ?? ''}
                          disabled={c.drop || c.autoIncrement}
                          onChange={(e) =>
                            updateCol(idx, { default: e.target.value === '' ? null : e.target.value })
                          }
                          placeholder="NULL"
                        />
                      </td>
                      <td className="p-1.5">
                        <input
                          className="field"
                          style={{ height: 28, fontSize: 12, minWidth: 90 }}
                          value={c.comment}
                          disabled={c.drop}
                          onChange={(e) => updateCol(idx, { comment: e.target.value })}
                        />
                      </td>
                      <td className="p-1.5 text-center">
                        <button
                          type="button"
                          onClick={() => removeOrDropCol(idx)}
                          className="btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                          title={c.drop ? '恢复保留' : '删除字段'}
                        >
                          <Icon name={c.drop ? 'undo' : 'trash'} className="w-3.5 h-3.5" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <datalist id={`ddl-types-${engine}`}>
                {typeHints.map((t) => (
                  <option key={t} value={t} />
                ))}
              </datalist>
            </div>
          </div>

          {/* Indexes */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-[13px] font-medium">索引</span>
              <button type="button" onClick={addIndex} className="btn btn-sm">
                <Icon name="plus" className="w-3.5 h-3.5" />
                添加索引
              </button>
            </div>
            {indexes.length > 0 && (
              <div className="panel divide-y hair">
                {indexes.map((idxItem, i) => (
                  <div
                    key={i}
                    className={`p-2.5 flex flex-wrap items-center gap-2 ${
                      idxItem.drop ? 'opacity-45 line-through' : ''
                    }`}
                  >
                    <input
                      className="field mono flex-1 min-w-[140px]"
                      style={{ height: 28, fontSize: 12 }}
                      value={idxItem.name}
                      disabled={idxItem.drop}
                      onChange={(e) =>
                        setIndexes((p) => p.map((x, k) => (k === i ? { ...x, name: e.target.value } : x)))
                      }
                      placeholder="索引名（留空自动生成）"
                    />
                    <input
                      className="field mono flex-1 min-w-[160px]"
                      style={{ height: 28, fontSize: 12 }}
                      value={indexColsDraft[i] ?? idxItem.columns.join(', ')}
                      disabled={idxItem.drop}
                      onChange={(e) => {
                        const raw = e.target.value;
                        setIndexColsDraft((d) => ({ ...d, [i]: raw }));
                        setIndexes((p) =>
                          p.map((x, k) =>
                            k === i
                              ? {
                                  ...x,
                                  columns: raw
                                    .split(',')
                                    .map((s) => s.trim())
                                    .filter(Boolean),
                                }
                              : x,
                          ),
                        );
                      }}
                      onBlur={() =>
                        setIndexColsDraft((d) => {
                          if (!(i in d)) return d;
                          const next = { ...d };
                          delete next[i];
                          return next;
                        })
                      }
                      placeholder="字段名，多列用逗号分隔"
                    />
                    <label className="flex items-center gap-1 text-[12px] text-[var(--mut)]">
                      <input
                        type="checkbox"
                        checked={idxItem.unique}
                        disabled={idxItem.drop}
                        onChange={(e) =>
                          setIndexes((p) => p.map((x, k) => (k === i ? { ...x, unique: e.target.checked } : x)))
                        }
                      />
                      唯一
                    </label>
                    <button
                      type="button"
                      className="btn btn-ghost btn-sm btn-icon text-[var(--err)]"
                      onClick={() => {
                        setIndexColsDraft({});
                        setIndexes((p) =>
                          isAlter && idxItem.originalName
                            ? p.map((x, k) => (k === i ? { ...x, drop: !x.drop } : x))
                            : p.filter((_, k) => k !== i),
                        );
                      }}
                    >
                      <Icon name={idxItem.drop ? 'undo' : 'trash'} className="w-3.5 h-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Live DDL Preview */}
          <div className="space-y-1.5">
            <div className="text-[12.5px] font-medium text-[var(--mut)]">实时 SQL 预览</div>
            {previewErr ? (
              <div className="text-[12px] text-[var(--warn)] bg-[var(--warn)]/10 border border-[var(--warn)]/25 rounded-lg px-3 py-2">
                {previewErr}
              </div>
            ) : (
              <pre className="code p-3.5 m-0 text-[12px] overflow-auto max-h-[180px] selectable">
                {previewSQL || '-- 请编辑字段以生成 DDL'}
              </pre>
            )}
          </div>
        </div>

        <div className="px-6 py-3.5 border-t hair flex items-center justify-end gap-2 shrink-0">
          <button type="button" className="btn btn-sm" onClick={onClose} disabled={running}>
            取消
          </button>
          <button
            type="button"
            className="btn btn-primary btn-sm"
            disabled={running || !previewSQL}
            onClick={executeDDL}
          >
            {running ? '执行中…' : isAlter ? '执行结构修改' : '执行建表 SQL'}
          </button>
        </div>
      </div>
    </div>
  );
};
