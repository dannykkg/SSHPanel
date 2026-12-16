import React, { useEffect, useState } from 'react';
import type { AgentApprovalRequest } from '../types';
import { Icon, Tile } from './Icons';

interface Props {
  request: AgentApprovalRequest;
  queuedCount: number;
  onResolve: (id: string, approved: boolean) => void;
}

export const AgentApprovalModal: React.FC<Props> = ({ request, queuedCount, onResolve }) => {
  const [remainSec, setRemainSec] = useState(() =>
    Math.max(0, Math.ceil((request.expiresAt - Date.now()) / 1000)),
  );
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const update = () => {
      setRemainSec(Math.max(0, Math.ceil((request.expiresAt - Date.now()) / 1000)));
    };
    update();
    const timer = window.setInterval(update, 500);
    return () => window.clearInterval(timer);
  }, [request.id, request.expiresAt]);

  const handle = async (approved: boolean) => {
    if (submitting) return;
    setSubmitting(true);
    try {
      await onResolve(request.id, approved);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 overlay flex items-center justify-center p-4">
      <div className="sheet pop-in w-full max-w-[520px] overflow-hidden">
        <div className="px-6 pt-6 flex items-start gap-3.5">
          <Tile icon="shield" hue="#7c6cff" />
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <h3 className="text-[17px] font-semibold tracking-tight m-0">
                AI Agent 请求访问服务器
              </h3>
              {queuedCount > 1 && (
                <span className="pill pill-warn">还有 {queuedCount - 1} 条待确认</span>
              )}
            </div>
            <p className="mt-1 text-[13px] text-[var(--mut)] m-0 leading-relaxed">
              本次 Vault 解锁期间首次访问该主机，允许后在锁定或退出前不再重复弹窗。
            </p>
          </div>
        </div>

        <div className="p-6 space-y-4">
          <div className="p-3.5 rounded-xl bg-[var(--s1)] border hair flex items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="text-[14px] font-semibold truncate">{request.hostName}</div>
              <div className="flex items-center gap-2 mt-0.5 text-[12px] text-[var(--mut)]">
                <span className="mono">{request.alias}</span>
                <span className="opacity-40">·</span>
                <span>{request.authType === 'ssh_key' ? '单次密钥代签' : '内置安全通道'}</span>
                {request.bypassTun && (
                  <>
                    <span className="opacity-40">·</span>
                    <span>绕过 TUN</span>
                  </>
                )}
              </div>
            </div>
            <span className="pill pill-acc shrink-0 num">{remainSec}s</span>
          </div>

          <div>
            <div className="label">AI 请求执行的命令</div>
            <pre className="code p-3 m-0 whitespace-pre-wrap break-all selectable max-h-[140px] overflow-auto">
              {request.command}
            </pre>
          </div>
        </div>

        <div className="px-6 py-4 border-t hair flex items-center justify-between gap-3 bg-[var(--s1)]">
          <span className="text-[12px] text-[var(--mut)]">
            锁定 Vault 或关闭 AI 开关将立即撤销授权
          </span>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              disabled={submitting}
              onClick={() => handle(false)}
              className="btn btn-secondary"
            >
              拒绝
            </button>
            <button
              type="button"
              disabled={submitting}
              onClick={() => handle(true)}
              className="btn btn-primary"
            >
              <Icon name="check" className="w-3.5 h-3.5" />
              <span>允许本次解锁期间访问</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
