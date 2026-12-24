import React, { useState } from 'react';
import { payloadText } from '../i18n/errors';
import type { NginxConfSummary, NginxDoc, NginxNode, NginxSaveResult } from '../types';
import { Icon, Tile } from './Icons';
import { t as tr, useI18n } from '../i18n';

interface Props {
  nginxList: NginxConfSummary[];
  activeConfPath: string;
  doc: NginxDoc | null;
  mode: 'blocks' | 'raw';
  rawPreview: string;
  banner: NginxSaveResult | null;
  loading: boolean;
  saving: boolean;
  nginxDir: string;
  onSelectConf: (path: string) => void;
  onSwitchMode: (mode: 'blocks' | 'raw') => void;
  onChangeDoc: (next: NginxDoc) => void;
  onChangeRaw: (raw: string) => void;
  onTest: () => void;
  onSaveAndReload: () => void;
  onPin: (path: string, domain: string) => void;
}

const BLOCK_STYLE: Record<string, [string, string]> = {
  main: ['cog', '#7c6cff'],
  events: ['zap', '#38bdf8'],
  http: ['globe', '#4f8bff'],
  stream: ['route', '#06b6d4'],
  upstream: ['server', '#f59e0b'],
  server: ['globe', '#10b981'],
  location: ['route', '#a855f7'],
};

function updateNodeRecursive(
  nodes: NginxNode[],
  targetId: string,
  fn: (n: NginxNode) => NginxNode | null,
): NginxNode[] {
  const out: NginxNode[] = [];
  for (const n of nodes) {
    if (n.id === targetId) {
      const next = fn(n);
      if (next) out.push(next);
      continue;
    }
    if (n.children && n.children.length > 0) {
      out.push({ ...n, children: updateNodeRecursive(n.children, targetId, fn) });
    } else {
      out.push(n);
    }
  }
  return out;
}

function appendChildRecursive(nodes: NginxNode[], parentId: string, child: NginxNode): NginxNode[] {
  return nodes.map((n) => {
    if (n.id === parentId) {
      return { ...n, children: [...(n.children || []), child] };
    }
    if (n.children && n.children.length > 0) {
      return { ...n, children: appendChildRecursive(n.children, parentId, child) };
    }
    return n;
  });
}

function makePresetChild(kind: 'directive' | 'proxy' | 'ws' | 'cache' | 'server'): NginxNode {
  const uid = () => 'n-' + Date.now() + '-' + Math.floor(Math.random() * 1000);
  if (kind === 'directive') {
    return { id: uid(), kind: 'directive', key: 'gzip', value: 'on', enabled: true };
  }
  if (kind === 'proxy') {
    return {
      id: uid(),
      kind: 'block',
      key: 'location',
      args: '/api/',
      title: tr('config.nginx.titleProxy', { path: '/api/' }),
      enabled: true,
      children: [
        { id: uid(), kind: 'directive', key: 'proxy_pass', value: 'http://127.0.0.1:8080/', enabled: true },
        { id: uid(), kind: 'directive', key: 'proxy_set_header', value: 'Host $host', enabled: true },
        { id: uid(), kind: 'directive', key: 'proxy_set_header', value: 'X-Real-IP $remote_addr', enabled: true },
      ],
    };
  }
  if (kind === 'ws') {
    return {
      id: uid(),
      kind: 'block',
      key: 'location',
      args: '/ws',
      title: 'WebSocket · /ws',
      enabled: true,
      children: [
        { id: uid(), kind: 'directive', key: 'proxy_pass', value: 'http://127.0.0.1:3001', enabled: true },
        { id: uid(), kind: 'directive', key: 'proxy_http_version', value: '1.1', enabled: true },
        { id: uid(), kind: 'directive', key: 'proxy_set_header', value: 'Upgrade $http_upgrade', enabled: true },
        { id: uid(), kind: 'directive', key: 'proxy_set_header', value: 'Connection "upgrade"', enabled: true },
      ],
    };
  }
  if (kind === 'cache') {
    return {
      id: uid(),
      kind: 'block',
      key: 'location',
      args: '/assets/',
      title: tr('config.nginx.titleCache', { path: '/assets/' }),
      enabled: true,
      children: [
        { id: uid(), kind: 'directive', key: 'expires', value: '30d', enabled: true },
        { id: uid(), kind: 'directive', key: 'add_header', value: 'Cache-Control "public, immutable"', enabled: true },
      ],
    };
  }
  return {
    id: uid(),
    kind: 'block',
    key: 'server',
    title: tr('config.nginx.titleSite', { domain: 'example.com', port: 80 }),
    enabled: true,
    children: [
      { id: uid(), kind: 'directive', key: 'listen', value: '80', enabled: true },
      { id: uid(), kind: 'directive', key: 'server_name', value: 'example.com', enabled: true },
      {
        id: uid(),
        kind: 'block',
        key: 'location',
        args: '/',
        title: tr('config.nginx.titleRoute', { path: '/' }),
        enabled: true,
        children: [
          { id: uid(), kind: 'directive', key: 'root', value: 'html', enabled: true },
          { id: uid(), kind: 'directive', key: 'index', value: 'index.html', enabled: true },
        ],
      },
    ],
  };
}

