import React, { useEffect, useMemo, useState } from 'react';
import { api } from '../api/backend';
import type { HostGroup, HostMeta, SSHImportCandidate, SSHImportResult, SSHImportScan, SSHKeyMeta, ToastLevel } from '../types';
import { Icon } from './Icons';
import { ModalShell } from './Modals';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

type Toast = (msg: string, level?: ToastLevel) => void;

// ==================== KEY LIBRARY ====================

export const SSHKeysModal: React.FC<{ hosts: HostMeta[]; onClose: () => void; onToast: Toast }> = ({ hosts, onClose, onToast }) => {
  const { t } = useI18n();
  const [keys, setKeys] = useState<SSHKeyMeta[]>([]);
  const [loading, setLoading] = useState(true);
  const [form, setForm] = useState<{ mode: 'add' | 'rotate'; id?: string; name: string; pem: string; pass: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [renaming, setRenaming] = useState<{ id: string; name: string } | null>(null);
  const [confirmDel, setConfirmDel] = useState('');

  const load = async () => {
    setLoading(true);
    try {
      setKeys((await api.listSSHKeys()) || []);
    } catch (e: any) {
      onToast(errorText(e), 'error');
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    void load();
  }, []);

  const hostName = (id: string) => hosts.find((h) => h.id === id)?.name || id;

  const submit = async () => {
    if (!form) return;
    setBusy(true);
    setErr('');
    try {
      if (form.mode === 'add') {
        await api.addSSHKey(form.name, form.pem, form.pass);
        onToast(t('keys.added'));
      } else if (form.id) {
        await api.rotateSSHKey(form.id, form.pem, form.pass);
        onToast(t('keys.rotated'));
      }
      setForm(null);
      await load();
    } catch (e: any) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  const saveRename = async () => {
    if (!renaming) return;
    const { id, name } = renaming;
    setRenaming(null);
    if (!name.trim()) return;
    try {
      await api.renameSSHKey(id, name);
      await load();
    } catch (e: any) {
      onToast(errorText(e), 'error');
    }
  };

  const remove = async (k: SSHKeyMeta) => {
    setConfirmDel('');
    try {
      await api.deleteSSHKey(k.id);
      onToast(t('keys.deleted', { name: k.name }));
      await load();
    } catch (e: any) {
      onToast(errorText(e), 'error');
    }
  };

  return (
    <ModalShell title={t('keys.title')} sub={t('keys.sub')} wide onClose={onClose}>
      <div className="flex justify-end">
        <button className="btn btn-primary btn-sm" onClick={() => setForm({ mode: 'add', name: '', pem: '', pass: '' })}>
          <Icon name="plus" className="w-3.5 h-3.5" />
          <span>{t('keys.add')}</span>
        </button>
      </div>

      {form && (
        <div className="rounded-[14px] border hair p-4 space-y-2.5">
          <div className="text-[13px] font-medium">
            {form.mode === 'add' ? t('keys.add') : t('keys.rotateTitle', { name: form.name })}
          </div>
          {form.mode === 'add' && (
            <input className="field" placeholder={t('keys.namePh')} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          )}
          <textarea
            className="code"
            rows={4}
            spellCheck={false}
            placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
            value={form.pem}
            onChange={(e) => setForm({ ...form, pem: e.target.value })}
          />
          <input type="password" className="field" placeholder={t('modals.host.passphrasePh')} value={form.pass} onChange={(e) => setForm({ ...form, pass: e.target.value })} />
          {form.mode === 'rotate' && <div className="text-[12px] text-[var(--mut)]">{t('keys.rotateHint')}</div>}
          {err && <div className="bn-err rounded-[10px] px-3 py-2 text-[12.5px]">{err}</div>}
          <div className="flex justify-end gap-2">
            <button className="btn btn-ghost btn-sm" onClick={() => setForm(null)}>
              {t('common.cancel')}
            </button>
            <button className="btn btn-primary btn-sm" disabled={busy || !form.pem.trim()} onClick={submit}>
              {t('common.save')}
            </button>
          </div>
        </div>
      )}

      <div className="rounded-[14px] border hair divide">
        {loading ? (
          <div className="p-6 text-center text-[13px] text-[var(--mut)]">{t('common.loading')}</div>
        ) : keys.length === 0 ? (
          <div className="p-6 text-center text-[13px] text-[var(--mut)]">{t('keys.empty')}</div>
        ) : (
          keys.map((k) => (
            <div key={k.id} className="px-4 py-3 flex items-start gap-3">
              <Icon name="key" className="w-4 h-4 mt-0.5 text-[var(--mut)] shrink-0" />
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2">
                  {renaming?.id === k.id ? (
                    <input
                      className="field"
                      style={{ height: 28 }}
                      autoFocus
                      value={renaming.name}
                      onChange={(e) => setRenaming({ id: k.id, name: e.target.value })}
                      onBlur={saveRename}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter') saveRename();
                        if (e.key === 'Escape') {
                          e.stopPropagation();
                          setRenaming(null);
                        }
                      }}
                    />
                  ) : (
                    <span className="text-[13.5px] font-medium truncate">{k.name}</span>
                  )}
                  {k.encrypted && <span className="pill">{t('keys.hasPassphrase')}</span>}
                </div>
                <div className="mono text-[11.5px] text-[var(--mut)] truncate selectable">{k.fingerprint}</div>
                <div className="text-[12px] text-[var(--mut)] mt-1">
                  {k.hostIds.length === 0
                    ? t('keys.unused')
                    : t('keys.usedBy', { n: k.hostIds.length, hosts: k.hostIds.slice(0, 4).map(hostName).join(', ') })}
                </div>
              </div>
              <div className="flex items-center gap-1 shrink-0">
                <button
                  className="btn btn-ghost btn-sm btn-icon"
                  title={t('keys.copyPub')}
                  onClick={() => navigator.clipboard.writeText(k.publicKey).then(() => onToast(t('keys.pubCopied')))}
                >
                  <Icon name="copy" className="w-3.5 h-3.5" />
                </button>
                <button className="btn btn-ghost btn-sm btn-icon" title={t('files.rename')} onClick={() => setRenaming({ id: k.id, name: k.name })}>
                  <Icon name="edit" className="w-3.5 h-3.5" />
                </button>
                <button className="btn btn-ghost btn-sm" title={t('keys.rotate')} onClick={() => setForm({ mode: 'rotate', id: k.id, name: k.name, pem: '', pass: '' })}>
                  <Icon name="refresh" className="w-3.5 h-3.5" />
                  <span>{t('keys.rotate')}</span>
                </button>
                {confirmDel === k.id ? (
                  <>
                    <button className="btn btn-ghost btn-sm" onClick={() => setConfirmDel('')}>
                      {t('common.cancel')}
                    </button>
                    <button className="btn btn-danger btn-sm" onClick={() => remove(k)}>
                      {t('keys.confirmDelete')}
                    </button>
                  </>
                ) : (
                  <button
                    className="btn btn-danger btn-sm btn-icon"
                    disabled={k.hostIds.length > 0}
                    title={k.hostIds.length > 0 ? t('keys.inUse') : t('common.delete')}
                    onClick={() => setConfirmDel(k.id)}
                  >
                    <Icon name="trash" className="w-3.5 h-3.5" />
                  </button>
                )}
              </div>
            </div>
          ))
        )}
      </div>
    </ModalShell>
  );
};

