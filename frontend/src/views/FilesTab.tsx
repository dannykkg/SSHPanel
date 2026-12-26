import React, { useEffect, useMemo, useRef, useState } from 'react';
import { OnFileDrop, OnFileDropOff } from '../../wailsjs/runtime/runtime';
import { api } from '../api/backend';
import type { DriveInfo, FileEntry, HostMeta, ToastLevel } from '../types';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { Icon, Tile } from '../components/Icons';
import { ModalShell } from '../components/Modals';
import { useI18n } from '../i18n';
import { errorText, hasErrorMarker } from '../i18n/errors';

type SortKey = 'name' | 'size' | 'modified';
type Conflict = 'overwrite' | 'skip' | 'rename';

interface Props {
  host: HostMeta;
  isWindows: boolean;
  cwd: string;
  setCwd: (dir: string) => void;
  drives: DriveInfo[];
  active: boolean;
  onOpenEntry: (entry: FileEntry) => void;
  onOpenTerminal: (hostId: string, cwd: string) => void;
  onOpenNewFolder: (cwd: string, onDone: () => void) => void;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onHostUpdated: (h: HostMeta) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}

const PREFS_KEY = 'sshpanel.files.prefs';

function loadPrefs(): { showHidden: boolean; sort: SortKey; desc: boolean } {
  try {
    const p = JSON.parse(localStorage.getItem(PREFS_KEY) || '{}');
    return {
      showHidden: !!p.showHidden,
      sort: p.sort === 'size' || p.sort === 'modified' ? p.sort : 'name',
      desc: !!p.desc,
    };
  } catch {
    return { showHidden: false, sort: 'name', desc: false };
  }
}

export function fileHue(name: string): string {
  if (name.endsWith('.sh')) return '#10b981';
  if (/\.(json|cjs|js|ts)$/.test(name)) return '#f59e0b';
  if (name.endsWith('.conf')) return '#4f8bff';
  if (/\.ya?ml$/.test(name)) return '#a855f7';
  if (name.endsWith('.gz') || name.endsWith('.zip')) return '#ef4444';
  return '#94a3b8';
}

/** "-rwxr-xr-x" -> "755" (ignores the file-type char; returns "" if not parseable). */
export function permsToOctal(perms: string): string {
  const p = perms.length === 10 ? perms.slice(1) : perms;
  if (!/^[rwxstST-]{9}$/.test(p)) return '';
  let out = '';
  for (let i = 0; i < 9; i += 3) {
    let v = 0;
    if (p[i] === 'r') v += 4;
    if (p[i + 1] === 'w') v += 2;
    if (/[xst]/.test(p[i + 2])) v += 1;
    out += String(v);
  }
  return out;
}

function joinPath(isWindows: boolean, dir: string, name: string): string {
  if (isWindows && dir === '/') return '/' + name;
  return dir.endsWith('/') ? dir + name : `${dir}/${name}`;
}

function parentDir(p: string): string {
  const trimmed = p.replace(/\/+$/, '');
  const i = trimmed.lastIndexOf('/');
  return i <= 0 ? '/' : trimmed.slice(0, i);
}

type PromptState = {
  title: string;
  label: string;
  value: string;
  confirm: string;
  mono?: boolean;
  onSubmit: (v: string) => Promise<void>;
};

