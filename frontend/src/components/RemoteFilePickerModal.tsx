import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type { FileEntry } from '../types';
import { Icon, Tile } from './Icons';
import { useI18n } from '../i18n';
import { errorText } from '../i18n/errors';

export interface RemoteFilePickerProps {
  hostId: string;
  hostName?: string;
  initialPath?: string;
  mode: 'dir' | 'file' | 'both';
  title?: string;
  bookmarks?: string[];
  onClose: () => void;
  onSelect: (selectedPath: string) => void;
}

function parentDirOf(p: string): string {
  const clean = p.replace(/\/+$/, '');
  if (!clean || clean === '/') return '/';
  if (/^\/[A-Za-z]:$/.test(clean)) return '/';
  const idx = clean.lastIndexOf('/');
  if (idx <= 0) return '/';
  const parent = clean.slice(0, idx);
  return /^\/[A-Za-z]:$/.test(parent) ? parent + '/' : parent;
}

const KNOWN_FILE_EXTS = [
  '.conf', '.ini', '.log', '.yaml', '.yml', '.json', '.env', '.sh',
  '.toml', '.xml', '.txt', '.cfg', '.properties', '.service', '.js', '.ts', '.py',
];

function looksLikeFilePath(p: string): boolean {
  const low = p.toLowerCase();
  const base = low.slice(low.lastIndexOf('/') + 1);
  if (base === '.env' || base.startsWith('.env.') || base === 'caddyfile' || base === 'dockerfile') {
    return true;
  }
  return KNOWN_FILE_EXTS.some((ext) => low.endsWith(ext));
}