export const NginxEditorPanel: React.FC<Props> = ({
  nginxList,
  activeConfPath,
  doc,
  mode,
  rawPreview,
  banner,
  loading,
  saving,
  nginxDir,
  onSelectConf,
  onSwitchMode,
  onChangeDoc,
  onChangeRaw,
  onTest,
  onSaveAndReload,
  onPin,
}) => {
  const { t } = useI18n();
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  const [showComments, setShowComments] = useState(false);

  const toggleCollapse = (id: string) =>
    setCollapsed((prev) => ({ ...prev, [id]: !prev[id] }));

  const mutateNode = (id: string, fn: (n: NginxNode) => NginxNode | null) => {
    if (!doc) return;
    onChangeDoc({ ...doc, nodes: updateNodeRecursive(doc.nodes, id, fn) });
  };

  const addChild = (parentId: string, preset: 'directive' | 'proxy' | 'ws' | 'cache' | 'server') => {
    if (!doc) return;
    const child = makePresetChild(preset);
    onChangeDoc({ ...doc, nodes: appendChildRecursive(doc.nodes, parentId, child) });
    setCollapsed((prev) => ({ ...prev, [parentId]: false }));
  };

  const renderNode = (node: NginxNode, depth: number): React.ReactNode => {
    if (node.kind === 'comment') {
      if (!showComments) return null;
      return (
        <div
          key={node.id}
          className="px-3 py-1 mono text-[12px] text-[var(--mut)] opacity-65 italic truncate"
        >
          {node.value}
        </div>
      );
    }

    if (node.kind === 'directive') {
      const isMultiline = (node.value || '').includes('\n');
      return (
        <div
          key={node.id}
          className={`group flex items-start gap-2.5 px-3 py-2 rounded-[10px] border transition-all ${
            node.enabled
              ? 'bg-[var(--card)] border-[var(--line)]'
              : 'bg-[var(--s1)] border-dashed border-[var(--line)] opacity-60'
          }`}
        >
          <div className="pt-1">
            <input
              type="checkbox"
              className="swc"
              checked={node.enabled}
              title={node.enabled ? t('config.nginx.directiveDisable') : t('config.nginx.directiveEnable')}
              onChange={() => mutateNode(node.id, (cur) => ({ ...cur, enabled: !cur.enabled }))}
            />
          </div>

          <input
            className="mono text-[12.5px] font-medium bg-transparent outline-none w-[170px] shrink-0 pt-1 text-[var(--foreground)] focus:text-[var(--acc)]"
            value={node.key || ''}
            onChange={(e) => mutateNode(node.id, (cur) => ({ ...cur, key: e.target.value }))}
            placeholder={t('config.nginx.directivePlaceholder')}
            spellCheck={false}
          />

          <div className="flex-1 min-w-0">
            {isMultiline ? (
              <textarea
                className="code w-full"
                style={{ padding: '6px 10px', fontSize: 12 }}
                rows={Math.min(6, (node.value || '').split('\n').length + 1)}
                value={node.value || ''}
                spellCheck={false}
                onChange={(e) => mutateNode(node.id, (cur) => ({ ...cur, value: e.target.value }))}
              />
            ) : (
              <input
                className="field mono"
                style={{ height: 28, fontSize: 12.5 }}
                value={node.value || ''}
                spellCheck={false}
                onChange={(e) => mutateNode(node.id, (cur) => ({ ...cur, value: e.target.value }))}
                placeholder={t('config.nginx.valuePlaceholder')}
              />
            )}
          </div>

          <button
            type="button"
            onClick={() => mutateNode(node.id, () => null)}
            className="btn btn-danger btn-sm btn-icon reveal shrink-0"
            title={t('config.nginx.deleteDirective')}
          >
            <Icon name="trash" className="w-3.5 h-3.5" />
          </button>
        </div>
      );
    }

    // Container block (main / events / http / server / location / upstream ...)
    const [ic, hue] = BLOCK_STYLE[node.key || ''] || ['code', '#94a3b8'];
    const children = node.children || [];
    const dirCount = children.filter((c) => c.kind === 'directive').length;
    const subBlkCount = children.filter((c) => c.kind === 'block').length;
    // Default collapse disabled blocks & deeper location blocks cleanly so big nginx.conf stays scannable
    const isCollapsed = collapsed[node.id] ?? (!node.enabled || depth >= 2);

    return (
      <div
        key={node.id}
        className={`rounded-[14px] border overflow-hidden transition-opacity ${
          node.enabled
            ? 'bg-[var(--s1)] border-[var(--line)]'
            : 'bg-[var(--s1)] border-dashed border-[var(--line-2)] opacity-60'
        }`}
      >
        <div className="group flex items-center gap-2.5 px-3.5 py-2.5">
          <Tile icon={ic} hue={hue} sm />
          <button
            type="button"
            onClick={() => toggleCollapse(node.id)}
            className="flex-1 min-w-0 text-left cursor-pointer"
          >
            <div className="flex items-center gap-2 flex-wrap">
              <span className="text-[13.5px] font-semibold truncate">
                {node.title || `${node.key} ${node.args || ''}`.trim()}
              </span>
              {!node.enabled && <span className="pill">{t('config.nginx.commentedOut')}</span>}
              <span className="text-[12px] text-[var(--mut)] num">
                {dirCount > 0 ? t('config.nginx.dirCount', { count: dirCount }) : ''}
                {dirCount > 0 && subBlkCount > 0 ? ' · ' : ''}
                {subBlkCount > 0 ? t('config.nginx.subBlocks', { count: subBlkCount }) : ''}
              </span>
            </div>
          </button>

          {node.key === 'location' && (
            <input
              className="field mono hidden sm:block"
              style={{ height: 26, width: 150, fontSize: 12 }}
              value={node.args || ''}
              onClick={(e) => e.stopPropagation()}
              onChange={(e) =>
                mutateNode(node.id, (cur) => ({
                  ...cur,
                  args: e.target.value,
                  title: t('config.nginx.titleRoute', { path: e.target.value }),
                }))
              }
              placeholder={t('config.nginx.matchPath')}
              spellCheck={false}
            />
          )}

          {node.key !== 'main' && (
            <button
              type="button"
              onClick={() => mutateNode(node.id, () => null)}
              className="btn btn-danger btn-sm btn-icon reveal"
              title={t('config.nginx.deleteBlock')}
            >
              <Icon name="trash" className="w-3.5 h-3.5" />
            </button>
          )}

          <input
            type="checkbox"
            className="swc"
            checked={node.enabled}
            title={node.enabled ? t('config.nginx.blockDisable') : t('config.nginx.blockEnable')}
            onChange={() => mutateNode(node.id, (cur) => ({ ...cur, enabled: !cur.enabled }))}
          />

          <button
            type="button"
            onClick={() => toggleCollapse(node.id)}
            className="btn btn-ghost btn-sm btn-icon"
          >
            <Icon name={isCollapsed ? 'chevronDown' : 'chevronUp'} className="w-3.5 h-3.5" />
          </button>
        </div>

        {!isCollapsed && (
          <div className="px-3.5 pb-3.5 pt-1 space-y-2 border-t hair">
            {children.map((child) =>
              child.kind === 'block' ? (
                <div key={child.id} className="pl-2.5 border-l-2 hair">
                  {renderNode(child, depth + 1)}
                </div>
              ) : (
                renderNode(child, depth + 1)
              ),
            )}

            <div className="flex flex-wrap items-center gap-1.5 pt-1">
              <button
                type="button"
                className="add-dashed"
                style={{ height: 26, fontSize: 12 }}
                onClick={() => addChild(node.id, 'directive')}
              >
                <Icon name="plus" className="w-3 h-3" />
                {t('config.nginx.addDirective')}
              </button>
              {node.key === 'http' && (
                <button
                  type="button"
                  className="add-dashed"
                  style={{ height: 26, fontSize: 12 }}
                  onClick={() => addChild(node.id, 'server')}
                >
                  <Icon name="globe" className="w-3 h-3" />
                  {t('config.nginx.addSite')}
                </button>
              )}
              {node.key === 'server' && (
                <>
                  <button
                    type="button"
                    className="add-dashed"
                    style={{ height: 26, fontSize: 12 }}
                    onClick={() => addChild(node.id, 'proxy')}
                  >
                    <Icon name="route" className="w-3 h-3" />
                    {t('config.nginx.reverseProxy')}
                  </button>
                  <button
                    type="button"
                    className="add-dashed"
                    style={{ height: 26, fontSize: 12 }}
                    onClick={() => addChild(node.id, 'ws')}
                  >
                    <Icon name="zap" className="w-3 h-3" />
                    WebSocket
                  </button>
                  <button
                    type="button"
                    className="add-dashed"
                    style={{ height: 26, fontSize: 12 }}
                    onClick={() => addChild(node.id, 'cache')}
                  >
                    <Icon name="box" className="w-3 h-3" />
                    {t('config.nginx.staticCache')}
                  </button>
                </>
              )}
            </div>
          </div>
        )}
      </div>
    );
  };

  if (loading) {
    return (
      <div className="panel p-12 text-center text-[13px] text-[var(--mut)]">
        {t('config.nginx.scanning')}
      </div>
    );
  }

  if (nginxList.length === 0) {
    return (
      <div className="panel p-12 text-center">
        <div className="mx-auto w-fit">
          <Tile icon="globe" hue="#94a3b8" />
        </div>
        <div className="mt-4 text-[15px] font-semibold">{t('config.nginx.noConfTitle')}</div>
        <div className="mt-1 text-[13px] text-[var(--mut)]">
          {t('config.nginx.noConfDesc').split('{dir}')[0]}
          <span className="mono">{nginxDir || '/etc/nginx/conf.d'}</span>
          {t('config.nginx.noConfDesc').split('{dir}')[1]}
        </div>
      </div>
    );
  }

  return (
    <div
      className="grid grid-cols-1 lg:grid-cols-[240px_1fr] gap-4"
      style={{ height: 'clamp(480px, calc(100vh - 340px), 740px)' }}
    >
      {/* Left Conf List (Independent internal scroll) */}
      <div className="space-y-1.5 overflow-y-auto scroll pr-1 min-h-0">
        {nginxList.map((c) => (
          <button
            key={c.path}
            onClick={() => onSelectConf(c.path)}
            className={`opt ${c.path === activeConfPath ? 'on' : ''}`}
          >
            <div className="flex items-center gap-2">
              <span className="dot dot-ok dot-still" />
              <span className="text-[13.5px] font-medium truncate">{c.domain}</span>
            </div>
            <div className="mt-1 flex items-center justify-between text-[12px] text-[var(--mut)]">
              <span className="mono truncate">{c.name}</span>
              <span className="shrink-0">{t('config.nginx.blockCount', { count: c.blocks })}</span>
            </div>
          </button>
        ))}
      </div>

      {/* Right Fixed-Height Card with Pinned Header + Internal Scroll */}
      {doc && (
        <div className="panel flex flex-col min-w-0 min-h-0 overflow-hidden">
          {/* Pinned Header Toolbar */}
          <div className="shrink-0 px-5 py-3.5 border-b hair flex flex-wrap items-center justify-between gap-3 bg-[var(--card)]">
            <div className="min-w-0">
              <div className="text-[15.5px] font-semibold tracking-tight truncate">{doc.domain}</div>
              <div className="mono text-[12px] text-[var(--mut)] truncate mt-0.5">{doc.path}</div>
            </div>

            <div className="flex items-center gap-2 flex-wrap">
              {mode === 'blocks' && !doc.fallbackRaw && (
                <button
                  type="button"
                  onClick={() => setShowComments((v) => !v)}
                  className={`chipbtn ${showComments ? 'on' : ''}`}
                  style={{ height: 28, fontSize: 12 }}
                  title={t('config.nginx.commentsTip')}
                >
                  {t('config.nginx.comments')}
                </button>
              )}
              <div className="seg">
                <button
                  className={mode === 'blocks' ? 'on' : ''}
                  disabled={doc.fallbackRaw}
                  onClick={() => onSwitchMode('blocks')}
                >
                  <Icon name="blocks" className="w-3.5 h-3.5" />
                  {t('config.nginx.modeBlocks')}
                </button>
                <button
                  className={mode === 'raw' ? 'on' : ''}
                  onClick={() => onSwitchMode('raw')}
                >
                  <Icon name="code" className="w-3.5 h-3.5" />
                  {t('config.modeRaw')}
                </button>
              </div>
              <button
                onClick={() => onPin(doc.path, doc.domain)}
                className="btn btn-ghost btn-sm btn-icon"
                title={t('config.nginx.pin')}
              >
                <Icon name="star" className="w-3.5 h-3.5" />
              </button>
              <button onClick={onTest} className="btn btn-secondary btn-sm">
                <Icon name="check" className="w-3.5 h-3.5" />
                <span>{t('config.nginx.test')}</span>
              </button>
              <button
                disabled={saving}
                onClick={onSaveAndReload}
                className="btn btn-primary btn-sm"
              >
                <Icon name="refresh" className="w-3.5 h-3.5" />
                <span>{saving ? t('common.saving') : t('config.nginx.saveReload')}</span>
              </button>
            </div>
          </div>

          {/* Pinned Status Banners */}
          {doc.fallbackRaw && doc.fallbackReason && (
            <div className="shrink-0 mx-5 mt-3 px-3.5 py-2 rounded-xl pill-warn text-[12.5px]">
              {payloadText(doc.fallbackReasonInfo, doc.fallbackReason)}
            </div>
          )}
          {banner && (
            <div
              className={`shrink-0 mx-5 mt-3 px-3.5 py-2.5 rounded-xl text-[12.5px] mono whitespace-pre-wrap max-h-28 overflow-y-auto scroll ${
                banner.ok ? 'bn-ok' : 'bn-err'
              }`}
            >
              {banner.rolledBack && t('config.nginx.rolledBack') + '\n'}
              {banner.output || (banner.ok ? t('config.nginx.testOk') : t('config.nginx.testFailed'))}
            </div>
          )}

          {/* Fixed-Height Internal Scrollable Body */}
          {mode === 'blocks' && !doc.fallbackRaw ? (
            <div className="flex-1 min-h-0 overflow-y-auto scroll p-4 space-y-3">
              {doc.nodes.map((node) => renderNode(node, 0))}
            </div>
          ) : (
            <div className="flex-1 min-h-0 p-4 flex flex-col">
              <textarea
                className="code flex-1 min-h-0 w-full scroll"
                style={{ resize: 'none', height: '100%' }}
                spellCheck={false}
                value={rawPreview}
                onChange={(e) => onChangeRaw(e.target.value)}
              />
            </div>
          )}
        </div>
      )}
    </div>
  );
};