// ==================== IMPORT ~/.ssh/config ====================

export const ImportSSHConfigModal: React.FC<{
  hostGroups: HostGroup[];
  onClose: () => void;
  onImported: () => void;
  onToast: Toast;
}> = ({ hostGroups, onClose, onImported, onToast }) => {
  const { t } = useI18n();
  const [scan, setScan] = useState<SSHImportScan | null>(null);
  const [rows, setRows] = useState<(SSHImportCandidate & { checked: boolean })[]>([]);
  const [pass, setPass] = useState<Record<string, string>>({});
  const [groupId, setGroupId] = useState('');
  const [filter, setFilter] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<SSHImportResult | null>(null);

  useEffect(() => {
    api
      .scanSSHConfig()
      .then((s) => {
        setScan(s);
        setRows(s.candidates.map((c) => ({ ...c, checked: !c.exists })));
      })
      .catch((e) => onToast(errorText(e), 'error'));
  }, []);

  const visible = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return rows.filter((r) => !q || `${r.alias} ${r.hostName} ${r.user}`.toLowerCase().includes(q));
  }, [rows, filter]);

  const encryptedPaths = useMemo(
    () => [...new Set(rows.filter((r) => r.checked && r.keyStatus === 'encrypted' && r.keyPath).map((r) => r.keyPath!))],
    [rows],
  );
  const checkedCount = rows.filter((r) => r.checked).length;

  const setRow = (alias: string, patch: Partial<SSHImportCandidate & { checked: boolean }>) =>
    setRows((prev) => prev.map((r) => (r.alias === alias ? { ...r, ...patch } : r)));

  const toggleAllVisible = (on: boolean) => {
    const keys = new Set(visible.map((r) => r.alias));
    setRows((prev) => prev.map((r) => (keys.has(r.alias) ? { ...r, checked: on } : r)));
  };

  const doImport = async () => {
    setBusy(true);
    try {
      const res = await api.importSSHHosts({
        items: rows.filter((r) => r.checked).map((r) => ({ alias: r.alias, importAlias: r.importAlias })),
        passphrases: pass,
        groupId: groupId || undefined,
      });
      setResult(res);
      onImported();
    } catch (e: any) {
      onToast(errorText(e), 'error');
    } finally {
      setBusy(false);
    }
  };

  const keyLabel = (r: SSHImportCandidate) => {
    switch (r.keyStatus) {
      case 'ok':
        return <span className="pill pill-ok">{t('keys.import.keyOk')}</span>;
      case 'inlibrary':
        return <span className="pill pill-ok">{t('keys.import.keyInLibrary')}</span>;
      case 'encrypted':
        return <span className="pill pill-warn">{t('keys.import.keyEncrypted')}</span>;
      case 'missing':
        return <span className="pill pill-err">{t('keys.import.keyMissing')}</span>;
      default:
        return <span className="pill">{t('keys.import.keyNone')}</span>;
    }
  };

  if (result) {
    return (
      <ModalShell
        title={t('keys.import.doneTitle')}
        onClose={onClose}
        footer={
          <button className="btn btn-primary" onClick={onClose}>
            {t('common.close')}
          </button>
        }
      >
        <div className="text-[13.5px]">{t('keys.import.doneSummary', { n: result.imported, added: result.keysAdded, reused: result.keysReused })}</div>
        {result.needSecret.length > 0 && (
          <div className="bn-warn rounded-xl px-3 py-2 text-[12.5px]">{t('keys.import.needSecret', { hosts: result.needSecret.join(', ') })}</div>
        )}
        {result.warnings.length > 0 && (
          <div className="code p-3 text-[12px] whitespace-pre-wrap max-h-[180px] overflow-auto">{result.warnings.join('\n')}</div>
        )}
        <div className="text-[12px] text-[var(--mut)]">{t('keys.import.afterHint')}</div>
      </ModalShell>
    );
  }

  return (
    <ModalShell
      title={t('keys.import.title')}
      sub={scan ? scan.configPath : t('common.loading')}
      wide
      closeOnBackdrop={false}
      onClose={onClose}
      footer={
        <>
          <button className="btn btn-ghost" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button className="btn btn-primary" disabled={busy || checkedCount === 0} onClick={doImport}>
            {busy ? t('common.processing') : t('keys.import.importBtn', { n: checkedCount })}
          </button>
        </>
      }
    >
      {scan && !scan.found && <div className="bn-warn rounded-xl px-3 py-2 text-[13px]">{t('keys.import.notFound')}</div>}
      {scan && scan.found && (
        <>
          <div className="text-[12.5px] text-[var(--mut)]">{t('keys.import.intro')}</div>
          <div className="flex flex-wrap items-center gap-2">
            <input className="field flex-1 min-w-[180px]" style={{ height: 32 }} placeholder={t('keys.import.filterPh')} value={filter} onChange={(e) => setFilter(e.target.value)} />
            <select className="field w-auto" style={{ height: 32 }} value={groupId} onChange={(e) => setGroupId(e.target.value)}>
              <option value="">{t('keys.import.noGroup')}</option>
              {hostGroups.map((g) => (
                <option key={g.id} value={g.id}>
                  {t('keys.import.intoGroup', { name: g.name })}
                </option>
              ))}
            </select>
            <button className="btn btn-ghost btn-sm" onClick={() => toggleAllVisible(true)}>
              {t('keys.import.selectAll')}
            </button>
            <button className="btn btn-ghost btn-sm" onClick={() => toggleAllVisible(false)}>
              {t('keys.import.selectNone')}
            </button>
          </div>

          <div className="rounded-[14px] border hair divide max-h-[42vh] overflow-auto">
            {visible.length === 0 && <div className="p-6 text-center text-[13px] text-[var(--mut)]">{t('keys.import.empty')}</div>}
            {visible.map((r) => (
              <div key={r.alias} className={`px-3 py-2.5 grid grid-cols-[22px_150px_1fr_auto] items-center gap-3 ${r.checked ? '' : 'opacity-60'}`}>
                <input type="checkbox" checked={r.checked} onChange={(e) => setRow(r.alias, { checked: e.target.checked })} />
                <input
                  className="field mono"
                  style={{ height: 28, fontSize: 12.5 }}
                  value={r.importAlias}
                  title={t('keys.import.aliasTip', { alias: r.alias })}
                  onChange={(e) => setRow(r.alias, { importAlias: e.target.value })}
                />
                <div className="min-w-0">
                  <div className="mono text-[12.5px] truncate">
                    {r.user}@{r.hostName}
                    {r.port !== 22 ? `:${r.port}` : ''}
                  </div>
                  <div className="text-[11.5px] text-[var(--mut)] truncate">
                    {r.proxyJump && <span>{t('keys.import.via', { jump: r.proxyJump })} · </span>}
                    {r.keyPath ? <span className="mono">{r.keyPath.replace(/^.*[\\/]\.ssh[\\/]/, '~/.ssh/')}</span> : t('keys.import.noKeyFile')}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  {r.exists && <span className="pill">{t('keys.import.exists')}</span>}
                  {keyLabel(r)}
                </div>
              </div>
            ))}
          </div>

          {encryptedPaths.length > 0 && (
            <div className="rounded-[14px] border hair p-3 space-y-2">
              <div className="text-[12.5px] font-medium">{t('keys.import.passTitle')}</div>
              {encryptedPaths.map((p) => (
                <div key={p} className="flex items-center gap-2">
                  <span className="mono text-[12px] text-[var(--mut)] w-40 truncate" title={p}>
                    {p.replace(/^.*[\\/]\.ssh[\\/]/, '~/.ssh/')}
                  </span>
                  <input
                    type="password"
                    className="field flex-1"
                    style={{ height: 30 }}
                    placeholder={t('modals.host.passphrasePh')}
                    value={pass[p] || ''}
                    onChange={(e) => setPass((prev) => ({ ...prev, [p]: e.target.value }))}
                  />
                </div>
              ))}
              <div className="text-[11.5px] text-[var(--mut)]">{t('keys.import.passHint')}</div>
            </div>
          )}

          {scan.warnings.length > 0 && (
            <details className="text-[12px] text-[var(--mut)]">
              <summary className="cursor-pointer">{t('keys.import.warnings', { n: scan.warnings.length })}</summary>
              <div className="code p-2 mt-1 whitespace-pre-wrap">{scan.warnings.join('\n')}</div>
            </details>
          )}
          <div className="flex items-center gap-1.5 text-[12px] text-[var(--mut)]">
            <Icon name="shield" className="w-3.5 h-3.5" />
            {t('keys.import.vaultNote')}
          </div>
        </>
      )}
    </ModalShell>
  );
};