export const FilesTab: React.FC<Props> = ({
  host,
  isWindows,
  cwd,
  setCwd,
  drives,
  active,
  onOpenEntry,
  onOpenTerminal,
  onOpenNewFolder,
  onRequestConfirm,
  onHostUpdated,
  onToast,
}) => {
  const { t } = useI18n();
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [lastIdx, setLastIdx] = useState<number | null>(null);
  const [query, setQuery] = useState('');
  const [prefs, setPrefs] = useState(loadPrefs);
  const [editingPath, setEditingPath] = useState(false);
  const [pathInput, setPathInput] = useState(cwd);
  const [prompt, setPrompt] = useState<PromptState | null>(null);
  const [conflictAsk, setConflictAsk] = useState<{ paths: string[]; names: string[] } | null>(null);
  const [uploadMenu, setUploadMenu] = useState(false);
  const [dragOver, setDragOver] = useState(false);
  const reqRef = useRef(0);
  const cwdRef = useRef(cwd);
  cwdRef.current = cwd;

  useEffect(() => {
    localStorage.setItem(PREFS_KEY, JSON.stringify(prefs));
  }, [prefs]);

  const load = async (dir = cwd) => {
    const req = ++reqRef.current;
    setLoading(true);
    try {
      const list = (await api.listDir(host.id, dir)) || [];
      if (reqRef.current !== req) return;
      setFiles(list);
      setSelected((prev) => {
        const valid = new Set(list.map((f) => f.path));
        return new Set([...prev].filter((p) => valid.has(p)));
      });
    } catch (err: any) {
      if (reqRef.current !== req) return;
      onToast(t('hostDetail.files.listFailed', { err: errorText(err) }), 'error');
    } finally {
      if (reqRef.current === req) setLoading(false);
    }
  };

  useEffect(() => {
    setSelected(new Set());
    setLastIdx(null);
    setQuery('');
    setPathInput(cwd);
    if (active) void load(cwd);
  }, [host.id, cwd, active]);

  // Native drag-and-drop: files dropped on the list upload to the current folder.
  const uploadRef = useRef<(paths: string[]) => void>(() => {});
  useEffect(() => {
    if (!active) return;
    OnFileDrop((_x, _y, paths) => {
      setDragOver(false);
      if (paths && paths.length > 0) uploadRef.current(paths);
    }, true);
    return () => OnFileDropOff();
  }, [active]);

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = files.filter((f) => (prefs.showHidden || !f.name.startsWith('.')) && (!q || f.name.toLowerCase().includes(q)));
    const dir = prefs.desc ? -1 : 1;
    return [...list].sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
      if (prefs.sort === 'size') return (a.size - b.size) * dir || a.name.localeCompare(b.name);
      if (prefs.sort === 'modified') return a.modified.localeCompare(b.modified) * dir || a.name.localeCompare(b.name);
      return a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' }) * dir;
    });
  }, [files, query, prefs]);

  const hiddenCount = files.filter((f) => f.name.startsWith('.')).length;
  const allSelected = visible.length > 0 && visible.every((f) => selected.has(f.path));
  const someSelected = visible.some((f) => selected.has(f.path));

  const sortBy = (k: SortKey) =>
    setPrefs((p) => (p.sort === k ? { ...p, desc: !p.desc } : { ...p, sort: k, desc: k !== 'name' }));

  const toggleOne = (idx: number, p: string, shift: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (shift && lastIdx !== null && lastIdx < visible.length) {
        const [a, b] = [Math.min(lastIdx, idx), Math.max(lastIdx, idx)];
        const on = !prev.has(p);
        for (let i = a; i <= b; i++) {
          if (on) next.add(visible[i].path);
          else next.delete(visible[i].path);
        }
      } else if (next.has(p)) next.delete(p);
      else next.add(p);
      return next;
    });
    setLastIdx(idx);
  };

  const toggleAll = () => {
    setSelected(allSelected ? new Set() : new Set(visible.map((f) => f.path)));
    setLastIdx(null);
  };

  // --- Upload ---
  const runUpload = async (paths: string[], conflict: Conflict) => {
    const dir = cwdRef.current;
    try {
      const n = await api.uploadPaths(host.id, dir, paths, conflict);
      onToast(t('hostDetail.files.uploaded', { n }));
    } catch (err: any) {
      if (hasErrorMarker(err, 'TRANSFER_CANCELED')) onToast(t('hostDetail.files.uploadCanceled'), 'warn');
      else onToast(t('hostDetail.files.uploadFailed', { err: errorText(err) }), 'error');
    } finally {
      if (cwdRef.current === dir) void load(dir);
    }
  };

  const startUpload = async (paths: string[]) => {
    if (paths.length === 0) return;
    try {
      const names = await api.uploadConflicts(host.id, cwdRef.current, paths);
      if (names.length > 0) {
        setConflictAsk({ paths, names });
        return;
      }
    } catch (err: any) {
      onToast(errorText(err), 'error');
      return;
    }
    void runUpload(paths, 'overwrite');
  };
  uploadRef.current = (paths) => void startUpload(paths);

  const pickAndUpload = async (mode: 'files' | 'folder') => {
    setUploadMenu(false);
    try {
      const paths = await api.pickUploadPaths(mode, cwd);
      if (paths && paths.length > 0) await startUpload(paths);
    } catch (err: any) {
      onToast(errorText(err), 'error');
    }
  };

  // --- Download (no global lock: each transfer is its own task in the transfer panel) ---
  const downloadFile = async (p: string) => {
    try {
      const dst = await api.downloadFileDialog(host.id, p);
      if (dst) onToast(t('hostDetail.files.savedTo', { path: dst }));
    } catch (err: any) {
      if (hasErrorMarker(err, 'TRANSFER_CANCELED')) onToast(t('hostDetail.files.downloadCanceled'), 'warn');
      else onToast(t('hostDetail.files.downloadFailed', { err: errorText(err) }), 'error');
    }
  };

  const downloadPaths = async (paths: string[], clear = false) => {
    if (paths.length === 0) return;
    try {
      const res = await api.downloadPathsDialog(host.id, paths);
      if (res?.destDir) {
        onToast(
          res.dirCount > 0
            ? t('hostDetail.files.downloadedWithDirs', { files: res.fileCount, dirs: res.dirCount, dest: res.destDir })
            : t('hostDetail.files.downloaded', { files: res.fileCount, dest: res.destDir }),
        );
        if (clear) setSelected(new Set());
      }
    } catch (err: any) {
      if (hasErrorMarker(err, 'TRANSFER_CANCELED')) onToast(t('hostDetail.files.downloadCanceled'), 'warn');
      else onToast(t('hostDetail.files.downloadFailed', { err: errorText(err) }), 'error');
    }
  };

  // --- Entry actions ---
  const ask = (s: PromptState) => setPrompt(s);

  const rename = (f: FileEntry) =>
    ask({
      title: t('files.renameTitle', { name: f.name }),
      label: t('files.newName'),
      value: f.name,
      confirm: t('files.rename'),
      onSubmit: async (v) => {
        const name = v.trim();
        if (!name || name === f.name) return;
        await api.renamePath(host.id, f.path, joinPath(isWindows, parentDir(f.path), name));
        onToast(t('files.renamed', { name }));
      },
    });

  const moveOrCopy = (f: FileEntry, mode: 'move' | 'copy') =>
    ask({
      title: mode === 'move' ? t('files.moveTitle', { name: f.name }) : t('files.copyTitle', { name: f.name }),
      label: t('files.destPath'),
      value: mode === 'copy' ? joinPath(isWindows, parentDir(f.path), `${f.name}.copy`) : f.path,
      confirm: mode === 'move' ? t('files.move') : t('files.copy'),
      mono: true,
      onSubmit: async (v) => {
        const dst = v.trim();
        if (!dst || dst === f.path) return;
        if (mode === 'move') await api.renamePath(host.id, f.path, dst);
        else await api.copyPath(host.id, f.path, dst);
        onToast(mode === 'move' ? t('files.moved', { dst }) : t('files.copied', { dst }));
      },
    });

  const chmod = (f: FileEntry) =>
    ask({
      title: t('files.chmodTitle', { name: f.name }),
      label: t('files.chmodLabel'),
      value: permsToOctal(f.perms) || (f.isDir ? '755' : '644'),
      confirm: t('files.apply'),
      mono: true,
      onSubmit: async (v) => {
        await api.chmodPath(host.id, f.path, v.trim());
        onToast(t('files.chmodDone', { name: f.name, mode: v.trim() }));
      },
    });

  const newFile = () =>
    ask({
      title: t('files.newFileTitle'),
      label: t('files.fileName'),
      value: '',
      confirm: t('common.create'),
      onSubmit: async (v) => {
        const name = v.trim();
        if (!name) return;
        await api.createEmptyFile(host.id, joinPath(isWindows, cwd, name));
        onToast(t('files.fileCreated', { name }));
      },
    });

  const deleteEntries = (list: FileEntry[]) => {
    if (list.length === 0) return;
    const single = list.length === 1 ? list[0] : null;
    onRequestConfirm({
      title: single
        ? single.isDir
          ? t('hostDetail.files.deleteDirTitle', { name: single.name })
          : t('hostDetail.files.deleteFileTitle', { name: single.name })
        : t('files.deleteManyTitle', { n: list.length }),
      description: list.some((f) => f.isDir) ? t('hostDetail.files.deleteDirDesc') : t('hostDetail.files.deleteFileDesc'),
      risk: 'danger',
      hostLabel: `${host.name} (${host.host})`,
      targetLabel: single ? single.path : list.map((f) => f.name).join(', '),
      commandPreview: list
        .map((f) => {
          if (isWindows) {
            const w = f.path.replace(/^\/([A-Za-z]:)/, '$1').replace(/\//g, '\\');
            return `Remove-Item -LiteralPath '${w}'${f.isDir ? ' -Recurse' : ''} -Force`;
          }
          return f.isDir ? `rm -rf -- '${f.path}'` : `rm -- '${f.path}'`;
        })
        .join('\n'),
      confirmLabel: single && !single.isDir ? t('hostDetail.files.deleteFileConfirm') : t('hostDetail.files.deleteDirConfirm'),
      onConfirm: async () => {
        for (const f of list) {
          try {
            await api.deletePath(host.id, f.path);
          } catch (err: any) {
            onToast(t('hostDetail.files.deleteFailed', { err: errorText(err) }), 'error');
            break;
          }
        }
        setSelected(new Set());
        onToast(single ? t('hostDetail.files.deleted', { name: single.name }) : t('files.deletedMany', { n: list.length }));
        void load(cwd);
      },
    });
  };

  // --- Bookmarks ---
  const bookmarks = host.bookmarks || [isWindows ? '/C:/' : '/'];
  const saveBookmarks = async (next: string[]) => {
    try {
      await api.updateHostBookmarks(host.id, next);
      onHostUpdated({ ...host, bookmarks: next });
    } catch (err: any) {
      onToast(errorText(err), 'error');
    }
  };

  const submitPath = () => {
    const p = pathInput.trim();
    setEditingPath(false);
    if (p && p !== cwd) setCwd(p);
  };

  const crumbs = cwd === '/' ? [] : cwd.split('/').filter(Boolean);
  const cols = isWindows ? 'grid-cols-[36px_1fr_90px_130px_150px]' : 'grid-cols-[36px_1fr_90px_130px_96px_150px]';
  const sortMark = (k: SortKey) => (prefs.sort === k ? (prefs.desc ? ' ↓' : ' ↑') : '');

  return (
    <div className="panel overflow-hidden grid grid-cols-1 md:grid-cols-[200px_1fr]">
      <div className="border-b md:border-b-0 md:border-r hair p-3 bg-[var(--s1)] space-y-0.5">
        {isWindows && drives.length > 0 && (
          <div className="mb-3">
            <div className="px-2 pb-1.5 text-[12px] font-medium text-[var(--mut)]">{t('hostDetail.files.drives')}</div>
            {drives.map((d) => (
              <button key={d.path} onClick={() => setCwd(d.path)} className={`nav ${cwd.startsWith(d.path) ? 'on' : ''}`}>
                <Icon name="hardDrive" className="w-3.5 h-3.5" />
                <span className="mono text-[12.5px]">{d.name}</span>
                {d.totalGb > 0 && <span className="ml-auto text-[11px] text-[var(--mut)] num">{d.usedPct}%</span>}
              </button>
            ))}
          </div>
        )}
        <div className="px-2 pb-2 flex items-center justify-between text-[12px] font-medium text-[var(--mut)]">
          <span>{t('hostDetail.files.bookmarks')}</span>
          {!bookmarks.includes(cwd) && (
            <button
              type="button"
              className="btn btn-ghost btn-sm btn-icon"
              title={t('files.addBookmark')}
              onClick={() => saveBookmarks([...bookmarks, cwd])}
            >
              <Icon name="plus" className="w-3.5 h-3.5" />
            </button>
          )}
        </div>
        {bookmarks.map((b) => (
          <div key={b} className={`nav group ${cwd === b ? 'on' : ''}`} onClick={() => setCwd(b)} role="button" title={b}>
            <Icon name={b === '/' ? 'server' : 'folder'} className="w-3.5 h-3.5" />
            <span className="mono text-[12.5px] truncate flex-1">
              {b === '/' ? (isWindows ? t('hostDetail.files.thisPc') : t('hostDetail.files.root')) : b.replace(/\/$/, '').split('/').pop() || b}
            </span>
            <button
              type="button"
              className="reveal opacity-60 hover:opacity-100"
              title={t('files.removeBookmark')}
              onClick={(e) => {
                e.stopPropagation();
                saveBookmarks(bookmarks.filter((x) => x !== b));
              }}
            >
              <Icon name="x" className="w-3 h-3" />
            </button>
          </div>
        ))}
      </div>

      <div className="min-w-0">
        <div className="h-12 px-3 flex items-center gap-2 border-b hair">
          {editingPath ? (
            <input
              className="field mono flex-1"
              style={{ height: 32 }}
              autoFocus
              value={pathInput}
              onChange={(e) => setPathInput(e.target.value)}
              onBlur={submitPath}
              onKeyDown={(e) => {
                if (e.key === 'Enter') submitPath();
                if (e.key === 'Escape') {
                  setPathInput(cwd);
                  setEditingPath(false);
                }
              }}
              placeholder={t('files.pathPh')}
            />
          ) : (
            <div
              className="flex items-center min-w-0 overflow-x-auto flex-1 cursor-text"
              onDoubleClick={() => setEditingPath(true)}
              title={t('files.editPathTip')}
            >
              <button onClick={() => setCwd('/')} className="btn btn-ghost btn-sm">
                <Icon name="server" className="w-3.5 h-3.5" />
                <span>{isWindows ? t('hostDetail.files.thisPc') : t('hostDetail.files.root')}</span>
              </button>
              {crumbs.map((seg, i) => {
                const raw = '/' + crumbs.slice(0, i + 1).join('/');
                const target = isWindows && i === 0 && /^[A-Za-z]:$/.test(seg) ? raw + '/' : raw;
                return (
                  <React.Fragment key={target}>
                    <Icon name="chevronRight" className="w-3.5 h-3.5 text-[var(--mut)] opacity-60" />
                    <button onClick={() => setCwd(target)} className="btn btn-ghost btn-sm mono">
                      {seg}
                    </button>
                  </React.Fragment>
                );
              })}
              <button className="btn btn-ghost btn-sm btn-icon ml-1" title={t('files.editPathTip')} onClick={() => setEditingPath(true)}>
                <Icon name="edit" className="w-3 h-3" />
              </button>
            </div>
          )}
          <div className="flex items-center gap-1 shrink-0">
            <button onClick={() => load(cwd)} className="btn btn-ghost btn-sm btn-icon" title={t('hostDetail.files.refreshDir')}>
              <Icon name="refresh" className="w-3.5 h-3.5" />
            </button>
            <button onClick={() => onOpenTerminal(host.id, cwd)} className="btn btn-ghost btn-sm btn-icon" title={t('hostDetail.files.openTerminalHere')}>
              <Icon name="terminal" className="w-3.5 h-3.5" />
            </button>
            <button onClick={newFile} className="btn btn-ghost btn-sm btn-icon" title={t('files.newFile')}>
              <Icon name="file" className="w-3.5 h-3.5" />
            </button>
            <button onClick={() => onOpenNewFolder(cwd, () => load(cwd))} className="btn btn-ghost btn-sm">
              <Icon name="folderPlus" className="w-3.5 h-3.5" />
              <span>{t('hostDetail.files.newFolder')}</span>
            </button>
            <div className="relative">
              <button onClick={() => setUploadMenu((v) => !v)} className="btn btn-primary btn-sm">
                <Icon name="upload" className="w-3.5 h-3.5" />
                <span>{t('hostDetail.files.upload')}</span>
                <Icon name="chevronDown" className="w-3 h-3" />
              </button>
              {uploadMenu && (
                <div className="absolute right-0 top-9 z-20 sheet p-1 w-44" onMouseLeave={() => setUploadMenu(false)}>
                  <button className="nav w-full" onClick={() => pickAndUpload('files')}>
                    <Icon name="file" className="w-3.5 h-3.5" />
                    <span>{t('files.uploadFiles')}</span>
                  </button>
                  <button className="nav w-full" onClick={() => pickAndUpload('folder')}>
                    <Icon name="folder" className="w-3.5 h-3.5" />
                    <span>{t('files.uploadFolder')}</span>
                  </button>
                </div>
              )}
            </div>
          </div>
        </div>

        <div className="px-4 py-2 flex items-center gap-2 border-b hair">
          <div className="relative flex-1 max-w-[320px]">
            <span className="absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--mut)]">
              <Icon name="search" className="w-3.5 h-3.5" />
            </span>
            <input
              className="field"
              style={{ paddingLeft: 30, height: 30, fontSize: 12.5 }}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t('files.searchPh')}
            />
          </div>
          <label className="flex items-center gap-1.5 text-[12.5px] text-[var(--mut)] cursor-pointer">
            <input type="checkbox" checked={prefs.showHidden} onChange={(e) => setPrefs((p) => ({ ...p, showHidden: e.target.checked }))} />
            {t('files.showHidden', { n: hiddenCount })}
          </label>
          <span className="ml-auto text-[12px] text-[var(--mut)] num">{t('files.count', { n: visible.length })}</span>
        </div>

        {selected.size > 0 && (
          <div className="px-4 py-2 flex flex-wrap items-center gap-2 border-b hair bg-[var(--acc-s)]">
            <span className="text-[12.5px] font-medium num">{t('hostDetail.files.selectedCount', { n: selected.size })}</span>
            <button onClick={() => downloadPaths([...selected], true)} className="btn btn-primary btn-sm">
              <Icon name="download" className="w-3.5 h-3.5" />
              <span>{t('hostDetail.files.downloadToFolder')}</span>
            </button>
            <button onClick={() => deleteEntries(files.filter((f) => selected.has(f.path)))} className="btn btn-danger btn-sm">
              <Icon name="trash" className="w-3.5 h-3.5" />
              <span>{t('common.delete')}</span>
            </button>
            {!allSelected && (
              <button onClick={toggleAll} className="btn btn-ghost btn-sm">
                {t('hostDetail.files.selectAll', { n: visible.length })}
              </button>
            )}
            <button onClick={() => setSelected(new Set())} className="btn btn-ghost btn-sm">
              {t('hostDetail.files.clearSelection')}
            </button>
          </div>
        )}

        <div className={`grid ${cols} px-4 h-9 items-center text-[12px] text-[var(--mut)] border-b hair select-none`}>
          <div className="flex items-center justify-center">
            <button
              type="button"
              role="checkbox"
              aria-checked={allSelected ? true : someSelected ? 'mixed' : false}
              disabled={visible.length === 0}
              onClick={toggleAll}
              title={allSelected ? t('hostDetail.files.deselectAll') : t('hostDetail.files.selectAllInDir')}
              className={`w-4 h-4 rounded-[5px] border grid place-items-center cursor-pointer disabled:opacity-35 ${
                allSelected || someSelected ? 'bg-[var(--acc)] border-[var(--acc)] text-white' : 'border-[var(--line-2)]'
              }`}
            >
              {allSelected ? <Icon name="check" className="w-3 h-3" /> : someSelected ? <span className="w-2 h-0.5 rounded-full bg-current" /> : null}
            </button>
          </div>
          <button className="text-left hover:text-[var(--txt)]" onClick={() => sortBy('name')}>
            {t('common.name')}
            {sortMark('name')}
          </button>
          <button className="text-left hover:text-[var(--txt)]" onClick={() => sortBy('size')}>
            {t('hostDetail.files.colSize')}
            {sortMark('size')}
          </button>
          <button className="text-left hover:text-[var(--txt)] hidden sm:block" onClick={() => sortBy('modified')}>
            {t('hostDetail.files.colModified')}
            {sortMark('modified')}
          </button>
          {!isWindows && <span>{t('files.colPerms')}</span>}
          <span />
        </div>

        <div
          style={{ ['--wails-drop-target' as any]: 'drop' }}
          className={`min-h-[180px] relative ${dragOver ? 'outline-2 outline-dashed outline-[var(--acc)] -outline-offset-4' : ''}`}
          onDragEnter={() => setDragOver(true)}
          onDragLeave={(e) => {
            if (e.currentTarget === e.target) setDragOver(false);
          }}
          onDragOver={(e) => e.preventDefault()}
        >
          {loading ? (
            <div className="py-14 text-center text-[13px] text-[var(--mut)]">{t('hostDetail.files.loading')}</div>
          ) : visible.length === 0 ? (
            <div className="py-14 text-center text-[13px] text-[var(--mut)]">
              {files.length > 0 ? t('files.noMatch') : t('hostDetail.files.emptyDir')}
              <div className="mt-1 text-[12px]">{t('files.dropHint')}</div>
            </div>
          ) : (
            visible.map((f, idx) => {
              const isSel = selected.has(f.path);
              return (
                <div key={f.path} className={`group row-hover grid ${cols} px-4 h-11 items-center ${isSel ? 'bg-[var(--acc-s)]' : ''}`}>
                  <div className="flex items-center justify-center">
                    <button
                      type="button"
                      role="checkbox"
                      aria-checked={isSel}
                      onClick={(e) => {
                        e.stopPropagation();
                        toggleOne(idx, f.path, e.shiftKey);
                      }}
                      title={t('hostDetail.files.checkTitle')}
                      className={`w-4 h-4 rounded-[5px] border grid place-items-center cursor-pointer ${
                        isSel ? 'bg-[var(--acc)] border-[var(--acc)] text-white' : 'border-[var(--line-2)] opacity-60 group-hover:opacity-100'
                      }`}
                    >
                      {isSel && <Icon name="check" className="w-3 h-3" />}
                    </button>
                  </div>
                  <button onClick={() => onOpenEntry(f)} className="flex items-center gap-3 min-w-0 text-left cursor-pointer">
                    <Tile icon={f.isDir ? 'folder' : 'file'} hue={f.isDir ? '#4f8bff' : fileHue(f.name)} sm />
                    <span className={`truncate text-[13px] ${f.isDir ? 'font-medium' : ''} ${f.name.startsWith('.') ? 'opacity-70' : ''}`}>{f.name}</span>
                    {f.isSymlink && <span className="pill text-[10.5px] shrink-0">{t('files.symlink')}</span>}
                  </button>
                  <span className="text-[12.5px] text-[var(--mut)] num">{f.sizeHuman}</span>
                  <span className="text-[12.5px] text-[var(--mut)] hidden sm:block num">{f.modified}</span>
                  {!isWindows && (
                    <button
                      className="mono text-[11.5px] text-[var(--mut)] text-left hover:text-[var(--txt)] truncate"
                      title={`${f.perms} · ${t('files.chmodTip')}`}
                      onClick={() => chmod(f)}
                    >
                      {permsToOctal(f.perms) || f.perms}
                    </button>
                  )}
                  <div className="reveal flex items-center justify-end">
                    <button onClick={() => rename(f)} className="btn btn-ghost btn-sm btn-icon" title={t('files.rename')}>
                      <Icon name="edit" className="w-3.5 h-3.5" />
                    </button>
                    <button onClick={() => moveOrCopy(f, 'move')} className="btn btn-ghost btn-sm btn-icon" title={t('files.move')}>
                      <Icon name="arrowRight" className="w-3.5 h-3.5" />
                    </button>
                    <button onClick={() => moveOrCopy(f, 'copy')} className="btn btn-ghost btn-sm btn-icon" title={t('files.copy')}>
                      <Icon name="copy" className="w-3.5 h-3.5" />
                    </button>
                    <button
                      onClick={() => (f.isDir ? downloadPaths([f.path]) : downloadFile(f.path))}
                      className="btn btn-ghost btn-sm btn-icon"
                      title={f.isDir ? t('hostDetail.files.downloadFolderTo') : t('hostDetail.files.saveAs')}
                    >
                      <Icon name="download" className="w-3.5 h-3.5" />
                    </button>
                    <button onClick={() => deleteEntries([f])} className="btn btn-danger btn-sm btn-icon" title={t('common.delete')}>
                      <Icon name="trash" className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>

      {prompt && <PromptModal state={prompt} onClose={() => setPrompt(null)} onDone={() => load(cwd)} />}

      {conflictAsk && (
        <ModalShell title={t('files.conflictTitle')} sub={t('files.conflictSub', { n: conflictAsk.names.length })} onClose={() => setConflictAsk(null)}>
          <div className="code p-3 mono text-[12px] max-h-[160px] overflow-auto whitespace-pre-wrap">{conflictAsk.names.join('\n')}</div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
            {(
              [
                ['overwrite', t('files.conflictOverwrite'), t('files.conflictOverwriteDesc')],
                ['rename', t('files.conflictRename'), t('files.conflictRenameDesc')],
                ['skip', t('files.conflictSkip'), t('files.conflictSkipDesc')],
              ] as const
            ).map(([k, label, desc]) => (
              <button
                key={k}
                type="button"
                className="opt text-left"
                onClick={() => {
                  const paths = conflictAsk.paths;
                  setConflictAsk(null);
                  void runUpload(paths, k);
                }}
              >
                <div className="text-[13.5px] font-semibold">{label}</div>
                <div className="mt-1 text-[12px] text-[var(--mut)] leading-snug">{desc}</div>
              </button>
            ))}
          </div>
        </ModalShell>
      )}
    </div>
  );
};

const PromptModal: React.FC<{ state: PromptState; onClose: () => void; onDone: () => void }> = ({ state, onClose, onDone }) => {
  const { t } = useI18n();
  const [value, setValue] = useState(state.value);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    const el = inputRef.current;
    if (!el) return;
    el.focus();
    // Select the base name so typing replaces it but keeps the extension.
    const dot = state.value.lastIndexOf('.');
    const slash = state.value.lastIndexOf('/');
    el.setSelectionRange(slash + 1, dot > slash + 1 ? dot : state.value.length);
  }, []);

  const submit = async () => {
    setBusy(true);
    setErr('');
    try {
      await state.onSubmit(value);
      onDone();
      onClose();
    } catch (e: any) {
      setErr(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ModalShell
      title={state.title}
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-ghost">
            {t('common.cancel')}
          </button>
          <button type="button" disabled={busy} onClick={submit} className="btn btn-primary">
            {state.confirm}
          </button>
        </>
      }
    >
      <div>
        <label className="label">{state.label}</label>
        <input
          ref={inputRef}
          className={`field ${state.mono ? 'mono' : ''}`}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && !busy && submit()}
        />
      </div>
      {err && <div className="bn-err rounded-[10px] px-3 py-2 text-[12.5px]">{err}</div>}
    </ModalShell>
  );
};