export const RemoteFilePickerModal: React.FC<RemoteFilePickerProps> = ({
  hostId,
  hostName,
  initialPath,
  mode,
  title,
  bookmarks,
  onClose,
  onSelect,
}) => {
  const { t } = useI18n();
  const startDir =
    initialPath && initialPath.startsWith('/')
      ? looksLikeFilePath(initialPath)
        ? parentDirOf(initialPath)
        : initialPath
      : '/';

  const [cwd, setCwd] = useState(startDir || '/');
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [selectedFile, setSelectedFile] = useState<string>(
    mode !== 'dir' && initialPath && initialPath.startsWith('/') && initialPath !== startDir
      ? initialPath
      : '',
  );

  const load = async (dir: string) => {
    setLoading(true);
    setError('');
    setQuery('');
    try {
      const list = await api.listDir(hostId, dir);
      setEntries(list || []);
      setCwd(dir);
    } catch (err: any) {
      // If initial path is a file or doesn't exist, try its parent directory first before falling back to '/'
      if (dir !== '/' && entries.length === 0) {
        const parent = parentDirOf(dir);
        if (parent !== dir) {
          try {
            const pList = await api.listDir(hostId, parent);
            setEntries(pList || []);
            setCwd(parent);
            return;
          } catch {}
        }
        try {
          const rootList = await api.listDir(hostId, '/');
          setEntries(rootList || []);
          setCwd('/');
          setError(t('hostDetail.picker.fellBackToRoot', { dir }));
          return;
        } catch {}
      }
      setError(errorText(err));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load(startDir || '/');
  }, [hostId]);

  const quickRoots = Array.from(
    new Set([
      '/',
      ...(bookmarks || []),
      '/var/www',
      '/opt',
      '/etc',
      '/usr/local',
      '/home',
      '/root',
    ]),
  ).slice(0, 8);

  const crumbs = cwd === '/' ? [] : cwd.split('/').filter(Boolean);
  const filtered = entries.filter((e) => {
    if (query && !e.name.toLowerCase().includes(query.toLowerCase())) return false;
    return true;
  });

  const confirmValue =
    mode === 'dir' ? cwd : mode === 'file' ? selectedFile : selectedFile || cwd;

  const canConfirm = mode === 'file' ? Boolean(selectedFile) : Boolean(confirmValue);

  const modalTitle =
    title || (mode === 'dir' ? t('hostDetail.picker.titleDir') : mode === 'file' ? t('hostDetail.picker.titleFile') : t('hostDetail.picker.titleBoth'));

  return (
    <div className="fixed inset-0 z-[55] overlay flex items-center justify-center p-4">
      <div
        className="sheet pop-in w-full flex flex-col overflow-hidden"
        style={{ maxWidth: 680, height: 'min(78vh, 620px)' }}
      >
        {/* Header */}
        <div className="shrink-0 px-5 py-4 border-b hair flex items-center justify-between gap-3">
          <div className="min-w-0">
            <h3 className="text-[16px] font-semibold tracking-tight m-0">{modalTitle}</h3>
            {hostName && (
              <p className="mt-0.5 text-[12px] text-[var(--mut)] m-0 truncate">{t('hostDetail.picker.host', { name: hostName })}</p>
            )}
          </div>
          <button type="button" onClick={onClose} className="btn btn-ghost btn-sm btn-icon">
            <Icon name="x" className="w-4 h-4" />
          </button>
        </div>

        {/* Quick Roots & Breadcrumbs */}
        <div className="shrink-0 px-4 py-2.5 bg-[var(--s1)] border-b hair space-y-2">
          <div className="flex flex-wrap items-center gap-1.5">
            {quickRoots.map((r) => (
              <button
                key={r}
                type="button"
                onClick={() => {
                  setSelectedFile('');
                  load(r);
                }}
                className={`chipbtn ${cwd === r ? 'on' : ''}`}
                style={{ height: 24, padding: '0 8px', fontSize: 12 }}
              >
                <span className="mono">{r === '/' ? '/' : r}</span>
              </button>
            ))}
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={cwd === '/'}
              onClick={() => {
                setSelectedFile('');
                load(parentDirOf(cwd));
              }}
              className="btn btn-secondary btn-sm shrink-0"
              title={t('hostDetail.picker.upTitle')}
            >
              ↑ {t('hostDetail.picker.up')}
            </button>

            <div className="flex-1 flex items-center min-w-0 overflow-x-auto px-2 py-1 rounded-lg bg-[var(--card)] border hair text-[12.5px]">
              <button
                type="button"
                onClick={() => {
                  setSelectedFile('');
                  load('/');
                }}
                className="mono text-[var(--mut)] hover:text-[var(--foreground)] cursor-pointer shrink-0"
              >
                /
              </button>
              {crumbs.map((seg, i) => {
                const target = '/' + crumbs.slice(0, i + 1).join('/');
                return (
                  <React.Fragment key={target}>
                    <span className="mx-1 text-[var(--mut)] opacity-50">/</span>
                    <button
                      type="button"
                      onClick={() => {
                        setSelectedFile('');
                        load(target);
                      }}
                      className="mono hover:underline cursor-pointer shrink-0"
                    >
                      {seg}
                    </button>
                  </React.Fragment>
                );
              })}
            </div>

            <div className="relative w-36 shrink-0">
              <span className="absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--mut)]">
                <Icon name="search" className="w-3.5 h-3.5" />
              </span>
              <input
                className="field"
                style={{ height: 28, paddingLeft: 28, fontSize: 12 }}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t('hostDetail.picker.filter')}
              />
            </div>

            <button
              type="button"
              onClick={() => load(cwd)}
              className="btn btn-ghost btn-sm btn-icon shrink-0"
              title={t('common.refresh')}
            >
              <Icon name="refresh" className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        {error && (
          <div className="shrink-0 mx-4 mt-2.5 px-3 py-2 rounded-lg bn-err text-[12px]">
            {error}
          </div>
        )}

        {/* Directory / File Listing (Internal Scroll) */}
        <div className="flex-1 min-h-0 overflow-y-auto scroll divide">
          {loading ? (
            <div className="py-16 text-center text-[13px] text-[var(--mut)]">{t('hostDetail.picker.loading')}</div>
          ) : filtered.length === 0 ? (
            <div className="py-16 text-center text-[13px] text-[var(--mut)]">
              {query ? t('hostDetail.picker.noMatch', { query }) : t('hostDetail.picker.emptyDir')}
            </div>
          ) : (
            filtered.map((entry) => {
              const isSelected = !entry.isDir && selectedFile === entry.path;
              const fileClickable = !entry.isDir && mode !== 'dir';
              return (
                <div
                  key={entry.path}
                  className={`group row-hover flex items-center gap-3 px-4 h-11 ${
                    isSelected ? 'bg-[var(--s3)]' : ''
                  }`}
                >
                  <button
                    type="button"
                    onClick={() => {
                      if (entry.isDir) {
                        setSelectedFile('');
                        load(entry.path);
                      } else if (fileClickable) {
                        setSelectedFile(entry.path);
                      }
                    }}
                    onDoubleClick={() => {
                      if (!entry.isDir && fileClickable) {
                        onSelect(entry.path);
                      }
                    }}
                    className={`flex-1 flex items-center gap-3 min-w-0 text-left ${
                      entry.isDir || fileClickable ? 'cursor-pointer' : 'opacity-50 cursor-default'
                    }`}
                  >
                    <Tile
                      icon={entry.isDir ? 'folder' : 'file'}
                      hue={entry.isDir ? '#4f8bff' : isSelected ? '#7c6cff' : '#94a3b8'}
                      sm
                    />
                    <span
                      className={`mono text-[12.5px] truncate ${
                        entry.isDir || isSelected ? 'font-medium' : ''
                      }`}
                    >
                      {entry.name}
                      {entry.isDir ? '/' : ''}
                    </span>
                  </button>

                  <span className="text-[12px] text-[var(--mut)] num shrink-0">
                    {entry.isDir ? '' : entry.sizeHuman}
                  </span>

                  {entry.isDir && mode !== 'file' && (
                    <button
                      type="button"
                      onClick={() => onSelect(entry.path)}
                      className="btn btn-secondary btn-sm reveal shrink-0"
                    >
                      {t('hostDetail.picker.pickThisDir')}
                    </button>
                  )}

                  {isSelected && (
                    <span className="pill pill-acc shrink-0">{t('hostDetail.picker.selected')}</span>
                  )}
                </div>
              );
            })
          )}
        </div>

        {/* Footer with Selected Path & Confirm */}
        <div className="shrink-0 px-5 py-3.5 border-t hair bg-[var(--s1)] flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 flex-1 text-[12px] text-[var(--mut)] flex items-center gap-1.5">
            <span className="shrink-0">{t('hostDetail.picker.selectedLabel')}</span>
            <span className="mono text-[var(--foreground)] font-medium truncate">
              {confirmValue || t('hostDetail.picker.clickToPick')}
            </span>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button type="button" onClick={onClose} className="btn btn-ghost">
              {t('common.cancel')}
            </button>
            <button
              type="button"
              disabled={!canConfirm}
              onClick={() => canConfirm && onSelect(confirmValue)}
              className="btn btn-primary"
            >
              <Icon name="check" className="w-4 h-4" />
              <span>
                {mode === 'dir'
                  ? t('hostDetail.picker.pickCurrentDir')
                  : selectedFile
                  ? t('hostDetail.picker.pickThisFile')
                  : t('hostDetail.picker.pickCurrentDir')}
              </span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
